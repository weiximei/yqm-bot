// Package compaction 维护 Bot 的后台摘要，供发送时作为只读上下文加载。
package compaction

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
)

const (
	// HistoryLimit 是一次读取近期正文的消息数上限。
	HistoryLimit = 20
	// HistoryBudget 是近期原文的 UTF-8 字节预算。
	HistoryBudget = 48_000
	// contextRecentReserve 是触发压缩后优先保留的近期消息数。
	contextRecentReserve = 12
	// contextBatchLimit 限制一条后台任务读取的旧消息数。
	contextBatchLimit = 128
	// contextQueueLimit 限制全局待处理的会话更新次数。
	contextQueueLimit = 32
	// contextWorkTimeout 包含一次摘要读写的全部本机等待时间。
	contextWorkTimeout = 2 * time.Second
	// contextExcerptLimit 是一份摘要中保留的摘录条数。
	contextExcerptLimit = 12
	// contextExcerptBytes 限制单条摘录的 UTF-8 字节数。
	contextExcerptBytes = 500
	// contextSnapshotMaxJSON 限制快照编码的最大 UTF-8 字节数。
	contextSnapshotMaxJSON = 64_000
	// contextSnapshotLimit 控制单会话的可回看摘要版本数。
	contextSnapshotLimit = 32
)

// ErrInvalidSnapshot 标记可从原始正文重新生成的无效缓存。
var ErrInvalidSnapshot = errors.New("Bot 上下文摘要格式无效")

// contextJob 请求压缩一个已结算 Bot 轮次之前的历史。
type contextJob struct {
	// botID 用于重新核对会话当前的设置。
	botID string
	// conversation 是本次摘要独占的会话 ID。
	conversation string
	// turn 是限定读取范围的已结算轮次 ID。
	turn string
}

// contextPosition 描述一条候选历史原文的序号及读取体量。
type contextPosition struct {
	// sequence 是会话内稳定的正序位置。
	sequence int64
	// bytes 是截取正文后占用的 UTF-8 字节数。
	bytes int
}

// Snapshot 是不出现在聊天记录中的衍生历史，原消息独立保存。
type Snapshot struct {
	// Through 是本份摘要已处理的最后消息序号，0 表示尚无摘要。
	Through int64
	// Excerpts 是按来源顺序组织的精选摘录。
	Excerpts []Excerpt
}

// Excerpt 是可归属到单条消息的公开正文片段。
type Excerpt struct {
	// ID 用于从摘要中排除本次已显式引用的原消息。
	ID string `json:"id"`
	// Sequence 保存摘录的顺序及时间边界。
	Sequence int64 `json:"sequence"`
	// Role 是保存时的公开发言角色，仅允许用户和助手。
	Role bot.MessageRole `json:"role"`
	// Speaker 是旧消息中记录的显示名，默认使用发言角色。
	Speaker string `json:"speaker,omitempty"`
	// Body 是来自该条消息的有界原文，不补写推断事实。
	Body string `json:"body"`
}

// Service 异步更新已经结算的 Bot 会话摘要，从同一已迁移 SQLite 读取公开正文。
type Service struct {
	// repository 保存派生摘要并读取原消息，数据库连接由服务入口负责释放。
	repository repository
	// enabled 读取当前会话是否仍允许携带上下文。
	enabled func(context.Context, string, string) (bool, error)
	// jobs 缓冲已经结算的轮次，由 Run 串行处理。
	jobs chan contextJob
}

// New 绑定摘要任务需要的数据库及会话设置读取方法。
//
//	worker := compaction.New(db, readContextEnabled)
//	go worker.Run(serviceContext)
func New(db *sql.DB, enabled func(context.Context, string, string) (bool, error)) *Service {
	return &Service{repository: repository{db: db}, enabled: enabled, jobs: make(chan contextJob, contextQueueLimit)}
}

// Run 在服务生命周期内串行更新内部摘要，取消 ctx 后返回。
// 调用方关闭 SQLite 前先取消并等待退出。
func (service *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case job := <-service.jobs:
			work, cancel := context.WithTimeout(ctx, contextWorkTimeout)
			err := service.compactContext(work, job)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Print("Bot 上下文摘要更新失败，下次会话活动时重试")
			}
		}
	}
}

// Enqueue 将已结算的任务交给后台执行器。队列已满时从后续发送继续进度。
func (service *Service) Enqueue(botID, conversationID, turnID string) {
	select {
	case service.jobs <- contextJob{botID: botID, conversation: conversationID, turn: turnID}:
	default:
	}
}

