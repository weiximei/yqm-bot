package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation/visualization"
	"github.com/google/uuid"
)

// ErrNativeInactive 表示工具未准备、正在问答或本次原生轮次已经结束。
var ErrNativeInactive = errors.New("此原生轮次当前无法接收该操作")

// ErrNativeInput 表示用户输入与当前问答或追加契约不匹配。
var ErrNativeInput = errors.New("原生对话输入无效")

// ErrNativeUnconfirmed 表示工具没有确认动作，调用方不得自动重放。
var ErrNativeUnconfirmed = errors.New("工具未确认追加指令，原请求不会自动重发")

// ErrNativeResume 表示工具侧历史不能按保存的身份续接。
var ErrNativeResume = errors.New("工具侧会话无法确认续接，请新建对话")

// NativeModel 是具备原生交互与续接的模型策略。
type NativeModel interface {
	Model
	// StreamNative 在一个明确的工具会话内运行，成功后才返回可续接地址。
	StreamNative(context.Context, []Text, NativeRun, func(string) error) (string, error)
}

// NativeRun 是本轮已受理的原生会话配置。
type NativeRun struct {
	// Scope 绑定工作台会话、回复者和已保存配置，限制本地路径与历史。
	Scope string
	// Resume 是 Go 从同一工作台会话读出的可信工具身份，空串则创建。
	Resume string
	// ReplayContext 让群聊原生会话同步可能在其他工具产生的公开回复。
	ReplayContext bool
	// Directory 是本轮已登记的执行目录，空值使用适配器的隔离目录。
	Directory string
	// VerifiedDirectory 是已核验的真实目录，用于拒绝路径在受理后变化。
	VerifiedDirectory string
	// Images 是随当前输入发送的已校验原图。
	Images []ImageInput
	// Control 管理当前轮次用户输入，不来自浏览器初始化请求。
	Control *NativeControl
	// MCP 是适用于本轮连接和工作空间的已启用服务器。
	MCP []ChatMCP
	// RequiredMCP 是用户本轮明确选择的服务器标识，未选择时为空。
	RequiredMCP string
	// SkillFiles 是本轮已选择的完整平台 Skill 快照，未选择时为空。
	SkillFiles ChatSkillFiles
	// Visualizations 归档本次前台原生会话的可视化，后台任务留空。
	Visualizations *visualization.Store
}

