package testingworkbench

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/assetyaml"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/portable"
)

// importReceiptDoc 和目标索引同事务写入，防止网络重试时生成另一套本机身份。
const importReceiptDoc documentKind = "definition-import"

// DefinitionExchange 请求本机导出，或预检和导入已审核的可移植定义。
type DefinitionExchange struct {
	ProjectID     string `json:"projectId"`     // 本机项目。
	EnvironmentID string `json:"environmentId"` // 本机显式选定的目标环境。
	Text          string `json:"text"`          // 空值表示导出当前已保存定义。
	Token         string `json:"token"`         // 首次留空，仅确认相同预览时提交。
}

// DefinitionPreview 不包含登录态、审批、账户或历史结果。
type DefinitionPreview struct {
	Text     string   `json:"text"`     // 本机交换的 YAML 源文。
	Token    string   `json:"token"`    // 未确认导入时绑定目标与内容。
	Paths    []string `json:"paths"`    // 按相对路径排列的变更清单。
	Imported bool     `json:"imported"` // 已提交索引后为真。
}

// suiteFile 只接受独立的已审核用例或流程。
type suiteFile struct {
	portable.Header `yaml:",inline"` // 套件名称与来源身份。
	Members         []Member         `yaml:"members"` // 不带运行结果的定义引用。
}

// planFile 不携带启用、最近触发时间、密钥或授权。
type planFile struct {
	portable.Header `yaml:",inline"` // 计划身份。
	TaskID          string           `yaml:"taskId,omitempty"`    // 同包需求身份，仅部署和 CI 可关联。
	SuiteID         string           `yaml:"suiteId"`             // 同包内回归集。
	EnvironmentID   string           `yaml:"environmentId"`       // 来源环境标识，仅供核对。
	Trigger         Trigger          `yaml:"trigger"`             // 定时、部署或 CI。
	Interval        int              `yaml:"interval,omitempty"`  // 定时间隔分钟数。
	Viewport        Viewport         `yaml:"viewport"`            // 运行设备。
	DatasetID       string           `yaml:"datasetId,omitempty"` // 非敏感参数引用。
}

// ExchangeDefinitions 按项目复用文件日志与业务事务。示例 POST /api/v1/testing/definitions，首次只传 projectId。
func (s *Service) ExchangeDefinitions(ctx context.Context, in DefinitionExchange) (DefinitionPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var p Project
	var out DefinitionPreview
	if err := s.repo.get(ctx, projectDoc, in.ProjectID, &p); err != nil {
		return out, err
	}
	if in.Text == "" {
		if in.Token != "" {
			return out, ErrConflict
		}
		b, err := s.exportDefinitions(ctx, p)
		if err != nil {
			return out, err
		}
		out.Text, err = assetyaml.MergeVersion("", b, "", nil, assetyaml.Structured)
		if err != nil {
			return out, invalid(err.Error())
		}
		if _, err := portable.Read(out.Text); err != nil {
			return out, invalid(err.Error())
		}
		out.Paths = slices.Sorted(maps.Keys(b.Files))
		return out, nil
	}
	env, err := environment(p, in.EnvironmentID)
	if err != nil {
		return out, err
	}
	b, err := portable.Read(in.Text)
	if err != nil {
		return out, invalid(err.Error())
	}
	out.Paths = slices.Sorted(maps.Keys(b.Files))
	out.Text = in.Text
	out.Token = planDigest([]any{p.ID, p.Revision, env, in.Text})
	if in.Token != "" && in.Token != out.Token {
		return out, ErrConflict
	}
	receipt := p.ID + "/" + planDigest(b)
	var previous string
	if err := s.repo.get(ctx, importReceiptDoc, receipt, &previous); !errors.Is(err, ErrMissing) {
		if err != nil {
			return out, err
		}
		return out, fmt.Errorf("该项目已经导入此定义包: %w", ErrConflict)
	}
	batch, err := s.prepareImport(ctx, p, env, b)
	if err != nil {
		return out, invalid(err.Error())
	}
	if in.Token == "" {
		return out, nil
	}
	if err := s.ensureProjectDirectory(ctx, &p); err != nil {
		return out, err
	}
	batch.writes = append(batch.writes, definitionWrite{importReceiptDoc, receipt, env.ID})
	if err := s.commitDefinitions(ctx, p, batch.files, batch.writes); err != nil {
		return out, err
	}
	out.Imported = true
	out.Token = ""
	return out, nil
}

