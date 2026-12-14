// Package comments 管理工作区 Git 审查批注、交接预览和原会话回执。
package comments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
	"github.com/google/uuid"
)

// Service 将批注、Git 差异和原执行会话绑定。写入与交接受理互斥，运行中的模型不持有互斥锁。
type Service struct {
	// repository 保存批注和交接预览，读取原会话受理后的持久回执。
	repository repository
	// projects 提供本机检出登记。
	projects *workspace.Service
	// git 是已核验 Git 调用的来源。
	git *gittool.Service
	// agents 提供本机活动终端身份。
	agents *agent.Service
	// mutations 串行化批注写入和受理，防止编辑与真实发送交错。
	mutations sync.Mutex
}

// New 复用本机工作台存储、Git 策略和 Agent 的终端登记。
//
//	notes := comments.New(db, projects, git, agents)
func New(db *sql.DB, projects *workspace.Service, git *gittool.Service, agents *agent.Service) *Service {
	return &Service{repository: repository{db: db}, projects: projects, git: git, agents: agents}
}

// List 读取工作区配对的当前和旧批注。目录清理后仍可读取已有记录。
func (s *Service) List(ctx context.Context, pair Pair, before int64) (Page, error) {
	if err := validatePair(pair); err != nil || before < 0 {
		return Page{Items: []Comment{}}, conversation.ErrInput
	}
	return s.repository.list(ctx, pair, before)
}

// HistoryTargets 返回保存过可见批注的目标身份，允许访问已清理目录的历史。
func (s *Service) HistoryTargets(ctx context.Context, sourceID string) ([]string, error) {
	if !conversation.ValidID(sourceID) {
		return nil, conversation.ErrInput
	}
	return s.repository.historyTargets(ctx, sourceID)
}

// snapshot 核验两份已登记目录并读取有界 Git 行定位。
func (s *Service) snapshot(ctx context.Context, pair Pair, expected Version) (gittool.Review, error) {
	if err := validatePair(pair); err != nil {
		return gittool.Review{}, err
	}
	source, err := s.projects.Find(ctx, pair.SourceID)
	if err != nil {
		return gittool.Review{}, err
	}
	target, err := s.projects.Find(ctx, pair.TargetID)
	if err != nil {
		return gittool.Review{}, err
	}
	for _, item := range []workspace.Workspace{source, target} {
		if err := workspace.ValidateTaskWorkspace(ctx, item); err != nil {
			return gittool.Review{}, err
		}
	}
	view, err := s.git.ReviewWorktree(ctx, source.Root, target.Root)
	if err != nil {
		return view, err
	}
	if view.BaseCommit == "" || expected != (Version{view.Key, view.Source.Commit, view.Target.Commit, view.BaseCommit}) {
		return view, gittool.ErrReviewChanged
	}
	return view, nil
}

// validatePair 拒绝无效登记身份和同检出的比较。
func validatePair(pair Pair) error {
	if !conversation.ValidID(pair.SourceID) || !conversation.ValidID(pair.TargetID) || pair.SourceID == pair.TargetID {
		return conversation.ErrInput
	}
	return nil
}

