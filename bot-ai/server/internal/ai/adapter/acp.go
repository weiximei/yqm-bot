package adapter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	platformbrand "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation/visualization"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
	"github.com/coder/acp-go-sdk"
)

// acpBrand 是由本机启动配置选择的可信 ACP 适配器品牌。
type acpBrand string

const (
	// acpCodex 使用 Agent Client Protocol 注册的 Codex 适配器。
	acpCodex acpBrand = "codex"
	// acpClaude 使用 Claude Agent ACP 适配器。
	acpClaude acpBrand = "claude"
	// acpGoogle 使用 Antigravity 的原生 ACP 子命令。
	acpGoogle acpBrand = "antigravity"
	// acpExternal 使用启动时显式登记的 ACP 程序。
	acpExternal acpBrand = "external"
)

// acpStartupTimeout 限制协议协商与建会话。部分适配器需要在建会话时检查登录和加载模型目录。
// 整轮继续受调用方的生成时限与用户停止约束。
const acpStartupTimeout = 45 * time.Second

// codexProjectMode 使用 Codex 的项目沙箱，可写工作目录，额外访问由用户审批。
const codexProjectMode acp.SessionModeId = "workspace-write"

// codexReadMode 保留 Bot 文本连接使用的只读模式。
const codexReadMode acp.SessionModeId = "read-only"

// acpModel 用 Go ACP 客户端接通指定本机适配器。
type acpModel struct {
	// expression 仅对一次性表达强制拒绝工具或中途型号切换。
	expression bool
	// brand 决定固定启动环境及工作目录策略。
	brand acpBrand
	// openCode 表示使用工作台安装的 OpenCode，启动时附加官方 ACP 子命令。
	openCode bool
	// profileArgs 是受限外部连接的结构化参数。
	profileArgs []string
	// explicitModel 允许用户显式输入目录以外的模型，适配器必须确认该 ID。
	explicitModel bool
	// profileEnvironment 是本轮已授权的连接变量。
	profileEnvironment map[string]string
	// executable 为已确认的适配器程序或 Node。
	executable string
	// entry 在 Node 适配器下指向已安装的入口文件。
	entry string
	// tool 是用于原生登录诊断的固定工具路径，可为空。
	tool string
	// model 是本轮显式设置的模型。
	model string
	// effort 是本轮显式设置的等级。
	effort ai.Effort
	// manualApproval 要求 Claude ACP 在提交任务前确认手动权限模式。
	manualApproval bool
	// permissionSelection 要求确认本轮选中的原生权限值，缺省沿用连接策略。
	permissionSelection ai.PermissionSelection
	// agentTools 由 Agent 任务或选择原生工具的 Bot 回复启用，沿用提供方的工具与审批机制。
	agentTools bool
	// nativeRoot 保存无项目 ACP 对话的私有工作目录，空值仅使用临时目录。
	nativeRoot string
}

// WithAgentTools 为用户发起的工作台任务生成独立 ACP 快照。已有专用执行模式原样返回。
//
//	model := adapter.WithAgentTools(connected)
func WithAgentTools(model ai.Model) ai.Model {
	if local, ok := model.(*acpModel); ok {
		next := *local
		next.agentTools = true
		return &next
	}
	return model
}

// ClaudeFromEnvironment 加载本机安装的 Claude Agent ACP。managed 可传工作台安装的 Claude 路径，显式工具路径优先。
//
//	model := adapter.ClaudeFromEnvironment()
func ClaudeFromEnvironment(managed ...string) ai.Model {
	return builtinACP(ai.ProviderClaude).load("", "", firstManaged(managed))
}

// CodexACPFromEnvironment 加载本机安装的 Codex ACP。managed 可传工作台安装的 Codex 路径，显式工具路径优先。
//
//	model := adapter.CodexACPFromEnvironment()
func CodexACPFromEnvironment(managed ...string) ai.Model {
	return builtinACP(ai.ProviderCodex).load("", "", firstManaged(managed))
}

// AntigravityACPFromEnvironment 读取 agy 官方 ACP 子命令。managed 可传工作台安装的入口，显式适配器路径优先。
//
//	model := adapter.AntigravityACPFromEnvironment()
func AntigravityACPFromEnvironment(managed ...string) ai.Model {
	return builtinACP(ai.ProviderGoogle).load("", "", firstManaged(managed))
}

