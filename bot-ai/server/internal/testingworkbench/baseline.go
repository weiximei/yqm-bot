package testingworkbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"math"
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/screenshot"
)

// saveImage 是本机执行器可选的差异证据写入能力。
type saveImage interface {
	// SaveImage 将生成的差异图写入本轮证据目录。
	SaveImage(run Run, name string, source []byte) error
}

// baselineKey 按执行器、资产、版本和视口隔离基准，Playwright 继续读取既有索引。
func baselineKey(run Run) string {
	asset := run.Start.AssetID
	if kind := run.effectiveRunnerKind(); kind != RunnerPlaywright {
		asset = fmt.Sprintf("%q:%s", kind, asset)
	}
	if run.Start.Current {
		// 旧单用例回退到发布版本时可复用原基准；当前套件按完整冻结计划识别。
		if len(run.Batches) == 1 && run.Batches[0].Version > 0 && run.Batches[0].AssetID == run.Start.AssetID {
			return fmt.Sprintf("%s:%d:%s", asset, run.Batches[0].Version, run.Start.Viewport)
		}
		body, _ := json.Marshal(run.Batches)
		return fmt.Sprintf("%s:current:%x:%s", asset, sha256.Sum256(body), run.Start.Viewport)
	}
	return fmt.Sprintf("%s:%d:%s", asset, run.Start.Version, run.Start.Viewport)
}

// runBaselines 冻结这轮适用的截图基准。变更选测会移动步序，因此不套用整套基准。
func (s *Service) runBaselines(ctx context.Context, run Run) ([]Baseline, error) {
	items := []Baseline{}
	if run.Start.AcceptanceToken != "" {
		for position, batch := range run.Batches {
			if batch.Version == 0 {
				continue
			}
			baseRun := Run{RunnerKind: run.RunnerKind, Start: Start{AssetID: batch.AssetID, Version: batch.Version, Viewport: run.Start.Viewport}}
			baseline, err := s.runBaselines(ctx, baseRun)
			if err != nil {
				return nil, err
			}
			for _, source := range baseline {
				source.Batch = position
				items = append(items, source)
			}
		}
		return items, nil
	}
	if (!run.Start.Current && run.Start.Version == 0) || len(run.Rationale) > 0 {
		return items, nil
	}
	err := s.repo.get(ctx, baselineDoc, baselineKey(run), &items)
	if errors.Is(err, ErrMissing) {
		err = nil
	}
	return items, err
}

// SetBaseline 从已通过报告选定同一资产版本和视口的某个截图。
func (s *Service) SetBaseline(ctx context.Context, id string, batch, index int, tolerance float64) (Baseline, error) {
	if batch < 0 || index < 0 || math.IsNaN(tolerance) || tolerance < 0 || tolerance > 100 {
		return Baseline{}, invalid("截图基准容差须为 0 至 100")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	run, err := s.Run(ctx, id)
	if err != nil {
		return Baseline{}, err
	}
	if run.Status != Passed || (!run.Start.Current && run.Start.Version == 0) || len(run.Rationale) > 0 {
		return Baseline{}, invalid("仅通过的当前定义或历史版本运行可设为截图基准")
	}
	if batch >= len(run.Batches) || index >= len(run.Batches[batch].Steps) || run.Batches[batch].Steps[index].Action != Screenshot {
		return Baseline{}, invalid("请选择保存截图的浏览器步骤")
	}
	at := slices.IndexFunc(run.Results, func(step StepResult) bool { return step.Batch == batch && step.Index == index && step.Artifact != "" })
	if at < 0 {
		return Baseline{}, ErrMissing
	}
	if _, err = s.readArtifact(run, run.Results[at].Artifact); err != nil {
		return Baseline{}, err
	}
	items, err := s.runBaselines(ctx, run)
	if err != nil {
		return Baseline{}, err
	}
	v := Baseline{Batch: batch, Index: index, RunID: id, Artifact: run.Results[at].Artifact, Tolerance: tolerance}
	at = slices.IndexFunc(items, func(base Baseline) bool { return base.Batch == batch && base.Index == index })
	if at < 0 {
		items = append(items, v)
	} else {
		items[at] = v
	}
	return v, s.repo.save(ctx, baselineDoc, baselineKey(run), items)
}

// compare 将步骤实测截图与冻结基准比较，失败时真正影响报告结论。
func (s *Service) compare(ctx context.Context, run Run, result *StepResult, runner Runner) {
	if result.Status != Passed || result.Artifact == "" || run.Batches[result.Batch].Steps[result.Index].Action != Screenshot {
		return
	}
	i := slices.IndexFunc(run.Baselines, func(base Baseline) bool { return base.Batch == result.Batch && base.Index == result.Index })
	if i < 0 {
		return
	}
	base := run.Baselines[i]
	source, err := s.Run(ctx, base.RunID)
	if err != nil {
		result.Status, result.Actual = Blocked, "截图基准已不可读取"
		return
	}
	before, err := s.readArtifact(source, base.Artifact)
	if err != nil {
		result.Status, result.Actual = Blocked, "截图基准已不可读取"
		return
	}
	after, err := runner.Artifact(run, result.Artifact)
	if err != nil {
		result.Status, result.Actual = Blocked, "现场截图已不可读取"
		return
	}
	difference, err := screenshot.Compare(ctx, before, after)
	if err != nil {
		result.Status, result.Actual = Blocked, "截图尺寸过大、已取消或 PNG 无效"
		return
	}
	if difference.Percent == nil {
		result.Status, result.Actual = Failed, "截图尺寸与基准不同"
		result.Comparison = &ImageComparison{}
		return
	}
	comparison := ImageComparison{Percent: difference.Percent}
	if saver, ok := runner.(saveImage); ok {
		var data bytes.Buffer
		name := fmt.Sprintf("%d-%d-diff.png", result.Batch, result.Index)
		if err = png.Encode(&data, difference.Overlay); err == nil && saver.SaveImage(run, name, data.Bytes()) == nil {
			comparison.Diff = name
		}
	}
	result.Comparison = &comparison
	result.Actual = fmt.Sprintf("差异像素 %.2f%%，允许 %.2f%%", *difference.Percent, base.Tolerance)
	if *difference.Percent > base.Tolerance {
		result.Status = Failed
	}
}
