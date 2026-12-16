package testingworkbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/assetyaml"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// AssetYAMLSource 是用例或编排编辑器可读取的原文和并发令牌。
type AssetYAMLSource struct {
	Text        string `json:"text"`        // 用户可以修正的 YAML 原文。
	Fingerprint string `json:"fingerprint"` // 打开时的源内容 SHA-256。
	Revision    int    `json:"revision"`    // 对应的 SQLite 草稿修订。
	Changed     bool   `json:"changed"`     // 源文件相对已保存草稿有外部修改。
	Path        string `json:"path"`        // 相对于工作台数据根的源文件位置。
}

// AssetYAMLForm 校验用例或编排原文，或将表单改动合并回原文。
type AssetYAMLForm struct {
	Kind      AssetKind   `json:"kind,omitempty"`      // case 或 flow，旧请求省略时按 case 解析。
	Text      string      `json:"text"`                // 原文，新草稿生成时可空。
	Draft     *Definition `json:"draft,omitempty"`     // 存在时按表单更新，否则解析原文。
	StepOrder []int       `json:"stepOrder,omitempty"` // 新顺序下的原步骤或环节下标，-1 表示新增。
}

// AssetYAMLPreview 返回同一份测试资产的原文和表单定义。
type AssetYAMLPreview struct {
	Text  string     `json:"text"`  // 可保存的 YAML。
	Draft Definition `json:"draft"` // 已按对应资产契约校验的字段。
}

// AssetYAMLEdit 保存用例或编排时携带的编辑来源。
type AssetYAMLEdit struct {
	Text        *string `json:"text,omitempty"`        // 应用到表单的原文，省略时由服务读取。
	Fingerprint string  `json:"fingerprint,omitempty"` // 原文读取令牌，外部修改的源文件须确认。
	StepOrder   []int   `json:"stepOrder,omitempty"`   // 表单步骤或环节与原节点的对应关系。
}

// yamlDefinition 是两类源文件共用的字段。可选指针区分用例步骤与编排成员。
type yamlDefinition struct {
	ID           string     `yaml:"id,omitempty"`           // V2 稳定身份。
	Kind         AssetKind  `yaml:"kind,omitempty"`         // V2 文件类型。
	Name         string     `yaml:"name"`                   // 资产名称。
	Goal         string     `yaml:"goal,omitempty"`         // 业务目标或预期。
	Module       string     `yaml:"module,omitempty"`       // 所属业务模块。
	Dependencies []string   `yaml:"dependencies,omitempty"` // 回归选测使用的共享依赖。
	StepDelayMS  *StepDelay `yaml:"stepDelayMs,omitempty"`  // 默认步骤停留毫秒数，缺省为正常速度。
	Steps        *[]Step    `yaml:"steps,omitempty"`        // 用例步骤，可为空列表。
	Members      *[]Member  `yaml:"members,omitempty"`      // 编排环节，可为空列表。
}

// ReadAssetYAML 按项目和资产身份读取用例或编排源文件，返回可修复的原文。
func (s *Service) ReadAssetYAML(ctx context.Context, projectID, id string) (AssetYAMLSource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var asset Asset
	if err := s.repo.get(ctx, assetDoc, id, &asset); err != nil {
		return AssetYAMLSource{}, err
	}
	if asset.ProjectID != projectID || !usesAssetYAML(asset.Kind) {
		return AssetYAMLSource{}, ErrMissing
	}
	var project Project
	if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
		return AssetYAMLSource{}, err
	}
	source, _, err := s.readAssetSource(project.Directory, asset)
	if projectfs.ValidDirectory(project.Directory) {
		source.Path = "test/" + project.Directory + "/" + assetSourcePath(asset)
	}
	return source, err
}

// PreviewAssetYAML 校验原文或预览表单改动，允许未写完的草稿且不产生持久写入。
//
//	preview, err := testingworkbench.PreviewAssetYAML(testingworkbench.AssetYAMLForm{Kind: testingworkbench.Flow, Text: yamlText})
func PreviewAssetYAML(form AssetYAMLForm) (AssetYAMLPreview, error) {
	kind := form.Kind
	if kind == "" {
		kind = Case
	}
	if !usesAssetYAML(kind) {
		return AssetYAMLPreview{}, invalid("YAML 仅用于测试用例和测试编排")
	}
	text := form.Text
	if form.Draft != nil {
		draft := *form.Draft
		draft.Name = strings.TrimSpace(draft.Name)
		if err := validateDraft(kind, draft, false); err != nil {
			return AssetYAMLPreview{}, err
		}
		var err error
		text, err = renderAssetYAML(kind, text, draft, form.StepOrder)
		if err != nil {
			return AssetYAMLPreview{}, invalid(err.Error())
		}
	}
	definition, err := parseAssetYAML(kind, text)
	if err != nil {
		return AssetYAMLPreview{}, err
	}
	return AssetYAMLPreview{Text: text, Draft: definition}, nil
}