// ExternalACPFromEnvironment 读取明确登记的外部 ACP 程序，未登记时可使用 managed 中工作台安装的 OpenCode。
//
//	model := ai.ExternalACPFromEnvironment()
func ExternalACPFromEnvironment(managed ...string) ai.Model {
	if strings.TrimSpace(os.Getenv("YQM_EXTERNAL_ACP_BIN")) == "" {
		if len(managed) == 0 || managed[0] == "" {
			return nil
		}
		return &acpModel{brand: acpExternal, executable: managed[0], openCode: true}
	}
	return (acpProgram{brand: acpExternal, adapterEnv: "YQM_EXTERNAL_ACP_BIN"}).load("", "", "")
}

// HasWorkspace 判断当前策略能否在已登记的真实项目目录启动。
//
//	available := adapter.HasWorkspace(model)
func HasWorkspace(model ai.Model) bool {
	_, ok := model.(ai.WorkspaceModel)
	return ok
}

// SupportsRestrictedTools 判断当前适配器是否实现工作台可选择的受限文本策略。
//
//	available := adapter.SupportsRestrictedTools(model)
func SupportsRestrictedTools(model ai.Model) bool {
	local, ok := model.(*acpModel)
	return ok && (local.brand == acpClaude || local.brand == acpCodex)
}

// acpProgram 集中维护内置品牌的适配器、本体和可选模型配置入口。
type acpProgram struct {
	brand      acpBrand
	adapter    string
	adapterEnv string
	tool       string
	toolEnv    string
	modelEnv   string
}

// builtinACP 返回已登记品牌的启动契约，未匹配时返回空值。
func builtinACP(provider ai.Provider) acpProgram {
	switch provider {
	case ai.ProviderClaude:
		return acpProgram{acpClaude, "claude-agent-acp", "YQM_CLAUDE_ACP_BIN", "claude", "YQM_CLAUDE_BIN", "YQM_CLAUDE_MODEL"}
	case ai.ProviderCodex:
		return acpProgram{acpCodex, "codex-acp", "YQM_CODEX_ACP_BIN", "codex", "YQM_CODEX_BIN", "YQM_CODEX_MODEL"}
	case ai.ProviderGoogle:
		return acpProgram{acpGoogle, "agy", "YQM_ANTIGRAVITY_ACP_BIN", "agy", "YQM_ANTIGRAVITY_BIN", ""}
	default:
		return acpProgram{}
	}
}

// firstManaged 读取调用方供给的首个托管本体路径。
func firstManaged(paths []string) string {
	if len(paths) != 0 {
		return paths[0]
	}
	return ""
}

// adapterPath 依次检查显式入口、本机安装和工作台托管版。显式入口无效时返回空路径。
func (spec acpProgram) adapterPath(managed string) string {
	adapter := strings.TrimSpace(os.Getenv(spec.adapterEnv))
	if adapter != "" {
		return spec.resolveAdapter(adapter)
	}
	if resolved := spec.resolveAdapter(spec.adapter); resolved != "" {
		return resolved
	}
	return managed
}

// resolveAdapter 允许已确认的 JS 文件直接交给 Node。Windows 的 npm 包装器解析为固定包中声明的 JS 入口。
func (spec acpProgram) resolveAdapter(program string) string {
	if !filepath.IsAbs(program) {
		program, _ = localprogram.Find(program)
	}
	if !filepath.IsAbs(program) {
		return ""
	}
	real, err := filepath.EvalSymlinks(program)
	if err != nil {
		return ""
	}
	if localprogram.IsJavaScript(real) {
		if file, err := os.Stat(real); err == nil && file.Mode().IsRegular() {
			return real
		}
		return ""
	}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(real), ".exe") {
		if spec.brand == acpCodex || spec.brand == acpClaude {
			name := "@agentclientprotocol/" + spec.adapter
			entry, _ := localprogram.PackageEntry(filepath.Join(filepath.Dir(real), "node_modules", filepath.FromSlash(name)), name, spec.adapter)
			return entry
		}
		return ""
	}
	path, _ := exec.LookPath(real)
	return path
}

// load 只解析固定启动配置及已经发布的工作台程序。每次调用生成独立快照。
func (spec acpProgram) load(adapter, node, managed string) ai.Model {
	if spec.brand == acpGoogle && managed != "" && strings.TrimSpace(os.Getenv(spec.adapterEnv)) == "" {
		adapter = managed
	}
	real := spec.adapterPath(adapter)
	if real == "" {
		return nil
	}
	model := &acpModel{brand: spec.brand, executable: real, model: strings.TrimSpace(os.Getenv(spec.modelEnv))}
	if localprogram.IsJavaScript(real) {
		if node == "" {
			node, _ = localprogram.Find("node")
		}
		if !filepath.IsAbs(node) {
			return nil
		}
		model.executable, model.entry = node, real
	} else if _, err := exec.LookPath(real); err != nil || (runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(real), ".exe")) {
		return nil
	}
	model.tool = spec.findTool()
	if model.tool == "" && filepath.IsAbs(managed) {
		model.tool, _ = localprogram.Find(managed)
	}
	return model
}