// Change 校验当前 Git 行后更新意见，删除和复核允许使用持久化历史。
func (s *Service) Change(ctx context.Context, pair Pair, input Change) (Comment, error) {
	s.mutations.Lock()
	defer s.mutations.Unlock()
	var item Comment
	if err := validatePair(pair); err != nil {
		return item, err
	}
	if !conversation.ValidID(input.ID) || input.Revision < 0 {
		return item, conversation.ErrInput
	}
	var snippet string
	if input.Action == Save {
		text := strings.TrimSpace(input.Text)
		if text == "" || len([]rune(text)) > 1000 || strings.ContainsFunc(text, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\t'
		}) {
			return item, fmt.Errorf("%w: 批注须包含 1 到 1000 个字符", conversation.ErrInput)
		}
		input.Text = text
		view, err := s.snapshot(ctx, pair, input.Version)
		if err != nil {
			return item, err
		}
		i := slices.IndexFunc(view.Lines, func(line gittool.ReviewLine) bool { return line.LineAnchor == input.Anchor })
		if i < 0 {
			return item, fmt.Errorf("%w: 请选择当前提交中的新增或删除行", conversation.ErrInput)
		}
		snippet = view.Lines[i].Snippet
	}
	err := s.repository.write(ctx, func(tx commentTransaction) error {
		if input.Action == Save && input.Revision == 0 {
			item = Comment{Reference: Reference{ID: input.ID, Revision: 1}, Version: input.Version, Anchor: input.Anchor, Snippet: snippet, Text: input.Text}
			return tx.insertComment(ctx, pair, item)
		}
		var err error
		item, err = tx.findComment(ctx, pair, input.ID)
		if err != nil {
			return err
		}
		if item.Revision != input.Revision {
			return conversation.ErrSettingsConflict
		}
		switch input.Action {
		case Save, Remove:
			if item.Receipt != nil || item.Resolved {
				return fmt.Errorf("%w: 此批注已经交接或解决", conversation.ErrBusy)
			}
			if input.Action == Save {
				if item.Version != input.Version || item.Anchor != input.Anchor {
					return gittool.ErrReviewChanged
				}
				item.Text = input.Text
			}
		case Resolve:
			item.Resolved = true
		case Reopen:
			item.Resolved = false
		default:
			return conversation.ErrInput
		}
		item.Revision++
		return tx.updateComment(ctx, pair, item, input.Action == Remove)
	})
	return item, err
}

// checkSelection 重读批注，防止预览后修改、解决、交接或跨任务发送。
func (s *Service) checkSelection(ctx context.Context, pair Pair, input PreviewInput) ([]Comment, error) {
	if len(input.Entries) < 1 || len(input.Entries) > 40 {
		return nil, fmt.Errorf("%w: 每批请选择 1 到 40 条批注", conversation.ErrInput)
	}
	result := make([]Comment, 0, len(input.Entries))
	seen := make(map[string]bool, len(input.Entries))
	for _, selected := range input.Entries {
		if !conversation.ValidID(selected.ID) || seen[selected.ID] {
			return nil, conversation.ErrInput
		}
		seen[selected.ID] = true
		item, err := s.repository.findComment(ctx, pair, selected.ID)
		if err != nil {
			return nil, err
		}
		if item.Revision != selected.Revision || item.Version != input.Version || item.Resolved || item.Receipt != nil {
			return nil, fmt.Errorf("%w: 选中的批注已变化，请重新选择", conversation.ErrSettingsConflict)
		}
		result = append(result, item)
	}
	return result, nil
}

// Preview 将用户选中的意见和收件人固定在可重试的批次中。
func (s *Service) Preview(ctx context.Context, pair Pair, input PreviewInput) (Batch, error) {
	identity, err := uuid.Parse(input.ID)
	if err != nil || identity.String() != input.ID || identity.Version() != 4 {
		return Batch{}, conversation.ErrInput
	}
	s.mutations.Lock()
	defer s.mutations.Unlock()
	existing, err := s.repository.findBatch(ctx, pair, input.ID)
	if err == nil {
		if existing.Version != input.Version || existing.Recipient != input.Recipient || !slices.Equal(existing.Entries, input.Entries) {
			return Batch{}, conversation.ErrSettingsConflict
		}
		return existing, nil
	}
	if !errors.Is(err, conversation.ErrMissing) {
		return Batch{}, err
	}
	view, err := s.snapshot(ctx, pair, input.Version)
	if err != nil {
		return Batch{}, err
	}
	batch := Batch{PreviewInput: input, Branch: view.Source.Branch}
	if err := s.resolveRecipient(ctx, pair, &batch); err != nil {
		return Batch{}, err
	}
	items, err := s.checkSelection(ctx, pair, input)
	if err != nil {
		return Batch{}, err
	}
	batch.Text = formatBatch(batch, items)
	if displaytext.Length(batch.Text) > 20_000 {
		return Batch{}, fmt.Errorf("%w: 预览正文过长，请分成较小批次", conversation.ErrInput)
	}
	return batch, s.repository.insertBatch(ctx, pair, batch)
}

