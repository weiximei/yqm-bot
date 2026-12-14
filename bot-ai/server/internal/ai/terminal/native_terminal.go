// Package terminal 管理原生 CLI 的 PTY 宿主、受限缓冲和会话清理。
package terminal

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
	"github.com/google/uuid"
)

// terminalBridge 是运行在 Go 所拥有进程中的跨平台 PTY 入口。
//
//go:embed native_terminal_bridge.mjs
var terminalBridge string

// ErrTerminalRuntime 表示交互终端需要的受信任运行时尚未准备好。
var ErrTerminalRuntime = errors.New("终端依赖未准备完成，请检查网络后重试")

// TerminalRuntime 绑定同一次终端启动使用的 Node.js 与原生 PTY 模块。
type Runtime struct {
	// Node 是已解析的 Node.js 绝对路径。
	Node string
	// Module 是已校验的原生 PTY 模块绝对路径。
	Module string
}

// TerminalRuntimeProvider 为终端准备或复用本机可信的 Node.js 与 PTY 模块。
type RuntimeProvider interface {
	// PrepareTerminalRuntime 同步返回可用于本次启动的路径，取消时结束本次准备。
	PrepareTerminalRuntime(ctx context.Context) (Runtime, error)
}

// ErrTerminalBusy 表示已有终端或服务正在关闭。
var ErrTerminalBusy = errors.New("已有原生 CLI 终端正在运行")

// ErrTerminalMissing 表示连接与终端会话身份不匹配。
var ErrTerminalMissing = errors.New("原生 CLI 终端已结束")

// TerminalState 是 Go 确认的原生终端状态。
type State string

const (
	// TerminalStarting 已拥有会话，但宿主尚未确认启动。
	TerminalStarting State = "starting"
	// TerminalRunning 为已启动且可交互的真实工具。
	TerminalRunning State = "running"
	// TerminalExited 表示 PTY 已确认退出。
	TerminalExited State = "exited"
	// TerminalFailed 表示启动失败、缓冲跳过或终态无法确认。
	TerminalFailed State = "failed"
)

// TerminalAction 限定浏览器可用于原生进程的操作。
type Action string

const (
	// TerminalInput 是用户通过终端明确发送的按键。
	TerminalInput Action = "input"
	// TerminalResize 同步实际浏览器行列数。
	TerminalResize Action = "resize"
	// terminalStop 请求 PTY 退出。
	terminalStop Action = "stop"
)

// TerminalCommand 是终端输入事件或可视尺寸。
type Command struct {
	// Kind 决定本次操作的有限类型。
	Kind Action `json:"kind"`
	// Text 是本次键盘或粘贴输入。
	Text string `json:"text,omitempty"`
	// Cols 为终端实际列数，20 至 400。
	Cols int `json:"cols,omitempty"`
	// Rows 为终端实际行数，5 至 200。
	Rows int `json:"rows,omitempty"`
}

// View 提供有限的原生终端增量及独立的消息归档状态。
type View struct {
	// SessionID 标识拥有本次输出的独立 PTY 进程。
	SessionID string `json:"sessionId,omitempty"`
	// State 是真实进程状态。
	State State `json:"state"`
	// Cursor 是此次读到的 UTF-8 字节位置。
	Cursor int64 `json:"cursor"`
	// Reset 表示过期客户端需清屏再接受当前缓冲。
	Reset bool `json:"reset"`
	// Text 是终端公开输出，包括原生 ANSI 控制符。
	Text string `json:"text"`
	// ExitCode 仅在原生 PTY 证实退出时存在。
	ExitCode *int `json:"exitCode,omitempty"`
	// HistoryStatus 是结构化消息的归档进度，设置终端省略。
	HistoryStatus terminalhistory.HistoryStatus `json:"historyStatus,omitempty"`
	// HistoryRevision 在每次已确认的消息保存后递增，0 表示尚未创建 Agent 会话。
	HistoryRevision int `json:"historyRevision,omitempty"`
	// ActivityRevision 在工具报告的实时活动变化后递增，与历史归档修订独立。
	ActivityRevision int `json:"activityRevision,omitempty"`
}

