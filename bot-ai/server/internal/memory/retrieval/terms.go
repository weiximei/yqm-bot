// Package retrieval 生成本地索引和查询共用的规范词，无全局状态或外部依赖。
//
//	query := retrieval.Match("订单数据库")
package retrieval

import (
	"encoding/hex"
	"slices"
	"strings"
	"unicode"
)

// Terms 提取中文双字、三字和英文标识，用有界去重防止过长输入放大索引。
func Terms(s string, limit int) []string {
	seen := map[string]bool{}
	var out []string
	var word []rune
	// add 将分词结果限制在安全字符和条数内。
	add := func(v string) {
		if len(out) < limit && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	// 包含标点的技术名增加一个完整词键，避免 C++、C# 等被拆成单字后无法命中。
	for _, token := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune(".+#_-", r))
	}) {
		token = strings.Trim(token, ".-_")
		if len(token) > 1 && len(token) <= 64 && strings.ContainsAny(token, ".+#_-") {
			add("identifier" + hex.EncodeToString([]byte(token)))
		}
		if len(out) >= limit/2 {
			break
		}
	}
	var prev []rune
	for _, r := range strings.ToLower(s) + " " {
		if unicode.Is(unicode.Han, r) {
			if len(word) > 1 {
				add(string(word))
			}
			word = nil
			prev = append(prev, r)
			if len(prev) >= 2 {
				add(string(prev[len(prev)-2:]))
			}
			if len(prev) == 3 {
				add(string(prev))
				prev = prev[1:]
			}
		} else {
			prev = nil
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				if len(word) < 64 {
					word = append(word, r)
				}
			} else {
				if len(word) > 1 {
					add(string(word))
				}
				word = nil
			}
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// Match 只拼接本地生成的字母和数字词，不透传 FTS 运算符。
func Match(s string) string { return strings.Join(Terms(s, 32), " OR ") }

// Score 以相同分词复核候选，索引缺失时也能在有界窗口内匹配。
func Score(terms []string, title, body string) int {
	score := 0
	for _, v := range Terms(title, 128) {
		if slices.Contains(terms, v) {
			score += 3
		}
	}
	for _, v := range Terms(body, 2048) {
		if slices.Contains(terms, v) {
			score++
		}
	}
	return score
}
