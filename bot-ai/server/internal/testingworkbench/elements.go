package testingworkbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/assetyaml"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/elements"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// ElementLocator 使用本地执行器已登记的定位枚举。
type ElementLocator = elements.Locator[LocatorKind]

// elementPage 复用领域定位策略的结构化页面。
type elementPage = elements.Page[LocatorKind]

// elementDoc 分别保存编辑来源和已确认的生效版本。
const elementDoc documentKind = "elements"

// ElementSource 表示元素编辑器的一次读写。首次保存使用读取空页面得到的指纹。
type ElementSource struct {
	RecordingID string   `json:"recordingId,omitempty"` // 仅预览时读取同项目受控页面。
	Comparison  []string `json:"comparison,omitempty"`  // 重扫差异，疑似删除仅提示。

	Observed    string   `json:"observed,omitempty"` // 最近确认的扫描基线，不含输入值。
	ProjectID   string   `json:"projectId"`          // 本机项目身份。
	ID          string   `json:"id"`                 // 文件身份。
	Text        string   `json:"text"`               // YAML 原文。
	Current     string   `json:"current"`            // 上次明确激活的版本。
	Revision    int      `json:"revision"`           // 草稿修订号。
	Fingerprint string   `json:"fingerprint"`        // 磁盘原文摘要。
	References  []string `json:"references"`         // 影响范围。
	Changed     bool     `json:"changed"`            // 磁盘存在外部编辑。
}

