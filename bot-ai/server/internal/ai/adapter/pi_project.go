package adapter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
	"github.com/google/uuid"
)

// PiModel 使用 Pi 原生工具及项目配置，工作台通过固定 JSONL 会话提交任务。
type PiModel struct {
	// Runtime 由可信目录创建，浏览器不能传入启动入口。
	Runtime ai.PiRuntime
	// Preferences 是当前轮显式的模型与思考等级。
	Preferences ai.Preferences
	// Environment 是当前连接已解密的环境。
	Environment map[string]string
	// ACP 是同一已确认 Pi 安装的 MCP 入口，普通会话仍使用原有 RPC。
	ACP ai.Model
	// restricted 在后台文本任务中关闭工具和本机扩展。
	restricted bool
}

// Mode 沿用目录保存的 ACP 接入类型，以兼容本机模型及连接设置。
func (PiModel) Mode() ai.Mode { return ai.ModeACP }

// Name 返回工具使用的模型或空默认。
func (m PiModel) Name() string { return m.Preferences.Model }

// WithPreferences 为此轮生成独立快照。
func (m PiModel) WithPreferences(options ai.Preferences) ai.Model {
	m.Preferences = options
	if configurable, ok := m.ACP.(ai.ConfigurableModel); ok {
		m.ACP = configurable.WithPreferences(options)
	}
	return m
}

// WithChatMCP 仅在轮次需要平台服务器时选用 Pi 已登记的 ACP 入口。
func WithChatMCP(model ai.Model, servers []ai.ChatMCP) ai.Model {
	if pi, ok := model.(PiModel); ok && len(servers) > 0 && pi.ACP != nil {
		return WithAgentTools(pi.ACP)
	}
	return model
}

// Stream 在独立的临时目录启动。
func (m PiModel) Stream(ctx context.Context, messages []ai.Text, delta func(string) error) error {
	return m.StreamWithImages(ctx, "", "", messages, nil, nil, delta)
}

// StreamInWorkspace 在登记的本机目录启动受控会话。
func (m PiModel) StreamInWorkspace(ctx context.Context, folder, verified string, messages []ai.Text, delta func(string) error) error {
	return m.StreamWithImages(ctx, folder, verified, messages, nil, nil, delta)
}

// StreamWithConsent 用同一 Pi RPC 会话处理纯文本任务和原生扩展交互。
func (m PiModel) StreamWithConsent(ctx context.Context, folder, verified string, messages []ai.Text, control *ai.NativeControl, delta func(string) error) error {
	return m.StreamWithImages(ctx, folder, verified, messages, nil, control, delta)
}

// piArguments 保留 Pi 自己的工具与项目策略，只覆盖用户在工作台选定的模型和等级。
func piArguments(runtime ai.PiRuntime, value ai.Preferences) []string {
	args := []string{runtime.Entry}
	if value.Model != "" {
		args = append(args, "--model="+value.Model)
	}
	if value.Effort != ai.EffortDefault {
		level := string(value.Effort)
		if value.Effort == ai.EffortNone {
			level = "off"
		}
		if value.Effort == ai.EffortUltra {
			level = "xhigh"
		}
		args = append(args, "--thinking="+level)
	}
	return args
}

