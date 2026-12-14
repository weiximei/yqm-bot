package comments

import (
	"fmt"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

// errRecipientUnavailable 表示原会话已删除、解绑或群成员已退出。
var errRecipientUnavailable = fmt.Errorf("%w: 原会话、终端或回复成员已不可用", conversation.ErrMissing)

// Pair 是服务端登记的两份检出，源和目标须属于同一个仓库。
type Pair struct {
	// SourceID 是批注实际所属的任务工作区。
	SourceID string
	// TargetID 是查看改动时选择的目标工作区。
	TargetID string
}

// Version 绑定审查两端及删除侧代码所在的 merge base。
type Version struct {
	// Key 把确认绑定到 Git 检出和分支。
	Key string `json:"key"`
	// SourceCommit 是新增侧的完整提交编号。
	SourceCommit string `json:"sourceCommit"`
	// TargetCommit 是比较目标的完整提交编号。
	TargetCommit string `json:"targetCommit"`
	// BaseCommit 是删除侧的完整提交编号。
	BaseCommit string `json:"baseCommit"`
}

// Reference 是一次明确选中的批注及它的编辑版本。
type Reference struct {
	// ID 是批注 UUID。
	ID string `json:"id"`
	// Revision 从 1 开始，每次成功写入递增。
	Revision int64 `json:"revision"`
}

// Comment 保存 Git 行和审查意见。历史记录仍保留原始片段。
type Comment struct {
	Reference
	// Version 是签名审查快照，Git 变化后保持原归属。
	Version Version `json:"version"`
	// Anchor 是实际差异侧、路径和行号。
	Anchor gittool.LineAnchor `json:"anchor"`
	// Snippet 由 Git 读取，始终与 Anchor 一起保存。
	Snippet string `json:"snippet"`
	// Text 是用户填写的纯文本。
	Text string `json:"text"`
	// Resolved 指用户已经核对修订或关闭该意见，可重新打开。
	Resolved bool `json:"resolved"`
	// Receipt 是真正在原会话落盘的新轮次。尚未受理时省略。
	Receipt *Receipt `json:"receipt,omitempty"`
}

// Action 是一次取决于已有修订的批注写入。
type Action string

const (
	// Save 创建或编辑未交接批注。
	Save Action = "save"
	// Remove 逻辑删除未交接批注。
	Remove Action = "remove"
	// Resolve 标记已解决，允许历史批注。
	Resolve Action = "resolve"
	// Reopen 重新打开一条已解决批注。
	Reopen Action = "reopen"
)

// Change 是保存、删除或复核的受控请求。
type Change struct {
	Reference
	// Action 选择本次操作。
	Action Action `json:"action"`
	// Version 与 Anchor 仅在保存时需要，由 Go 重新核验。
	Version Version `json:"version"`
	// Anchor 是用户点选的已提交差异行。
	Anchor gittool.LineAnchor `json:"anchor"`
	// Text 是保存正文，其他操作省略。
	Text string `json:"text"`
}

// RecipientKind 选择应用内部认可的原始接收入口。
type RecipientKind string

const (
	// Agent 发送到绑定源工作区的 Agent 聊天。
	Agent RecipientKind = "agent"
	// Bot 发送到 Bot 的原对话。群聊仅允许原回复成员。
	Bot RecipientKind = "bot"
	// Terminal 将预览带到原终端，原生输入需独立满足安全条件。
	Terminal RecipientKind = "terminal"
	// Clipboard 只生成可复制内容。
	Clipboard RecipientKind = "clipboard"
)

// Recipient 是由来源入口记录并由 Go 验证的身份。
type Recipient struct {
	// Kind 表示真实接收入口。
	Kind RecipientKind `json:"kind"`
	// ID 是 Agent 会话、Bot 或当前 PTY 的标识。
	ID string `json:"id,omitempty"`
	// ConversationID 是 Bot 会话 ID。
	ConversationID string `json:"conversationId,omitempty"`
	// ReplyID 是任务卡所在的 Bot 回复 ID。
	ReplyID string `json:"replyId,omitempty"`
	// Connection 是 PTY 的固定品牌或命名连接。
	Connection string `json:"connection,omitempty"`
	// ArchiveID 是用于恢复同一原生会话的归档标识。
	ArchiveID string `json:"archiveId,omitempty"`
}

// PreviewInput 保存一份明确选择及其接收人。
type PreviewInput struct {
	// ID 是浏览器生成的批次 UUID，同时用于原对话幂等。
	ID string `json:"id"`
	// Version 是预览时核验的 Git 比较版本。
	Version Version `json:"version"`
	// Entries 是明确勾选的至少一条当前版本批注。
	Entries []Reference `json:"entries"`
	// Recipient 由打开工作台的实际入口提供。
	Recipient Recipient `json:"recipient"`
}

// Batch 是已经预览的不可变交接文本。
type Batch struct {
	PreviewInput
	// Text 是服务端根据预览时保存的原始意见生成的完整正文。
	Text string `json:"text"`
	// Branch 是源 worktree 在审查时的分支。
	Branch string `json:"branch"`
	// Name 是从原会话或配置读取的显示名称。
	Name string `json:"name"`
	// GroupName 是原 Bot 群聊名称，单聊省略。
	GroupName string `json:"groupName,omitempty"`
	// MemberID 仅在群聊时存在，来自该原回复的已验证成员。
	MemberID string `json:"-"`
}

// Receipt 表示交接的新轮次已经持久化。
type Receipt struct {
	// BatchID 对应 Agent 或 Bot 的新轮次 ID。
	BatchID string `json:"batchId"`
	// Recipient 标识用于回到原会话的真实目标。
	Recipient Recipient `json:"recipient"`
	// Before 是 Agent 历史中紧随本轮的排他游标，无后续轮次时省略。
	Before string `json:"before,omitempty"`
	// Sequence 是 Bot 新用户消息的显示序号，尚未读取历史时省略。
	Sequence int64 `json:"sequence,omitempty"`
}

// Page 是一页有界的批注列表。
type Page struct {
	// Items 按创建顺序倒序返回。
	Items []Comment `json:"items"`
	// Before 是排他的下一页游标，0 表示已经读取全部。
	Before int64 `json:"before,omitempty"`
}
