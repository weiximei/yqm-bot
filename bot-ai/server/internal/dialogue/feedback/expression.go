package feedback

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
)

// Purpose 表示允许润色的两种事实。
type Purpose string

const (
	// Ack 只表达收到和准备。
	Ack Purpose = "ack"
	// MilestonePurpose 只表达已核实的阶段成果。
	MilestonePurpose Purpose = "milestone"
	// Limit 为完整模型输出的字节上限。
	Limit = 1024
)

// Facts 记录受控表达所需信息，阶段名称与数量只在 Go 本地替换。
// 用 Prompt 构造一次性文本输入，Validate 返回空字符串时使用同一事实的本地模板。
//
//	facts := feedback.Facts{Purpose: feedback.Ack, Preferences: persona.Default()}
//	messages := facts.Prompt()
//	text := facts.Validate(`{"text":"收到，我来处理。"}`)
type Facts struct {
	// Purpose 决定文案语法。
	Purpose Purpose
	// Preferences 为受理时的语气和频控。
	Preferences persona.Preferences
	// Document 表示确有已绑定的资料。
	Document bool
	// Stage 为已确认完成的本地阶段，禁止送入模型。
	Stage string
	// Left 为尚待处理项数，由最新步骤统计。
	Left int
}

// alternatives 为可验证的一句式语法。受控词表不接受模型自行附加事实。
func (f Facts) alternatives() []string {
	if f.Purpose == MilestonePurpose {
		return []string{"{stage}已经完成，还有{left}项待处理。", "{stage}的结果已保存，还剩{left}项待处理。", "已完成{stage}，还有{left}项待处理。"}
	}
	if f.Purpose != Ack {
		return nil
	}
	starts := []string{"好的，", "收到，", "好呀，", "明白了，"}
	if f.Preferences.Tone == persona.Professional || f.Preferences.Tone == persona.Concise {
		starts = []string{"收到，", "好的，"}
	}
	actions := []string{"我先看看你的要求。", "我先梳理一下。", "我来处理。", "我先核对一下。"}
	if f.Document {
		actions = append(actions, "我先看看这份资料。")
	}
	var options []string
	for _, prefix := range starts {
		for _, action := range actions {
			options = append(options, prefix+action)
			if f.Preferences.Emoji {
				options = append(options, prefix+"🙂 "+action)
			}
		}
	}
	return options
}

// Prompt 只传递语言、风格和允许的句式，不暴露用户输入、目标名称或项目内容。
func (f Facts) Prompt() []ai.Text {
	return []ai.Text{{Role: ai.RoleUser, Body: fmt.Sprintf("用途 %s，zh-CN，语气 %s，允许表情 %t。选择最自然的一句，保留占位符。只返回 {\"text\":\"所选原句\"}。候选：%s", f.Purpose, f.Preferences.Tone, f.Preferences.Emoji, strings.Join(f.alternatives(), " | "))}}
}

// Validate 精确读取单字段对象，拒绝重复键、尾随数据、额外声明和超长结果。
func (f Facts) Validate(raw string) string {
	if len(raw) > Limit || !utf8.ValidString(raw) {
		return ""
	}
	d := json.NewDecoder(strings.NewReader(raw))
	open, _ := d.Token()
	if open != json.Delim('{') {
		return ""
	}
	key, _ := d.Token()
	if key != "text" {
		return ""
	}
	var body string
	if d.Decode(&body) != nil || d.More() {
		return ""
	}
	close, err := d.Token()
	if err != nil || close != json.Delim('}') || strings.TrimSpace(raw[d.InputOffset():]) != "" {
		return ""
	}
	for _, allowed := range f.alternatives() {
		if body != allowed {
			continue
		}
		if f.Purpose == MilestonePurpose {
			if f.Left < 1 || f.Stage == "" || strings.ContainsAny(f.Stage, "\r\n\x60{}[]<>/:") {
				return ""
			}
			body = strings.NewReplacer("{stage}", f.Stage, "{left}", fmt.Sprint(f.Left)).Replace(body)
		}
		if utf8.RuneCountInString(body) <= 80 {
			return body
		}
	}
	return ""
}
