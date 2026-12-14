// Package authoring 编排个人 Skill 的独立澄清与文件生成轮次。
package authoring

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// Action 选择同一创建任务中的提示词策略。
type Action string

const (
	// Clarify 请求一个明确问题或就绪摘要。
	Clarify Action = "clarify"
	// Generate 按已核对的内容请求完整文本文件集合。
	Generate Action = "generate"
	// Opening 是尚未收到用户创意时的固定首条 Agent 消息。
	Opening = "请告诉我你的 Skill 创意。你希望它做什么，最后输出什么？"
)

// Exchange 是同一个创建任务中已经结束的澄清轮次。
type Exchange struct {
	// Input 是用户实际提交的想法或澄清回答。
	Input string `json:"input"`
	// Reply 是 Agent 已交付的问题或就绪摘要。当前待答轮次为空。
	Reply string `json:"reply"`
}

// Input 描述本次流及当前创建任务的独立上下文。
type Input struct {
	// ID 是浏览器分配的单次流 UUID，重试使用新值。
	ID string `json:"id"`
	// Provider 是选中的 Agent 品牌。
	Provider ai.Provider `json:"provider"`
	// ConnectionID 是已配置的命名连接标识，空值使用选中品牌的内置连接。
	ConnectionID string `json:"connectionId"`
	// Action 指示是在核对想法还是生成可校验的文件。
	Action Action `json:"action"`
	// History 保留同一创建任务按照时间排序的用户输入与 Agent 回复。
	History []Exchange `json:"history"`
}

// StreamModel 由 Agent 领域解析已配置连接，使用临时目录及现有模型适配器。
type StreamModel func(context.Context, ai.Provider, string, []ai.Text, func(string) error) error

// Stream 把服务器提供的 Skill 任务指令与隔离上下文交给已选 Agent，并沿用工作台增量契约。
//
//	err := authoring.Stream(ctx, taskID, input, agents.StreamDraft, emit)
func Stream(ctx context.Context, taskID string, input Input, model StreamModel, emit func(conversation.TurnEvent) error) error {
	instructions, limit, err := strategy(input.Action)
	if err != nil || !conversation.ValidID(taskID) || len(input.History) == 0 || len(input.History) > 32 {
		return conversation.ErrInput
	}
	messages := []ai.Text{{Role: ai.RoleSystem, Body: instructions}, {Role: ai.RoleAssistant, Body: Opening}}
	bytes := 0
	for i, item := range input.History {
		last := i == len(input.History)-1
		bytes += len(item.Input) + len(item.Reply)
		if strings.TrimSpace(item.Input) == "" || len(item.Input) > 12_000 || len(item.Reply) > 12_000 ||
			bytes > 90_000 || ((input.Action == Clarify && last) != (item.Reply == "")) {
			return conversation.ErrInput
		}
		messages = append(messages, ai.Text{Role: ai.RoleUser, Body: item.Input})
		if item.Reply != "" {
			messages = append(messages, ai.Text{Role: ai.RoleAssistant, Body: item.Reply})
		}
	}
	last := input.History[len(input.History)-1]
	if input.Action == Generate {
		messages = append(messages, ai.Text{Role: ai.RoleUser, Body: "现根据上述已核对的想法生成完整 Skill 文件。"})
	}
	work, cancel := context.WithTimeout(ctx, conversation.TurnTimeout)
	defer cancel()
	started := false
	state := conversation.TurnCompleted
	n := 0
	// 等第一段有效正文再开始响应，连接或额度不可用仍走 HTTP 错误映射。
	err = model(work, input.Provider, input.ConnectionID, messages, func(piece string) error {
		if piece == "" {
			return nil
		}
		if !utf8.ValidString(piece) || n+len(piece) > limit {
			return fmt.Errorf("%w：Skill 回复超出大小限制", conversation.ErrInput)
		}
		if !started {
			if err := emit(conversation.TurnEvent{Kind: conversation.ChatStarted, ConversationID: taskID,
				UserText: last.Input, Speaker: &conversation.ReplySpeaker{ID: taskID, Name: string(input.Provider), Avatar: conversation.AvatarResearch}}); err != nil {
				return err
			}
			started = true
		}
		n += len(piece)
		return emit(conversation.TurnEvent{Kind: conversation.ChatDelta, Text: piece})
	})
	if !started {
		if err != nil {
			return err
		}
		return fmt.Errorf("%w：Agent 未返回内容，请重试", conversation.ErrInput)
	}
	if err != nil {
		state = conversation.TurnFailed
	}
	return emit(conversation.TurnEvent{Kind: conversation.ChatFinished, State: state})
}

// strategy 为澄清和文件生成选择各自可验证的输出协议与大小上限。
func strategy(action Action) (string, int, error) {
	const base = "你正在独立的 Skill 创建会话中，帮助用户把想法整理成可复用的 Agent Skill。只处理这个写作任务。不要调用工具、执行命令或访问任何本机文件。"
	switch action {
	case Clarify:
		return base + `核对 Skill 的触发条件、输入、步骤、输出和重要边界。信息不足时，第一行严格输出 ASK，第二行开始用用户语言提出具体的澄清问题。可以澄清多轮，每轮只问必要问题。信息足以生成时，第一行严格输出 READY，第二行开始用用户语言概括已经核对的需求。不要输出文件、代码围栏或其它标记。`, 12_000, nil
	case Generate:
		return base + `依据已经核对的对话输出一个严格 JSON 对象，不加 Markdown 围栏或其它内容。格式为 {"id":"lowercase-kebab-name","files":[{"path":"SKILL.md","text":"文件正文"},{"path":"references/example.md","text":"可选资源"}]}。id 最多 64 个小写字母、数字或连字符。必须含 SKILL.md，并使用 YAML frontmatter 记录 name 和 description，正文包含可执行的操作步骤、边界和预期输出。可附用得上的文本资料或模板，文中引用真实相对路径。只生成 UTF-8 文本文件。`, 512 << 10, nil
	default:
		return "", 0, conversation.ErrInput
	}
}