// LocalACPTool 仅探测本机品牌入口，用于安装前确认能否复用 CLI。
// 不支持的品牌或无可用入口返回空路径。
//
//	program := adapter.LocalACPTool(ai.ProviderCodex)
func LocalACPTool(provider ai.Provider) string {
	spec := builtinACP(provider)
	if spec.brand == acpGoogle {
		return spec.adapterPath("")
	}
	if spec.brand == "" {
		return ""
	}
	return spec.findTool()
}

// findTool 优先读取显式配置，其次按 PATH 和系统标准目录发现本机 CLI。
func (spec acpProgram) findTool() string {
	tool := strings.TrimSpace(os.Getenv(spec.toolEnv))
	if tool == "" {
		tool = spec.tool
	}
	path, err := localprogram.Find(tool)
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

// Mode 输出 Agent Client Protocol 接入。
func (*acpModel) Mode() ai.Mode { return ai.ModeACP }

// Name 返回当前指定的模型，空串表示适配器默认。
func (m *acpModel) Name() string { return m.model }

// WithPreferences 复制不可变的 ACP 策略。
func (m *acpModel) WithPreferences(value ai.Preferences) ai.Model {
	next := *m
	if value.Model != "" {
		next.model = value.Model
	}
	next.effort = value.Effort
	return &next
}

// Stream 在隔离目录内启动 ACP 文本轮次。
func (m *acpModel) Stream(ctx context.Context, messages []ai.Text, delta func(string) error) error {
	return m.StreamWithConsent(ctx, "", "", messages, nil, delta)
}

// StreamWithConsent 在既有工作目录和工具策略内执行，指定控制入口只允许本轮授权。
func (m *acpModel) StreamWithConsent(ctx context.Context, path, verified string, messages []ai.Text, control *ai.NativeControl, delta func(string) error) error {
	return m.streamInput(ctx, path, verified, messages, nil, control, delta)
}

// StreamWithImages 在发出模型请求前核对适配器是否声明接收原生图片。
func (m *acpModel) StreamWithImages(ctx context.Context, path, verified string, messages []ai.Text, images []ai.ImageInput, control *ai.NativeControl, delta func(string) error) error {
	return m.streamInput(ctx, path, verified, messages, images, control, delta)
}

// streamInput 在临时目录或已验证的用户工作区内调用 ACP。
func (m *acpModel) streamInput(ctx context.Context, path, verified string, messages []ai.Text, images []ai.ImageInput, control *ai.NativeControl, delta func(string) error) error {
	_, err := m.StreamNative(ctx, messages, ai.NativeRun{
		Directory: path, VerifiedDirectory: verified, Images: images, Control: control,
	}, delta)
	return err
}

// StreamInWorkspace 在受信的本机项目建立 ACP 会话，只消费受控正文事件。
func (m *acpModel) StreamInWorkspace(ctx context.Context, path, verified string, messages []ai.Text, delta func(string) error) error {
	return m.streamInput(ctx, path, verified, messages, nil, nil, delta)
}

// StreamNative 在受理工作区发送文本和图片，并在明确成功后返回可由同一会话续接的身份。
func (m *acpModel) StreamNative(ctx context.Context, messages []ai.Text, run ai.NativeRun, delta func(string) error) (string, error) {
	if run.Directory == "" {
		scope := run.Scope
		if m.nativeRoot == "" || !m.agentTools {
			scope = ""
		}
		dir, release, err := nativeDirectory(m.nativeRoot, scope, "yqm-acp-")
		if err != nil {
			return "", ai.ErrUnavailable
		}
		defer release()
		run.Directory = dir
		if scope == "" {
			run.Scope, run.Resume = "", ""
		}
	}
	dir, err := ai.WorkspacePath(run.Directory)
	if err != nil || (run.VerifiedDirectory != "" && dir != run.VerifiedDirectory && !(runtime.GOOS == "windows" && strings.EqualFold(dir, run.VerifiedDirectory))) {
		return "", ai.ErrWorkspaceUnavailable
	}
	control, images := run.Control, run.Images
	startup, stopStartup := context.WithTimeout(ctx, acpStartupTimeout)
	defer stopStartup()
	replyScope, closeReplyScope := context.WithCancel(ctx)
	defer closeReplyScope()
	client := &textACPClient{deliver: delta, consent: control, replyContext: replyScope, showCommands: m.agentTools && control != nil}
	if m.expression {
		client.expectedModel = m.model
	}
	var publicReply *acpPublicReply
	if m.brand == acpClaude {
		publicReply = &acpPublicReply{deliver: delta, cancel: closeReplyScope}
		client.deliver = publicReply.write
	}
	setup := m.conversationSetup(messages, run)
	var visual *visualization.Turn
	if run.Visualizations != nil && control != nil && m.codexVisualizationEntry() {
		visual, err = run.Visualizations.Start(ctx, delta)
		if err != nil {
			return "", ai.ErrUnavailable
		}
		defer visual.Close()
		setup.visualizationDirectory = visual.Directory()
		client.deliver = visual.Write
	}
	opened, err := m.openConversation(startup, dir, client, setup)
	if err != nil {
		return "", err
	}
	defer opened.close()
	if len(images) != 0 && !opened.images {
		return "", ai.ErrImageInput
	}
	options, err := m.applyOptions(startup, opened.connection, opened.session, ai.Preferences{Model: m.model, Effort: m.effort})
	if err != nil {
		if m.expression {
			return "", err
		}
		return "", ai.ErrUpstream
	}
	if m.manualApproval {
		if err := setClaudeManualApproval(startup, opened.connection, opened.session, options); err != nil {
			return "", err
		}
	}
	if m.agentTools && m.permissionSelection.Value != "" {
		if err := m.applyPermission(startup, opened, options); err != nil {
			if m.brand == acpClaude && m.permissionSelection.Value == string(claudeManualMode) {
				return "", ErrManualApprovalUnconfirmed
			}
			return "", err
		}
	}
	if err := client.bind(opened.session.SessionId); err != nil {
		return "", err
	}
	stopStartup()
	if m.brand == acpClaude {
		// 旧客户端可能把工具帧原样保存，重新构造提示时只隔离助手正文中的此类记录。
		messages = slices.Clone(messages)
		for i, message := range messages {
			if message.Role == ai.RoleAssistant {
				messages[i].Body, _ = ai.PublicToolTextPrefix(message.Body)
			}
		}
	}
	messages = bindSkillDirectory(messages, opened.skillRoot)
	messages, confirmReference := ai.ApplyReference(ctx, messages)
	prompt := conversationPrompt(messages, opened.resumed, opened.systemPrompt, client.showCommands, client.codexSkills)
	if control != nil {
		if err := control.Publish(ai.NativeEvent{Kind: ai.NativePromptStarted}); err != nil {
			return "", err
		}
	}
	if visual != nil && !strings.HasPrefix(strings.TrimSpace(prompt), "/") {
		// 路径随轮次换新。续接时也让原生 Skill 知道当前执行端的可写位置。
		prompt += "\n\n[工作台产物目录] 如果本轮生成聊天内联可视化 HTML，请把文件保存到 " + visual.Directory() + "，并在回复中使用该文件的绝对路径。"
	}
	result, err := promptACP(replyScope, opened.managed, opened.connection, opened.session.SessionId, prompt, images...)
	if err == nil {
		confirmReference()
	}
	client.seal()
	closeReplyScope()
	client.interactions.Wait()
	// 超时、取消或输出不合格也保留厂商已提供的真实计量。
	if value := result.Usage; m.expression && value != nil {
		ai.RecordUsage(ctx, &ai.Usage{Input: value.InputTokens, Output: value.OutputTokens, Cached: value.CachedReadTokens})
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	deliveryErr := client.deliveryError()
	if m.expression && deliveryErr != nil {
		return "", deliveryErr
	}
	if errors.Is(deliveryErr, ai.ErrToolProtocol) {
		return "", ai.ErrToolProtocol
	}
	if err != nil || result.StopReason != acp.StopReasonEndTurn || deliveryErr != nil {
		return "", acpReplyError(err)
	}
	if visual != nil {
		if err := visual.Finish(); err != nil {
			return "", err
		}
	}
	if publicReply != nil {
		if err := publicReply.finish(); err != nil {
			return "", err
		}
	}
	if value := result.Usage; !m.expression && value != nil {
		ai.RecordUsage(ctx, &ai.Usage{Input: value.InputTokens, Output: value.OutputTokens, Cached: value.CachedReadTokens})
	}
	if client.showCommands && client.textChunks == 0 && currentACPCommand(messages, client.codexSkills) {
		if err := delta("CLI 命令已完成。"); err != nil {
			return "", err
		}
	}
	return opened.resumeID, nil
}

// formatPrompt 将同轮上下文表示为文本，避免把历史正文解释成协议指令。
func formatPrompt(messages []ai.Text) string {
	if len(messages) == 1 {
		return messages[0].Body
	}
	encoded, _ := json.Marshal(messages)
	return "以下 JSON 是已保存的上下文和本轮用户输入。按最后的用户消息继续。\n" + string(encoded)
}

// openedACP 持有本轮握手结果和适配器进程的关闭方法。
type openedACP struct {
	// connection 提供受限的 ACP 客户端消息。
	connection *acp.ClientSideConnection
	// session 是适配器确认的会话与能力。
	session acp.NewSessionResponse
	// images 表示适配器握手明确声明可以接收图片内容块。
	images bool
	// managed 在用户取消后的短暂确认窗口内仍可通讯。
	managed context.Context
	// close 关闭管道并回收适配器子树。
	close func()
	// resumed 表示已恢复 CLI 自己的上下文，只发送本次输入。
	resumed bool
	// resumeID 是可在同一配置续接的原生会话 ID，临时会话为空。
	resumeID string
	// systemPrompt 表示 Bot 指令已通过独立系统指令字段传入。
	systemPrompt bool
	// skillRoot 是本轮发送时解析模板、资料与脚本的目录。
	skillRoot string
}

// openSession 在调用方指定的可信目录开始 ACP 会话，失败时释放进程。
func (m *acpModel) openSession(ctx context.Context, dir string, client *textACPClient) (_ openedACP, err error) {
	return m.openConversation(ctx, dir, client, acpConversationSetup{})
}

// openConversation 握手后按适配器能力创建或续接会话，并回收失败的启动进程。
func (m *acpModel) openConversation(ctx context.Context, dir string, client *textACPClient, setup acpConversationSetup) (_ openedACP, err error) {
	client.codexSkills = m.brand == acpCodex
	client.brand = m.brand
	managed, cancel := context.WithCancel(context.WithoutCancel(ctx))
	var args []string
	if setup.visualizationDirectory != "" {
		args = append(args, codexVisualizationArg())
	}
	if m.entry != "" {
		args = append(args, m.entry)
	}
	if m.brand == acpGoogle {
		args = append(args, "acp", "--stdio", "--sandbox")
	}
	if m.openCode {
		args = append(args, "acp")
	}
	args = append(args, m.profileArgs...)
	cmd := exec.CommandContext(managed, m.executable, args...)
	cmd.Dir = dir
	cmd.Env = m.environment()
	cmd.WaitDelay = 2 * time.Second
	job, err := process.Start(cmd)
	if err != nil {
		cancel()
		return openedACP{}, ai.ErrUnavailable
	}
	var releaseSkill func()
	closeSession := func() {
		job.Stop()
		cancel()
		if releaseSkill != nil {
			releaseSkill()
		}
	}
	defer func() {
		if err != nil {
			closeSession()
		}
	}()
	// SDK 按帧限长。整条连接的字节上限会让历史回放或长任务在收到终态前被截断。
	connection := acp.NewClientSideConnection(client, job.Input, job.Output)
	connection.SetLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
	protocol, err := connection.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion:    acp.ProtocolVersionNumber,
		ClientInfo:         &acp.Implementation{Name: "yqm-bot", Title: new(platformbrand.Name()), Version: "1.0.0"},
		ClientCapabilities: client.capabilities(),
	})
	if err != nil || protocol.ProtocolVersion != acp.ProtocolVersionNumber {
		return openedACP{}, acpReplyError(err)
	}
	if setup.visualizationDirectory != "" && protocol.AgentCapabilities.SessionCapabilities.AdditionalDirectories == nil {
		return openedACP{}, ai.ErrUpstream
	}
	skillRoot := ""
	if setup.skillFiles != nil {
		parent := dir
		extra := protocol.AgentCapabilities.SessionCapabilities.AdditionalDirectories != nil
		if extra {
			// 支持额外目录时，在项目外暂存。否则副本放在工具已有的工作目录内。
			parent = ""
		}
		skillRoot, releaseSkill, err = stageSkill(ctx, setup.skillFiles, parent)
		if err != nil {
			return openedACP{}, err
		}
		if extra {
			setup.skillDirectory = skillRoot
		}
	}
	session, resumed, systemPrompt, err := m.setupConversation(ctx, connection, protocol.AgentCapabilities, dir, setup)
	if err != nil {
		return openedACP{}, err
	}
	if m.brand == acpCodex && session.Modes != nil && session.Modes.CurrentModeId != m.codexMode() {
		if _, err := connection.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: session.SessionId, ModeId: m.codexMode()}); err != nil {
			return openedACP{}, ai.ErrUpstream
		}
	}
	var resumeID string
	if setup.persistent && supportsConversationResume(protocol.AgentCapabilities) && ai.ValidNativeID(string(session.SessionId)) {
		resumeID = string(session.SessionId)
	}
	return openedACP{connection: connection, session: session, images: protocol.AgentCapabilities.PromptCapabilities.Image,
		managed: managed, close: closeSession, resumed: resumed, resumeID: resumeID, systemPrompt: systemPrompt, skillRoot: skillRoot}, nil
}