// encodeFile 加入独立源文，拒绝重复身份。
func encodeFile[T any](b portable.Bundle, kind portable.Kind, id string, value T) error {
	name := portable.Path(kind, id)
	if _, ok := b.Files[name]; ok {
		return invalid("重复定义：" + name)
	}
	text, err := assetyaml.MergeVersion("", value, "", nil, assetyaml.Structured)
	if err != nil {
		return err
	}
	b.Files[name] = text
	return nil
}

// exportDefinitions 只导出当前生效的业务定义，排除未审核的草稿与本机运行参数。
func (s *Service) exportDefinitions(ctx context.Context, p Project) (portable.Bundle, error) {
	b := portable.Bundle{Files: map[string]string{}}
	if err := encodeFile(b, portable.Project, p.ID, portable.Header{Kind: portable.Project, ID: p.ID, Name: p.Name}); err != nil {
		return b, err
	}
	for _, env := range p.Environments {
		if err := encodeFile(b, portable.Environment, env.ID, portable.EnvironmentFile{Header: portable.Header{Kind: portable.Environment, ID: env.ID, Name: env.Name}, VersionPath: env.VersionPath}); err != nil {
			return b, err
		}
	}
	pages, err := s.repo.elementPages(ctx, p.ID)
	if err != nil {
		return b, err
	}
	for _, page := range pages {
		if page.ProjectID == p.ID && page.Current != "" {
			b.Files[portable.Path(portable.Elements, page.ID)] = page.Current
		}
	}
	assets, err := s.repo.projectAssets(ctx, p.ID)
	if err != nil {
		return b, err
	}
	names := map[string]string{}
	for _, a := range assets {
		d := activeDefinition(a)
		if d.Name == "" || a.Kind == Playwright {
			continue
		}
		names[a.ID] = a.ID
		if d.SourceID != "" {
			names[a.ID] = d.SourceID
		}
	}
	for _, a := range assets {
		id := names[a.ID]
		if id == "" {
			continue
		}
		d := activeDefinition(a)
		d.Members = slices.Clone(d.Members)
		for i, m := range d.Members {
			if names[m.ID] == "" || m.Version > 0 {
				return b, invalid("存在不可移植的脚本、缺失成员或历史固定版本：" + d.Name)
			}
			d.Members[i].ID = names[m.ID]
		}
		if a.Kind == Suite {
			if err := encodeFile(b, portable.Suite, id, suiteFile{portable.Header{Kind: portable.Suite, ID: id, Name: d.Name}, d.Members}); err != nil {
				return b, err
			}
			continue
		}
		original := ""
		if a.Current != nil && a.Current.Revision == a.Revision {
			original = a.YAMLSource
		}
		text, err := renderAssetYAML(a.Kind, original, d, nil)
		if err != nil {
			return b, err
		}
		path := portable.Path(portable.Kind(a.Kind), id)
		if b.Files[path] != "" {
			return b, invalid("重复来源 ID：" + id)
		}
		b.Files[path] = text
	}
	rules, err := list[Rule](ctx, s.repo, ruleDoc, -1)
	if err != nil {
		return b, err
	}
	for _, rule := range rules {
		if rule.Start.ProjectID != p.ID {
			continue
		}
		plan := planFile{Header: portable.Header{Kind: portable.Plan, ID: rule.ID, Name: rule.Name}, TaskID: rule.TaskID, SuiteID: names[rule.Start.AssetID], EnvironmentID: rule.Start.EnvironmentID, Trigger: rule.Trigger, Interval: rule.Interval, Viewport: rule.Start.Viewport}
		if len(rule.Start.Parameters) > 0 {
			plan.DatasetID = rule.ID
			params := map[string]string{}
			for key := range rule.Start.Parameters {
				params[key] = ""
			}
			if err := encodeFile(b, portable.Dataset, rule.ID, portable.DatasetFile{Header: portable.Header{Kind: portable.Dataset, ID: rule.ID, Name: rule.Name}, Parameters: params}); err != nil {
				return b, err
			}
		}
		if err := encodeFile(b, portable.Plan, rule.ID, plan); err != nil {
			return b, err
		}
	}
	tasks, err := list[DevelopmentTask](ctx, s.repo, taskDoc, -1)
	if err != nil {
		return b, err
	}
	for _, task := range tasks {
		if task.ProjectID != p.ID {
			continue
		}
		file := portable.Requirements{Header: portable.Header{Kind: portable.Requirement, ID: task.ID, Name: task.Name}}
		for _, rule := range task.Requirements {
			if rule.Superseded || rule.Expected == "" {
				continue
			}
			line := portable.Rule{ID: rule.ID, Expected: rule.Expected}
			if v := rule.Verification; v != nil && len(v.Assertions) == 1 && names[v.AssetID] != "" {
				ref := &portable.Reference{AssertionID: v.Assertions[0], MemberID: v.MemberID}
				if v.MemberID == "" {
					ref.CaseID = names[v.AssetID]
				} else {
					ref.FlowID = names[v.AssetID]
				}
				line.Verification = ref
			}
			file.Rules = append(file.Rules, line)
		}
		if len(file.Rules) > 0 {
			if err := encodeFile(b, portable.Requirement, file.ID, file); err != nil {
				return b, err
			}
		}
	}
	for _, rule := range rules {
		if rule.Start.ProjectID == p.ID && rule.TaskID != "" && b.Files[portable.Path(portable.Requirement, rule.TaskID)] == "" {
			return b, invalid("自动计划关联的需求尚无可导出的已确认预期：" + rule.Name)
		}
	}
	return b, nil
}