// NativeScope 根据稳定的受理快照绑定本机工具历史。
//
//	scope := ai.NativeScope(sessionID, connectionID, connectionRevision)
func NativeScope(values ...any) string {
	data, _ := json.Marshal(values)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// nativeIDPattern 限定外部工具返回的会话标识长度及字符。
var nativeIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// ValidNativeID 限定可以存储并再次交给对应工具的原生会话标识。
func ValidNativeID(value string) bool { return nativeIDPattern.MatchString(value) }

// NativeEventKind 是原生卡片可展示的有限事件。
type NativeEventKind string

const (
	// NativeReady 表示工具接受追加指令。
	NativeReady NativeEventKind = "ready"
	// NativeQuestionOpened 表示当前轮次等待用户回答。
	NativeQuestionOpened NativeEventKind = "question"
	// NativeQuestionClosed 表示当前问答已结束。
	NativeQuestionClosed NativeEventKind = "questionClosed"
	// NativeSteered 表示该条追加指令已被工具确认。
	NativeSteered NativeEventKind = "steered"
	// NativeIssue 提供有界且公开的工具问题说明。
	NativeIssue NativeEventKind = "issue"
	// NativeExecution 交付可持久化的工具进度或一次性授权决定。
	NativeExecution NativeEventKind = "execution"
	// NativePromptStarted 表示 ACP 已完成会话和模型设置，开始提交任务。
	NativePromptStarted NativeEventKind = "promptStarted"
	// NativeCommands 替换当前 CLI 对话公布的命令及 Codex 原生 Skill。
	NativeCommands NativeEventKind = "commands"
	// NativePlan 替换当前轮次对用户公开的执行计划。
	NativePlan NativeEventKind = "plan"
	// NativeNotice 是 CLI 主动发给用户的即时提示。
	NativeNotice NativeEventKind = "notice"
)

// NativeSteering 标识工具何时接收追加的指令。
type NativeSteering string

const (
	// NativeSteerNow 表示当前运行轮次可接收追加。
	NativeSteerNow NativeSteering = "now"
	// NativeSteerNext 表示当前会话的下一轮排队提交。
	NativeSteerNext NativeSteering = "next"
)

// NativeOption 是工具提供的人机问答选项。
type NativeOption struct {
	// Label 是展示用短文案，答案在 Go 中按索引匹配。
	Label string `json:"label"`
	// Description 为选项说明，可为空。
	Description string `json:"description,omitempty"`
	// Permission 是授权选项的类型，普通问答省略。
	Permission NativePermissionChoice `json:"permission,omitempty"`
}

// NativePermissionChoice 区分本次决定和由 CLI 按其规则记住的决定。
type NativePermissionChoice string

const (
	// NativeAllowOnce 仅允许本次。
	NativeAllowOnce NativePermissionChoice = "allow_once"
	// NativeAllowAlways 将允许决定交给 CLI 记住。
	NativeAllowAlways NativePermissionChoice = "allow_always"
	// NativeRejectOnce 仅拒绝本次。
	NativeRejectOnce NativePermissionChoice = "reject_once"
	// NativeRejectAlways 将拒绝决定交给 CLI 记住。
	NativeRejectAlways NativePermissionChoice = "reject_always"
)

// NativeQuestionPurpose 区分普通提问、工具权限与外部网页授权。
type NativeQuestionPurpose string

const (
	// NativeQuestionPermission 是需要用户明确允许或拒绝的工具操作。
	NativeQuestionPermission NativeQuestionPurpose = "permission"
	// NativeQuestionURL 是需要用户确认后才能打开的外部授权网页。
	NativeQuestionURL NativeQuestionPurpose = "url"
)

// RequiresAuthorization 报告当前等待是否需要用户授权，工作台用它区分普通输入。
func (purpose NativeQuestionPurpose) RequiresAuthorization() bool {
	return purpose == NativeQuestionPermission || purpose == NativeQuestionURL
}

// NativeURLDecision 是用户针对当前授权网页的单次决定，沿用 ACP 的固定值。
type NativeURLDecision string

const (
	// NativeURLAccept 表示用户同意打开网页。
	NativeURLAccept NativeURLDecision = "accept"
	// NativeURLDecline 表示用户明确拒绝授权请求。
	NativeURLDecline NativeURLDecision = "decline"
	// NativeURLCancel 表示用户关闭本次询问。
	NativeURLCancel NativeURLDecision = "cancel"
)

// NativeQuestion 是当前原生工具等待的单个问题。
type NativeQuestion struct {
	// Purpose 为空时是普通问题，其他值标识对应的授权类型。
	Purpose NativeQuestionPurpose `json:"purpose,omitempty"`
	// Detail 是工具声明的路径等公开摘要，不参与执行。
	Detail string `json:"detail,omitempty"`
	// ID 是 Go 生成的一次性 UUID。
	ID string `json:"id"`
	// Title 是工具提供的标题。
	Title string `json:"title,omitempty"`
	// Prompt 是需要用户答复的提示。
	Prompt string `json:"prompt"`
	// Options 按工具给出的顺序排列。
	Options []NativeOption `json:"options"`
	// Multiple 允许选择多个选项。
	Multiple bool `json:"multiple"`
	// Other 允许输入自定义文字。
	Other bool `json:"other"`
	// Sensitive 让浏览器遮蔽输入，不向工作台历史或日志存储答复。
	Sensitive bool `json:"sensitive"`
	// Form 是适配器提供的普通多字段输入，与单选和授权问题互斥。
	Form *NativeForm `json:"form,omitempty"`
	// URL 是待确认的完整授权网址，仅随当前 URL 问题公布。
	URL string `json:"url,omitempty"`
}

// NativeAnswer 是一次与当前原生问题绑定的用户选择。
type NativeAnswer struct {
	// Selected 按原问题索引提供已选项。
	Selected []int `json:"selected,omitempty"`
	// Text 在允许自定义输入的题目中使用。
	Text string `json:"text,omitempty"`
	// Cancel 表示明确跳过当前问题。
	Cancel bool `json:"cancel,omitempty"`
	// Form 保存用户明确提交的原始字段值。空对象表示没有填写可选字段。
	Form map[string]json.RawMessage `json:"form,omitempty"`
	// URLDecision 只用于当前 URL 问题，空值表示使用其他回答方式。
	URLDecision NativeURLDecision `json:"urlDecision,omitempty"`
}

// NativeEvent 是公开的单次原生消息，不带内部会话身份。
type NativeEvent struct {
	// Kind 决定浏览器展示的控制状态。
	Kind NativeEventKind `json:"kind"`
	// Question 只在等待回答时提供。
	Question *NativeQuestion `json:"question,omitempty"`
	// Steering 表明追加的执行时机。
	Steering NativeSteering `json:"steering,omitempty"`
	// Text 是已确认的追加文本，或固定的错误说明。
	Text string `json:"text,omitempty"`
	// Execution 仅用于已经发生的公开执行记录。
	Execution *ExecutionRecord `json:"execution,omitempty"`
	// Commands 是 CLI 公布的命令列表，空列表清除菜单。
	Commands []NativeCommand `json:"commands,omitempty"`
	// Plan 是本轮公开计划的完整快照，空列表清除计划。
	Plan []NativePlanEntry `json:"plan,omitempty"`
	// Notice 在适配器主动公布提示时提供，只在当前轮次显示。
	Notice *NativeSessionNotice `json:"notice,omitempty"`
}

// NativeCommand 是 CLI 主动公布的原生命令，用户仍需提交输入框才能执行。
type NativeCommand struct {
	// Name 是不含开头斜杠的命令名，Codex 原生 Skill 保留 $ 前缀。
	Name string `json:"name"`
	// Description 是工具提供的命令说明，缺省为空。
	Description string `json:"description,omitempty"`
	// Hint 说明可填写的参数，缺省为空。
	Hint string `json:"hint,omitempty"`
}

// NativePlanEntry 是一项 CLI 公开的计划进度，状态使用工具执行的已有枚举。
type NativePlanEntry struct {
	// Text 是条目的公开说明。
	Text string `json:"text"`
	// State 为等待、执行中或已完成。
	State ExecutionState `json:"state"`
}

// NativeNoticeLevel 是即时提示的展示等级，由适配器声明。
type NativeNoticeLevel string

const (
	// NativeNoticeInfo 是普通信息。
	NativeNoticeInfo NativeNoticeLevel = "info"
	// NativeNoticeWarning 是需要留意的提醒。
	NativeNoticeWarning NativeNoticeLevel = "warning"
	// NativeNoticeError 是 CLI 报告的错误提示，不等同于轮次终态。
	NativeNoticeError NativeNoticeLevel = "error"
)

// NativeSessionNotice 是在当前回复附近展示的 CLI 公开通知。
type NativeSessionNotice struct {
	// Level 决定提示的视觉和读屏语义。
	Level NativeNoticeLevel `json:"level"`
	// Title 为可独立阅读的短标题。
	Title string `json:"title"`
	// Description 是可选的普通文字描述。
	Description string `json:"description,omitempty"`
}

// NativeInstruction 是已通过服务校验的单条追加指令。
type NativeInstruction struct {
	// Text 是用户明确提交的追加内容。
	Text string
	// result 通知对应 HTTP 请求工具是否确认。
	result chan error
}

// NativeControl 是一次回复的问答和追加入口。问答、终态和确认由适配器持有。
type NativeControl struct {
	// ctx 在回复取消或释放时终止所有待处理的动作。
	ctx context.Context
	// emit 在同一适配器调用链中交付有序原生事件。
	emit func(NativeEvent) error
	// mu 保护原生追加状态和一次性问答。
	mu sync.Mutex
	// steering 为空时禁止追加。
	steering NativeSteering
	// submitting 保证一次最多一条追加请求。
	submitting bool
	// confirmed 保存工具明确接收的追加，随正文一起结算。
	confirmed []string
	// instructions 是有界的独占追加传递通道。
	instructions chan *NativeInstruction
	// question 是当前可入队的问答，移除即拒绝重复。
	question *NativeQuestion
	// answers 是当前问答的有界接收通道。
	answers chan NativeAnswer
	// validateForm 与当前表单同时持有，问答结束时解除。
	validateForm func(map[string]json.RawMessage) bool
}

// NewNativeControl 绑定一条活动回复及其事件推送。
//
//	control := ai.NewNativeControl(ctx, emitNativeEvent)
func NewNativeControl(ctx context.Context, emit func(NativeEvent) error) *NativeControl {
	return &NativeControl{ctx: ctx, emit: emit, instructions: make(chan *NativeInstruction, 1)}
}

// Instructions 是工具运行时读取的串行追加动作。
func (control *NativeControl) Instructions() <-chan *NativeInstruction {
	if control == nil {
		return nil
	}
	return control.instructions
}

// Ready 在工具真正支持相应操作时发布能力。
func (control *NativeControl) Ready(mode NativeSteering) error {
	control.mu.Lock()
	control.steering = mode
	control.mu.Unlock()
	return control.emit(NativeEvent{Kind: NativeReady, Steering: mode})
}

// Steer 向本次运行提交追加并等待工具确认。
func (control *NativeControl) Steer(ctx context.Context, text string) error {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 8000 || strings.ContainsRune(text, 0) {
		return ErrNativeInput
	}
	item := &NativeInstruction{Text: text, result: make(chan error, 1)}
	control.mu.Lock()
	if control.ctx.Err() != nil || control.steering == "" || control.submitting || len(control.confirmed) >= 10 || control.answers != nil {
		control.mu.Unlock()
		return ErrNativeInactive
	}
	control.submitting = true
	control.instructions <- item
	control.mu.Unlock()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case err := <-item.result:
		return err
	case <-control.ctx.Done():
		return ErrNativeUnconfirmed
	case <-ctx.Done():
		return ErrNativeUnconfirmed
	case <-timer.C:
		return ErrNativeUnconfirmed
	}
}

