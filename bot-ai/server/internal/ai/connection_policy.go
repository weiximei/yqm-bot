package ai

import "slices"

// Providers 返回公共设置和 Agent 支持的固定品牌，顺序用于决定初始默认项。
func Providers() []Provider {
	return []Provider{ProviderCodex, ProviderClaude, ProviderGoogle, ProviderExternal}
}

// ValidProvider 判断不可信请求是否使用已知的工具品牌。
func ValidProvider(provider Provider) bool { return slices.Contains(Providers(), provider) }

// ConnectionPolicy 是本机工作台保存的连接启停和新建默认选项。
type ConnectionPolicy struct {
	// Default 是服务保存的明确首选品牌，缺省时按注册顺序选择。
	Default Provider `json:"defaultProvider"`
	// Disabled 是明确暂停的已知品牌。原有数据和配置照常可读。
	Disabled []Provider `json:"disabled"`
}

// Enabled 判断品牌未被用户暂停。适配器是否安装须由调用者另行检查。
func (p ConnectionPolicy) Enabled(provider Provider) bool {
	return !slices.Contains(p.Disabled, provider)
}
