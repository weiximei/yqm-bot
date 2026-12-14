package testingworkbench

import "testing"

// TestLocatorRetestBatches 验证自动复测保留前置和收尾，跳过独立成员并重排已有截图基准。
func TestLocatorRetestBatches(t *testing.T) {
	oldStep := Step{Name: "订单状态", Phase: Verify, Action: Visible, Target: "order.old"}
	fixedStep := oldStep
	fixedStep.Target = "order.new"
	original := Run{
		Batches: []Batch{
			{AssetID: "unrelated-before", Reset: true},
			{AssetID: "prepare", Version: 1, Reset: true},
			{AssetID: "status", Version: 2, Bindings: map[string]string{"id": "{{orderId}}"}, Steps: []Step{oldStep}},
			{AssetID: "cleanup", Version: 3},
			{AssetID: "unrelated-after", Reset: true},
		},
		Baselines: []Baseline{
			{Batch: 0, RunID: "unrelated"},
			{Batch: 1, RunID: "setup"},
			{Batch: 2, RunID: "stale"},
			{Batch: 3, RunID: "cleanup"},
		},
	}
	batches, baselines := locatorRetestBatches(original, map[string]Asset{
		"status": {ID: "status", Revision: 5, Draft: Definition{Name: "修订草稿", Steps: []Step{fixedStep}}},
	}, []LocatorRepairChange{{AssetID: "status", Batch: 2, Before: oldStep.Target, After: fixedStep.Target}})
	if len(batches) != 3 || batches[0].AssetID != "prepare" || batches[2].AssetID != "cleanup" || !batches[0].Reset {
		t.Fatalf("复测须包含修订步骤的整个共享上下文，实际 %+v", batches)
	}
	batch := batches[1]
	if batch.AssetID != "status" || batch.Version != 0 || batch.Revision != 5 ||
		len(batch.Steps) != 1 || batch.Steps[0].Target != "order.new" || batch.Bindings["id"] != "{{orderId}}" {
		t.Fatalf("复测须使用修订草稿和原输入绑定，实际 %+v", batch)
	}
	if len(baselines) != 2 || baselines[0].Batch != 0 || baselines[0].RunID != "setup" ||
		baselines[1].Batch != 2 || baselines[1].RunID != "cleanup" {
		t.Fatalf("保留未修改步骤的截图基准并重排索引，实际 %+v", baselines)
	}
	if original.Batches[2].Version != 2 || original.Batches[2].Steps[0].Target != "order.old" || original.Baselines[1].Batch != 1 {
		t.Fatalf("原报告快照须保留，实际 %+v", original)
	}
}