// Confirm 只有工具确认本次追加时发布用户输入，结果与本次请求对应。
func (control *NativeControl) Confirm(item *NativeInstruction, result error) error {
	if item == nil {
		return ErrNativeInactive
	}
	control.mu.Lock()
	control.submitting = false
	if result == nil {
		control.confirmed = append(control.confirmed, item.Text)
	}
	control.mu.Unlock()
	item.result <- result
	if result != nil {
		return nil
	}
	return control.emit(NativeEvent{Kind: NativeSteered, Text: item.Text})
}

// Confirmed 返回可以随已结算回复保存的追加正文副本。
func (control *NativeControl) Confirmed() []string {
	if control == nil {
		return nil
	}
	control.mu.Lock()
	defer control.mu.Unlock()
	return slices.Clone(control.confirmed)
}

// Ask 发布受限问题，并等待当前轮次的唯一有效回答或取消。
func (control *NativeControl) Ask(ctx context.Context, question NativeQuestion) (NativeAnswer, error) {
	return control.ask(ctx, question, nil)
}

// ask 绑定本轮的唯一问答槽。类型和业务校验留在同一次回答中，失败可以重新填写。
func (control *NativeControl) ask(ctx context.Context, question NativeQuestion, validateForm func(map[string]json.RawMessage) bool) (NativeAnswer, error) {
	if strings.TrimSpace(question.Prompt) == "" || len(question.Prompt) > 4096 || len(question.Title) > 256 || len(question.Detail) > 2048 || len(question.Options) > 12 {
		return NativeAnswer{}, ErrNativeInput
	}
	for _, option := range question.Options {
		if option.Label == "" || len(option.Label) > 256 || len(option.Description) > 1024 {
			return NativeAnswer{}, ErrNativeInput
		}
	}
	question.ID = uuid.NewString()
	answers := make(chan NativeAnswer, 1)
	control.mu.Lock()
	if control.answers != nil {
		control.mu.Unlock()
		return NativeAnswer{}, ErrNativeInactive
	}
	control.question, control.answers, control.validateForm = &question, answers, validateForm
	control.mu.Unlock()
	defer func() {
		control.mu.Lock()
		control.question, control.answers, control.validateForm = nil, nil, nil
		control.mu.Unlock()
	}()
	if err := control.emit(NativeEvent{Kind: NativeQuestionOpened, Question: &question}); err != nil {
		return NativeAnswer{}, err
	}
	started := time.Now()
	var answer NativeAnswer
	var err error
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case <-control.ctx.Done():
		err = control.ctx.Err()
	case answer = <-answers:
	}
	if question.Purpose == NativeQuestionPermission && !question.Sensitive {
		event := permissionReceipt(question, answer, err, started)
		err = errors.Join(err, control.emit(NativeEvent{Kind: NativeExecution, Execution: &event}))
	}
	if err != nil {
		if control.ctx.Err() == nil {
			err = errors.Join(err, control.emit(NativeEvent{Kind: NativeQuestionClosed}))
		}
		return NativeAnswer{}, err
	}
	return answer, control.emit(NativeEvent{Kind: NativeQuestionClosed})
}

