// Package displaytext 提供与工作台表单一致的文本长度及名称规范化。
//
//	key := displaytext.Fold(input)
//	if displaytext.Length(input) > 40 { /* 提示名称超出长度 */ }
package displaytext

import (
	"strings"
	"unicode/utf16"

	"golang.org/x/text/unicode/norm"
)

// Fold 统一名称唯一性和匹配使用的 Unicode 规范化。
func Fold(value string) string { return strings.ToLower(norm.NFKC.String(strings.TrimSpace(value))) }

// Length 返回和桌面输入 maxLength 一致的 UTF-16 代码单元数。
func Length(value string) int { return len(utf16.Encode([]rune(value))) }