// nativeTerminalCapacity 限制并行 PTY 数和此服务保留的最近终端缓冲数。
const (
	// nativeTerminalActiveLimit 是同时运行上限。
	nativeTerminalActiveLimit = 3
	// nativeTerminalRetainedLimit 是包括已退出记录在内的内存保留上限。
	nativeTerminalRetainedLimit = 12
)

// NativeTerminals 管理本机应用的原生终端。进程与终态按已保存连接和会话 UUID 隔离。
type Service struct {
	// runtime 提供首次启动所需的私有运行时与下载互斥。
	runtime RuntimeProvider
	// backend 读取每个新终端的本机配置；已启动的终端仍使用原宿主。
	backend func() Backend
	// mu 保护连接与当前进程的所属关系。
	mu sync.Mutex
	// jobs 按启动时间保留受限的进程与终态。
	jobs []*terminalJob
	// closed 指示 Go 服务已经进入关闭阶段。
	closed bool
}

// New 将终端会话绑定到同一服务的工具及运行时目录。
//
//	terminals := terminal.New(releases)
func New(runtime RuntimeProvider, backend ...func() Backend) *Service {
	preference := automaticBackend
	if len(backend) > 0 && backend[0] != nil {
		preference = backend[0]
	}
	return &Service{runtime: runtime, backend: preference}
}

// automaticBackend 为没有注入本机设置的调用方保留自动选择。
func automaticBackend() Backend { return BackendAuto }

// terminalJob 只引用本轮 PTY、副作用与实时输出。
type terminalJob struct {
	// agent 是 Agent 工作台可重新连接的终端身份；登录或设置用途为空。
	agent *AgentTerminal
	// connection 与 id 联合校验权限。
	connection, id string
	// historyID 是工作台归档的稳定身份，恢复会话时和进程 ID 不同。
	historyID string
	// workspace 是已绑定的项目目录，空串使用临时目录。
	workspace string
	// process 独占所选 PTY 宿主及其通信管道。
	process process.Process
	// directory 是仅本轮持有的临时工作目录。
	directory string
	// exitCode 是原生 PTY 返回的退出码。
	exitCode *int
	// mu 保护状态、输出及通知字段。
	mu sync.Mutex
	// commands 限制待写入的操作，单一写入者保持帧边界。
	commands chan terminalWrite
	// state 是最新确认的原生状态。
	state State
	// data 保留已提交到终端缓冲的最后 256 KiB。
	data string
	// cursor 为 data 结束对应的累计字节位置。
	cursor int64
	// historyStatus 与 historyRevision 由同一把锁保护，独立于屏幕输出游标。
	historyStatus   terminalhistory.HistoryStatus
	historyRevision int
	// activity 和 activityRevision 是由同一把锁保护的最近原生报告及其修订。
	activity         ProgramActivity
	activityRevision int
	// pid 是 PTY 宿主明确返回的本轮原生进程号。
	pid int
	// changed 用于唤醒已经等待新增量的用户。
	changed chan struct{}
	// finished 在原生管道和宿主均回收后关闭。
	finished chan struct{}
	// stop 串行化关闭、超时和用户取消。
	stop func()
}

// Launch 是适配器从受信的已保存连接解析出的原生工具命令。
type Launch struct {
	// Program 是已核对的本机可执行文件。
	Program string
	// Args 是固定授权或启动参数。
	Args []string
	// Environment 是该工具专用的进程环境。
	Environment []string
	// History 在 Agent 工作台明确打开终端时配置，登录和设置终端留空。
	History *terminalhistory.HistoryCapture
	// AdmitWorkspace 领取实际目录的执行占用，终端退出后由 PTY 归还。
	AdmitWorkspace WorkspaceAdmission
	// AdmitModel 领取原生交互终端的共用模型额度，进程退出后归还。
	AdmitModel func() (release func(), err error)
}

// WorkspaceAdmission 在准备有项目的终端前确认独占资格。
type WorkspaceAdmission func(directory string) (release func(), err error)

