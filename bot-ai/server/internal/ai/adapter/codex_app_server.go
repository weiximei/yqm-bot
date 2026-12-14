package adapter

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
)

// codexAppServer 是显式选择的只读文本策略，保留 Go 已确认的原生线程地址。
type codexAppServer struct {
	// tool 是工作台识别的原生 Codex 可执行文件。
	tool string
	// nativeRoot 是该实例的私有工作目录根。
	nativeRoot string
	// preferences 是本轮明确指定的模型和等级。
	preferences ai.Preferences
	// environment 是为当前连接解密的用户变量。
	environment map[string]string
}

// Mode 返回 App Server 的固定协议标识。
func (m *codexAppServer) Mode() ai.Mode { return ai.ModeAppServer }

// Name 返回用户指定的真实模型标识，空串使用 Codex 运行默认值。
func (m *codexAppServer) Name() string { return m.preferences.Model }

// WithPreferences 复制本轮的模型偏好，复用已授权的连接与只读运行策略。
func (m *codexAppServer) WithPreferences(preferences ai.Preferences) ai.Model {
	next := *m
	if preferences.Model != "" {
		next.preferences.Model = preferences.Model
	}
	next.preferences.Effort = preferences.Effort
	return &next
}

// Stream 在隔离临时目录中启动原生 App Server，向现有工作台发送流式增量。
func (m *codexAppServer) Stream(ctx context.Context, messages []ai.Text, deliver func(string) error) error {
	_, err := m.StreamNative(ctx, messages, ai.NativeRun{}, deliver)
	return err
}

// StreamNative 在受控原生线程中处理问答、追加、流式文本和可验证的续接。
func (m *codexAppServer) StreamNative(ctx context.Context, messages []ai.Text, run ai.NativeRun, deliver func(string) error) (string, error) {
	dir, release, err := nativeDirectory(m.nativeRoot, run.Scope, "yqm-codex-app-")
	if err != nil {
		return "", ai.ErrUnavailable
	}
	defer release()
	args := []string{"app-server", "--listen", "stdio://"}
	if run.Control != nil {
		args = append(args, "--enable", "default_mode_request_user_input")
	}
	cmd := exec.Command(m.tool, args...)
	cmd.Dir = dir
	local := acpModel{brand: acpCodex, profileEnvironment: m.environment}
	cmd.Env = local.environment()
	job, err := process.Start(cmd)
	if err != nil {
		return "", ai.ErrUnavailable
	}
	defer job.Stop()
	return m.converse(ctx, job, dir, messages, run, deliver)
}

// appServerMethod 列出工作台使用的固定原生 JSONL 方法。
type appServerMethod string

const (
	// appInitialize 建立客户端握手。
	appInitialize appServerMethod = "initialize"
	// appInitialized 确认握手。
	appInitialized appServerMethod = "initialized"
	// appModelList 查询当前工具可用模型。
	appModelList appServerMethod = "model/list"
	// appSkillList 查询当前工作目录可用的 Skill。
	appSkillList appServerMethod = "skills/list"
	// appThreadStart 创建隔离本轮线程。
	appThreadStart appServerMethod = "thread/start"
	// appThreadResume 按已有可信原生身份续接线程。
	appThreadResume appServerMethod = "thread/resume"
	// appTurnSteer 将一次明确指令发给当前活动轮次。
	appTurnSteer appServerMethod = "turn/steer"
	// appQuestion 是 Codex 提交的只读问答请求。
	appQuestion appServerMethod = "item/tool/requestUserInput"
	// appTurnStart 提交本轮用户输入。
	appTurnStart appServerMethod = "turn/start"
	// appTurnInterrupt 请求原生 CLI 中断当前轮次。
	appTurnInterrupt appServerMethod = "turn/interrupt"
	// appText 发布当前轮次正文增量。
	appText appServerMethod = "item/agentMessage/delta"
	// appCompleted 确认当前轮次结束。
	appCompleted appServerMethod = "turn/completed"
)

// appTurnState 是已知的原生结束值。其他值不确认成功。
type appTurnState string

const (
	// appTurnCompleted 表示原生轮次正常完成。
	appTurnCompleted appTurnState = "completed"
	// appTurnInterrupted 表示工具确认当前轮次被中断。
	appTurnInterrupted appTurnState = "interrupted"
)

// appFrame 是原生 App Server 的最小结果和通知投影。
type appFrame struct {
	// ID 区分对当前请求的响应和无需回复的通知。
	ID json.RawMessage `json:"id"`
	// Method 是本机协议通知名或工具请求名。
	Method appServerMethod `json:"method"`
	// Result 是对当前固定请求的结构化响应。
	Result json.RawMessage `json:"result"`
	// Error 表示原生端明确拒绝了此请求。
	Error json.RawMessage `json:"error"`
	// Params 只解释属于当前线程和轮次的正文与结果。
	Params struct {
		// ThreadID 必须与当前私有线程一致。
		ThreadID string `json:"threadId"`
		// TurnID 标记正文所属轮次。
		TurnID string `json:"turnId"`
		// Questions 只在工具提交问答时出现。
		Questions []appQuestionItem `json:"questions"`
		// Delta 是当前正文增量。
		Delta string `json:"delta"`
		// Turn 是原生终态通知。
		Turn struct {
			// ID 标记本轮唯一身份。
			ID string `json:"id"`
			// Status 决定是否可以确认生成成功。
			Status appTurnState `json:"status"`
		} `json:"turn"`
	} `json:"params"`
}

