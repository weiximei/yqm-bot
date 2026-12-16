// Package persona 使用本地偏好表达已确认的受理事实，不调用模型。
//
// text := persona.Default().Acknowledge("分析这个文档", true)
package persona

import "strings"

// Tone 是发言风格。
type Tone string

const (
	// Natural 自然交流。
	Natural Tone = "natural"
	// Professional 专业表达。
	Professional Tone = "professional"
	// Concise 简短表达。
	Concise Tone = "concise"
	// Lively 活泼表达。
	Lively Tone = "lively"
)

// Frequency 决定阶段反馈频率。
type Frequency string

const (
	// Normal 显示关键进展。
	Normal Frequency = "normal"
	// Focused 只显示必要信息。
	Focused Frequency = "focused"
	// Detailed 允许额外阶段信息。
	Detailed Frequency = "detailed"
)

// Preferences 保存每个身份的版本化偏好。
type Preferences struct {
	// Version 为乐观锁版本。
	Version int `json:"revision"`
	// Tone 指定语气。
	Tone Tone `json:"tone"`
	// Frequency 指定主动反馈频率。
	Frequency Frequency `json:"frequency"`
	// Emoji 表示允许表情。
	Emoji bool `json:"emoji"`
}

// Default 为首次进入会话提供自然表达。
func Default() Preferences { return Preferences{Version: 1, Tone: Natural, Frequency: Normal} }

// Valid 核对完整的外部偏好值。
func (p Preferences) Valid() bool {
	return p.Version > 0 && (p.Tone == Natural || p.Tone == Professional || p.Tone == Concise || p.Tone == Lively) && (p.Frequency == Normal || p.Frequency == Focused || p.Frequency == Detailed)
}

// Acknowledge 根据明确意图选择一句承诺，不把受理描述成已完成的操作。
func (p Preferences) Acknowledge(text string, file bool) string {
	var action string
	switch {
	case file:
		action = "我先看看这份资料，帮你梳理重点。"
	case strings.Contains(text, "报错") || strings.Contains(strings.ToLower(text), "bug"):
		action = "我先梳理一下问题，看看从哪里排查。"
	case strings.Contains(text, "分析") || strings.Contains(text, "检查"):
		action = "我先核对一下你提到的内容。"
	case strings.HasPrefix(text, "@"):
		action = "我先看看这条消息里的要求。"
	case strings.HasPrefix(text, "让"):
		action = "我先确认分工，随后把进展告诉你。"
	case strings.Contains(text, "帮我") || strings.Contains(text, "整理") || strings.Contains(text, "生成"):
		action = "我先梳理一下你的要求。"
	default:
		return ""
	}
	prefix := "好的，"
	switch p.Tone {
	case Natural:
		if strings.Contains(text, "我查了一天了") {
			prefix = "辛苦了。"
		}
	case Professional:
		prefix = "收到。"
	case Lively:
		prefix = "好呀，"
	case Concise:
		return "收到，我来处理。"
	}
	if p.Emoji {
		prefix += "🙂 "
	}
	return prefix + action
}