// PendingQuestion 返回仍可以回答的问题类别，不读取提示、选项或回答内容。
func (control *NativeControl) PendingQuestion() (NativeQuestionPurpose, bool) {
	if control == nil {
		return "", false
	}
	control.mu.Lock()
	defer control.mu.Unlock()
	if control.question == nil || control.ctx.Err() != nil {
		return "", false
	}
	return control.question.Purpose, true
}

// Answer 校验问题身份、可选值和取消语义，然后仅提交一次。
func (control *NativeControl) Answer(questionID string, answer NativeAnswer) error {
	control.mu.Lock()
	defer control.mu.Unlock()
	q := control.question
	if q == nil || q.ID != questionID || control.ctx.Err() != nil {
		return ErrNativeInactive
	}
	answer.Text = strings.TrimSpace(answer.Text)
	if !validNativeAnswer(*q, answer) {
		return ErrNativeInput
	}
	if !answer.Cancel && control.validateForm != nil && !control.validateForm(answer.Form) {
		return ErrNativeInput
	}
	control.question = nil
	control.answers <- answer
	return nil
}

// validNativeAnswer 校验与当前问题匹配的回答方式，过滤重复索引。
func validNativeAnswer(q NativeQuestion, answer NativeAnswer) bool {
	if q.Purpose == NativeQuestionURL {
		return len(answer.Selected) == 0 && answer.Text == "" && answer.Form == nil && !answer.Cancel &&
			(answer.URLDecision == NativeURLAccept || answer.URLDecision == NativeURLDecline || answer.URLDecision == NativeURLCancel)
	}
	if answer.URLDecision != "" {
		return false
	}
	if answer.Cancel {
		return len(answer.Selected) == 0 && answer.Text == "" && answer.Form == nil
	}
	if q.Form != nil {
		return len(answer.Selected) == 0 && answer.Text == "" && answer.Form != nil
	}
	if answer.Form != nil {
		return false
	}
	if len(answer.Selected) > len(q.Options) || (!q.Multiple && len(answer.Selected) > 1) ||
		(answer.Text != "" && !q.Other && len(q.Options) > 0) || len(answer.Text) > 4096 ||
		strings.ContainsRune(answer.Text, 0) || (len(answer.Selected) == 0 && answer.Text == "") {
		return false
	}
	seen := make(map[int]bool, len(answer.Selected))
	for _, index := range answer.Selected {
		if index < 0 || index >= len(q.Options) || seen[index] {
			return false
		}
		seen[index] = true
	}
	return true
}

// NativeAnswerValues 转换固定的选项标签和用户文本，不透露答复到工作台历史。
func NativeAnswerValues(question NativeQuestion, answer NativeAnswer) []string {
	values := make([]string, 0, len(answer.Selected)+1)
	for _, index := range answer.Selected {
		values = append(values, question.Options[index].Label)
	}
	if answer.Text != "" {
		values = append(values, answer.Text)
	}
	return values
}

// Publish 将适配器确认的执行事件交给当前轮次的事件消费者。
func (control *NativeControl) Publish(event NativeEvent) error { return control.emit(event) }