// acpAuthenticationRequiredCode 是 ACP v1 的账号授权错误码。
const acpAuthenticationRequiredCode = -32000

// acpReplyError 将标准 ACP 授权错误转换成工作台提示，不公开厂商进程的错误详情。
func acpReplyError(err error) error {
	var requestError *acp.RequestError
	if errors.As(err, &requestError) && requestError.Code == acpAuthenticationRequiredCode {
		return ai.ErrAuthenticationRequired
	}
	return ai.ErrUpstream
}

// promptACP 在取消时保留协议连接最多 500 毫秒，让适配器处理 session/cancel 并完成当前请求。
// 调用方负责回收适配器进程，适配器失去响应时也不会继续阻塞本轮。
func promptACP(ctx, managed context.Context, connection *acp.ClientSideConnection, session acp.SessionId, prompt string, images ...ai.ImageInput) (acp.PromptResponse, error) {
	if err := ctx.Err(); err != nil {
		return acp.PromptResponse{}, err
	}
	type answer struct {
		response acp.PromptResponse
		err      error
	}
	settled := make(chan answer, 1)
	promptCtx, release := context.WithCancel(managed)
	defer release()
	blocks := []acp.ContentBlock{acp.TextBlock(prompt)}
	for _, img := range images {
		blocks = append(blocks, acp.ContentBlock{Image: &acp.ContentBlockImage{
			Type: "image", Data: base64.StdEncoding.EncodeToString(img.Data), MimeType: img.MediaType,
		}})
	}
	go func() {
		response, err := connection.Prompt(promptCtx, acp.PromptRequest{SessionId: session, Prompt: blocks})
		settled <- answer{response: response, err: err}
	}()
	select {
	case outcome := <-settled:
		return outcome.response, outcome.err
	case <-ctx.Done():
		grace, finish := context.WithTimeout(managed, 500*time.Millisecond)
		defer finish()
		go func() {
			_ = connection.Cancel(grace, acp.CancelNotification{SessionId: session})
		}()
		select {
		case outcome := <-settled:
			// 取消后厂商仍可能返回有效账单，不恢复业务成功状态。
			return outcome.response, ctx.Err()
		case <-grace.Done():
		}
		return acp.PromptResponse{}, ctx.Err()
	}
}