// Open 准备运行时、校验工作目录并启动经过调用方核对的结构化命令。
//
//	view, err := terminals.Open(ctx, connectionID, sessionID, workspace, launch)
func (terminals *Service) Open(ctx context.Context, connection, session, workspace string, launch Launch) (View, error) {
	id, err := uuid.Parse(session)
	if err != nil || id.String() != session {
		return View{}, ErrTerminalMissing
	}
	if workspace != "" {
		if actual, err := ai.WorkspacePath(workspace); err != nil || actual != workspace {
			return View{}, ai.ErrWorkspaceUnavailable
		}
	}
	terminals.mu.Lock()
	if view, found, err := terminals.reuseLaunch(connection, session, workspace, launch.History); found {
		terminals.mu.Unlock()
		return view, err
	}
	terminals.mu.Unlock()
	dir := workspace
	var temporary string
	if dir == "" {
		dir, err = os.MkdirTemp("", "yqm-native-terminal-")
		if err != nil {
			return View{}, err
		}
		temporary = dir
	}
	owned := false
	var releaseWorkspace, releaseModel func()
	// 两种占用都归属于进程，启动失败或重复受理时同步清理。
	release := func() {
		if releaseWorkspace != nil {
			releaseWorkspace()
		}
		if releaseModel != nil {
			releaseModel()
		}
	}
	defer func() {
		if !owned {
			release()
		}
		if !owned && temporary != "" {
			_ = os.RemoveAll(temporary)
		}
	}()
	if workspace != "" && launch.AdmitWorkspace != nil {
		releaseWorkspace, err = launch.AdmitWorkspace(workspace)
		if err != nil {
			return View{}, err
		}
	}
	prepared, source, historyStatus := terminalhistory.Prepare(ctx, terminalhistory.Launch{
		Args: launch.Args, Environment: launch.Environment, History: launch.History,
	}, dir, session)
	launch.Args, launch.Environment = prepared.Args, prepared.Environment
	if launch.History != nil && launch.History.Resume != nil && source == nil {
		return View{}, terminalhistory.ErrTerminalResumeUnavailable
	}
	defer func() {
		if !owned && source != nil {
			source.Close()
		}
	}()
	cmd, backend, err := terminals.command(ctx, launch)
	if err != nil {
		return View{}, err
	}
	terminals.mu.Lock()
	defer terminals.mu.Unlock()
	if view, found, err := terminals.reuseLaunch(connection, session, workspace, launch.History); found {
		return view, err
	}
	active, finished := 0, -1
	for index, job := range terminals.jobs {
		select {
		case <-job.finished:
			if finished == -1 {
				finished = index
			}
		default:
			active++
		}
	}
	if active >= nativeTerminalActiveLimit {
		return View{}, ErrTerminalBusy
	}
	if len(terminals.jobs) >= nativeTerminalRetainedLimit && finished >= 0 {
		terminals.jobs = slices.Delete(terminals.jobs, finished, finished+1)
	}
	if err := ctx.Err(); err != nil {
		return View{}, err
	}
	if workspace != "" {
		if actual, err := ai.WorkspacePath(dir); err != nil || actual != dir {
			return View{}, ai.ErrWorkspaceUnavailable
		}
	}
	if launch.AdmitModel != nil {
		releaseModel, err = launch.AdmitModel()
		if err != nil {
			return View{}, err
		}
	}
	cmd.Dir, cmd.Env = dir, launch.Environment
	process, err := process.Start(cmd)
	if err == nil && backend == BackendGo {
		// Windows 的 Job 绑定成功后才允许宿主启动真正的 CLI。
		if _, err = process.Input.Write([]byte{helperStart}); err != nil {
			process.Stop()
		}
	}
	if err != nil {
		return View{}, ai.ErrUnavailable
	}
	job := &terminalJob{connection: connection, id: session, workspace: workspace, directory: temporary, process: process,
		state: TerminalStarting, changed: make(chan struct{}), finished: make(chan struct{}), commands: make(chan terminalWrite, 16),
		historyStatus: historyStatus}
	if source != nil {
		job.historyID = source.ArchiveID()
	}
	if history := launch.History; history != nil {
		job.agent = &AgentTerminal{ID: session, ArchiveID: job.historyID, Connection: connection,
			Provider: history.Session.Provider, WorkspaceID: history.Session.WorkspaceID}
	}
	if historyStatus == terminalhistory.HistorySaved {
		job.historyRevision = 1
	}
	owned = true
	job.stop = sync.OnceFunc(job.end)
	terminals.jobs = append(terminals.jobs, job)
	log.Printf("原生终端 %s 使用 %s PTY", session, backend)
	go job.consume(source, release)
	go job.writeCommands()
	go job.limitLifetime()
	return job.snapshot(0), nil
}

