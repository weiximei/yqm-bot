package testingworkbench

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// stepVariableFields 返回实际会展开参数的字段，排除夹具名、属性名及请求方法等静态字段。
func stepVariableFields(step Step) []string {
	switch step.Action {
	case If:
		if step.Condition != nil {
			return []string{step.Condition.Left, step.Condition.Right}
		}
		return nil
	case Repeat, Reload:
		return nil
	case Open, HTTPStatus:
		return []string{step.Value}
	case HTTPRequest:
		return []string{step.Value, step.Body, step.ExpectedJSON}
	case URLEquals:
		return []string{step.Value, step.PagePath}
	}
	fields := append([]string{step.Target, step.Scope, step.PagePath}, step.Frames...)
	for _, candidate := range step.Alternatives {
		fields = append(fields, candidate.Value+candidate.Name)
	}
	switch step.Action {
	case Fill, SelectOption, TextEquals, ValueEquals, AttributeEquals, Press:
		fields = append(fields, step.Value)
	case Download:
		fields = append(fields, step.Value)
		if step.ExpectedDownloadText != nil {
			fields = append(fields, *step.ExpectedDownloadText)
		}
	case Drag:
		fields = append(fields, step.Destination)
	}
	return fields
}

// browserStepVariables 发现运行使用的参数及有保证的输出，分支只保留两路共同产生的输出。
func browserStepVariables(steps []Step) CaseVariables {
	result := CaseVariables{Inputs: []string{}, Outputs: []string{}}
	var names []string
	available := map[string]bool{"credential.username": true, "credential.password": true}
	var inspect func([]Step, map[string]bool)
	inspect = func(items []Step, known map[string]bool) {
		for _, step := range items {
			for _, field := range stepVariableFields(step) {
				for _, match := range stepParameter.FindAllStringSubmatch(field, -1) {
					if !known[match[1]] && !slices.Contains(result.Inputs, match[1]) {
						result.Inputs = append(result.Inputs, match[1])
					}
				}
			}
			switch step.Action {
			case Read:
				known[step.Output] = true
				if !slices.Contains(names, step.Output) {
					names = append(names, step.Output)
				}
			case Repeat:
				previous := known["iteration"]
				known["iteration"] = true
				inspect(step.Steps, known)
				known["iteration"] = previous
			case If:
				left, right := maps.Clone(known), maps.Clone(known)
				inspect(step.Steps, left)
				inspect(step.ElseSteps, right)
				for name, present := range left {
					if present && right[name] {
						known[name] = true
					}
				}
			}
		}
	}
	inspect(steps, available)
	for _, name := range names {
		if available[name] {
			result.Outputs = append(result.Outputs, name)
		}
	}
	return result
}

const (
	// maxBlockDepth 和 maxExpandedSteps 同时限制嵌套与实际执行量。
	maxBlockDepth    = 3
	maxExpandedSteps = 200
)