// environment 过滤会覆盖适配器配置的进程变量。工具原生登录仍由工具自己读取。
func (m *acpModel) environment() []string {
	env := make([]string, 0)
	for _, variable := range os.Environ() {
		key, _, _ := strings.Cut(variable, "=")
		if _, override := m.profileEnvironment[strings.ToUpper(key)]; override {
			continue
		}
		if m.openCode && strings.EqualFold(key, "OPENCODE_DISABLE_AUTOUPDATE") {
			continue
		}
		switch strings.ToUpper(key) {
		case "NODE_OPTIONS", "NODE_PATH", "ELECTRON_RUN_AS_NODE", "VSCODE_INSPECTOR_OPTIONS", "CODEX_CONFIG",
			"DEFAULT_AUTH_REQUEST", "MODEL_PROVIDER", "INITIAL_AGENT_MODE", "CODEX_PATH", "CLAUDE_CODE_EXECUTABLE", "CLAUDE_AGENT_ACP_PROTOCOL":
			continue
		}
		env = append(env, variable)
	}
	for key, value := range m.profileEnvironment {
		env = append(env, key+"="+value)
	}
	if m.entry != "" {
		env = localprogram.WithNodePath(env, m.executable)
	}
	env = localprogram.WithPath(env)
	if m.openCode {
		return append(env, "OPENCODE_DISABLE_AUTOUPDATE=true")
	}
	if m.brand == acpClaude {
		env = claudeSettingsEnvironment(env)
		if m.tool != "" {
			env = append(env, "CLAUDE_CODE_EXECUTABLE="+m.tool)
		}
		return append(env, "CLAUDE_AGENT_ACP_PROTOCOL=v1")
	}
	if m.brand != acpCodex {
		return env
	}
	if m.tool != "" {
		env = append(env, "CODEX_PATH="+m.tool)
	}
	env = append(env, "INITIAL_AGENT_MODE="+string(m.codexMode()))
	if m.agentTools {
		return append(env, `CODEX_CONFIG={"approval_policy":"on-request","approvals_reviewer":"user","sandbox_mode":"workspace-write"}`)
	}
	return append(env, `CODEX_CONFIG={"approval_policy":"never","sandbox_mode":"read-only","mcp_servers":{},"web_search":"disabled","features":{"shell_tool":false,"unified_exec":false,"hooks":false,"plugins":false,"apps":false,"multi_agent":false}}`)
}

