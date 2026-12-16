package testingworkbench

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
)

// recordingBrowser 是浏览器适配器扩展，固定协议的秘密不经过领域快照。
type recordingBrowser interface {
	Record(context.Context, RecordingSpec, <-chan RecordingControl, func(RecordingUpdate)) error
	Probe(context.Context, string, Environment) (StepResult, error)
}

// recordingSession 保留浏览器现场与有界控制。视图由 Service.mu 保护，命令串行执行。
type recordingSession struct {
	view     RecordingSnapshot     // 即时会话的最近状态。
	spec     RecordingSpec         // 会话建立时冻结的环境和范围。
	goal     string                // 草稿使用的已确认任务预期，可空。
	commands chan RecordingControl // 私有命令通道，单次发送不保留秘密。
	acks     chan string           // 适配器处理完成的命令 ID。
	done     chan struct{}         // 浏览器驱动完全回收后关闭。
	stop     context.CancelFunc    // 主动停止或服务退出。
	control  sync.Mutex            // 同一次只接受一个控制或持久化操作。
}

// StartRecording 为已登记的 Web 环境启动独立可交互浏览器。请求返回后继续运行。
// POST /api/v1/testing/recordings 使用项目、环境和 record 或 locator 模式。
func (s *Service) StartRecording(ctx context.Context, request RecordingRequest) (RecordingSnapshot, error) {
	driver, ok := s.browserRunner().(recordingBrowser)
	if !ok {
		return RecordingSnapshot{}, invalid("本机执行器不支持浏览器录制")
	}
	if request.Mode != RecordCase && request.Mode != RecordLocator {
		return RecordingSnapshot{}, invalid("未知浏览器录制模式")
	}
	var project Project
	if err := s.repo.get(ctx, projectDoc, request.ProjectID, &project); err != nil {
		return RecordingSnapshot{}, err
	}
	if project.Kind != ProjectExternal && project.Kind != ProjectManaged && project.Kind != "" {
		return RecordingSnapshot{}, invalid("请选择已登记的 Web 项目")
	}
	env, err := environment(project, request.EnvironmentID)
	if err != nil {
		return RecordingSnapshot{}, err
	}
	if request.Viewport == "" {
		request.Viewport = env.Viewport
	}
	if request.Viewport == "" {
		request.Viewport = Desktop
	}
	if request.Viewport != Desktop && request.Viewport != Mobile {
		return RecordingSnapshot{}, invalid("请选择桌面或手机视口")
	}
	var goal string
	if request.TaskID != "" || request.RuleID != "" {
		var task DevelopmentTask
		if err := s.repo.get(ctx, taskDoc, request.TaskID, &task); err != nil {
			return RecordingSnapshot{}, err
		}
		if task.ProjectID != project.ID || task.EnvironmentID != env.ID || request.Mode != RecordCase {
			return RecordingSnapshot{}, ErrMissing
		}
		if request.RuleID != "" {
			i := slices.IndexFunc(task.Requirements, func(rule Requirement) bool {
				return rule.ID == request.RuleID && !rule.Superseded && rule.Expected != ""
			})
			if i == -1 {
				return RecordingSnapshot{}, invalid("请先确认任务规则")
			}
			goal = task.Requirements[i].Expected
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lifetime.Err() != nil {
		return RecordingSnapshot{}, s.lifetime.Err()
	}
	for id, prior := range s.recordings {
		select {
		case <-prior.done:
			if len(s.recordings) >= 12 {
				delete(s.recordings, id)
			}
		default:
			if prior.spec.ProjectID == request.ProjectID && prior.spec.EnvironmentID == request.EnvironmentID {
				return RecordingSnapshot{}, invalid("此环境已有浏览器录制，请先结束")
			}
		}
	}
	if len(s.recordings) >= 12 || s.activeRecordings() >= 2 {
		return RecordingSnapshot{}, invalid("正在使用的录制浏览器过多，请先结束其他会话")
	}
	view := RecordingSnapshot{ID: newID(), State: RecordOpening, ProjectID: project.ID, EnvironmentID: env.ID, Viewport: request.Viewport, Steps: []Step{}, Targets: []RecordingTarget{}}
	lifetime, stop := context.WithTimeout(s.lifetime, 20*time.Minute)
	session := &recordingSession{view: view, spec: RecordingSpec{RecordingRequest: request, Environment: env}, goal: goal, commands: make(chan RecordingControl), acks: make(chan string, 1), done: make(chan struct{}), stop: stop}
	s.recordings[view.ID] = session
	s.workers.Go(func() { s.runRecording(lifetime, driver, session) })
	return view, nil
}

// activeRecordings 计数尚未退出的浏览器，调用者持有工作台锁。
func (s *Service) activeRecordings() int {
	count := 0
	for _, session := range s.recordings {
		select {
		case <-session.done:
		default:
			count++
		}
	}
	return count
}

// RecordingLink 公开可重新连接的录制会话身份和原请求范围。
type RecordingLink struct {
	// ID 标识当前真实录制浏览器。
	ID string `json:"id"`
	// RecordingRequest 保留工作台选择的项目、环境和录制用途。
	RecordingRequest
}

// ActiveRecordingLinks 返回仍在工作的录制会话。不提供屏幕、登录状态和输入记录。
func (s *Service) ActiveRecordingLinks(project string) []RecordingLink {
	s.mu.Lock()
	defer s.mu.Unlock()
	links := make([]RecordingLink, 0, 2)
	for id, session := range s.recordings {
		select {
		case <-session.done:
			continue
		default:
		}
		if session.spec.ProjectID == project && session.view.State != RecordComplete && session.view.State != RecordFailed {
			links = append(links, RecordingLink{ID: id, RecordingRequest: session.spec.RecordingRequest})
		}
	}
	return links
}

// runRecording 转发浏览器快照并在退出后结算。控制和秘密仅在进程间流转。
func (s *Service) runRecording(ctx context.Context, driver recordingBrowser, session *recordingSession) {
	defer close(session.done)
	defer session.stop()
	err := driver.Record(ctx, session.spec, session.commands, func(update RecordingUpdate) {
		s.mu.Lock()
		update.ID, update.ProjectID, update.EnvironmentID, update.Viewport = session.view.ID, session.view.ProjectID, session.view.EnvironmentID, session.view.Viewport
		if update.Frame != nil {
			update.Frame.Captured = time.Now().UTC()
		}
		session.view = update.RecordingSnapshot
		s.mu.Unlock()
		if update.Reply != "" {
			select {
			case session.acks <- update.Reply:
			case <-ctx.Done():
			}
		}
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	session.view.Frame = nil
	if session.view.State != RecordComplete {
		session.view.State = RecordFailed
		if errors.Is(err, context.DeadlineExceeded) {
			session.view.Error = "浏览器会话已超时，请重新打开"
		} else if session.view.Error == "" {
			session.view.Error = "无法打开或继续浏览器，请检查测试地址后重试"
		}
	}
}

// Recording 返回实时状态。after 已显示该帧时省略图像。
func (s *Service) Recording(id string, after uint64) (RecordingSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.recordings[id]
	if session == nil {
		return RecordingSnapshot{}, ErrMissing
	}
	view := session.view
	if view.Frame != nil && view.Frame.Number <= after {
		view.Frame = nil
	}
	return view, nil
}

// ControlRecording 执行用户的单次浏览器操作，结束录制时保存同项目普通用例草稿。
func (s *Service) ControlRecording(ctx context.Context, id string, command RecordingControl) (RecordingSnapshot, error) {
	s.mu.Lock()
	session := s.recordings[id]
	s.mu.Unlock()
	if session == nil {
		return RecordingSnapshot{}, ErrMissing
	}
	if err := validateRecordingControl(command); err != nil {
		return RecordingSnapshot{}, err
	}
	session.control.Lock()
	defer session.control.Unlock()
	view, err := s.Recording(id, 0)
	if err != nil {
		return view, err
	}
	if view.State != RecordComplete {
		if view.State == RecordOpening || view.State == RecordFailed {
			return view, ErrConflict
		}
		command.ID = newID()
		select {
		case session.commands <- command:
		case <-ctx.Done():
			return view, ctx.Err()
		case <-session.done:
			return view, ErrConflict
		}
		// 命令一旦投递，等待同一回执或浏览器退出，HTTP 取消不会放行并发命令。
		select {
		case <-session.acks:
		case <-session.done:
		}
		view, err = s.Recording(id, 0)
		if err != nil {
			return view, err
		}
	}
	if command.Action != RecordFinish || session.spec.Mode != RecordCase || view.State != RecordComplete || view.Asset != nil {
		return view, nil
	}
	draft := Asset{Kind: Case, Draft: Definition{Name: "浏览器录制用例", Goal: session.goal, Steps: view.Steps}}
	persist, stop := context.WithTimeout(s.lifetime, 5*time.Second)
	defer stop()
	saved, err := s.SaveAsset(persist, view.ProjectID, draft, false)
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	session.view.Asset = &saved
	view = session.view
	s.mu.Unlock()
	return view, nil
}

// StopRecording 回收页面与未完成的录制，不删除已经保存的用例。
func (s *Service) StopRecording(ctx context.Context, id string) error {
	s.mu.Lock()
	session := s.recordings[id]
	s.mu.Unlock()
	if session == nil {
		return ErrMissing
	}
	session.stop()
	select {
	case <-session.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// validateRecordingControl 拒绝未知动作、过大输入和未确认的空文本断言。
func validateRecordingControl(command RecordingControl) error {
	if len(command.Text) > 2000 {
		return invalid("现场输入过长")
	}
	switch command.Action {
	case RecordNavigate:
		if !validBrowserPath(command.Text) {
			return invalid("只能打开已配置环境的站内路径")
		}
	case RecordClick, RecordPick:
		if command.X < 0 || command.X >= 1440 || command.Y < 0 || command.Y >= 900 {
			return invalid("请点选浏览器视口内的目标")
		}
	case RecordScroll:
		if command.Delta < -1200 || command.Delta > 1200 {
			return invalid("滚动距离超出当前视口")
		}
	case RecordInspect, RecordAssert:
		if command.Step == nil || strings.TrimSpace(command.Step.Target) == "" {
			return invalid("请先选择定位目标")
		}
		if err := validateStep(*command.Step, true); err != nil {
			return err
		}
		if command.Action == RecordAssert && (command.Step.Action != Visible && command.Step.Action != TextEquals || !verifiesRule(*command.Step)) {
			return invalid("请确认文本或可见性预期")
		}
	case RecordScan, RecordInput, RecordPause, RecordResume, RecordCredential, RecordConfirmLogin, RecordFinish:
	default:
		return invalid("未知浏览器控制")
	}
	return nil
}
