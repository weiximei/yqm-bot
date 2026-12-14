package ai

// SkillSource 表示工具是否提供可枚举的 Skill 目录。
type SkillSource string

const (
	// SkillNative 来自 CLI 的结构化目录。
	SkillNative SkillSource = "native"
	// SkillLocal 来自 CLI 的本机 Skill 文件，可能缺少远端或内置项。
	SkillLocal SkillSource = "local"
	// SkillUnavailable 表示当前连接没有已接入的目录。
	SkillUnavailable SkillSource = "unavailable"
)

// SkillSuggestion 是可在输入框呈现的公开 Skill 元数据。
type SkillSuggestion struct {
	// Name 是 CLI 使用的名称，可包含插件命名空间。
	Name string `json:"name"`
	// Description 是 CLI 或本机 Skill 声明的摘要，可为空。
	Description string `json:"description,omitempty"`
	// Insert 是放入草稿的原生调用文本，不包含参数。
	Insert string `json:"insert"`
	// Origin 是 CLI、项目或平台目录。
	Origin ChatResourceOrigin `json:"origin"`
	// DisplayName 是与调用标识不同的技能名称，可为空。
	DisplayName string `json:"displayName,omitempty"`
}

// SkillCatalog 只返回用户可选的 Skill，包含当前结果的来源。
type SkillCatalog struct {
	// Source 为实际发现方式。
	Source SkillSource `json:"source"`
	// Skills 是去重后的建议列表，没有候选时为空数组。
	Skills []SkillSuggestion `json:"skills"`
	// MCP 是当前连接和项目范围里开启的 MCP 建议。
	MCP []ChatMCPSuggestion `json:"mcp,omitempty"`
}