// importBatch 汇集纯内存预览，所有本机身份由服务重新生成。
type importBatch struct {
	writes []definitionWrite // 原子索引。
	files  []sourceChange    // 拒绝覆盖本机既有文件。
}

// prepareImport 按元素、用例、流程、套件和计划的依赖顺序校验。计划和验收断言不继承授权。
func (s *Service) prepareImport(ctx context.Context, p Project, env Environment, b portable.Bundle) (importBatch, error) {
	var batch importBatch
	existing, err := s.repo.projectAssets(ctx, p.ID)
	if err != nil {
		return batch, err
	}
	occupied := map[string]bool{}
	for _, a := range existing {
		occupied[a.ID] = true
		occupied[a.Draft.SourceID] = true
	}
	pages := map[string]elementPage{}
	assets := map[string]Asset{}
	datasets := map[string]portable.DatasetFile{}
	taskIDs := map[string]string{}
	paths := slices.Sorted(maps.Keys(b.Files))
	for _, kind := range []portable.Kind{portable.Project, portable.Environment, portable.Elements, portable.Dataset, portable.Case, portable.Flow, portable.Suite, portable.Requirement, portable.Plan} {
		for _, path := range paths {
			k, id, err := portable.Split(path)
			if err != nil {
				return batch, err
			}
			if k != kind {
				continue
			}
			text := b.Files[path]
			switch kind {
			case portable.Project:
				h, err := assetyaml.Decode[portable.Header](text)
				if err != nil || h.Kind != kind || h.ID == "" || h.Name == "" {
					return batch, invalid("项目元数据无效")
				}
				continue
			case portable.Environment:
				value, err := assetyaml.Decode[portable.EnvironmentFile](text)
				if err != nil || value.Kind != kind || value.ID != id || value.Name == "" || value.VersionPath != "" && !validBrowserPath(value.VersionPath) {
					return batch, invalid("环境定义无效：" + path)
				}
				continue
			case portable.Elements:
				page, err := parsePage(text)
				if err != nil {
					return batch, err
				}
				if page.ID != id {
					return batch, invalid("元素 ID 不匹配：" + path)
				}
				var prior ElementSource
				if err := s.repo.get(ctx, elementDoc, p.ID+"/"+id, &prior); !errors.Is(err, ErrMissing) {
					if err != nil {
						return batch, err
					}
					return batch, invalid("目标已有同名元素库：" + id)
				}
				pages[id] = page
				batch.writes = append(batch.writes, definitionWrite{elementDoc, p.ID + "/" + id, ElementSource{ID: id, ProjectID: p.ID, Revision: 1, Text: text, Current: text}})
			case portable.Dataset:
				value, err := assetyaml.Decode[portable.DatasetFile](text)
				if err != nil || value.ID != id || value.Kind != kind || len(value.Parameters) > 32 || len(value.Fixtures) > 20 {
					return batch, invalid("数据集无效：" + path)
				}
				for key, v := range value.Parameters {
					if !identifier.MatchString(key) || strings.HasPrefix(key, "credential.") || len(v) > 2000 || strings.Contains(v, "{{credential.") {
						return batch, invalid("数据集参数无效")
					}
				}
				for _, f := range value.Fixtures {
					if !s.files.HasUploadFixture(p.Directory, f) {
						return batch, invalid("请先在本机登记夹具：" + f)
					}
				}
				datasets[id] = value
			case portable.Case, portable.Flow, portable.Suite:
				if _, ok := assets[id]; ok || occupied[id] {
					return batch, invalid("重复资产 ID：" + id)
				}
				a := Asset{ID: newID(), ProjectID: p.ID, Kind: AssetKind(kind), Revision: 1, Versions: []Version{}}
				var d Definition
				if kind == portable.Suite {
					file, err := assetyaml.Decode[suiteFile](text)
					if err != nil || file.Kind != kind || file.ID != id {
						return batch, invalid("套件身份错误：" + path)
					}
					d = normalizeDefinition(Definition{Name: file.Name, Members: file.Members})
				} else {
					d, err = parseAssetYAML(a.Kind, text)
					if err != nil {
						return batch, err
					}
					if d.SourceID != "" && d.SourceID != id {
						return batch, invalid("定义身份不匹配：" + path)
					}
				}
				if err := validateDraft(a.Kind, d, true); err != nil {
					return batch, err
				}
				if kind == portable.Case {
					if _, err := s.resolvePages(ctx, p.ID, d, pages, true); err != nil {
						return batch, err
					}
				}
				for i, m := range d.Members {
					child, ok := assets[m.ID]
					if !ok || child.Kind == Suite || a.Kind == Flow && child.Kind != Case || m.Version != 0 {
						return batch, invalid("缺失或不兼容的成员：" + m.ID)
					}
					d.Members[i].ID = child.ID
				}
				if a.Kind == Flow {
					staged := map[string]Asset{}
					for _, child := range assets {
						if child.Kind == Case {
							steps, err := s.resolvePages(ctx, p.ID, child.Draft, pages, true)
							if err != nil {
								return batch, err
							}
							child.Current = &CurrentDefinition{Revision: 1, Definition: Definition{Name: child.Draft.Name, Steps: steps}}
							staged[child.ID] = child
						}
					}
					check, err := s.inspectFlowAssets(ctx, p.ID, d.Members, staged)
					if err != nil {
						return batch, err
					}
					for _, m := range check.Members {
						for _, issue := range m.Issues {
							if issue.Kind != FlowRunInput {
								return batch, invalid(issue.Message)
							}
						}
					}
				}
				a.Draft = d
				a.Current = &CurrentDefinition{Revision: 1, Definition: d}
				if usesAssetYAML(a.Kind) {
					text, err = renderAssetYAML(a.Kind, text, d, nil)
					if err != nil {
						return batch, err
					}
					a.YAMLSource = text
					path = assetSourcePath(a)
				} else {
					path = portable.Path(kind, a.ID)
				}
				assets[id] = a
				batch.writes = append(batch.writes, definitionWrite{assetDoc, a.ID, a})
			case portable.Requirement:
				file, err := assetyaml.Decode[portable.Requirements](text)
				if err != nil || file.Kind != kind || file.ID != id || len(file.Rules) == 0 || len(file.Rules) > chatMaxPoints {
					return batch, invalid("需求定义无效：" + path)
				}
				task := DevelopmentTask{ID: newID(), ProjectID: p.ID, EnvironmentID: env.ID, Name: file.Name}
				if task.Name == "" {
					task.Name = id
				}
				seen := map[string]bool{}
				for _, r := range file.Rules {
					if r.ID == "" || seen[r.ID] || strings.TrimSpace(r.Expected) == "" || len(r.Expected) > 4000 {
						return batch, invalid("重复或空白规则：" + r.ID)
					}
					seen[r.ID] = true
					rule := Requirement{ID: newID(), Kind: MaterialSource, Expected: r.Expected, Source: r.Expected, Coverage: CoverageUncovered, CoverageRevision: 1}
					if ref := r.Verification; ref != nil {
						child := assets[ref.CaseID]
						linked := child
						if ref.FlowID == "" && ref.MemberID != "" {
							return batch, invalid("用例引用不能指定编排成员：" + r.ID)
						}
						if ref.FlowID != "" {
							linked = assets[ref.FlowID]
							if linked.Kind != Flow || ref.MemberID == "" || ref.CaseID != "" {
								return batch, invalid("编排引用错误：" + r.ID)
							}
							for _, m := range linked.Draft.Members {
								if m.MemberID == ref.MemberID {
									for _, a := range assets {
										if a.ID == m.ID {
											child = a
										}
									}
								}
							}
						}
						if child.Kind != Case || ref.AssertionID == "" || !slices.ContainsFunc(child.Draft.Steps, func(st Step) bool { return st.ID == ref.AssertionID && verifiesRule(st) }) {
							return batch, invalid("缺少成员或断言：" + r.ID)
						}
						rule.AssetID = linked.ID
					}
					task.Revision++
					task.Requirements = append(task.Requirements, rule)
				}
				taskIDs[id] = task.ID
				batch.writes = append(batch.writes, definitionWrite{taskDoc, task.ID, task})
				path = portable.Path(kind, task.ID)
			case portable.Plan:
				plan, err := assetyaml.Decode[planFile](text)
				if err != nil || plan.Kind != kind || plan.ID != id || strings.TrimSpace(plan.Name) == "" || len(plan.Name) > 240 || assets[plan.SuiteID].Kind != Suite || plan.Trigger != Schedule && plan.Trigger != Deployment && plan.Trigger != CI || plan.Trigger == Schedule && (plan.Interval < 1 || plan.Interval > 43200) || plan.Viewport != Desktop && plan.Viewport != Mobile {
					return batch, invalid("计划引用、触发方式或周期无效：" + path)
				}
				if plan.EnvironmentID != "" && b.Files[portable.Path(portable.Environment, plan.EnvironmentID)] == "" {
					return batch, invalid("缺少来源环境定义")
				}
				if plan.TaskID != "" && (taskIDs[plan.TaskID] == "" || plan.Trigger == Schedule) {
					return batch, invalid("缺少需求定义或定时计划不能关联验收任务：" + path)
				}
				data, ok := datasets[plan.DatasetID]
				if !ok && plan.DatasetID != "" {
					return batch, invalid("缺少数据集：" + plan.DatasetID)
				}
				r := Rule{ID: newID(), TaskID: taskIDs[plan.TaskID], Trigger: plan.Trigger, Interval: plan.Interval, Name: plan.Name, LastRun: time.Now().UTC(), Start: Start{ProjectID: p.ID, EnvironmentID: env.ID, AssetID: assets[plan.SuiteID].ID, Current: true, Viewport: plan.Viewport, Parameters: data.Parameters}}
				batch.writes = append(batch.writes, definitionWrite{ruleDoc, r.ID, r})
				path = portable.Path(kind, r.ID)
			}
			if _, err := s.files.ReadProjectFile(p.Directory, path, assetyaml.MaxBytes); !errors.Is(err, fs.ErrNotExist) {
				if err != nil {
					return batch, err
				}
				return batch, fmt.Errorf("目标文件已存在：%s", path)
			}
			batch.files = append(batch.files, sourceChange{Path: path, After: text})
		}
	}
	if len(batch.files) == 0 {
		return batch, invalid("没有可导入的业务定义")
	}
	return batch, nil
}