// SaveAssetYAML 按已有草稿、当前定义或历史版本的语义保存资产，并校验源文件修订。
func (s *Service) SaveAssetYAML(ctx context.Context, update Asset, activate, publish bool, edit AssetYAMLEdit) (Asset, error) {
	if !usesAssetYAML(update.Kind) || activate && publish {
		return Asset{}, ErrInput
	}
	mode := saveDraft
	if activate {
		mode = saveCurrent
	} else if publish {
		mode = publishVersion
	}
	return s.saveAssetSource(ctx, update.ProjectID, update, mode, &edit)
}

// renderAssetYAML 按资产种类生成对应的有序字段，并将表单改动同步到原节点。
func renderAssetYAML(kind AssetKind, text string, draft Definition, order []int) (string, error) {
	draft = normalizeDefinition(draft)
	value := yamlDefinition{Name: draft.Name, Goal: draft.Goal, Module: draft.Module, Dependencies: draft.Dependencies, StepDelayMS: draft.StepDelayMS}
	version := assetyaml.Version
	if draft.SourceID != "" {
		version = assetyaml.Structured
		value.ID = draft.SourceID
		value.Kind = kind
	}
	if kind == Flow {
		value.Members = &draft.Members
		return assetyaml.MergeVersion(text, value, "members", order, version)
	}
	value.Steps = &draft.Steps
	return assetyaml.MergeVersion(text, value, "steps", order, version)
}

// parseAssetYAML 复用既有业务校验，将两类源文件转成编辑器和运行计划使用的定义。
func parseAssetYAML(kind AssetKind, text string) (Definition, error) {
	value, err := assetyaml.Decode[yamlDefinition](text)
	if err != nil {
		return Definition{}, invalid(err.Error())
	}
	version, err := assetyaml.Schema(text)
	if err != nil {
		return Definition{}, invalid(err.Error())
	}
	if version == assetyaml.Structured && (value.Kind != kind || !identifier.MatchString(value.ID)) || version == assetyaml.Version && (value.Kind != "" || value.ID != "") {
		return Definition{}, invalid("请核对 YAML 版本、kind 和 id")
	}
	draft := Definition{SourceID: value.ID, Name: strings.TrimSpace(value.Name), Goal: value.Goal, Module: value.Module, Dependencies: value.Dependencies, StepDelayMS: value.StepDelayMS}
	if kind == Flow {
		if value.Steps != nil {
			return Definition{}, invalid("测试编排在 members 中引用用例")
		}
		if value.Members != nil {
			draft.Members = *value.Members
			for i := range draft.Members {
				if draft.Members[i].Bindings == nil {
					draft.Members[i].Bindings = map[string]string{}
				}
			}
		}
	} else {
		if value.Members != nil {
			return Definition{}, invalid("测试用例在 steps 中定义步骤")
		}
		if value.Steps != nil {
			draft.Steps = *value.Steps
		}
	}
	if err := validateDraft(kind, draft, false); err != nil {
		return Definition{}, err
	}
	return normalizeDefinition(draft), nil
}