// reuseLaunch 在持有服务锁时以进程身份去重，恢复时还保证同一归档只有一个活跃终端。
func (terminals *Service) reuseLaunch(connection, session, workspace string, history *terminalhistory.HistoryCapture) (View, bool, error) {
	if view, found, err := terminals.reuse(connection, session, workspace); found {
		return view, true, err
	}
	if history != nil && history.Resume != nil {
		if job := terminals.historyJob(history.Resume.ArchiveID); job != nil {
			if job.connection != connection || job.workspace != workspace {
				return View{}, true, ErrTerminalMissing
			}
			return job.snapshot(0), true, nil
		}
	}
	return View{}, false, nil
}

// ActiveHistory 返回当前归档的存活进程，使用原连接时可以直接重新连接。
func (terminals *Service) ActiveHistory(connection, archive string) string {
	terminals.mu.Lock()
	defer terminals.mu.Unlock()
	if job := terminals.historyJob(archive); job != nil && job.connection == connection {
		return job.id
	}
	return ""
}

// historyJob 在持有服务锁时定位尚未释放的归档宿主。
func (terminals *Service) historyJob(archive string) *terminalJob {
	for _, job := range terminals.jobs {
		if job.historyID != archive {
			continue
		}
		select {
		case <-job.finished:
		default:
			return job
		}
	}
	return nil
}

// reuse 在持有服务锁时返回已有会话或拒绝请求，避免重复打开前重新准备运行时。
func (terminals *Service) reuse(connection, session, workspace string) (View, bool, error) {
	if terminals.closed {
		return View{}, true, ErrTerminalBusy
	}
	for _, job := range terminals.jobs {
		if job.id == session {
			if job.connection != connection || job.workspace != workspace {
				return View{}, true, ErrTerminalMissing
			}
			return job.snapshot(0), true, nil
		}
	}
	return View{}, false, nil
}

// jobFor 确认当前会话与命名连接共同匹配。
func (terminals *Service) jobFor(connection, session string) (*terminalJob, error) {
	terminals.mu.Lock()
	defer terminals.mu.Unlock()
	for _, job := range terminals.jobs {
		if job.id == session && job.connection == connection {
			return job, nil
		}
	}
	return nil, ErrTerminalMissing
}

// Read 等待最多一秒获取当前位置之后的实时终端增量。
func (terminals *Service) Read(ctx context.Context, connection, session string, cursor int64) (View, error) {
	job, err := terminals.jobFor(connection, session)
	if err != nil {
		return View{}, err
	}
	job.mu.Lock()
	changed := job.changed
	wait := (job.state == TerminalRunning || job.state == TerminalStarting) && cursor == job.cursor
	job.mu.Unlock()
	if wait {
		select {
		case <-ctx.Done():
		case <-changed:
		case <-time.After(time.Second):
		}
	}
	return job.snapshot(cursor), nil
}

// Send 将已校验的窗口尺寸或用户按键写给当前 PTY。
func (terminals *Service) Send(ctx context.Context, connection, session string, input Command) error {
	job, err := terminals.jobFor(connection, session)
	if err != nil {
		return err
	}
	switch input.Kind {
	case TerminalInput:
		if len(input.Text) > 8192 || len(input.Text) == 0 {
			return ErrTerminalMissing
		}
	case TerminalResize:
		if input.Cols < 20 || input.Cols > 400 || input.Rows < 5 || input.Rows > 200 {
			return ErrTerminalMissing
		}
	default:
		return ErrTerminalMissing
	}
	job.mu.Lock()
	running := job.state == TerminalRunning
	job.mu.Unlock()
	if !running {
		return ErrTerminalMissing
	}
	return job.send(ctx, input)
}

