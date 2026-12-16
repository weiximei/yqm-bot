// Package consolidation 按原始任务归纳单范围复盘，不把摘要或模型重复输出算作验证。
//
//	ready := consolidation.Ready([]string{"a","b","c"},0)
package consolidation

import "strings"

// Ready 同条件、同顺序流程须三个已核验的独立任务且没有反例。
func Ready(origins []string, negative int) bool {
	seen := map[string]bool{}
	for _, id := range origins {
		if id != "" {
			seen[id] = true
		}
	}
	return negative == 0 && len(seen) >= 3
}

// Draft 生成仅供预览的 Markdown，保留适用条件与验证边界。
func Draft(condition, steps string, origins []string) string {
	return "# " + condition + "\n\n## 适用条件\n" + condition + "\n\n## 步骤\n" + steps + "\n\n## 验证边界\n仅在上述条件下由用户核验。其他场景须重新验证，执行时仍需原有授权。\n\n来源：" + strings.Join(origins, "、")
}
