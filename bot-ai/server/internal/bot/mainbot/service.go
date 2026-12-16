package mainbot

import (
	"context"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
)

// ModelResolver 返回已应用偏好的受限规划连接及同一次解析的身份和修订。
type ModelResolver func(context.Context, *ModelSelection) (aiprofile.Resolved, error)

// Service 管理主对话身份、历史和受限文本规划，执行与审批由编排服务管理。
type Service struct {
	// Memory 由宿主注入，仅限主对话的直接回答。
	Memory *memory.Service
	// repo 保存主对话和派发快照。
	repo Repository
	// library 校验用户可见的目标 Bot。
	library *catalog.Service
	// budget 与所有原生执行共享模型席位。
	budget *conversation.Budget
	// model 提供可选的受限文本连接。
	model ModelResolver
}

// New 初始化既有主会话配置和历史，任务生命周期交给工作台调度器。
//
// service, err := mainbot.New(ctx, repo, library, budget, resolveModel)
func New(ctx context.Context, repo Repository, library *catalog.Service, budget *conversation.Budget, model ModelResolver) (*Service, error) {
	if err := repo.initialize(ctx); err != nil {
		return nil, err
	}
	return &Service{repo: repo, library: library, budget: budget, model: model}, nil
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
