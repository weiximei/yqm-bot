package task

import (
	"errors"
	"testing"
)

// TestCommandOrdering 同一运行暂停后允许补充，用户停止后拒绝恢复和追加。
func TestCommandOrdering(t *testing.T) {
	v := Record{View: View{Version: 2, Phase: Running, RunID: "current"}}
	action := func(a Action) error {
		return v.Apply(Command{Action: a, Version: 2, RunID: "current", Text: "再检查第二章"})
	}
	if err := action(Pause); err != nil || v.Phase != Pausing {
		t.Fatal(v, err)
	}
	if err := action(Amend); err != nil || len(v.Instructions) != 1 || v.Phase != Pausing {
		t.Fatal(v, err)
	}
	v.Phase = Paused
	if err := action(Resume); err != nil || v.Phase != Queued {
		t.Fatal(v, err)
	}
	if err := action(Stop); err != nil || !v.StopIntent {
		t.Fatal(v, err)
	}
	for _, a := range []Action{Resume, Amend, Pause, Retry} {
		if err := action(a); !errors.Is(err, ErrConflict) {
			t.Fatal(a, err)
		}
	}
}

// TestRetryClosure 仅重建失效节点和依赖后继，保留独立交付以及旧运行关联。
func TestRetryClosure(t *testing.T) {
	r := Record{View: View{Phase: Failed, RunID: "old", Version: 4, Revision: 1, Steps: []Step{
		{ID: "A", NodeID: "requirements", Phase: Succeeded, Result: "结论"},
		{ID: "B", NodeID: "tests", Phase: Failed},
		{ID: "C", NodeID: "summary", Phase: Cancelled, After: []string{"requirements", "tests"}},
	}}}
	if err := r.Apply(Command{Action: Retry, RunID: "old", Version: 4, NodeID: "tests"}); err != nil {
		t.Fatal(err)
	}
	if r.RunID == "old" || r.RetryOf != "old" || r.Steps[0].Result != "结论" || r.Steps[1].ID == "B" || r.Steps[2].ID == "C" || r.Steps[2].Phase != Queued {
		t.Fatal(r)
	}
	if err := r.Apply(Command{Action: Stop, Version: 4, RunID: "old"}); !errors.Is(err, ErrConflict) {
		t.Fatal("旧操作修改了新运行")
	}
}

// TestTargetSelectionBoundary 核对新建或沿用必须与已经发布的选择一致，旧按钮不能再次消费。
func TestTargetSelectionBoundary(t *testing.T) {
	target := Target{Kind: Agent, Owner: "template", New: true}
	r := Record{View: View{Phase: Waiting, Reason: TargetRequired, TargetQuestion: "choose", Version: 5, RunID: "run", Choices: []Choice{{Label: "新建", Target: target}}}}
	c := Command{Action: SelectTarget, Question: "choose", Version: 5, RunID: "run", Target: &Target{Kind: Agent, Owner: "template"}}
	if err := r.Apply(c); !errors.Is(err, ErrConflict) || r.Request.Target != nil {
		t.Fatal("未经选择改用了原会话", r, err)
	}
	c.Target = &target
	if err := r.Apply(c); err != nil || r.Request.Target == nil || !r.Request.Target.New || r.Phase != Queued {
		t.Fatal(r, err)
	}
	if err := r.Apply(c); !errors.Is(err, ErrConflict) {
		t.Fatal("重复提交选择", err)
	}
}
