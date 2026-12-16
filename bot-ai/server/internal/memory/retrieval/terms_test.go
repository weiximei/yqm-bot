package retrieval

import (
	"strings"
	"testing"
)

// TestTerms 验证短词、技术标识、查询运算符与长度限制。
func TestTerms(t *testing.T) {
	for _, s := range []string{"C++", "C#", "订单", "会话", "主题", "foo.bar", "user_id", "go-test"} {
		if Score(Terms("请查"+s, 32), s, "") <= 0 {
			t.Fatal(s)
		}
	}
	if Score(Terms("C++", 32), "C#", "") != 0 || Match("会") != "" {
		t.Fatal("短词混用")
	}
	if len(Terms(strings.Repeat("abc xyz ", 100), 1)) > 1 || strings.ContainsAny(Match("\"OR AND *()"), "\"*()") {
		t.Fatal("未限制语法")
	}
}