// readAppFrames 从有界 JSONL 流读取，关闭时取消尚未消费的通知。
func readAppFrames(ctx context.Context, stream io.Reader, output chan<- appFrame) {
	defer close(output)
	reader := bufio.NewScanner(io.LimitReader(stream, 16<<20))
	reader.Buffer(make([]byte, 32<<10), 2<<20)
	for reader.Scan() {
		var frame appFrame
		if json.Unmarshal(reader.Bytes(), &frame) != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case output <- frame:
		}
	}
}

// appQuestionItem 表达 App Server 问答请求中的题目及选项。
type appQuestionItem struct {
	// ID 是本次工具请求内部的题号。
	ID string `json:"id"`
	// Title 是当前题目标题。
	Title string `json:"header"`
	// Prompt 是问题正文。
	Prompt string `json:"question"`
	// Options 为选项列表。
	Options []ai.NativeOption `json:"options"`
	// Other 允许自定义回答。
	Other bool `json:"isOther"`
	// Sensitive 表示输入应当遮蔽。
	Sensitive bool `json:"isSecret"`
}

// appInput 包装一个纯文本原生输入。
func appInput(text string) []map[string]any {
	return []map[string]any{{"type": "text", "text": text, "text_elements": []any{}}}
}

// converse 对固定握手、线程、问答、追加与完成事件核对身份。
func (m *codexAppServer) converse(ctx context.Context, job process.Process, directory string, messages []ai.Text, run ai.NativeRun, deliver func(string) error) (string, error) {
	life, release := context.WithCancel(context.Background())
	defer release()
	// 即便子进程堵塞写入，也在取消确认窗口结束后关闭管道。
	stopOnCancel := context.AfterFunc(ctx, func() { time.AfterFunc(800*time.Millisecond, release) })
	defer stopOnCancel()
	stream := make(chan appFrame, 16)
	go readAppFrames(life, job.Output, stream)
	stopInput := context.AfterFunc(life, func() { _ = job.Input.Close() })
	defer stopInput()
	budget := time.AfterFunc(acpStartupTimeout, release)
	defer budget.Stop()
	encoder := json.NewEncoder(job.Input)
	var thread, turn string
	var steering *ai.NativeInstruction
	var cancelled <-chan time.Time
	wait := ctx.Done()
	nextID := "1"
	prompt, instructions := nativePrompt(messages, run)
	config := map[string]any{
		"mcp_servers": map[string]any{}, "web_search": "disabled",
		"features": map[string]bool{"shell_tool": false, "unified_exec": false, "hooks": false,
			"plugins": false, "apps": false, "multi_agent": false, "default_mode_request_user_input": run.Control != nil},
	}
	if err := writeAppFrame(encoder, appInitialize, 1, map[string]any{
		"clientInfo":   map[string]string{"name": "yqm_bot", "title": brand.Name(), "version": "1.0.0"},
		"capabilities": map[string]bool{"experimentalApi": run.Control != nil},
	}); err != nil {
		return "", ai.ErrUpstream
	}
	for {
		select {
		case <-life.Done():
			return "", ai.ErrUpstream
		case <-cancelled:
			return "", ctx.Err()
		case <-wait:
			if turn == "" {
				return "", ctx.Err()
			}
			wait = nil
			timer := time.AfterFunc(650*time.Millisecond, release)
			defer timer.Stop()
			if err := writeAppFrame(encoder, appTurnInterrupt, 4, map[string]any{"threadId": thread, "turnId": turn}); err != nil {
				return "", ctx.Err()
			}
			cancelled = time.After(600 * time.Millisecond)
		case item := <-run.Control.Instructions():
			steering = item
			if err := writeAppFrame(encoder, appTurnSteer, 5, map[string]any{
				"threadId": thread, "expectedTurnId": turn, "input": appInput(item.Text),
			}); err != nil {
				return "", ai.ErrUpstream
			}
		case frame, open := <-stream:
			if !open {
				if run.Resume != "" && thread == "" {
					return "", ai.ErrNativeResume
				}
				return "", ai.ErrUpstream
			}
			if frame.Method != "" && len(frame.ID) != 0 {
				if err := answerAppQuestion(ctx, encoder, frame, thread, turn, run.Control); err != nil {
					return "", err
				}
				continue
			}
			responseID := string(frame.ID)
			if responseID == "5" && steering != nil {
				var result struct {
					// TurnID 是工具确认接收追加的活动轮次。
					TurnID string `json:"turnId"`
				}
				var confirmation error
				if len(frame.Error) > 0 || json.Unmarshal(frame.Result, &result) != nil || result.TurnID != turn {
					confirmation = ai.ErrNativeUnconfirmed
				}
				if err := run.Control.Confirm(steering, confirmation); err != nil {
					return "", err
				}
				steering = nil
				continue
			}
			if len(frame.Error) != 0 || (responseID != "" && responseID != nextID && !(wait == nil && responseID == "4")) {
				if run.Resume != "" && thread == "" {
					return "", ai.ErrNativeResume
				}
				return "", ai.ErrUpstream
			}
			switch responseID {
			case "1":
				nextID = "2"
				if err := writeAppFrame(encoder, appInitialized, 0, map[string]any{}); err != nil {
					return "", ai.ErrUpstream
				}
				params := map[string]any{"cwd": directory, "approvalPolicy": "never", "sandbox": "read-only", "config": config}
				if m.preferences.Model != "" {
					params["model"] = m.preferences.Model
				}
				if instructions != "" {
					params["developerInstructions"] = instructions
				}
				method := appThreadStart
				if run.Resume != "" {
					method = appThreadResume
					params["threadId"], params["excludeTurns"] = run.Resume, true
				} else {
					params["ephemeral"] = run.Scope == ""
				}
				if err := writeAppFrame(encoder, method, 2, params); err != nil {
					return "", ai.ErrUpstream
				}
			case "2":
				nextID = "3"
				var result struct {
					// Thread 是本轮创建或续接的持久原生线程。
					Thread struct{ ID string } `json:"thread"`
				}
				if json.Unmarshal(frame.Result, &result) != nil || !ai.ValidNativeID(result.Thread.ID) || (run.Resume != "" && run.Resume != result.Thread.ID) {
					if run.Resume != "" {
						return "", ai.ErrNativeResume
					}
					return "", ai.ErrUpstream
				}
				thread = result.Thread.ID
				params := map[string]any{"threadId": thread, "input": appInput(prompt)}
				if m.preferences.Effort != "" {
					params["effort"] = m.preferences.Effort
				}
				if err := writeAppFrame(encoder, appTurnStart, 3, params); err != nil {
					return "", ai.ErrUpstream
				}
			case "3":
				nextID = ""
				var result struct {
					// Turn 是工作台实际提交的原生轮次。
					Turn struct{ ID string } `json:"turn"`
				}
				if json.Unmarshal(frame.Result, &result) != nil || result.Turn.ID == "" || thread == "" {
					return "", ai.ErrUpstream
				}
				turn = result.Turn.ID
				budget.Stop()
				if run.Control != nil {
					if err := run.Control.Ready(ai.NativeSteerNow); err != nil {
						return "", err
					}
				}
			}
			if turn == "" || frame.Params.ThreadID != thread {
				continue
			}
			switch frame.Method {
			case appText:
				if frame.Params.TurnID == turn && frame.Params.Delta != "" && ctx.Err() == nil {
					if err := deliver(frame.Params.Delta); err != nil {
						return "", err
					}
				}
			case appCompleted:
				if frame.Params.Turn.ID == turn {
					if frame.Params.Turn.Status == appTurnCompleted {
						return thread, ctx.Err()
					}
					if frame.Params.Turn.Status == appTurnInterrupted && ctx.Err() != nil {
						return "", ctx.Err()
					}
					return "", ai.ErrUpstream
				}
			}
		}
	}
}