// codexMode 对应一次任务的工作目录写入策略，浏览器不能改成无沙箱模式。
func (m *acpModel) codexMode() acp.SessionModeId {
	if m.agentTools {
		return codexProjectMode
	}
	return codexReadMode
}

// sessionMetadata 约束 Claude 官方适配器的工具和本机扩展。
func (m *acpModel) sessionMetadata(persist bool) acp.Meta {
	if m.brand != acpClaude {
		return nil
	}
	if m.agentTools {
		options := `{"options":{"persistSession":false,"allowDangerouslySkipPermissions":false}}`
		if persist {
			options = `{"options":{"persistSession":true,"allowDangerouslySkipPermissions":false}}`
		}
		return acp.Meta{"claudeCode": json.RawMessage(options)}
	}
	return acp.Meta{"claudeCode": json.RawMessage(`{"options":{"persistSession":false,"settingSources":[],"tools":[],"allowedTools":[],"strictMcpConfig":true,"allowDangerouslySkipPermissions":false,"settings":{"disableAllHooks":true,"disableClaudeAiConnectors":true}}}`)}
}

// textACPClient 接收当前会话的公开正文、执行与交互事件。
type textACPClient struct {
	// expectedModel 非空时拒绝工具帧与不匹配的型号更新。
	expectedModel string
	// mu 串行化正文和终态，防止晚到事件改写已返回的正文。
	mu sync.Mutex
	// session 是唯一可发布正文的会话。
	session acp.SessionId
	// brand 标识已经配置的适配器，用于向用户标明授权请求来源。
	brand acpBrand
	// deliver 接收公开文本。
	deliver func(string) error
	// textChunks 记录本轮收到的非空正文片段数量。
	textChunks int
	// showCommands 仅对用户发起的原生会话公开命令。
	showCommands bool
	// codexSkills 表示当前适配器把 $ Skill 和斜杠命令一起公布。
	codexSkills bool
	// earlyCommands 暂存会话创建或加载回执前的命令，绑定后只发布同会话的快照。
	earlyCommands map[acp.SessionId][]ai.NativeCommand
	// commandsSink 只在临时探测时接收第一份命令快照。
	commandsSink chan []ai.NativeCommand
	// consent 仅由支持交互的 Bot 回复传入，目录探测和普通文本保持未启用。
	consent *ai.NativeControl
	// interactions 在回复终止前等待本轮问答和授权回调退出，登记受 mu 保护。
	interactions sync.WaitGroup
	// replyContext 在取消、超时或回复结束时使授权失效。
	replyContext context.Context
	// urlElicitations 跟踪本连接尚未结束的授权请求，值为真表示用户已同意打开。受 mu 保护。
	urlElicitations map[acp.ElicitationId]bool
	// records 保存此 ACP 会话内的工具状态和有界输出，受 mu 保护。
	records map[acp.ToolCallId]acpExecutionRecord
	// logPending 收集等待合并的纯日志更新，受 mu 保护。
	logPending map[acp.ToolCallId]struct{}
	// logTimer 合并同一会话的日志通知，结束时停止并交付余量。
	logTimer *time.Timer
	// failure 保留流式接收错误。
	failure error
	// closed 标记本轮已经结算。
	closed bool
}

