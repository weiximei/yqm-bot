// Package bot 定义本地 Bot 目录和会话共用的领域类型。
package bot

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// Kind 会话归属：独立助手或由多个独立助手组成的群聊。
type Kind string

const (
	// KindAssistant 独立助手，默认类型。
	KindAssistant Kind = "assistant"
	// KindGroup 群聊，不复制或修改成员本身配置。
	KindGroup Kind = "group"
)

// ValidKind 校验实际可保存的 Bot 类型。
func ValidKind(value Kind) bool {
	switch value {
	case KindAssistant, KindGroup:
		return true
	}
	return false
}

// Provider 是 Web 和已保存 Bot 配置共用的工具品牌。
type Provider = ai.Provider

const (
	// ProviderCodex 选择 Codex。
	ProviderCodex = ai.ProviderCodex
	// ProviderClaude 选择 Claude Code。
	ProviderClaude = ai.ProviderClaude
	// ProviderGoogle 选择 Google Antigravity。
	ProviderGoogle = ai.ProviderGoogle
	// ProviderExternal 选择受信的外部 ACP Agent。
	ProviderExternal = ai.ProviderExternal
)

// ValidProvider 校验实际可保存的底座工具。
func ValidProvider(value Provider) bool {
	switch value {
	case ProviderCodex, ProviderClaude, ProviderGoogle, ProviderExternal:
		return true
	}
	return false
}

// Avatar Bot 角色头像的稳定身份；原图裁切由头像注册表维护，不以颜色表达执行状态。
type Avatar = conversation.Avatar

const (
	// AvatarResearch 默认研究头像，蓝团。
	AvatarResearch = conversation.AvatarResearch
	// AvatarWriter 写作头像，紫云。
	AvatarWriter Avatar = "writer"
	// AvatarBuilder 编码头像，绿方。
	AvatarBuilder Avatar = "builder"
	// AvatarPlanner 规划头像，橙角。
	AvatarPlanner Avatar = "planner"
	// AvatarGeneral 通用头像，星团。
	AvatarGeneral Avatar = "general"
	// AvatarMoon 扩展头像，月芽。
	AvatarMoon Avatar = "moon"
	// AvatarRock 扩展头像，蓝岩。
	AvatarRock Avatar = "rock"
	// AvatarPeaks 扩展头像，双峰。
	AvatarPeaks Avatar = "peaks"
	// AvatarBerry 扩展头像，莓滴。
	AvatarBerry Avatar = "berry"
	// AvatarHeart 扩展头像，心动。
	AvatarHeart Avatar = "heart"
	// AvatarClover 扩展头像，幸运。
	AvatarClover Avatar = "clover"
	// AvatarBean 扩展头像，豆豆。
	AvatarBean Avatar = "bean"
	// AvatarStar 扩展头像，星芒。
	AvatarStar Avatar = "star"
	// AvatarArch 扩展头像，拱拱。
	AvatarArch Avatar = "arch"
	// AvatarDiamond 扩展头像，橙钻。
	AvatarDiamond Avatar = "diamond"
	// AvatarWave 扩展头像，浪尖。
	AvatarWave Avatar = "wave"
	// AvatarCloud 扩展头像，云团。
	AvatarCloud Avatar = "cloud"
	// AvatarPortraitResearcher 是手绘研究员。
	AvatarPortraitResearcher Avatar = "portrait-researcher"
	// AvatarPortraitWriter 是手绘写作者。
	AvatarPortraitWriter Avatar = "portrait-writer"
	// AvatarPortraitDeveloper 是手绘开发者。
	AvatarPortraitDeveloper Avatar = "portrait-developer"
	// AvatarPortraitDesigner 是手绘设计师。
	AvatarPortraitDesigner Avatar = "portrait-designer"
	// AvatarPortraitCoordinator 是手绘协调机器人。
	AvatarPortraitCoordinator Avatar = "portrait-coordinator"
	// AvatarPortraitAdvisor 是手绘顾问。
	AvatarPortraitAdvisor Avatar = "portrait-advisor"
)

// ValidAvatar 校验实际可保存的头像。
func ValidAvatar(value Avatar) bool {
	switch value {
	case AvatarResearch, AvatarWriter, AvatarBuilder, AvatarPlanner, AvatarGeneral, AvatarMoon, AvatarRock, AvatarPeaks, AvatarBerry, AvatarHeart, AvatarClover, AvatarBean, AvatarStar, AvatarArch, AvatarDiamond, AvatarWave, AvatarCloud,
		AvatarPortraitResearcher, AvatarPortraitWriter, AvatarPortraitDeveloper, AvatarPortraitDesigner, AvatarPortraitCoordinator, AvatarPortraitAdvisor:
		return true
	}
	return false
}

const (
	// MaxGroupMembers 是一个群聊可配置以及一次明确选择的最大成员数。
	MaxGroupMembers = 20
	// MaxConversations 是每个 Bot 保留的可见会话数，兼容旧 Desktop 会话序号。
	MaxConversations = 20
)

var (
	// ErrMissing 表示记录不存在或已删除。
	ErrMissing = conversation.ErrMissing
	// ErrInput 表示用户提供的 Bot 输入不符合领域规则。
	ErrInput = conversation.ErrInput
)