// answerAppQuestion 仅响应当前轮次的已知问答，其他工具请求明确拒绝。
func answerAppQuestion(ctx context.Context, encoder *json.Encoder, frame appFrame, thread, turn string, control *ai.NativeControl) error {
	questions := frame.Params.Questions
	if control == nil || frame.Method != appQuestion || thread == "" || turn == "" ||
		frame.Params.ThreadID != thread || frame.Params.TurnID != turn || len(questions) == 0 || len(questions) > 10 {
		return encoder.Encode(map[string]any{"id": frame.ID, "error": map[string]any{"code": -32601, "message": "Request not authorized"}})
	}
	answers := make(map[string]map[string][]string, len(questions))
	for _, item := range questions {
		if item.ID == "" || len(item.ID) > 100 || answers[item.ID] != nil {
			return ai.ErrUpstream
		}
		question := ai.NativeQuestion{Title: item.Title, Prompt: item.Prompt, Options: item.Options, Other: item.Other, Sensitive: item.Sensitive}
		answer, err := control.Ask(ctx, question)
		if err != nil {
			return err
		}
		answers[item.ID] = map[string][]string{"answers": ai.NativeAnswerValues(question, answer)}
	}
	return encoder.Encode(map[string]any{"id": frame.ID, "result": map[string]any{"answers": answers}})
}

// writeAppFrame 写入固定结构的请求；握手确认通知不使用 ID。
func writeAppFrame(encoder *json.Encoder, method appServerMethod, id int, params map[string]any) error {
	frame := map[string]any{"method": method, "params": params}
	if id != 0 {
		frame["id"] = id
	}
	return encoder.Encode(frame)
}
