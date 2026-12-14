package profile

import (
	"context"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
)

// localProfileID 是单用户本机资料的唯一记录。
const localProfileID = "local"

// PersonalProfile 是本机工作台显示资料，不承载远程账号、会话凭据或认证。
type PersonalProfile struct {
	// Name 是可选的本机显示名，默认空。
	Name string `json:"name"`
	// Version 是修改资料时使用的版本，默认 0。
	Version int64 `json:"version"`
}

// PersonalProfile 读取当前本机资料，未编辑时返回默认值。
//
//	current, err := service.PersonalProfile(ctx)
func (service *Service) PersonalProfile(ctx context.Context) (PersonalProfile, error) {
	return service.repository.personalProfile(ctx)
}

// SavePersonalProfile 原子更新资料，仅影响当前本机。
//
//	saved, err := service.SavePersonalProfile(ctx, draft)
func (service *Service) SavePersonalProfile(ctx context.Context, value PersonalProfile) (PersonalProfile, error) {
	value.Name = strings.TrimSpace(value.Name)
	if displaytext.Length(value.Name) > 40 || strings.ContainsAny(value.Name, "\x00\r\n") || value.Version < 0 {
		return PersonalProfile{}, conversation.ErrInput
	}
	return service.repository.savePersonalProfile(ctx, value)
}
