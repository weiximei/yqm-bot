package adapter

import (
	"encoding/json"
	"testing"
)

// TestPiUsageTotal 保留工具报告的输入与缓存计量，且区分零金额及缺报。
func TestPiUsageTotal(t *testing.T) {
	var total piUsageTotal
	total.add(json.RawMessage(`{"usage":{"input":40,"output":5,"cacheRead":20,"cacheWrite":10,"cost":{"total":0.001234}}}`))
	total.add(json.RawMessage(`{"usage":{"input":5,"output":3,"cacheRead":5,"cost":{"total":0}}}`))
	got := total.result()
	if got == nil || got.Input != 80 || got.Output != 8 || got.Cached == nil || *got.Cached != 25 ||
		got.CostMicroUSD() == nil || *got.CostMicroUSD() != 1234 {
		t.Fatalf("Pi 用量合计错误: %+v", got)
	}
	total.add(json.RawMessage(`{"usage":{"input":2,"output":1}}`))
	got = total.result()
	if got == nil || got.Input != 82 || got.Output != 9 || got.CostMicroUSD() != nil {
		t.Fatalf("部分费用被误报为完整费用: %+v", got)
	}
}
