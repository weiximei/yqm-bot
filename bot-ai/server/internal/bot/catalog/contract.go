package catalog

import (
	"errors"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// FilterAll 是用于列表查询的不限条件。
const FilterAll = "all"

const (
	// MaxNewBots 是正常创建时的可见记录上限。
	MaxNewBots = 100
	// MaxCatalogBots 容纳各自已有完整目录的 Web 和 Desktop 合并视图。
	MaxCatalogBots = 2 * MaxNewBots
)

// ErrConflict 表示表单版本已过期。
var ErrConflict = errors.New("Bot 配置已更新，请重新打开编辑")

// Form 是创建和更新时的配置副本。
type Form struct {
	// TemplateSkillID 只允许创建独立助手时绑定随程序发布的技能，不携带工具权限。
	TemplateSkillID string `json:"templateSkillId,omitempty"`
	// Kind 创建后的归属类型。
	Kind bot.Kind `json:"kind"`
	// Name 面向用户的名称，最多 40 个 UTF-16 单元。
	Name string `json:"name"`
	// Purpose 可选的用途说明。
	Purpose string `json:"purpose"`
	// Instructions 独立助手的指令文本。
	Instructions string `json:"instructions"`
	// Avatar 头像素材标识。
	Avatar bot.Avatar `json:"avatar"`
	// Provider 选择的工具类型。
	Provider bot.Provider `json:"provider"`
	// ConnectionID 是命名连接 UUID，空字符串沿用原品牌连接。
	ConnectionID string `json:"connectionId,omitempty"`
	// Directory 目录文本，服务端仅保存。
	Directory string `json:"directory"`
	// Members 群内有序的独立助手 ID。
	Members []string `json:"members"`
	// Version 编辑时表单打开的配置版本；新建时忽略。
	Version int `json:"version"`
}

// Item 是安全的列表投影，详细指令和目录单独读取。
type Item struct {
	// ID 是稳定记录标识。
	ID string `json:"id"`
	// Kind 是 Bot 类型。
	Kind bot.Kind `json:"kind"`
	// Name 是显示名称。
	Name string `json:"name"`
	// Purpose 是列表的用途摘要。
	Purpose string `json:"purpose"`
	// Avatar 是头像素材标识。
	Avatar bot.Avatar `json:"avatar"`
	// Provider 是工具类型。
	Provider bot.Provider `json:"provider"`
	// ConnectionID 是公开的连接地址，空串表示沿用品牌默认。
	ConnectionID string `json:"connectionId,omitempty"`
	// Members 是有序成员 ID；助手为空数组。
	Members []string `json:"members"`
	// Version 是配置修订。
	Version int `json:"version"`
	// UpdatedAt 是活动时间，Unix 毫秒。
	UpdatedAt int64 `json:"updatedAt"`
	// Unread 是真实的未读状态。
	Unread bool `json:"unread"`
	// DeleteReason 是当前配置的删除限制；空串表示允许请求删除。
	DeleteReason string `json:"deleteReason"`
	// Selected 是本地工作台当前的记录。
	Selected bool `json:"selected"`
	// HasHistory 表示目录下有已保存的可见消息。
	HasHistory bool `json:"hasHistory"`
	// Preview 是最近公开正文的截断摘要，空目录时为空。
	Preview string `json:"preview,omitempty"`
	// GroupPhase 是最近用户消息的协调结论，普通消息留空。
	GroupPhase conversation.GroupPhase `json:"groupPhase,omitempty"`
}

// Query 是有界列表的组合筛选。
type Query struct {
	// Search 以空白分隔的搜索词，最多 100 个 UTF-16 单元。
	Search string
	// Kind 是列表类型，空或 all 表示不限。
	Kind bot.Kind
	// Provider 是工具类型，空或 all 表示不限。
	Provider bot.Provider
	// Unread 只返回未读记录。
	Unread bool
}

// View 是 Web 渲染所需的目录、过滤结果和计数。
type View struct {
	// Catalog 是当前全部可见记录，包含用于群聊的成员摘要。
	Catalog []Item `json:"catalog"`
	// VisibleIDs 是当前筛选结果，已按列表顺序排序。
	VisibleIDs []string `json:"visibleIds"`
	// SelectedID 是当前选中项，空串表示无可选项。
	SelectedID string `json:"selectedId"`
	// UnreadCount 是全部未读项数量。
	UnreadCount int `json:"unreadCount"`
}
