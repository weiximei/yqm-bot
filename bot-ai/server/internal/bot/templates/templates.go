// Package templates 提供随服务发布的 Bot 创建模板。
package templates

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
)

// Category 是内置模板的稳定分类。
type Category string

const (
	// CategoryCoding 表示编程。
	CategoryCoding Category = "coding"
	// CategoryResearch 表示研究。
	CategoryResearch Category = "research"
	// CategoryWriting 表示写作。
	CategoryWriting Category = "writing"
	// CategoryPersonal 表示个人助理。
	CategoryPersonal Category = "personal"
)

// Template 是从 Desktop 移植的内置创建模板，不是已保存数据。
type Template struct {
	// SkillID 为创建时绑定的系统技能，不含工具授权。
	SkillID string `json:"skillId,omitempty"`
	// ID 是稳定的模板身份。
	ID string `json:"id"`
	// Category 是模板筛选分类。
	Category Category `json:"category"`
	// Description 是展示摘要。
	Description string `json:"description"`
	// Abilities 是展示用的能力说明。
	Abilities []string `json:"abilities"`
	// Configuration 是点击使用时提交给表单的初始副本。
	Configuration catalog.Form `json:"configuration"`
}

// templateData 仅包含随程序发布的模板资料，创建前不写业务数据。
//
//go:embed templates.json
var templateData []byte

// List 返回匹配查询与分类的内置模板，不写入 Bot 目录。
//
//	items, err := templates.List("研究", templates.CategoryResearch)
func List(query string, category Category) ([]Template, error) {
	switch category {
	case "", catalog.FilterAll, CategoryCoding, CategoryResearch, CategoryWriting, CategoryPersonal:
	default:
		return nil, fmt.Errorf("%w: 模板分类无效", bot.ErrInput)
	}
	if displaytext.Length(query) > 100 {
		return nil, fmt.Errorf("%w: 模板搜索内容过长", bot.ErrInput)
	}
	var all []Template
	if err := json.Unmarshal(templateData, &all); err != nil {
		return nil, err
	}
	matched := make([]Template, 0, len(all))
	for _, item := range all {
		if (category == "" || category == catalog.FilterAll || item.Category == category) &&
			strings.Contains(displaytext.Fold(item.Configuration.Name+" "+item.Description), displaytext.Fold(query)) {
			matched = append(matched, item)
		}
	}
	return matched, nil
}
