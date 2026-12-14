package ai

import (
	"errors"
	"strings"
	"unicode"
)

// ErrPermissionUnconfirmed 表示已声明的权限选项未能切换，本轮任务未提交。
var ErrPermissionUnconfirmed = errors.New("工具未确认所选权限模式，本轮任务未提交")

// PermissionSelection 是用户从适配器声明的权限设置中选择的一项。空 OptionID 对应旧版会话模式接口。
type PermissionSelection struct {
	// OptionID 是适配器声明的设置 ID，旧版模式字段为空。
	OptionID string `json:"optionId"`
	// Value 是适配器声明的非空选项值。
	Value string `json:"value"`
}

// Valid 检查浏览器和适配器传入的标识形状，具体取值在执行会话中核验。
func (p PermissionSelection) Valid() bool {
	return p.Value != "" && len(p.Value) <= 160 && len(p.OptionID) <= 160 &&
		strings.TrimSpace(p.Value) == p.Value && strings.TrimSpace(p.OptionID) == p.OptionID &&
		!strings.ContainsFunc(p.Value, unicode.IsControl) && !strings.ContainsFunc(p.OptionID, unicode.IsControl)
}

// PermissionCatalog 是从临时 ACP 会话探测到的一个权限设置。
type PermissionCatalog struct {
	// OptionID 是当前权限设置的身份，旧版模式接口使用空串。
	OptionID string `json:"optionId"`
	// Options 按原生连接公布的顺序呈现，缺少切换接口时为空。
	Options []PermissionOption `json:"options"`
}

// PermissionOption 是 CLI 发布的可选权限值和对用户可见的含义。
type PermissionOption struct {
	Option
	// Description 是连接公开的审批说明，未提供时省略。
	Description string `json:"description,omitempty"`
}
