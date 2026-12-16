package space

import "testing"

// TestThreshold 检查未知值、跨阈值和恢复语义。
func TestThreshold(t *testing.T) {
	if Critical(-1) || !Critical(0) || !Critical((256<<20)-1) || Critical(256<<20) {
		t.Fatal("低空间边界错误")
	}
}