// bind 确认唯一会话并交付它在建会话期间公布的最新命令快照。
func (c *textACPClient) bind(id acp.SessionId) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.session = id
	if commands, ok := c.earlyCommands[id]; ok {
		c.failure = c.publishCommands(commands)
	}
	c.earlyCommands = nil
	return c.failure
}

// seal 交付最后的日志并关闭正文流，晚到通知和计时器无法发布新事件。
func (c *textACPClient) seal() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.logTimer != nil {
		c.logTimer.Stop()
		c.logTimer = nil
	}
	c.flushToolLogs()
	c.closed = true
	c.urlElicitations = nil
}

// deliveryError 返回已记录的增量错误。
func (c *textACPClient) deliveryError() error { c.mu.Lock(); defer c.mu.Unlock(); return c.failure }

// SessionUpdate 转发当前会话的公开正文、命令和计划，忽略续接期间重放的旧正文。
func (c *textACPClient) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.failure != nil {
		return nil
	}
	if (c.showCommands || c.commandsSink != nil) && n.Update.AvailableCommandsUpdate != nil {
		return c.updateCommands(n.SessionId, n.Update.AvailableCommandsUpdate.AvailableCommands)
	}
	if c.deliver == nil || c.session == "" || n.SessionId != c.session {
		return nil
	}
	if c.expectedModel != "" {
		if n.Update.ToolCall != nil || n.Update.ToolCallUpdate != nil || n.Update.Plan != nil {
			c.failure = ai.ErrToolProtocol
			return c.failure
		}
		if change := n.Update.ConfigOptionUpdate; change != nil {
			option := selectOption(change.ConfigOptions, acp.SessionConfigOptionCategoryModel)
			if option == nil || string(option.CurrentValue) != c.expectedModel {
				c.failure = ai.ErrUnsupportedOption
				return c.failure
			}
		}
	}
	if chunk := n.Update.AgentMessageChunk; chunk != nil && chunk.Content.Text != nil {
		if chunk.Content.Text.Text != "" {
			c.textChunks++
		}
		c.failure = c.deliver(chunk.Content.Text.Text)
	} else if c.consent != nil {
		switch {
		case n.Update.Plan != nil:
			c.failure = c.consent.Publish(ai.NativeEvent{Kind: ai.NativePlan, Plan: publicPlan(n.Update.Plan.Entries)})
		case n.Update.Notice != nil:
			if notice := publicNotice(n.Update.Notice); notice != nil {
				c.failure = c.consent.Publish(ai.NativeEvent{Kind: ai.NativeNotice, Notice: notice})
			}
		default:
			c.failure = c.recordToolUpdate(n.Update)
		}
	}
	return c.failure
}

