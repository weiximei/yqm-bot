// Package elements 解析共享页面与候选定位。调用方按项目加载已生效原文并核对浏览器策略。
// 示例 page, err := elements.Parse[LocatorKind](source)。
package elements

import (
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/assetyaml"
	"regexp"
	"strings"
)

// Locator 只描述单个查找方式，不允许候选改变区域。
type Locator[K ~string] struct {
	Type  K      `yaml:"type" json:"type"`                       // 已登记的定位策略。
	Role  string `yaml:"role,omitempty" json:"role,omitempty"`   // 可访问角色。
	Name  string `yaml:"name,omitempty" json:"name,omitempty"`   // 角色的精确名称。
	Value string `yaml:"value,omitempty" json:"value,omitempty"` // 非角色策略的精确内容。
}

// Control 以父区域和框架约束所有候选。
type Control[K ~string] struct {
	Description  string       `yaml:"description"`            // 业务含义。
	Scope        string       `yaml:"scope,omitempty"`        // 精确父区域。
	ScopeLocator K            `yaml:"scopeLocator,omitempty"` // 父区域策略。
	ScopeRole    string       `yaml:"scopeRole,omitempty"`    // 父区域角色。
	Frames       []string     `yaml:"frames,omitempty"`       // 同源框架路径。
	Locators     []Locator[K] `yaml:"locators"`               // 首项优先，最多五项。
}

// Page 按稳定控件 ID 索引当前路由。
type Page[K ~string] struct {
	ID       string                `yaml:"id"`       // 项目内唯一。
	Kind     Kind                  `yaml:"kind"`     // 固定为元素库。
	Path     string                `yaml:"path"`     // 同源相对路径。
	Elements map[string]Control[K] `yaml:"elements"` // 可复用的控件。
}

// Kind 区分页面和其他 YAML。
type Kind string

// Library 是唯一合法的元素文件种类。
const Library Kind = "elements"

// Identity 限制页面和元素标识，点号保留给引用分隔符。
var Identity = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_-]{0,63}$")

// Parse 仅接受 V2，拒绝空候选、未知字段及超出规模的页面。
func Parse[K ~string](source string) (Page[K], error) {
	var p Page[K]
	v, err := assetyaml.Schema(source)
	if err != nil {
		return p, err
	}
	p, err = assetyaml.Decode[Page[K]](source)
	if err != nil {
		return p, err
	}
	if v != assetyaml.Structured || p.Kind != Library || !Identity.MatchString(p.ID) || len(p.Elements) < 1 || len(p.Elements) > 80 {
		return p, errors.New("请提供 V2 元素库、有效页面 ID 和 1 至 80 个控件")
	}
	for id, e := range p.Elements {
		if !Identity.MatchString(id) || len(e.Locators) < 1 || len(e.Locators) > 5 || len(e.Description) > 512 {
			return p, errors.New("无效控件身份或候选数量：" + id)
		}
		for _, l := range e.Locators {
			if l.Type == "" || (l.Name == "") == (l.Value == "") || (l.Name == "") != (l.Role == "") || strings.TrimSpace(l.Name+l.Value) == "" {
				return p, errors.New("请填写唯一的角色名称或定位值：" + id)
			}
		}
	}
	return p, nil
}
