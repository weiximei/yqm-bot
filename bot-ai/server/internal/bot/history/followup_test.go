package history

import (
	"strings"
	"testing"
)

// TestFollowupFragmentKeepsUnicodeBoundary 验证长回复截断时不会留下半个代理对。
func TestFollowupFragmentKeepsUnicodeBoundary(t *testing.T) {
	const pair = "🌱"
	text := strings.Repeat(pair, 3)
	if got := trimFollowupUTF16(text, 5, false); got != pair+pair {
		t.Fatalf("头部截断损坏字符：%q", got)
	}
	if got := trimFollowupUTF16(text, 5, true); got != pair+pair {
		t.Fatalf("尾部截断损坏字符：%q", got)
	}
}
