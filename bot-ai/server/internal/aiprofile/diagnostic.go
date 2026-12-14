package aiprofile

import (
	"context"
	"errors"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
)

// Check 读取已保存命名连接的实际可执行文件和环境，停用只限制正式会话。
func (s *Service) Check(ctx context.Context, id string, base func(ai.Provider) ai.Model) (adapter.DiagnosticView, error) {
	item, err := s.readProfile(ctx, id, "")
	if err != nil {
		return adapter.DiagnosticView{}, err
	}
	model, err := s.buildModel(item, base(item.Provider))
	if err != nil {
		status := adapter.DiagnosticCheckFailed
		if errors.Is(err, ai.ErrUnavailable) {
			status = adapter.DiagnosticMissing
		}
		return adapter.DiagnosticView{Status: status, CheckedAt: time.Now().UTC()}, nil
	}
	return adapter.Check(ctx, model), nil
}

// SavedModel 读取一条已保存连接自己的路径、接入方式和凭据。expected 为空时允许任意品牌，
// 否则严格匹配调用入口。停用仅限制正式会话，仍可诊断与管理账号。
func (s *Service) SavedModel(ctx context.Context, id string, expected ai.Provider, base func(ai.Provider) ai.Model) (ai.Model, error) {
	item, err := s.readProfile(ctx, id, expected)
	if err != nil {
		return nil, err
	}
	return s.buildModel(item, base(item.Provider))
}

// readProfile 读取诊断和账号调用使用的 CLI 快照，普通停用连接仍可读取。
func (s *Service) readProfile(ctx context.Context, id string, expected ai.Provider) (record, error) {
	stored, _, err := read(ctx, s.db)
	if err != nil {
		return record{}, err
	}
	for _, item := range stored.Records {
		if item.ID == id && (expected == "" || item.Provider == expected) {
			if item.Mode != ai.ModeACP {
				return record{}, errLegacyMode
			}
			return item, nil
		}
	}
	return record{}, ai.ErrUnavailable
}