// Stop 请求当前真实工具退出并返回最后的确认状态。
func (terminals *Service) Stop(connection, session string) (View, error) {
	job, err := terminals.jobFor(connection, session)
	if err != nil {
		return View{}, err
	}
	job.stop()
	job.mu.Lock()
	defer job.mu.Unlock()
	job.data = ""
	return View{State: job.state, Cursor: job.cursor, ExitCode: job.exitCode,
		HistoryStatus: job.historyStatus, HistoryRevision: job.historyRevision, ActivityRevision: job.activityRevision}, nil
}

// Close 在 Go 服务关闭时回收所属进程。
func (terminals *Service) Close() {
	terminals.mu.Lock()
	terminals.closed = true
	jobs := terminals.jobs
	terminals.jobs = nil
	terminals.mu.Unlock()
	var group sync.WaitGroup
	for _, job := range jobs {
		group.Go(job.stop)
	}
	group.Wait()
}

// terminalWrite 是有界队列中的一次输入，确认后才返回给 HTTP 调用方。
type terminalWrite struct {
	// context 可取消长时间滞留的同一个输入。
	context context.Context
	// input 是已校验的键盘、尺寸或停止事件。
	input Command
	// result 缓冲一次写入确认，浏览器离开后同样可以释放。
	result chan error
}

// writeCommands 串行执行单个终端的输入；Go 回收管道会打断尚未完成的写入。
func (job *terminalJob) writeCommands() {
	encoder := json.NewEncoder(job.process.Input)
	for {
		select {
		case <-job.finished:
			return
		case task := <-job.commands:
			err := task.context.Err()
			if err == nil {
				err = encoder.Encode(task.input)
			}
			task.result <- err
		}
	}
}

// send 在有界预算内提交并等待单次原生输入。
func (job *terminalJob) send(ctx context.Context, value Command) error {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	task := terminalWrite{context: ctx, input: value, result: make(chan error, 1)}
	select {
	case <-job.finished:
		return ErrTerminalMissing
	case job.commands <- task:
	default:
		return ErrTerminalBusy
	}
	select {
	case <-job.finished:
		return ErrTerminalMissing
	case <-ctx.Done():
		return ErrTerminalBusy
	case err := <-task.result:
		if err != nil {
			return ErrTerminalMissing
		}
		return nil
	}
}

// end 优先等待 PTY 真实退出，超时仅认定终态未确认并回收本机进程。
func (job *terminalJob) end() {
	go func() { _ = job.send(context.Background(), Command{Kind: terminalStop}) }()
	select {
	case <-job.finished:
	case <-time.After(2 * time.Second):
		job.mu.Lock()
		pid := job.pid
		job.mu.Unlock()
		forceTerminalChild(pid)
		_ = job.process.Input.Close()
		_ = job.process.Output.Close()
		<-job.finished
	}
}

// limitLifetime 释放离开网页或异常断开后没有回收的原生终端。
func (job *terminalJob) limitLifetime() {
	startup := time.NewTimer(8 * time.Second)
	defer startup.Stop()
	for {
		job.mu.Lock()
		state, changed := job.state, job.changed
		job.mu.Unlock()
		if state == TerminalRunning {
			break
		}
		select {
		case <-job.finished:
			return
		case <-startup.C:
			job.stop()
			return
		case <-changed:
		}
	}
	timer := time.NewTimer(15 * time.Minute)
	defer timer.Stop()
	select {
	case <-job.finished:
	case <-timer.C:
		job.stop()
	}
}