// readAssetSource 优先读磁盘，源文件缺失时从已提交的 YAML 或旧定义恢复编辑视图。
func (s *Service) readAssetSource(directory string, asset Asset) (AssetYAMLSource, bool, error) {
	text := asset.YAMLSource
	if text == "" && asset.Draft.Name != "" {
		var err error
		text, err = renderAssetYAML(asset.Kind, "", asset.Draft, nil)
		if err != nil {
			return AssetYAMLSource{}, false, err
		}
	}
	if projectfs.ValidDirectory(directory) {
		data, err := s.files.ReadProjectFile(directory, assetSourcePath(asset), assetyaml.MaxBytes)
		if err == nil {
			raw := string(data)
			return AssetYAMLSource{Text: raw, Fingerprint: sourceFingerprint(raw), Revision: asset.Revision, Changed: raw != text}, true, nil
		}
		if errors.Is(err, fs.ErrInvalid) {
			return AssetYAMLSource{}, false, ErrInput
		}
		if !errors.Is(err, os.ErrNotExist) {
			return AssetYAMLSource{}, false, err
		}
	}
	if asset.YAMLSource != "" {
		// 曾有源文件被外部删除，旧指纹不能在无提示的情况下重新创建。
		return AssetYAMLSource{Text: text, Fingerprint: sourceFingerprint("missing:" + text), Revision: asset.Revision, Changed: true}, false, nil
	}
	return AssetYAMLSource{Text: text, Fingerprint: sourceFingerprint(text), Revision: asset.Revision}, false, nil
}

// usesAssetYAML 判定拥有独立 YAML 源文件的测试资产类别。
func usesAssetYAML(kind AssetKind) bool { return kind == Case || kind == Flow }

// assetSourcePath 根据资产类别和服务器分配的稳定 ID 定位源文件。
func assetSourcePath(asset Asset) string {
	if asset.Kind == Flow {
		return "flows/" + asset.ID + ".yaml"
	}
	return "cases/" + asset.ID + ".yaml"
}

// sourceFingerprint 直接按内容字节计算令牌，保留注释和换行改动的冲突检测。
func sourceFingerprint(text string) string {
	hash := sha256.Sum256([]byte(text))
	return hex.EncodeToString(hash[:])
}

// prepareSource 只在内存合并草稿。单文件和多文件事务均按同一原文指纹比较。
func (s *Service) prepareSource(directory string, previous Asset, asset *Asset, edit *AssetYAMLEdit) (sourceChange, error) {
	source, exists, err := s.readAssetSource(directory, previous)
	if err != nil {
		return sourceChange{}, err
	}
	if edit != nil && edit.Fingerprint != "" && edit.Fingerprint != source.Fingerprint ||
		source.Changed && (edit == nil || edit.Fingerprint == "") {
		return sourceChange{}, fmt.Errorf("YAML 文件已在外部修改，请重新读取 YAML 后保存: %w", ErrConflict)
	}
	text := source.Text
	var order []int
	if edit != nil {
		if edit.Text != nil {
			text = *edit.Text
		}
		order = edit.StepOrder
	}
	merged, err := PreviewAssetYAML(AssetYAMLForm{Kind: asset.Kind, Text: text, Draft: &asset.Draft, StepOrder: order})
	if err != nil {
		return sourceChange{}, err
	}
	merged.Draft.DataSources = retainDraftData(asset.Draft, merged.Draft)
	asset.YAMLSource, asset.Draft = merged.Text, merged.Draft
	before := source.Text
	if !exists {
		before = ""
	}
	return sourceChange{Path: assetSourcePath(*asset), Before: before, After: merged.Text, Exists: exists}, nil
}

// stageAssetSource 校验并原子替换源文件，返回 SQLite 事务失败时的恢复操作。
// 调用方持有领域写入锁，写入前另行核对磁盘状态变化。
func (s *Service) stageAssetSource(directory string, previous Asset, asset *Asset, edit *AssetYAMLEdit) (func(), error) {
	change, err := s.prepareSource(directory, previous, asset, edit)
	if err != nil {
		return nil, err
	}
	path, exists := change.Path, change.Exists
	if exists && change.After == change.Before {
		return func() {}, nil
	}
	current, currentExists, err := s.readAssetSource(directory, previous)
	if err != nil {
		return nil, err
	}
	if currentExists != exists || exists && current.Text != change.Before {
		return nil, fmt.Errorf("文件已变化: %w", ErrConflict)
	}
	if err := s.files.SaveProjectFile(directory, path, []byte(change.After)); err != nil {
		return nil, err
	}
	return func() {
		// 仅回滚仍是本次刚写的文件，保留外部编辑器随后写入的内容。
		current, err := s.files.ReadProjectFile(directory, path, assetyaml.MaxBytes)
		if err != nil || string(current) != change.After {
			return
		}
		if exists {
			err = s.files.SaveProjectFile(directory, path, []byte(change.Before))
		} else {
			err = s.files.RemoveProjectFile(directory, path)
		}
		if err != nil {
			log.Printf("AI 测试恢复 YAML 草稿失败: %v", err)
		}
	}, nil
}