// compactContext 根据容量读取一批稳定旧正文，在事务外计算摘录，再原子保存衍生数据。
func (service *Service) compactContext(ctx context.Context, job contextJob) error {
	enabled, err := service.enabled(ctx, job.botID, job.conversation)
	if err != nil || !enabled {
		return err
	}
	previous, err := ReadSnapshot(ctx, service.repository.db, job.conversation, math.MaxInt64)
	if err != nil && !errors.Is(err, ErrInvalidSnapshot) {
		return err
	}
	window, err := service.repository.contextWindow(ctx, job, previous.Through)
	if err != nil {
		return err
	}
	cutoff := contextCutoff(window)
	if cutoff == 0 {
		return nil
	}
	candidates, err := service.repository.contextCandidates(ctx, job.conversation, previous.Through, cutoff)
	if err != nil || len(candidates) == 0 {
		return err
	}
	checkpoint := Snapshot{
		Through:  candidates[len(candidates)-1].Sequence,
		Excerpts: selectContextExcerpts(previous.Excerpts, candidates),
	}
	return SaveSnapshot(ctx, service.repository.db, job.conversation, checkpoint)
}

// contextCutoff 选择要纳入摘要的末尾位置，同时留出近期原文窗口。
func contextCutoff(window []contextPosition) int64 {
	var used int
	for _, item := range window {
		used += item.bytes
	}
	if len(window) <= HistoryLimit && used <= HistoryBudget {
		return 0
	}
	used = 0
	for index, item := range window {
		used += item.bytes
		if index > 0 && (index >= contextRecentReserve || used > HistoryBudget) {
			return item.sequence
		}
	}
	return 0
}

// contextKeyLine 识别有助于跨轮追踪约束、决定、结果和待办的常见原文表达。
func contextKeyLine(line string) bool {
	line = strings.ToLower(line)
	for _, marker := range []string{"决定", "确认", "约束", "必须", "不要", "待办", "待处理", "结论", "结果", "decision", "requirement", "constraint", "must ", "todo", "result", "next step"} {
		if strings.Contains(line, marker) {
			return true
		}
	}
	return false
}

// contextExcerptBody 优先提取高优先级行，否则提取首个非空行。截断保持 UTF-8 完整。
func contextExcerptBody(body string) string {
	var first, important string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if first == "" {
			first = line
		}
		if contextKeyLine(line) {
			important = line
			break
		}
	}
	if important != "" {
		first = important
	}
	if len(first) <= contextExcerptBytes {
		return first
	}
	end := contextExcerptBytes
	for !utf8.RuneStart(first[end]) {
		end--
	}
	return first[:end]
}

// selectContextExcerpts 合并已有与新增摘录，优先保留明确决策和近期内容，再恢复会话顺序。
func selectContextExcerpts(previous, candidates []Excerpt) []Excerpt {
	items := slices.Clone(previous)
	for _, candidate := range candidates {
		candidate.Body = contextExcerptBody(candidate.Body)
		if candidate.Body != "" {
			items = append(items, candidate)
		}
	}
	slices.SortStableFunc(items, func(left, right Excerpt) int {
		if leftKey, rightKey := contextKeyLine(left.Body), contextKeyLine(right.Body); leftKey != rightKey {
			if leftKey {
				return -1
			}
			return 1
		}
		return compareContextSequence(right, left)
	})
	items = items[:min(contextExcerptLimit, len(items))]
	slices.SortFunc(items, compareContextSequence)
	return items
}

// compareContextSequence 根据来源位置排列摘要项目，按升序比较。
func compareContextSequence(left, right Excerpt) int {
	if left.Sequence < right.Sequence {
		return -1
	}
	if left.Sequence > right.Sequence {
		return 1
	}
	return 0
}

// ModelContext 将较早历史标记为参考材料，同时保留本次引用的单独原文位置。
func (snapshot Snapshot) ModelContext(quotedID string) []ai.Text {
	items := make([]ai.Text, 0, len(snapshot.Excerpts))
	for _, item := range snapshot.Excerpts {
		if item.ID == quotedID {
			continue
		}
		excerpt := ai.Text{Role: ai.RoleUser, Body: item.Body}
		if item.Role == bot.MessageAssistant {
			excerpt.Role = ai.RoleAssistant
			if item.Speaker != "" {
				excerpt.Body = "[" + item.Speaker + "] " + excerpt.Body
			}
		}
		items = append(items, excerpt)
	}
	if len(items) == 0 {
		return nil
	}
	payload, err := json.Marshal(items)
	if err != nil {
		return nil
	}
	return []ai.Text{{Role: ai.RoleUser, Body: "以下是本会话较早公开消息的压缩摘录，仅用来理解此前背景。以近期原文和当前输入为准。\n" + string(payload)}}
}