// rpcArguments 为独立 RPC 轮次生成参数，后台受限策略禁止加载本机工具、扩展和工作目录说明。
func (m PiModel) rpcArguments() []string {
	args := append(piArguments(m.Runtime, m.Preferences), "--mode", "rpc", "--no-session")
	if m.restricted {
		args = append(args, "--no-tools", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-context-files")
	}
	return args
}

// piEventKind 是 Pi RPC 回复中用于流式输出与结算的闭合事件集。
type piEventKind string

const (
	// piResponse 是起始命令回执。
	piResponse piEventKind = "response"
	// piMessageUpdate 携带正文增量。
	piMessageUpdate piEventKind = "message_update"
	// piMessageEnd 携带助手本次尝试的停止原因。
	piMessageEnd piEventKind = "message_end"
	// piAgentSettled 表示本轮以及内部重试结束。
	piAgentSettled piEventKind = "agent_settled"
	// piTextDelta 是公开正文事件。
	piTextDelta piEventKind = "text_delta"
	// piPrompt 发起一轮。
	piPrompt piEventKind = "prompt"
	// piImage 为本轮提供原生图片块。
	piImage piEventKind = "image"
	// piDialogRequest 是 Pi 扩展提出的用户交互。
	piDialogRequest piEventKind = "extension_ui_request"
	// piDialogResponse 将本轮的明确答复交回 Pi 扩展。
	piDialogResponse piEventKind = "extension_ui_response"
	// piToolStart 表示 Pi 工具已进入执行流程。
	piToolStart piEventKind = "tool_execution_start"
	// piToolEnd 表示 Pi 工具完成或失败。
	piToolEnd piEventKind = "tool_execution_end"
)

// piImageData 由库把已核验图片编码成 Pi JSONL 所需的 base64。
type piImageData struct {
	// Kind 固定为原生图像。
	Kind piEventKind `json:"type"`
	// Data 是原图。
	Data []byte `json:"data"`
	// MediaType 是已验证类型。
	MediaType string `json:"mimeType"`
}

// piRecord 是来自子进程的有界公开状态与正文。
type piRecord struct {
	// Kind 区分命令回执、增量与终态。
	Kind piEventKind `json:"type"`
	// ID 仅在命令回执出现。
	ID string `json:"id"`
	// Success 为回执结果。
	Success bool `json:"success"`
	// Aborted 指示本轮已中断。
	Aborted bool `json:"aborted"`
	// piDialog 保存扩展交互字段，普通事件中为空。
	piDialog
	// ToolCallID 是 Pi 上报的本轮工具动作标识。
	ToolCallID string `json:"toolCallId"`
	// ToolName 是公开工具名称，不传递命令参数。
	ToolName string `json:"toolName"`
	// ToolError 指示已完成的工具动作是否失败。
	ToolError bool `json:"isError"`
	// Message 在消息结束时是结算对象，在扩展确认时可为说明文字。
	Message json.RawMessage `json:"message"`
	// Event 包含 Pi 的助手增量。
	Event struct {
		// Kind 是本次增量类型。
		Kind piEventKind `json:"type"`
		// Delta 为公开文字。
		Delta string `json:"delta"`
	} `json:"assistantMessageEvent"`
}

// piStopReason 是影响 Go 结算的 Pi 助手停止原因。
type piStopReason string

const (
	// piStopError 表示模型提供方或流返回错误。
	piStopError piStopReason = "error"
	// piStopAborted 表示本轮已中止。
	piStopAborted piStopReason = "aborted"
)

// StreamWithImages 使用真实 Pi 进程，保持已验证目录和明确提交的附件边界。
func (m PiModel) StreamWithImages(ctx context.Context, folder, verified string, messages []ai.Text, images []ai.ImageInput, control *ai.NativeControl, delta func(string) error) error {
	return m.stream(ctx, messages, ai.NativeRun{Directory: folder, VerifiedDirectory: verified, Images: images, Control: control}, delta)
}

// StreamNative 在同一 Pi RPC 入口交付本轮资源。Pi RPC 每轮独立，不返回续接 ID。
func (m PiModel) StreamNative(ctx context.Context, messages []ai.Text, run ai.NativeRun, delta func(string) error) (string, error) {
	return "", m.stream(ctx, messages, run, delta)
}

// stream 为 Pi 准备实际工作目录，临时 Skill 文件随 RPC 进程清理。
func (m PiModel) stream(ctx context.Context, messages []ai.Text, run ai.NativeRun, delta func(string) error) error {
	folder, verified, images, control := run.Directory, run.VerifiedDirectory, run.Images, run.Control
	// Pi RPC 走固定原生命令行参数，没有公布可供运行时确认的 ACP 档位目录。
	if !ai.KnownEffort(m.Preferences.Effort) {
		return ai.ErrUnsupportedOption
	}
	if folder == "" {
		temp, err := os.MkdirTemp("", "yqm-pi-")
		if err != nil {
			return ai.ErrUnavailable
		}
		defer os.RemoveAll(temp)
		folder = temp
	}
	actual, err := ai.WorkspacePath(folder)
	if err != nil || (verified != "" && actual != verified) {
		return ai.ErrWorkspaceUnavailable
	}
	if run.SkillFiles != nil {
		directory, cleanup, err := stageSkill(ctx, run.SkillFiles, actual)
		if err != nil {
			return err
		}
		defer cleanup()
		messages = bindSkillDirectory(messages, directory)
	}
	cmd := exec.CommandContext(ctx, m.Runtime.Node, m.rpcArguments()...)
	cmd.Dir = actual
	local := acpModel{profileEnvironment: m.Environment}
	cmd.Env = local.environment()
	process, err := process.Start(cmd)
	if err != nil {
		return ai.ErrUnavailable
	}
	defer process.Stop()
	promptID := uuid.NewString()
	content := make([]piImageData, 0, len(images))
	for _, image := range images {
		content = append(content, piImageData{Kind: piImage, Data: image.Data, MediaType: image.MediaType})
	}
	messages, confirmReference := ai.ApplyReference(ctx, messages)
	encoder := json.NewEncoder(process.Input)
	if err := encoder.Encode(map[string]any{"type": piPrompt, "id": promptID, "message": formatPrompt(messages), "images": content}); err != nil {
		return err
	}
	scanner := bufio.NewScanner(process.Output)
	// Pi 会回传包含原始图片的历史条目；允许 6 MiB 图片的 base64 及协议开销。
	scanner.Buffer(make([]byte, 8192), 12<<20)
	accepted, delivered, failed := false, false, false
	var usage piUsageTotal
	tools := make(map[string]ai.ExecutionRecord)
	for scanner.Scan() {
		var event piRecord
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return ai.ErrUpstream
		}
		switch event.Kind {
		case piDialogRequest:
			if m.restricted {
				return ai.ErrRestrictedTools
			}
			if event.Method == piConfirm {
				_ = json.Unmarshal(event.Message, &event.piDialog.Body)
			}
			if err := event.piDialog.respond(ctx, encoder, event.ID, control); err != nil {
				return err
			}
		case piToolStart, piToolEnd:
			if m.restricted {
				return ai.ErrRestrictedTools
			}
			if err := event.publishTool(control, tools); err != nil {
				return err
			}
		case piResponse:
			if event.ID == promptID {
				if !event.Success {
					return ai.ErrUpstream
				}
				confirmReference()
				accepted = true
				if control != nil {
					if err := control.Publish(ai.NativeEvent{Kind: ai.NativePromptStarted}); err != nil {
						return err
					}
				}
			}
		case piMessageUpdate:
			if event.Event.Kind == piTextDelta && event.Event.Delta != "" {
				if err := delta(event.Event.Delta); err != nil {
					return err
				}
				delivered = true
			}
		case piMessageEnd:
			var message struct {
				Role       ai.Role      `json:"role"`
				StopReason piStopReason `json:"stopReason"`
			}
			if err := json.Unmarshal(event.Message, &message); err != nil {
				return ai.ErrUpstream
			}
			if message.Role == ai.RoleAssistant {
				failed = message.StopReason == piStopError || message.StopReason == piStopAborted
				usage.add(event.Message)
			}
		case piAgentSettled:
			ai.RecordUsage(ctx, usage.result())
			if accepted && delivered && !failed && !event.Aborted {
				return nil
			}
			return ai.ErrUpstream
		}
	}
	return errors.Join(ctx.Err(), ai.ErrUpstream)
}

// piTerminalArgs 启动相同的已验证 Pi 原生交互进程，不使用浏览器或连接的自定义 argv。
func piTerminalArgs(runtime ai.PiRuntime, value ai.Preferences) []string {
	return piArguments(runtime, value)
}

// isPiRuntime 检查目录策略已提供完整的本机运行时名称。
func isPiRuntime(runtime *ai.PiRuntime) bool {
	return runtime != nil && filepath.IsAbs(runtime.Node) && strings.TrimSpace(runtime.Entry) != ""
}