// validateIdentities 防止旧格式携带新语义，拒绝从表单注入编译结果。
func validateIdentities(kind AssetKind, d Definition) error {
	v2 := d.SourceID != ""
	if v2 && (!identifier.MatchString(d.SourceID) || !usesAssetYAML(kind)) {
		return invalid("V2 身份无效")
	}
	seen := map[string]bool{}
	check := func(id string) bool {
		if !v2 {
			return id == ""
		}
		if !identifier.MatchString(id) || seen[id] {
			return false
		}
		seen[id] = true
		return true
	}
	for _, m := range d.Members {
		if !check(m.MemberID) {
			return invalid("请核对 YAML 版本及唯一的 memberId")
		}
	}
	var visit func([]Step, int) error
	visit = func(steps []Step, depth int) error {
		if depth > 4 {
			return ErrInput
		}
		for _, st := range steps {
			if st.Element != "" || len(st.Alternatives) > 0 || !check(st.ID) {
				return invalid("请核对 YAML 版本及唯一的步骤 id")
			}
			if len(st.Steps) > 0 {
				if err := visit(st.Steps, depth+1); err != nil {
					return err
				}
			}
			if len(st.ElseSteps) > 0 {
				if err := visit(st.ElseSteps, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(d.Steps, 0)
}

// parsePage 将每种候选送入与执行相同的校验，禁止候选扩大作用域。
func parsePage(text string) (elementPage, error) {
	p, err := elements.Parse[LocatorKind](text)
	if err != nil {
		return p, invalid(err.Error())
	}
	if !projectfs.ValidDirectory(p.ID) || !validBrowserPath(p.Path) || strings.Contains(p.Path, "{{credential.") {
		return p, invalid("页面身份或路径无效")
	}
	for _, e := range p.Elements {
		for _, l := range e.Locators {
			st := Step{Name: "定位", Action: Visible, Phase: Verify}
			applyControl(&st, p, e, l)
			if err := validateStep(st, true); err != nil {
				return p, err
			}
		}
	}
	return p, nil
}

// applyControl 只替换定位字段，断言预期始终取自原步骤。
func applyControl(st *Step, p elementPage, e elements.Control[LocatorKind], l ElementLocator) {
	st.PagePath, st.Frames, st.Scope, st.ScopeRole, st.ScopeLocator = p.Path, e.Frames, e.Scope, e.ScopeRole, e.ScopeLocator
	st.Target, st.Locator, st.Role = l.Name+l.Value, l.Type, l.Role
}

// resolveElements 在冻结计划前复制每层步骤。原版本复测直接使用已冻结计划。
func (s *Service) resolveElements(ctx context.Context, project string, d Definition) ([]Step, error) {
	return s.resolvePages(ctx, project, d, map[string]elementPage{}, false)
}

// resolvePages 导入时仅允许包内引用，禁止误用目标项目的同名元素。
func (s *Service) resolvePages(ctx context.Context, project string, d Definition, pages map[string]elementPage, isolated bool) ([]Step, error) {
	if d.SourceID == "" {
		return d.Steps, nil
	}

	var resolve func([]Step) ([]Step, error)
	resolve = func(input []Step) ([]Step, error) {
		steps := slices.Clone(input)
		for i := range steps {
			st := &steps[i]
			var err error
			if st.Steps, err = resolve(st.Steps); err != nil {
				return nil, err
			}
			if st.ElseSteps, err = resolve(st.ElseSteps); err != nil {
				return nil, err
			}
			if !strings.HasPrefix(st.Target, "@") {
				continue
			}
			page, id, ok := strings.Cut(st.Target[1:], ".")
			if !ok || !elements.Identity.MatchString(page) || !elements.Identity.MatchString(id) || st.Scope != "" || st.PagePath != "" || len(st.Frames) > 0 || st.Locator != "" || st.Role != "" {
				return nil, invalid("请使用独立的 @页面.控件 引用：" + st.Target)
			}
			p, loaded := pages[page]
			if !loaded {
				if isolated {
					return nil, invalid("缺少元素库：" + page)
				}
				var source ElementSource
				err := s.repo.get(ctx, elementDoc, project+"/"+page, &source)
				if err != nil && !errors.Is(err, ErrMissing) {
					return nil, err
				}
				if source.Current == "" {
					return nil, invalid("元素库未生效：" + page)
				}
				p, err = parsePage(source.Current)
				if err != nil {
					return nil, err
				}
				pages[page] = p
			}
			control, ok := p.Elements[id]
			if !ok {
				return nil, invalid("缺少共享元素：" + st.Target)
			}
			st.Element = st.Target
			applyControl(st, p, control, control.Locators[0])
			if writesBrowser(st.Action) && st.Phase != Cleanup && st.Action != Drag {
				st.Alternatives = control.Locators[1:]
			}
		}
		return steps, nil
	}
	steps, err := resolve(d.Steps)
	if err != nil {
		return nil, err
	}
	_, err = validateBrowserSteps(steps, "", 0, true)
	return steps, err
}

// Elements 在同一写入锁下预览、保存或激活单页。示例 POST /api/v1/testing/elements 先只传 projectId、id。
func (s *Service) Elements(ctx context.Context, input ElementSource, save, activate bool) (ElementSource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var p Project
	if !elements.Identity.MatchString(input.ID) || !projectfs.ValidDirectory(input.ID) {
		return ElementSource{}, invalid("请使用字母开头的页面 ID")
	}
	if err := s.repo.get(ctx, projectDoc, input.ProjectID, &p); err != nil {
		return ElementSource{}, err
	}
	key := p.ID + "/" + input.ID
	path := "elements/" + input.ID + ".yaml"
	source := ElementSource{ID: input.ID, ProjectID: p.ID}
	if err := s.repo.get(ctx, elementDoc, key, &source); err != nil && !errors.Is(err, ErrMissing) {
		return source, err
	}
	prior := source.Text
	data, err := s.files.ReadProjectFile(p.Directory, path, assetyaml.MaxBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return source, err
	}
	exists := err == nil
	if exists {
		source.Text = string(data)
	}
	source.Fingerprint = sourceFingerprint(source.Text)
	source.Changed = prior != source.Text || !exists && source.Revision > 0
	if !exists && source.Revision > 0 {
		// 外部删除后仍展示恢复副本，但旧编辑器须重新核对后才能恢复文件。
		source.Fingerprint = sourceFingerprint("missing:" + source.Text)
	}
	assets, err := s.repo.projectAssets(ctx, p.ID)
	if err != nil {
		return source, err
	}
	source.References = []string{}
	affected := map[string]bool{}
	for _, kind := range []AssetKind{Case, Flow, Suite} {
		for _, a := range assets {
			if a.Kind != kind {
				continue
			}
			for _, d := range []Definition{a.Draft, activeDefinition(a)} {
				if refersToPage(d.Steps, input.ID) || slices.ContainsFunc(d.Members, func(m Member) bool { return affected[m.ID] }) {
					affected[a.ID] = true
					source.References = append(source.References, d.Name)
					break
				}
			}
		}
	}
	if !save {
		if input.RecordingID != "" {
			session := s.recordings[input.RecordingID]
			if session == nil || session.view.ProjectID != p.ID || session.view.State != RecordActive && session.view.State != RecordPaused {
				return source, ErrMissing
			}
			if input.Revision != source.Revision || input.Fingerprint != source.Fingerprint {
				return source, ErrConflict
			}
			source.Text = input.Text
			return mergeScan(source, session.view)
		}
		return source, nil
	}
	if input.Fingerprint != source.Fingerprint || input.Revision != source.Revision {
		return source, fmt.Errorf("元素库已变化，请重新读取并比较: %w", ErrConflict)
	}
	page, err := parsePage(input.Text)
	if err != nil {
		return source, err
	}
	if page.ID != input.ID {
		return source, invalid("页面 ID 与文件名不一致")
	}
	if activate {
		for _, a := range assets {
			if affected[a.ID] && a.Kind == Case {
				if err := validateReferences(activeDefinition(a).Steps, page); err != nil {
					return source, err
				}
			}
		}
		source.Current = input.Text
	}
	if err := s.ensureProjectDirectory(ctx, &p); err != nil {
		return source, err
	}
	if input.Observed != "" {
		scan, err := parsePage(input.Observed)
		if err != nil || scan.ID != page.ID {
			return source, ErrInput
		}
		source.Observed = input.Observed
	}
	source.Text = input.Text
	source.Fingerprint = sourceFingerprint(source.Text)
	source.Revision++
	source.Changed = false
	err = s.commitDefinitions(ctx, p, []sourceChange{{Path: path, Before: string(data), Exists: exists, After: source.Text}}, []definitionWrite{{elementDoc, key, source}})
	return source, err
}

// activeDefinition 仅返回当前正式定义，未激活时为空。
func activeDefinition(a Asset) Definition { d, _ := definition(a, currentDefinitionVersion); return d }

// refersToPage 递归核对分支和循环中的元素引用。
func refersToPage(steps []Step, page string) bool {
	for _, st := range steps {
		if strings.HasPrefix(st.Target, "@"+page+".") || refersToPage(st.Steps, page) || refersToPage(st.ElseSteps, page) {
			return true
		}
	}
	return false
}

// validateReferences 禁止移除已生效用例仍依赖的控件。
func validateReferences(steps []Step, p elementPage) error {
	for _, st := range steps {
		if id, ok := strings.CutPrefix(st.Target, "@"+p.ID+"."); ok {
			if _, found := p.Elements[id]; !found {
				return invalid("仍有生效用例引用 " + st.Target)
			}
		}
		if err := validateReferences(st.Steps, p); err != nil {
			return err
		}
		if err := validateReferences(st.ElseSteps, p); err != nil {
			return err
		}
	}
	return nil
}

// mergeScan 以作用域和主定位生成稳定 ID，三方比较时只替换未被手改的候选，未见的控件保留。
func mergeScan(source ElementSource, view RecordingSnapshot) (ElementSource, error) {
	page := elementPage{ID: source.ID, Kind: elements.Library, Path: view.Path, Elements: map[string]elements.Control[LocatorKind]{}}
	observed := elementPage{ID: source.ID, Kind: elements.Library, Path: view.Path, Elements: map[string]elements.Control[LocatorKind]{}}
	var err error
	if source.Text != "" {
		page, err = parsePage(source.Text)
		if err != nil {
			return source, err
		}
		if page.Path != view.Path {
			return source, invalid("当前页面路径与元素库不一致")
		}
	}
	base, _ := parsePage(source.Observed)
	for _, target := range view.Targets {
		if !target.Diagnostic.Actionable || target.Diagnostic.Count != 1 {
			continue
		}
		st := target.Step
		loc := ElementLocator{Type: st.Locator, Role: st.Role, Value: st.Target}
		if loc.Type == RoleName {
			loc.Name, loc.Value = loc.Value, ""
		}
		e := elements.Control[LocatorKind]{Scope: st.Scope, ScopeLocator: st.ScopeLocator, ScopeRole: st.ScopeRole, Frames: st.Frames, Description: st.Target, Locators: []ElementLocator{loc}}
		data, _ := json.Marshal(e)
		id := "el_" + sourceFingerprint(string(data))[:12]
		for key, current := range page.Elements {
			if current.Scope == e.Scope && current.ScopeRole == e.ScopeRole && current.ScopeLocator == e.ScopeLocator && slices.Equal(current.Frames, e.Frames) && slices.Contains(current.Locators, loc) {
				id = key
				break
			}
		}
		// 备选变化保留原身份，重扫只更新与基线相同的字段。
		e.Locators = append(e.Locators, target.Alternatives...)
		observed.Elements[id] = e
		current, exists := page.Elements[id]
		if !exists {
			source.Comparison = append(source.Comparison, "新增 "+id+" · "+st.Target)
			page.Elements[id] = e
		} else if !reflect.DeepEqual(current, e) {
			if reflect.DeepEqual(current, base.Elements[id]) {
				page.Elements[id] = e
				source.Comparison = append(source.Comparison, "候选变化 "+id)
			} else {
				source.Comparison = append(source.Comparison, "保留人工修改 "+id)
			}
		}
	}
	if len(observed.Elements) == 0 {
		return source, invalid("未找到唯一可操作的目标，请点选或限定区域")
	}
	for id := range page.Elements {
		if _, ok := observed.Elements[id]; !ok {
			source.Comparison = append(source.Comparison, "本次未见，保留 "+id)
		}
	}
	slices.Sort(source.Comparison)
	source.Observed, err = assetyaml.MergeVersion("", observed, "", nil, assetyaml.Structured)
	if err != nil {
		return source, err
	}
	source.Text, err = assetyaml.MergeVersion(source.Text, page, "", nil, assetyaml.Structured)
	if err == nil {
		_, err = parsePage(source.Text)
	}
	return source, err
}