// snapshot 按连续字节位置读取增量，过期客户端收到重置标识。
func (job *terminalJob) snapshot(cursor int64) View {
	job.mu.Lock()
	defer job.mu.Unlock()
	start := job.cursor - int64(len(job.data))
	reset := cursor < start || cursor > job.cursor
	if reset {
		cursor = start
	}
	return View{SessionID: job.id, State: job.state, Cursor: job.cursor, Reset: reset, Text: job.data[cursor-start:], ExitCode: job.exitCode,
		HistoryStatus: job.historyStatus, HistoryRevision: job.historyRevision, ActivityRevision: job.activityRevision}
}

// consume 只接收有限桥接事件，最终释放进程、目录占用、模型额度和等待者。
func (job *terminalJob) consume(source *terminalhistory.Transcript, releaseAdmission func()) {
	defer close(job.finished)
	if releaseAdmission != nil {
		defer releaseAdmission()
	}
	var exited, historyDone chan struct{}
	var activityScanner programStatusScanner
	if source != nil {
		activityScanner.format = source.Format()
		exited, historyDone = make(chan struct{}), make(chan struct{})
		go job.collectHistory(source, exited, historyDone)
	}
	if job.directory != "" {
		defer os.RemoveAll(job.directory)
	}
	defer job.process.Stop()
	reader := bufio.NewScanner(job.process.Output)
	reader.Buffer(make([]byte, 8192), 256<<10)
	var exitCode *int
	for reader.Scan() {
		var event bridgeEvent
		if json.Unmarshal(reader.Bytes(), &event) != nil {
			break
		}
		if event.Kind == terminalEventExit {
			exitCode = event.Code
			break
		}
		activity := ProgramUnknown
		if activityScanner.format != "" && event.Kind == terminalEventOutput {
			var probe bool
			activity, probe = activityScanner.scan(event.Text)
			if probe {
				// 必须在将输出交给浏览器前应答，否则浏览器的设备属性回复会截断探测。
				_ = job.send(context.Background(), Command{Kind: TerminalInput, Text: programStatusReply})
			}
		}
		if event.Kind == terminalEventFailed || !job.apply(event.Kind, event.PID, event.Text, activity) {
			break
		}
	}
	// 清除 PID 后再等待归档刷盘，停止超时不会向已退出的进程组补发信号。
	job.mu.Lock()
	pid := job.pid
	job.pid = 0
	job.mu.Unlock()
	if exitCode == nil {
		forceTerminalChild(pid)
	}
	if exited != nil {
		close(exited)
		<-historyDone
	}
	job.mu.Lock()
	defer job.mu.Unlock()
	job.state = TerminalFailed
	if exitCode != nil {
		job.state = TerminalExited
		job.exitCode = exitCode
	}
	close(job.changed)
}

// terminalEvent 定义内置 PTY 桥的固定事件。
type terminalEvent string

const (
	// terminalEventReady 表示原生子进程存在。
	terminalEventReady terminalEvent = "ready"
	// terminalEventOutput 按输入顺序提供工具输出。
	terminalEventOutput terminalEvent = "output"
	// terminalEventExit 表示 PTY 确认退出。
	terminalEventExit terminalEvent = "exit"
	// terminalEventFailed 表示本机桥接失败。
	terminalEventFailed terminalEvent = "failed"
)

// apply 记录当前终端真实进程号与有界输出，并唤醒读者。
func (job *terminalJob) apply(kind terminalEvent, pid int, text string, activity ProgramActivity) bool {
	job.mu.Lock()
	defer job.mu.Unlock()
	switch kind {
	case terminalEventReady:
		if job.state != TerminalStarting || pid < 1 {
			return false
		}
		job.state, job.pid = TerminalRunning, pid
	case terminalEventOutput:
		if activity != ProgramUnknown && activity != job.activity {
			job.activity = activity
			job.activityRevision++
		}
		job.cursor += int64(len(text))
		preserved := job.data + text
		index := max(0, len(preserved)-(256<<10))
		for index < len(preserved) && !utf8.RuneStart(preserved[index]) {
			index++
		}
		job.data = strings.Clone(preserved[index:])
	default:
		return false
	}
	close(job.changed)
	job.changed = make(chan struct{})
	return true
}
