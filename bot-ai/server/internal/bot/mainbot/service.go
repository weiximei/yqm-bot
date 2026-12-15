package mainbot

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
)

// maxActive 限制主对话内同时运行或等待额度的计划。
const maxActive = 8

// ModelResolver 返回使用现有受限文本策略的规划连接。
type ModelResolver func(context.Context, *ModelSelection) (ai.Model, error)

// Service 受理主对话，复用 Bot 的模型额度、原生控制和结算。
type Service struct {
	// repo 保存主对话和派发快照。
	repo Repository
	// library 校验用户可见的目标 Bot。
	library *catalog.Service
	// chat 受理原 Bot 轮次及原生审批。
	chat *chat.ChatService
	// history 在用户明确要求时创建目标会话。
	history *history.Service
	// streams 和 budget 均与普通 Bot 和 Agent 共用。
	streams *conversation.TurnStreams
	budget  *conversation.Budget
	// model 提供可选的受限文本连接。
	model ModelResolver
	// mu 串行化请求受理、停止以及临近停止时的审批提交。
	mu sync.Mutex
	// active 只保存当前进程正在执行或排队等待的计划。
	active map[string]*activeTurn
}

// activeTurn 保存单个活动计划的取消入口及停止意图。
type activeTurn struct {
	// stop 通知本计划的上下文取消。
	stop context.CancelFunc
	// stopping 一旦设置就不再提交新的工具审批。
	stopping bool
}

// New 初始化内置身份和恢复状态。调用方应在关闭 SQLite 前关闭共享轮次流。
//
//	service, err := mainbot.New(ctx, repository, library, chat, history, streams, budget, resolveModel)
func New(ctx context.Context, repo Repository, library *catalog.Service, chat *chat.ChatService, history *history.Service, streams *conversation.TurnStreams, budget *conversation.Budget, model ModelResolver) (*Service, error) {
	if err := repo.initialize(ctx); err != nil {
		return nil, err
	}
	return &Service{repo: repo, library: library, chat: chat, history: history, streams: streams, budget: budget, model: model, active: make(map[string]*activeTurn)}, nil
}

// Profile 返回置顶项当前配置。
func (s *Service) Profile(ctx context.Context) (Profile, error) { return s.repo.profile(ctx) }

// Rename 保存显示名，不改变主会话身份和历史。
func (s *Service) Rename(ctx context.Context, name string, revision int) (Profile, error) {
	name = strings.TrimSpace(name)
	if name == "" || displaytext.Length(name) > 40 || revision < 1 || strings.ContainsAny(name, "\x00\r\n") {
		return Profile{}, ErrInput
	}
	if err := s.repo.rename(ctx, name, revision); err != nil {
		return Profile{}, err
	}
	return s.repo.profile(ctx)
}

// History 读取主会话一页。返回的非零游标可加载更早一页。
func (s *Service) History(ctx context.Context, before int64) ([]Turn, int64, error) {
	return s.repo.turns(ctx, before)
}

