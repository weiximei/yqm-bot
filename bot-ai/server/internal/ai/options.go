package ai

import "errors"

// ErrUnsupportedOption 表示适配器没有声明或确认指定的模型或思考等级。
var ErrUnsupportedOption = errors.New("适配器不支持所选模型或思考等级，请刷新模型目录")

// Option 是适配器明确声明的公开模型或等级选项。
type Option struct {
	// Value 是 ACP 在请求中使用的稳定值。
	Value string `json:"value"`
	// Label 是适配器提供的显示名称。
	Label string `json:"label"`
}

// Catalog 是某个 ACP 模型当前可选的公开设置。
type Catalog struct {
	// DefaultModel 为临时会话首次握手确认的默认值，仅供本地表达策略使用。
	DefaultModel string `json:"-"`
	// Source 说明命名连接模型目录来源；既有品牌入口可省略。
	Source CatalogSource `json:"source,omitempty"`
	// Models 按适配器的公布顺序排列，无目录时为空数组。
	Models []Option `json:"models"`
	// Efforts 按本次模型公开的顺序排列，无独立等级时为空数组。
	Efforts []Option `json:"efforts"`
	// CurrentEffort 是探测所选模型时会话使用的档位，CLI 未公布可确认值时省略。
	CurrentEffort Effort `json:"currentEffort,omitempty"`
	// ModelEfforts 是预读模式下已确认的逐模型档位。缺少模型表示本轮未能确认。
	ModelEfforts map[string]ModelEfforts `json:"modelEfforts,omitempty"`
}

// ModelEfforts 表示指定模型确认为可用的档位及当前值。
type ModelEfforts struct {
	// Efforts 是工具公布的顺序，空数组表示模型没有独立档位。
	Efforts []Option `json:"efforts"`
	// CurrentEffort 是该模型的当前档位，未确认时省略。
	CurrentEffort Effort `json:"currentEffort,omitempty"`
}

// CatalogSource 说明模型选项来自连接自身工具还是 Claude 官方别名。
type CatalogSource string

const (
	// CatalogToolOptions 由当前进程实际公布的可选项。
	CatalogToolOptions CatalogSource = "tool"
	// CatalogLocalModels 模型 ID 由连接有效环境给出，实际路由由网关确认。
	CatalogLocalModels CatalogSource = "configuration"
	// CatalogClaudeAliases 是工具支持的官方别名，不表示账户已获模型权限。
	CatalogClaudeAliases CatalogSource = "aliases"
)
