package ai

import (
	"regexp"
	"strings"
	"unicode"
)

// modelID 保留兼容接口模型标识的命名空间和版本分隔符。
var modelID = regexp.MustCompile(`^[a-zA-Z0-9_./:@-]{0,160}$`)

// ValidModelID 校验模型标识格式。ACP 允许原始选项，具体取值由实际会话目录核对。
//
//	ok := ai.ValidModelID(ai.ModeACP, "custom-model[1m]")
func ValidModelID(mode Mode, value string) bool {
	if mode == ModeACP {
		return len(value) <= 160 && strings.TrimSpace(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
	}
	return modelID.MatchString(value)
}

// Effort 是连接公布的推理选项标识。空串交由工具使用默认设置。
type Effort string

const (
	// EffortDefault 由当前模型选择默认等级。
	EffortDefault Effort = ""
	// EffortLow 请求低推理级别。
	EffortLow Effort = "low"
	// EffortMedium 请求中推理级别。
	EffortMedium Effort = "medium"
	// EffortHigh 请求高推理级别。
	EffortHigh Effort = "high"
	// EffortXHigh 请求极高推理级别，模型可拒绝不支持的选项。
	EffortXHigh Effort = "xhigh"
	// EffortNone 关闭适用模型的显式推理。
	EffortNone Effort = "none"
	// EffortMinimal 选择适配器的最小推理级别。
	EffortMinimal Effort = "minimal"
	// EffortMax 选择适配器公布的最大级别。
	EffortMax Effort = "max"
	// EffortUltra 选择适配器公布的 Ultra 级别。
	EffortUltra Effort = "ultra"
)

// KnownEffort 判断固定参数的旧式适配器是否认识该偏好。ACP 使用实时会话目录。
func KnownEffort(effort Effort) bool {
	switch effort {
	case EffortDefault, EffortLow, EffortMedium, EffortHigh, EffortXHigh, EffortNone, EffortMinimal, EffortMax, EffortUltra:
		return true
	}
	return false
}

// ValidEffort 检查原始档位值是否能传输和保存，不限制语言、符号或业务取值。
//
//	ok := ai.ValidEffort(ai.Effort("🧠:deep"))
func ValidEffort(effort Effort) bool {
	value := string(effort)
	return effort == EffortDefault || (len(value) <= 160 && strings.TrimSpace(value) != "" &&
		!strings.ContainsFunc(value, unicode.IsControl))
}

// SupportsEffort 检查接入协议能否承载该档位。ACP 仍须在模型会话中核对可选值。
func SupportsEffort(mode Mode, effort Effort) bool {
	switch mode {
	case ModeACP:
		return ValidEffort(effort)
	case ModeHTTP:
		return effort == EffortDefault
	default:
		return KnownEffort(effort)
	}
}

// Preferences 是 Go 保存的模型选项，空模型沿用启动时配置。
type Preferences struct {
	// Model 是单个模型 ID，空串使用连接默认。
	Model string `json:"model"`
	// Effort 是 CLI 选项的原始标识。HTTP 当前只接受默认。
	Effort Effort `json:"effort"`
}

// ConfigurableModel 创建不可变的每轮连接快照，复用已配置的执行权限及凭据。
//
//	snapshot := configured.WithPreferences(ai.Preferences{Model: "gpt-5"})
type ConfigurableModel interface {
	Model
	// WithPreferences 返回独立的选项快照，空值沿用启动默认。
	WithPreferences(Preferences) Model
}