// Submit 独立受理用户请求，浏览器断开不停止真实任务。
func (s *Service) Submit(ctx context.Context, input Input) error {
	input.Text = strings.TrimSpace(input.Text)
	if !conversation.ValidID(input.ID) || input.Text == "" || displaytext.Length(input.Text) > 16000 ||
		(input.TargetID != "" && !conversation.ValidID(input.TargetID)) ||
		len(input.ConversationID) > 128 || (input.ConversationID != "" && input.TargetID == "") ||
		(input.NewConversation && (input.TargetID == "" || input.ConversationID != "")) {
		return ErrInput
	}
	if choice := input.Model; choice != nil && (!ai.ValidProvider(choice.Provider) ||
		(choice.ID != "" && !aiprofile.ValidConnectionID(choice.ID)) ||
		!ai.ValidModelID(ai.ModeACP, choice.Preferences.Model) || !ai.ValidEffort(choice.Preferences.Effort)) {
		return ErrInput
	}
	if input.TargetID != "" {
		target, err := s.library.Detail(ctx, input.TargetID)
		if err != nil {
			return err
		}
		if target.Kind != bot.KindAssistant {
			return ErrInput
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.active) >= maxActive {
		return conversation.ErrBusy
	}
	fresh, err := s.repo.accept(ctx, input)
	if err != nil || !fresh {
		return err
	}
	stopCtx, stop := context.WithCancel(context.Background())
	s.active[input.ID] = &activeTurn{stop: stop}
	key := conversation.StreamKey{Scope: conversation.StreamMainBot, Owner: profileID, ID: input.ID}
	_, err = s.streams.Start(key, func(parent context.Context, _ *conversation.TurnStream) error {
		run, cancel := context.WithCancel(parent)
		unregister := context.AfterFunc(stopCtx, cancel)
		defer func() {
			unregister()
			cancel()
			s.mu.Lock()
			delete(s.active, input.ID)
			s.mu.Unlock()
			stop()
		}()
		return s.run(run, input)
	})
	if err != nil {
		stop()
		delete(s.active, input.ID)
		save, cancel := context.WithTimeout(context.WithoutCancel(ctx), conversation.TurnSettlement)
		defer cancel()
		return errors.Join(err, s.repo.save(save, Turn{ID: input.ID, Phase: Failed, Reply: "服务暂时无法安排此任务，请重新发送。", model: input.Model}))
	}
	return nil
}

// Stop 通知执行者停止。最终状态在目标执行结算后保存。
func (s *Service) Stop(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := s.active[id]
	if active == nil {
		return conversation.ErrMissing
	}
	active.stopping = true
	active.stop()
	return nil
}

// run 将规划和下游轮次放到同一持久化主对话任务，退出时提交真实结果。
func (s *Service) run(ctx context.Context, input Input) (err error) {
	turn := Turn{ID: input.ID, Text: input.Text, Phase: Running, model: input.Model}
	defer func() {
		switch {
		case ctx.Err() != nil:
			turn.Phase, turn.Reply = Interrupted, "任务已停止，已取得的结果仍可查看。"
		case err != nil:
			turn.Phase = Failed
			if turn.Reply == "" {
				turn.Reply = "任务未完成，请检查目标对话及 AI 连接后重试。"
			}
		}
		save, cancel := context.WithTimeout(context.WithoutCancel(ctx), conversation.TurnSettlement)
		defer cancel()
		if failure := s.repo.save(save, turn); failure != nil {
			log.Printf("主 Bot 结算失败: %v", failure)
			err = errors.Join(err, failure)
		}
	}()
	if err = s.repo.save(ctx, turn); err != nil {
		return err
	}
	turn.Reply, turn.Steps, err = s.plan(ctx, input)
	if err != nil {
		if errors.Is(err, ai.ErrUnavailable) || errors.Is(err, ai.ErrRestrictedTools) {
			turn.Reply = "主 Bot 的对话连接暂不可用。请切换模型或检查 AI 设置，也可以在消息里指名派发。"
		} else if errors.Is(err, ai.ErrUnsupportedOption) {
			turn.Reply = "当前连接不支持所选模型或思考等级，请重新选择。"
		}
		return err
	}
	turn.Phase = Succeeded
	if len(turn.Steps) == 0 {
		return nil
	}
	turn.Phase = Running
	if err = s.repo.save(ctx, turn); err != nil {
		return err
	}
	for index := range turn.Steps {
		if err = s.runStep(ctx, &turn, index); err != nil {
			for next := index + 1; next < len(turn.Steps); next++ {
				turn.Steps[next].Phase = Interrupted
				turn.Steps[next].Note = "上一步未完成，尚未派发。"
			}
			if ctx.Err() == nil {
				turn.Reply = "部分任务未完成。请查看各步骤的状态和已经收回的结果。"
			}
			return err
		}
	}
	turn.Phase, turn.Reply = Succeeded, "任务已完成，结果和审批记录见下方。"
	return nil
}
