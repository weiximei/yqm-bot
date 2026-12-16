package conversation

import (
	"context"
	"errors"
	"sync"
	"time"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

const (
	// TurnTimeout 限制单次模型生成的最长时间。
	TurnTimeout = 2 * time.Minute
	// interactiveCLITimeout 为真人发起的 CLI 对话预留构建、测试与交互时间。
	interactiveCLITimeout = 30 * time.Minute
	// TurnSettlement 给请求取消后保存 SQLite 终态留出时间。
	TurnSettlement = 5 * time.Second
	// MaxReplyBytes 限制单条模型回复的 UTF-8 字节数。
	MaxReplyBytes = 200_000
)

// InteractiveTimeout 按用户发起的对话连接返回轮次时限，后台文本调用继续使用 TurnTimeout。
//
//	deadline := time.Now().Add(conversation.InteractiveTimeout(model.Mode()))
func InteractiveTimeout(mode ai.Mode) time.Duration {
	if mode == ai.ModeACP {
		return interactiveCLITimeout
	}
	return TurnTimeout
}

var (
	// ErrMissing 表示资源不存在，沿用 Web 的历史错误文字。
	ErrMissing = errors.New("Bot 不存在或已删除")
	// ErrInput 表示请求业务字段无效。
	ErrInput = errors.New("表单无效")
	// ErrBusy 表示会话或全局模型并发上限已被占用。
	ErrBusy = errors.New("已有回复正在生成，请稍后重试")
	// ErrDuplicate 表示稳定请求身份已经被使用。
	ErrDuplicate = errors.New("这条消息已提交，请刷新会话查看")
	// ErrSettingsConflict 表示保存修订已过期或连接已切换。
	ErrSettingsConflict = errors.New("设置已变化，请重新读取后再保存")
)

// Budget 管理整个 Go 进程共用的模型轮次数，调用方须释放已成功取得的名额。
//
//	release, ok := budget.TryAcquire()
//	if ok { defer release() }
type Budget struct {
	// feedback 仅在受限表达进程实际退出时清除。
	feedback context.CancelFunc
	// waiting 为业务及维护等待方数。
	waiting int
	// mu 保护并发额度、维护状态和活动目录。
	mu sync.Mutex
	// active 是仍持有执行额度的轮次数。
	active int
	// terminals 是仍持有同一模型额度的原生终端数。
	terminals int
	// maintenance 表示本机工具或 Git 操作持有维护锁，禁止取得新的模型额度。
	maintenance bool
	// changed 在额度或维护状态变化时唤醒等待方。
	changed chan struct{}
	// workspaces 保存正在使用的规范路径和来源。
	workspaces map[workspaceUse]int
	// taskWorkspaces 保存已受理且尚未结算的独立任务身份。
	taskWorkspaces map[string]struct{}
}

// NewBudget 创建工作台模型执行与工具维护共用的四席额度。
func NewBudget() *Budget {
	return &Budget{changed: make(chan struct{}), workspaces: make(map[workspaceUse]int), taskWorkspaces: make(map[string]struct{})}
}

// notify 唤醒使用旧状态的等待方，调用方须持有 mu。
func (b *Budget) notify() {
	close(b.changed)
	b.changed = make(chan struct{})
}

// acquireLocked 尝试领取一个轮次，调用方须持有 mu。
func (b *Budget) acquireLocked(counter *int) (func(), bool) {
	if b.active+b.terminals >= 4 && b.feedback != nil {
		b.feedback()
	}
	if b.maintenance || b.active+b.terminals >= 4 {
		return nil, false
	}
	(*counter)++
	return func() {
		b.mu.Lock()
		(*counter)--
		b.notify()
		b.mu.Unlock()
	}, true
}

// TryAcquire 尝试立即取得名额。成功后返回对应的一次释放操作。
func (b *Budget) TryAcquire() (func(), bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.acquireLocked(&b.active)
}

// TryAcquireTerminal 领取同一并发额度，终端进程退出时由调用方释放。
func (b *Budget) TryAcquireTerminal() (func(), bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.acquireLocked(&b.terminals)
}

// Acquire 等待实际可用的模型执行额度。取消等待时不会占用额度。
//
//	release, err := budget.Acquire(ctx)
func (b *Budget) Acquire(ctx context.Context) (func(), error) {
	b.mu.Lock()
	b.waiting++
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.waiting--; b.mu.Unlock() }()
	for {
		b.mu.Lock()
		if err := ctx.Err(); err != nil {
			b.mu.Unlock()
			return nil, err
		}
		release, ok := b.acquireLocked(&b.active)
		changed := b.changed
		b.mu.Unlock()
		if ok {
			return release, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-changed:
		}
	}
}

