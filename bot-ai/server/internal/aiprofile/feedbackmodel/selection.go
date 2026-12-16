// Package feedbackmodel 只在一个已确认的工具目录内选择表达型号，规则不读取历史耗时。
//
// id := feedbackmodel.Select(ai.ProviderCodex, catalog, feedbackmodel.Auto, "", "")
// 空 ID 表示使用本地表达，不尝试其他账号。
package feedbackmodel

import (
	"regexp"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// Mode 为每条连接独立保存的策略。
type Mode string

const (
	// Auto 是无记录时的默认策略。
	Auto Mode = "auto"
	// Manual 仅使用保存的目录原始值。
	Manual Mode = "manual"
	// Default 仅使用显式的连接默认型号。
	Default Mode = "default"
	// Off 禁止额外生成。
	Off Mode = "off"
)

// Status 为当前可用性，不代表生成成功。
type Status string

const (
	// Ready 允许尝试一次生成。
	Ready Status = "ready"
	// Discovering 正在读取目录。
	Discovering Status = "discovering"
	// Unavailable 无法确认目录或受限能力。
	Unavailable Status = "unavailable"
	// Cooldown 到期前使用本地模板。
	Cooldown Status = "cooldown"
	// Disabled 由用户明确关闭。
	Disabled Status = "off"
)

// Valid 校验型号字段与模式组合。
func (m Mode) Valid(id string) bool {
	switch m {
	case Off, Auto, Default:
		return id == ""
	case Manual:
		return id != "" && strings.TrimSpace(id) == id && ai.ValidModelID(ai.ModeACP, id)
	}
	return false
}

// Version 在适配器确认方式或系列规则更改后使旧缓存失效。
const Version = "acp-select-v1/rules-v1"

// series 按固定优先级匹配完整 ID，显示标签不参与。
var series = map[ai.Provider][]*regexp.Regexp{
	ai.ProviderCodex:  {regexp.MustCompile(`^gpt-(4\.1|5(\.[0-9]+)?)-nano$`), regexp.MustCompile(`^gpt-(4o|4\.1|5(\.[0-9]+)?(-codex)?)-mini$`), regexp.MustCompile(`^o[34]-mini$`)},
	ai.ProviderClaude: {regexp.MustCompile(`^claude-(haiku-4(-[0-9]+)?|3(-5)?-haiku)$`)},
	ai.ProviderGoogle: {regexp.MustCompile(`^gemini-[23](\.[0-9]+)?-flash-lite$`), regexp.MustCompile(`^gemini-[23](\.[0-9]+)?-flash$`)},
}

// suffix 仅识别明确的版本日期及预览标识。
var suffix = regexp.MustCompile(`(-preview)?(-[0-9]{4}-[0-9]{2}-[0-9]{2}|-[0-9]{8}|-[0-9]{3})?$`)

// Select 忽略别名、配置推断以及未核实选择结果，稳定版优先于同系列预览版。
func Select(provider ai.Provider, c ai.Catalog, mode Mode, id, def string) string {
	if c.Source != ai.CatalogToolOptions || !mode.Valid(id) || mode == Off {
		return ""
	}
	best, rank := "", 1000
	for _, m := range c.Models {
		v := m.Value
		if _, ok := c.ModelEfforts[v]; !ok || !Manual.Valid(v) {
			continue
		}
		if mode == Manual && v == id || mode == Default && v == def {
			return v
		}
		if mode != Auto {
			continue
		}
		for i, re := range series[provider] {
			if !re.MatchString(suffix.ReplaceAllString(v, "")) {
				continue
			}
			priority := i * 2
			if strings.Contains(v, "-preview") {
				priority++
			}
			if priority < rank || priority == rank && v < best {
				rank, best = priority, v
			}
		}
	}
	return best
}
