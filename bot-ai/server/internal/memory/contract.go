// Package memory 负责本机记忆的范围核验、候选提炼、版本写入与限域召回。
// 共享应用数据库，后台任务由宿主通过 StartLearning 启停。
//
//	svc := memory.New(db, dataDir, runtime)
//	view, err := svc.Overview(ctx)
package memory

// Action 记录用户变更和服务内部的自动采纳及停用动作。
type Action string

const (
	// AutoSave 内部自动采纳，禁止 HTTP 直接请求。
	AutoSave Action = "auto_save"
	// AutoPause 内部证据或授权变化导致暂停。
	AutoPause Action = "auto_pause"
	// Create 独立保存。
	Create Action = "create"
	// Correct 纠正内容。
	Correct Action = "correct"
	// Pin 优先提供。
	Pin Action = "pin"
	// Unpin 取消固定。
	Unpin Action = "unpin"
	// Pause 暂停使用。
	Pause Action = "pause"
	// Resume 恢复使用。
	Resume Action = "resume"
	// Forget 彻底遗忘。
	Forget Action = "forget"
	// Configure 调整授权。
	Configure Action = "configure"
)

// ScopeKind 表示服务端解析的共享范围。
type ScopeKind string

const (
	// Personal 同一本机资料的个人对话。
	Personal ScopeKind = "user"
	// Project 已登记项目。
	Project ScopeKind = "workspace"
	// Private 独立助手私聊。
	Private ScopeKind = "bot"
	// Shared 同一成员集合的群聊。
	Shared ScopeKind = "group"
	// Session 指定会话。
	Session ScopeKind = "session"
)

// Option 表示服务端提供的可选身份。
type Option struct {
	// ID 标识，不允许手填路径。
	ID string `json:"id"`
	// Label 显示名称。
	Label string `json:"label"`
}

// Scope 表示有效记忆范围。
type Scope struct {
	// ID 本机资料内的授权键。
	ID string `json:"id"`
	// Label 当前名称。
	Label string `json:"label"`
	// Kind 共享类型。
	Kind ScopeKind `json:"kind"`
}

// Policy 表示本机记忆读取授权。
type Policy struct {
	// Version 乐观锁版本，未保存为零。
	Version int `json:"version"`
	// Enabled 默认关闭读取。
	Enabled bool `json:"enabled"`
	// Temporary 临时模式禁用读写和原生续接。
	Temporary bool `json:"temporary"`
	// Muted 是暂停读取的范围键，空列表表示只按条目和总授权判断。
	Muted []string `json:"muted"`
	// Connections 显式授权的连接，默认空。
	Connections []string `json:"connections"`
}

// Entry 表示记忆的一个不可变版本。
type Entry struct {
	// Adoption 对应自动采纳复盘，手动或已由用户纠正的记忆为空。
	Adoption string `json:"adoption,omitempty"`
	// ID 稳定身份。
	ID string `json:"id"`
	// Scope 来源范围键。
	Scope string `json:"scope"`
	// Title 范围内唯一的规则名。
	Title string `json:"title"`
	// Statement 完整陈述，含适用条件。
	Statement string `json:"statement"`
	// Version 从一递增的修订。
	Version int `json:"version"`
	// Pinned 是否优先提供。
	Pinned bool `json:"pinned"`
	// Paused 是否暂停。
	Paused bool `json:"paused"`
	// Origin 可选来源消息引用。
	Origin string `json:"origin"`
	// Updated 变更时间，毫秒。
	Updated int64 `json:"updated"`
	// Action 触发此次修订的操作。
	Action Action `json:"action"`
}

// Usage 表示记忆提供记录。
type Usage struct {
	// Turn 原始轮次或回复身份。
	Turn string `json:"turn"`
	// Connection 实际连接。
	Connection string `json:"connection"`
	// Version 提供时的版本。
	Version int `json:"version"`
	// Reason 命中原因。
	Reason Reason `json:"reason"`
	// Sent 是否已确认成功发送。
	Sent bool `json:"sent"`
	// At 请求时间，毫秒。
	At int64 `json:"at"`
}

// Evidence 表示条目的历史与提供记录。
type Evidence struct {
	// Versions 按版本倒序。
	Versions []Entry `json:"versions"`
	// Uses 最近一百次提供记录。
	Uses []Usage `json:"uses"`
	// Source 仍可见的来源摘录。
	Source string `json:"source"`
}

// Overview 表示设置页目录与当前授权。
type Overview struct {
	// Indexed 表示 FTS5 索引可用，缺失时采用限定范围的近期窗口。
	Indexed bool `json:"indexed"`
	// Scopes 允许管理的范围。
	Scopes []Scope `json:"scopes"`
	// Connections 可选模型连接。
	Connections []Option `json:"connections"`
	// Policy 已提交的读取策略。
	Policy Policy `json:"policy"`
}

// Page 表示单范围分页结果。
type Page struct {
	// Items 当前页，最多五十条。
	Items []Entry `json:"items"`
	// Next 下一页游标，末页为空。
	Next string `json:"next"`
}

// Space 表示当前数据目录与可复用空间预览。
type Space struct {
	// Root 本机数据目录。
	Root string `json:"root"`
	// Available 可用字节，未知为负一。
	Available int64 `json:"available"`
	// Database 数据库文件字节。
	Database int64 `json:"database"`
	// Reusable 库内可复用字节。
	Reusable int64 `json:"reusable"`
	// Memory 记忆正文和版本估算字节。
	Memory int64 `json:"memory"`
	// Attachments 附件总字节，已计入数据库。
	Attachments int64 `json:"attachments"`
	// Expired 过期未绑定上传的预计库内字节。
	Expired int64 `json:"expired"`
	// Count 过期未绑定的上传数量。
	Count int64 `json:"count"`
	// Chat 聊天正文估算字节。
	Chat int64 `json:"chat"`
	// Backups 独立备份文件字节。
	Backups int64 `json:"backups"`
	// Logs 日志目录文件字节。
	Logs int64 `json:"logs"`
	// Cache 缓存目录文件字节。
	Cache int64 `json:"cache"`
	// Models 模型目录文件字节。
	Models int64 `json:"models"`
	// Index 全文索引估算字节，缺失为零。
	Index int64 `json:"index"`
	// Files 其余普通文件字节。
	Files int64 `json:"files"`
	// Partial 有跳过项时为真。
	Partial bool `json:"partial"`
	// Low 低于警戒线。
	Low bool `json:"low"`
	// Critical 暂停非必要写入。
	Critical bool `json:"critical"`
	// At 统计时间，毫秒。
	At int64 `json:"at"`
}

// Change 表示一次用户写请求。
type Change struct {
	// RequestID 重试时保持不变的请求标识。
	RequestID string `json:"requestId"`
	// Action 用户动作。
	Action Action `json:"action"`
	// Version 预期版本。
	Version int `json:"version"`
	// Scope 新建时的范围。
	Scope string `json:"scope"`
	// Title 规则名。
	Title string `json:"title"`
	// Statement 完整陈述。
	Statement string `json:"statement"`
	// Origin 可选原消息引用。
	Origin string `json:"origin"`
	// Policy 修改策略时使用。
	Policy Policy `json:"policy"`
}

// Result 表示成功提交的引用。
type Result struct {
	// ID 已提交身份。
	ID string `json:"id"`
	// Version 本次提交版本。
	Version int `json:"version"`
}