// errACPUnavailableCapability 表示当前 Web 客户端未声明所请求的主机能力。
var errACPUnavailableCapability = errors.New("该 ACP 客户端未启用此主机能力")

// ReadTextFile 拒绝通过 Go 客户端直接读取任意文件。
func (*textACPClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, errACPUnavailableCapability
}

// WriteTextFile 拒绝通过 Go 客户端写文件。
func (*textACPClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, errACPUnavailableCapability
}

// CreateTerminal 拒绝创建未授权的主机终端。
func (*textACPClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, errACPUnavailableCapability
}

// KillTerminal 拒绝控制未建立的终端。
func (*textACPClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, errACPUnavailableCapability
}

// TerminalOutput 拒绝读取未建立的终端。
func (*textACPClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, errACPUnavailableCapability
}

// ReleaseTerminal 拒绝释放未建立的终端。
func (*textACPClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, errACPUnavailableCapability
}

// WaitForTerminalExit 拒绝等待未建立的终端。
func (*textACPClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, errACPUnavailableCapability
}

// ResolveACPAdapter 检查固定品牌的适配器入口与显式配置，供发行服务判断是否需要安装。
// managed 是已发布的托管入口。没有匹配时 path 为空，不启动进程。
func ResolveACPAdapter(provider ai.Provider, managed string) (path, command string, explicitlyConfigured bool) {
	spec := builtinACP(provider)
	if spec.adapter == "" {
		return "", "", false
	}
	return spec.adapterPath(managed), spec.adapter, strings.TrimSpace(os.Getenv(spec.adapterEnv)) != ""
}

// ManagedACPModel 以固定品牌的适配器、解释器和已发布 CLI 构建模型策略。
// 参数仅来自本机发布目录，可选的适配器和 Node 路径为空时按正常本机发现流程解析。
//
//	model := adapter.ManagedACPModel(ai.ProviderCodex, adapterPath, nodePath, cliPath)
func ManagedACPModel(provider ai.Provider, adapter, node, managed string) ai.Model {
	spec := builtinACP(provider)
	if spec.adapter == "" {
		return nil
	}
	return spec.load(adapter, node, managed)
}
