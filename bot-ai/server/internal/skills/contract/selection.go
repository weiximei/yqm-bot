// Package contract 只传递技能身份，不携带路径、权限或包正文。
package contract

import "strings"

// Mode 描述本轮选择语义，缺省指针兼容旧输入。
type Mode string

const (
	// Explicit 使用预览中指定的版本。
	Explicit Mode = "explicit"
	// Inherit 重新核对界面展示的默认项。
	Inherit Mode = "inherit"
	// None 明确清空本轮选择。
	None Mode = "none"
)

// Origin 区分可锁版的技能来源。
type Origin string

// Platform 仅标识个人库。原生命令继续由 CLI 解析。
const Platform Origin = "platform"

// Builtin 为随应用发布的只读来源。
const Builtin Origin = "builtin"

// BuiltinPrefix 不允许个人包占用。
const BuiltinPrefix = "$builtin:"

// Qualified 判断用户首词是否显式引用工作台技能。
func Qualified(text string) bool {
	text = strings.TrimSpace(text)
	return strings.HasPrefix(text, Prefix) || strings.HasPrefix(text, BuiltinPrefix)
}

// SelectedBuiltin 用于阻止消息被旧短句路径二次接管。
func (s *Selection) SelectedBuiltin() bool {
	if s != nil {
		for _, ref := range s.Items {
			if ref.Origin == Builtin {
				return true
			}
		}
	}
	return false
}

// Prefix 仅允许在原始输入首词出现。
const Prefix = "$platform:"

// Ref 指向已发布的单一版本。
type Ref struct {
	// Origin 区分个人与内置来源。
	Origin Origin `json:"origin"`
	// SkillID 为服务端分配的稳定身份。
	SkillID string `json:"skillId"`
	// VersionID 是不可变发布身份。
	VersionID string `json:"versionId"`
	// MemberID 仅群聊指定。
	MemberID string `json:"memberId,omitempty"`
}

// Selection 在原始请求、任务和步骤中保持同一引用。
type Selection struct {
	// Mode 决定明确选择、继承或清空。
	Mode Mode `json:"mode"`
	// Items 每个实际接收者最多一项。
	Items []Ref `json:"items,omitempty"`
	// Targets 只由受理逻辑写入已核验身份，客户端不得指定。
	Targets []Target `json:"resolvedTargets,omitempty"`
	// MemberPreviews 仅群聊多成员分配使用，按成员 ID 核实各自策略。
	MemberPreviews map[string]string `json:"memberPreviews,omitempty"`
	// Preview 绑定所见策略与目标。
	Preview string `json:"previewId,omitempty"`
}

// Shortcut 从用户原文读取别名和剩余任务，不扫描素材或历史。
//
// slug, task := contract.Shortcut("$platform:weekly 写周报")
func Shortcut(text string) (string, string) {
	f := strings.Fields(text)
	if len(f) > 0 && strings.HasPrefix(f[0], BuiltinPrefix) && f[0] != BuiltinPrefix {
		return "builtin:" + strings.TrimPrefix(f[0], BuiltinPrefix), strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), f[0]))
	}
	if len(f) > 0 && strings.HasPrefix(f[0], Prefix) && !strings.Contains(strings.TrimPrefix(f[0], Prefix), ":") {
		return strings.TrimPrefix(f[0], Prefix), strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), f[0]))
	}
	return "", text
}

// Target 由业务域从真实会话与连接解析，不依赖客户端的目录路径。
type Target struct {
	// Owner 是 Bot、群组或 Agent 会话 ID。
	Owner string `json:"ownerId"`
	// Conversation 是已有会话 ID。
	Conversation string `json:"conversationId,omitempty"`
	// Workspace 是已登记项目 ID。
	Workspace string `json:"workspaceId,omitempty"`
	// Member 是群内唯一指定的实际接收者。
	Member string `json:"memberId,omitempty"`
	// Agent 区分 Agent 与 Bot。
	Agent bool `json:"agent,omitempty"`
	// Connection 是已验证的模型连接键。
	Connection string `json:"connection,omitempty"`
}
