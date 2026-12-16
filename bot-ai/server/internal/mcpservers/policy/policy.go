// Package policy 按目标和已核验的工具声明计算允许集，不读取凭据。
// 例如 preview := policy.Resolve(target, entries)，执行时必须重算并核对 PreviewID。
package policy

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"slices"
	"strings"
)

// Rule 绑定一次核验的声明。未匹配的执行者和工具一律不可用。
type Rule struct {
	// Groups 仅系统工具使用，私聊授权默认不能被群成员继承。
	Groups []string `json:"groups,omitempty"`
	// ExcludedGroups 收窄已授权成员的群使用范围，不允许据此扩权。
	ExcludedGroups []string `json:"excludedGroups,omitempty"`
	// Digest 为工具完整声明的 SHA256。
	Digest string `json:"digest"`
	// Agent 允许范围内的 Agent 用户对话。
	Agent bool `json:"agent"`
	// Bots 允许的实际回复者，默认空。
	Bots []string `json:"bots"`
	// ReadOnly 仅用户核定只读后才免本次审批。
	ReadOnly bool `json:"readOnly"`
}

// Rules 以区分大小写的原名为键，未列工具默认关闭。
type Rules map[string]Rule

// Reason 是公开的不可用原因，空表示可以选择。
type Reason string

// Unregistered 区分未登记的本机路径和确实未绑定项目的会话。
const Unregistered = "unregistered-directory"

const (
	// Disabled 表示配置停用。
	Disabled Reason = "disabled"
	// Scope 表示项目或主体不在许可范围内。
	Scope Reason = "out_of_scope"
	// Check 表示检查缺失、过期或失败。
	Check Reason = "check_required"
	// Auth 表示上游缺少凭据。
	Auth Reason = "needs_auth"
)

// Item 是单个接收者选择的一个服务。
type Item struct {
	// Binding 是业务域冻结的实际执行主体、项目、连接摘要，客户端不能赋值。
	Binding string `json:"binding,omitempty"`
	// Member 仅群聊指定真实成员。
	Member string `json:"memberId,omitempty"`
	// Server 为稳定 UUID。
	Server string `json:"serverId"`
	// Revision 为配置与策略的共有版本。
	Revision int64 `json:"revision"`
	// Tools 为本轮允许的工具原名，不允许空集合。
	Tools []string `json:"tools"`
}

// Selection 沿用工作台三种选择模式，预览仅用于一致性校验。
type Selection struct {
	// Mode 区分继承、显式子集与关闭。
	Mode contract.Mode `json:"mode"`
	// PreviewID 绑定实际目标和工具摘要。
	PreviewID string `json:"previewId,omitempty"`
	// Items 只在显式选择时提交。
	Items []Item `json:"items,omitempty"`
}

// Entry 是一个目标下的候选，不包含地址或密钥。
type Entry struct {
	// PackageID 只读内置服务所属包，外部配置为空。
	PackageID string `json:"packageId,omitempty"`
	// PackageVersion 绑定发布版本。
	PackageVersion string `json:"packageVersion,omitempty"`
	// PackageDigest 绑定完整清单。
	PackageDigest string `json:"packageDigest,omitempty"`
	Item
	// Name 为公开显示名。
	Name string `json:"name"`
	// Reason 非空表示不可用。
	Reason Reason `json:"reason,omitempty"`
	// Digests 用于绑定声明和预览。
	Digests map[string]string `json:"digests,omitempty"`
}

// Requirement 表示用户已选 Skill 声明的必需项。旧引用仅按平台别名精确匹配。
type Requirement struct {
	// Member 群聊中的指定接收人。
	Member string `json:"memberId,omitempty"`
	// Server 已发布版本绑定的 UUID 或旧平台别名。
	Server string `json:"serverId"`
	// Tool 为空时此服务器任意一个工具即可。
	Tool string `json:"tool,omitempty"`
}

// Preview 只展示当前目标的公开元数据。
type Preview struct {
	// Requirements 只对明确选定的版本返回依赖，不会改变候选或授予权限。
	Requirements []Requirement `json:"requirements,omitempty"`
	// Entries 按服务器创建顺序排列。
	Entries []Entry `json:"entries"`
	// PreviewID 由目标和候选确定。
	PreviewID string `json:"previewId"`
}

// Digest 对有确定 JSON 表示的内部结构计算稳定摘要。
func Digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// Alias 兼容已有快捷引用和不可变 Skill 版本。
func Alias(id string) string { return "platform_" + strings.ReplaceAll(id, "-", "") }

// Resolve 将目标、范围与核验摘要绑定，避免相同展示名混用。
func Resolve(t contract.Target, entries []Entry) Preview {
	return Preview{Entries: entries, PreviewID: Digest([]any{t, entries})}
}

// Allows 按实际成员核对授权，群本身不能代替成员。
func (r Rule) Allows(t contract.Target) bool {
	if t.Agent {
		return r.Agent
	}
	id := t.Owner
	if t.Member != "" {
		if slices.Contains(r.ExcludedGroups, t.Owner) {
			return false
		}
		id = t.Member
	}
	return id != "" && slices.Contains(r.Bots, id)
}

// Contains 检查实际选择是否包含对应版本的服务和全部工具。
func (e Entry) Contains(i Item) bool {
	if e.Reason != "" || e.Server != i.Server || e.Member != i.Member || e.Revision != i.Revision || len(i.Tools) == 0 || len(i.Tools) > len(e.Tools) {
		return false
	}
	for n, k := range i.Tools {
		if !slices.Contains(e.Tools, k) || slices.Contains(i.Tools[:n], k) {
			return false
		}
	}
	return true
}

// Binding 排除尚未分配的新会话 ID。执行时另外核实会话归属。
func Binding(t contract.Target) string { t.Conversation = ""; return Digest(t) }