// formatBatch 按原路径、侧和行号输出可复制的纯文本。
func formatBatch(batch Batch, items []Comment) string {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].Anchor, items[j].Anchor
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Side != b.Side {
			return a.Side == gittool.ReviewBefore
		}
		return a.Line < b.Line
	})
	var result strings.Builder
	fmt.Fprintf(&result, "Git 审查批注 · %s · %.12s\n", batch.Branch, batch.Version.SourceCommit)
	for _, item := range items {
		side := "修改后"
		if item.Anchor.Side == gittool.ReviewBefore {
			side = "修改前"
		}
		fmt.Fprintf(&result, "\n%s · %s第 %d 行\n  %s\n%s\n", printableField(item.Anchor.Path), side, item.Anchor.Line, printableField(item.Snippet), item.Text)
	}
	return strings.TrimSpace(result.String())
}

// printableField 转义 Git 元数据中的控制字符，保留原始快照并保证交接文本安全可读。
func printableField(value string) string {
	if !strings.ContainsFunc(value, unicode.IsControl) {
		return value
	}
	quoted := strconv.QuoteToGraphic(value)
	return quoted[1 : len(quoted)-1]
}

// Dispatch 验证同一批次及其接收人，在原轮次受理后返回持久回执。start 须等待受理或错误。
func (s *Service) Dispatch(ctx context.Context, pair Pair, id string, start func(Batch) error) (Receipt, error) {
	s.mutations.Lock()
	defer s.mutations.Unlock()
	batch, err := s.repository.findBatch(ctx, pair, id)
	if err != nil {
		return Receipt{}, err
	}
	receipt := Receipt{BatchID: id, Recipient: batch.Recipient}
	if batch.Recipient.Kind != Agent && batch.Recipient.Kind != Bot {
		return Receipt{}, conversation.ErrInput
	}
	if exists, err := s.repository.accepted(ctx, batch); exists || err != nil {
		return receipt, err
	}
	if _, err := s.snapshot(ctx, pair, batch.Version); err != nil {
		return Receipt{}, err
	}
	original := batch.MemberID
	if err := s.resolveRecipient(ctx, pair, &batch); err != nil {
		return Receipt{}, err
	}
	if original != batch.MemberID {
		return Receipt{}, conversation.ErrSettingsConflict
	}
	if _, err := s.checkSelection(ctx, pair, batch.PreviewInput); err != nil {
		return Receipt{}, err
	}
	if err := start(batch); err != nil {
		return Receipt{}, err
	}
	exists, err := s.repository.accepted(ctx, batch)
	if err == nil && !exists {
		err = conversation.ErrBusy
	}
	return receipt, err
}

// resolveRecipient 按来源策略核验会话、已有回复或原终端归档，客户端名称不参与决策。
func (s *Service) resolveRecipient(ctx context.Context, pair Pair, batch *Batch) error {
	target := batch.Recipient
	switch target.Kind {
	case Clipboard:
		batch.Name = "剪贴板"
		return nil
	case Agent:
		name, err := s.repository.agentRecipient(ctx, pair.SourceID, target.ID)
		batch.Name = name
		return err
	case Bot:
		reply, err := s.repository.botRecipient(ctx, pair.SourceID, target)
		if err != nil {
			return err
		}
		batch.Name = reply.name
		if reply.owner == bot.KindGroup {
			allowed, err := s.repository.groupHasMember(ctx, target.ID, reply.member)
			if err != nil {
				return err
			}
			if !allowed || reply.memberName == "" {
				return errRecipientUnavailable
			}
			batch.GroupName, batch.MemberID, batch.Name = batch.Name, reply.member, reply.memberName
		} else if reply.owner != bot.KindAssistant || reply.member != target.ID {
			return errRecipientUnavailable
		}
		return nil
	case Terminal:
		if s.agents != nil {
			for _, terminal := range s.agents.ActiveTerminals() {
				if terminal.ID == target.ID && terminal.ArchiveID == target.ArchiveID &&
					terminal.WorkspaceID == pair.SourceID && terminal.Connection == target.Connection {
					batch.Name = string(terminal.Provider)
					return nil
				}
			}
		}
		name, err := s.repository.terminalRecipient(ctx, pair.SourceID, target)
		batch.Name = name
		return err
	default:
		return ai.ErrNativeInput
	}
}