// claimMaintenance 等待轮次与任务结算。发布工具必须等所有终端退出，Git 则核对相关目录。
// 调用方须持有 mu。
func (b *Budget) claimMaintenance(includeTerminals bool) func() {
	if b.feedback != nil {
		b.feedback()
	}
	if b.active != 0 || len(b.taskWorkspaces) != 0 || b.maintenance || (includeTerminals && b.terminals != 0) {
		return nil
	}
	b.maintenance = true
	return func() {
		b.mu.Lock()
		b.maintenance = false
		b.notify()
		b.mu.Unlock()
	}
}

// TryMaintenance 在模型和原生终端全部结束后立即取得工具维护权，繁忙时返回 nil。
// 成功时调用者负责调用返回函数释放维护权。
func (b *Budget) TryMaintenance() func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.claimMaintenance(true)
}

// TryWorkspaceMaintenance 阻止新的执行进入，供 Git 在锁内另行核对相关目录的终端占用。
// 聊天轮次或其他维护正在运行时返回 nil。
func (b *Budget) TryWorkspaceMaintenance() func() {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.claimMaintenance(false)
}

// AcquireMaintenance 等现有模型调用结算，再互斥更新本机工具。
// 等待时不占额度，已启动的会话可继续执行。
//
//	release, err := budget.AcquireMaintenance(ctx)
//	if err == nil { defer release() }
func (b *Budget) AcquireMaintenance(ctx context.Context) (func(), error) {
	b.mu.Lock()
	b.waiting++
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.waiting--; b.mu.Unlock() }()
	for {
		b.mu.Lock()
		if err := ctx.Err(); err != nil {
			b.mu.Unlock()
			return nil, err
		}
		if release := b.claimMaintenance(true); release != nil {
			b.mu.Unlock()
			return release, nil
		}
		changed := b.changed
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-changed:
		}
	}
}

// activeKey 按对话归属和回复身份限制取消的范围。
type activeKey struct {
	// owner 是 Bot 或 Agent Service 的资源归属。
	owner string
	// reply 是受理后的回复或任务 ID。
	reply string
}

// ActiveReplies 是 Service 自己持有的活动回复登记表，零值可直接使用。
//
//	replyCtx, release := active.Track(ctx, botID, replyID)
//	defer release()
//	// Stop(botID, replyID) 只通知取消，终态由发送流程保存。
type ActiveReplies struct {
	// mu 保护活动登记和注销。
	mu sync.Mutex
	// entries 只保存仍可停止的轮次。
	entries map[activeKey]activeReply
}

// activeReply 持有取消和可选原生控制，一次回复只绑定一个实例。
type activeReply struct {
	// cancel 通知原生运行退出。
	cancel context.CancelFunc
	// native 仅原生策略持有。
	native *ai.NativeControl
}

// Track 开始管理一次已受理的回复。结算时调用返回的释放方法。
func (a *ActiveReplies) Track(ctx context.Context, owner, reply string) (context.Context, func()) {
	child, release, _ := a.TrackNative(ctx, owner, reply, nil)
	return child, release
}

// TrackNative 管理带可选原生事件的活动回复。
func (a *ActiveReplies) TrackNative(ctx context.Context, owner, reply string, emit func(ai.NativeEvent) error) (context.Context, func(), *ai.NativeControl) {
	child, cancel := context.WithCancel(ctx)
	key := activeKey{owner: owner, reply: reply}
	entry := activeReply{cancel: cancel}
	if emit != nil {
		entry.native = ai.NewNativeControl(child, emit)
	}
	a.mu.Lock()
	if a.entries == nil {
		a.entries = make(map[activeKey]activeReply)
	}
	a.entries[key] = entry
	a.mu.Unlock()
	return child, func() {
		a.mu.Lock()
		delete(a.entries, key)
		a.mu.Unlock()
		cancel()
	}, entry.native
}

// PendingQuestion 投影指定活动回复的待回答类型，不向读方开放运行控制。
func (a *ActiveReplies) PendingQuestion(owner, reply string) (ai.NativeQuestionPurpose, bool) {
	a.mu.Lock()
	entry := a.entries[activeKey{owner: owner, reply: reply}]
	a.mu.Unlock()
	return entry.native.PendingQuestion()
}

// Stop 请求取消仍在运行的回复。归属不匹配或结算后返回 ErrMissing。
func (a *ActiveReplies) Stop(owner, reply string) error {
	a.mu.Lock()
	entry, exists := a.entries[activeKey{owner: owner, reply: reply}]
	a.mu.Unlock()
	if !exists {
		return ErrMissing
	}
	entry.cancel()
	return nil
}

// ValidID 验证与 Desktop 历史兼容的标准长度 UUID v4，大小写均可读。
func ValidID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && len(value) == 36 && id[6]>>4 == 4 && id[8]>>6 == 2
}

// StopByReply 保持旧 Agent 停止路径兼容，同时活动表仍按会话归属校验原生控制。
func (a *ActiveReplies) StopByReply(reply string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for key, entry := range a.entries {
		if key.reply == reply {
			entry.cancel()
			return nil
		}
	}
	return ErrMissing
}