// 输入校验仅接受固定键名、普通夹具文件名、HTML 属性和合法 JSON Pointer 转义。
var (
	keyChord      = regexp.MustCompile(`^[A-Za-z0-9]+(?:\+[A-Za-z0-9]+){0,4}$`)
	fixtureName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,119}$`)
	attributeName = regexp.MustCompile(`^[A-Za-z_:][A-Za-z0-9_.:-]{0,119}$`)
	jsonPointer   = regexp.MustCompile(`^(?:/(?:[^~/]|~[01])*)*$`)
	sha256Digest  = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// validateBrowserSteps 校验每层步骤和阶段，返回展开后的最大步骤数。
func validateBrowserSteps(steps []Step, inherited Phase, depth int, complete bool) (int, error) {
	if depth > maxBlockDepth || len(steps) > 50 {
		return 0, invalid("步骤块过深或单块步骤过多")
	}
	total := 0
	for i, step := range steps {
		if inherited != "" {
			if (step.Phase != "" && step.Phase != inherited) || step.Action == ManualInput || step.Action == Screenshot || step.Action == Download {
				return 0, invalid("块内步骤必须继承父阶段，人工填写、截图和下载须作为顶层步骤")
			}
			step.Phase = inherited
		}
		if err := validateStep(step, complete); err != nil {
			return 0, fmt.Errorf("第 %d 步: %w", i+1, err)
		}
		count := 1
		for _, children := range [][]Step{step.Steps, step.ElseSteps} {
			if len(children) == 0 {
				continue
			}
			size, err := validateBrowserSteps(children, step.Phase, depth+1, complete)
			if err != nil {
				return 0, fmt.Errorf("第 %d 步的步骤块: %w", i+1, err)
			}
			count += size * max(1, step.Times)
		}
		total += count
		if total > maxExpandedSteps {
			return 0, invalid("展开后的步骤超过 200 项")
		}
	}
	return total, nil
}

// writesBrowser 标识收尾阶段需要绑定本轮资源的页面动作。
func writesBrowser(action Action) bool {
	switch action {
	case Click, Fill, SelectOption, Press, DoubleClick, RightClick, Drag, Check, Uncheck, Upload, Download:
		return true
	default:
		return false
	}
}

// validateStepExtensions 校验新增字段只出现在对应动作，敏感字段继续使用原有专用通道。
func validateStepExtensions(step Step, complete bool) error {
	for _, value := range []string{step.Destination, step.Attribute, step.Body, step.JSONPath, step.ExpectedJSON} {
		if len(value) > 4000 || strings.Contains(value, "{{credential.") {
			return invalid("步骤扩展字段过长或引用了凭据")
		}
	}
	if step.Action != If && (step.Condition != nil || len(step.ElseSteps) > 0) ||
		step.Action != Repeat && step.Times != 0 ||
		step.Action != If && step.Action != Repeat && len(step.Steps) > 0 {
		return invalid("条件和子步骤字段仅用于 if 或 repeat")
	}
	if step.Action != HTTPRequest && (step.Method != "" || step.Body != "" || step.JSONPath != "" || step.ExpectedJSON != "") {
		return invalid("HTTP 请求扩展字段仅用于 http_request")
	}
	if step.Action != Download && (step.ExpectedSHA256 != "" || step.ExpectedDownloadText != nil) {
		return invalid("下载内容断言仅用于 download")
	}
	if step.Action != Drag && step.Destination != "" || step.Action != AttributeEquals && step.Attribute != "" ||
		step.Action != CountEquals && step.Count != nil || step.Action != Scroll && (step.ScrollX != 0 || step.ScrollY != 0) {
		return invalid("步骤扩展字段与动作不匹配")
	}
	switch step.Action {
	case If, Repeat:
		if step.Phase == Cleanup || (complete && len(step.Steps)+len(step.ElseSteps) == 0) {
			return invalid("条件或循环需要准备或验证阶段的非空步骤块")
		}
		if step.Action == If {
			if step.Condition == nil && complete {
				return invalid("请填写分支的 condition")
			}
			if step.Condition != nil && (len(step.Condition.Left) > 2000 || len(step.Condition.Right) > 2000 ||
				strings.Contains(step.Condition.Left, "{{credential.") || strings.Contains(step.Condition.Right, "{{credential.")) {
				return invalid("分支条件过长或引用了凭据")
			}
		} else if (complete || step.Times != 0) && (step.Times < 1 || step.Times > 10) {
			return invalid("循环次数须为 1 至 10")
		}
	case Press:
		if (complete || step.Value != "") && !keyChord.MatchString(stepParameter.ReplaceAllString(step.Value, "Key")) {
			return invalid("请填写按键或组合键，例如 Enter 或 Control+KeyA")
		}
	case Drag:
		if len(step.Destination) > 250 || complete && strings.TrimSpace(step.Destination) == "" {
			return invalid("请填写拖拽目标")
		}
	case Scroll:
		if step.ScrollX < -10000 || step.ScrollX > 10000 || step.ScrollY < -10000 || step.ScrollY > 10000 ||
			complete && step.Target == "" && step.ScrollX == 0 && step.ScrollY == 0 {
			return invalid("请填写滚动目标或有效的滚动像素")
		}
	case Upload:
		if (complete || step.Value != "") && !fixtureName.MatchString(step.Value) {
			return invalid("上传仅接受项目 fixtures 目录里的固定文件名")
		}
	case Download:
		if step.ExpectedSHA256 != "" && !sha256Digest.MatchString(step.ExpectedSHA256) {
			return invalid("下载文件 SHA-256 须为 64 位十六进制")
		}
		if step.ExpectedDownloadText != nil && (len(*step.ExpectedDownloadText) > 4000 || strings.Contains(*step.ExpectedDownloadText, "{{credential.")) {
			return invalid("下载预期文本过长或引用了凭据")
		}
	case AttributeEquals:
		if (complete || step.Attribute != "") && !attributeName.MatchString(step.Attribute) {
			return invalid("请填写有效的 HTML 属性名")
		}
	case CountEquals:
		if complete && step.Count == nil || step.Count != nil && (*step.Count < 0 || *step.Count > 10000) {
			return invalid("预期元素数须为 0 至 10000")
		}
	case HTTPRequest:
		return validateHTTPRequest(step, complete)
	}
	return nil
}

// validateHTTPRequest 将请求限制在已选环境的相对路径，核对 JSON 和收尾范围。
func validateHTTPRequest(step Step, complete bool) error {
	switch step.Method {
	case "", MethodGet, MethodHead, MethodPost, MethodPut, MethodPatch, MethodDelete:
	default:
		return invalid("未知的 HTTP 请求方法")
	}
	readOnly := step.Method == "" || step.Method == MethodGet || step.Method == MethodHead
	if (complete || step.Value != "") && !validBrowserPath(stepParameter.ReplaceAllString(step.Value, "value")) ||
		step.ExpectedStatus != 0 && (step.ExpectedStatus < 100 || step.ExpectedStatus > 599) {
		return invalid("请核对同源相对路径和 HTTP 预期状态码")
	}
	if step.Body != "" && (readOnly || !json.Valid([]byte(step.Body))) ||
		step.ExpectedJSON != "" && (step.Method == MethodHead || !json.Valid([]byte(step.ExpectedJSON))) ||
		step.JSONPath != "" && (!jsonPointer.MatchString(step.JSONPath) || step.ExpectedJSON == "") {
		return invalid("请核对请求 JSON、预期 JSON 和 JSON Pointer")
	}
	if step.Phase == Cleanup && !readOnly && !strings.Contains(step.Value, "{{") {
		return invalid("写入型收尾请求的路径须引用本轮变量")
	}
	return nil
}
