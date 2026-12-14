package testingworkbench

import (
	"net/url"
	"slices"
	"strings"
)

// browserRoles 是执行器接受的精确可访问角色。页面里的自定义角色不形成定位。
var browserRoles = []string{"alert", "button", "cell", "checkbox", "combobox", "dialog", "form", "group", "heading", "link", "list", "listitem", "main", "menuitem", "navigation", "option", "radio", "region", "row", "searchbox", "status", "tab", "table", "textbox"}

// validLocator 校验策略和角色搭配，空策略等同旧用例的 data-testid。
func validLocator(kind LocatorKind, role string) bool {
	switch kind {
	case "", TestID, Placeholder, Text, Label, CSS, XPath:
		return role == ""
	case RoleName:
		return slices.Contains(browserRoles, role)
	default:
		return false
	}
}

// validBrowserPath 约束标签页、框架和显式导航到站内路径。
func validBrowserPath(path string) bool {
	if len(path) > 512 || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "\\\r\n\x00") {
		return false
	}
	u, err := url.Parse(path)
	return err == nil && u.Host == "" && u.Scheme == "" && u.User == nil
}

// validateLocator 校验结构化范围及页面约束，禁止把凭据绑定到定位参数。
func validateLocator(step Step) error {
	if !validLocator(step.Locator, step.Role) || !validLocator(step.ScopeLocator, step.ScopeRole) {
		return invalid("未知定位策略或无效角色")
	}
	if ((step.Locator == CSS || step.Locator == XPath) && (strings.Contains(step.Target, ">>") || strings.Contains(step.Destination, ">>"))) ||
		((step.ScopeLocator == CSS || step.ScopeLocator == XPath) && strings.Contains(step.Scope, ">>")) {
		return invalid("CSS 和 XPath 选择器须使用单一定位引擎")
	}
	if (step.Scope == "" && step.ScopeLocator != "") || len(step.Frames) > 4 || (step.PagePath != "" && !validBrowserPath(step.PagePath)) {
		return invalid("定位区域、标签页或框架无效")
	}
	for _, path := range step.Frames {
		if !validBrowserPath(path) || strings.Contains(path, "{{credential.") {
			return invalid("框架必须属于同源页面")
		}
	}
	if strings.Contains(step.PagePath, "{{credential.") {
		return invalid("页面定位不能引用凭据")
	}
	return nil
}
