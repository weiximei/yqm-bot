package graph

import (
	"errors"
	"slices"
	"testing"
)

// TestAssessment 核实示例 A 的并行就绪集、资料变更范围和无效图拒绝。
func TestAssessment(t *testing.T) {
	source := Ports{In: map[string]string{"file": "textRef"}, Out: map[string]string{"result": "textRef"}}
	merge := Ports{In: map[string]string{"a": "textRef", "b": "textRef"}, Out: source.Out}
	registry := map[string]Ports{"read@1": source, "merge@1": merge}
	spec := Spec{SchemaVersion: 1, Key: "assessment", Version: 1, Inputs: map[string]string{"requirements": "textRef", "diff": "textRef", "report": "textRef"}, Outputs: map[string]string{"assessment": "summary.result"}}
	for i, id := range []string{"criteria", "code", "tests"} {
		spec.Nodes = append(spec.Nodes, Node{ID: id, Uses: "read@1", In: map[string]string{"file": "input." + []string{"requirements", "diff", "report"}[i]}})
	}
	spec.Nodes = append(spec.Nodes, Node{ID: "coverage", Uses: "merge@1", In: map[string]string{"a": "criteria.result", "b": "tests.result"}}, Node{ID: "summary", Uses: "merge@1", In: map[string]string{"a": "code.result", "b": "coverage.result"}})
	p, err := Compile(spec, registry)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]State{}
	ready, err := p.Advance(states)
	if err != nil || len(ready) != 3 {
		t.Fatalf("%+v %v", ready, err)
	}
	for _, n := range p.Order {
		states[n.ID] = State{Phase: Succeeded}
	}
	spec.Nodes[2].Fingerprint = "R2"
	q, err := Compile(spec, registry)
	if err != nil {
		t.Fatal(err)
	}
	reused, check, changed := q.Diff(p, states)
	if !slices.Equal(reused, []string{"criteria", "code"}) || len(check) != 0 || !slices.Equal(changed, []string{"tests", "coverage", "summary"}) {
		t.Fatal(reused, check, changed)
	}
	spec.Nodes[0].After = []string{"summary"}
	if _, err := Compile(spec, registry); !errors.Is(err, ErrInvalid) {
		t.Fatal("未拒绝环")
	}
	spec.Nodes[0].After = nil
	spec.Inputs["report"] = "blobRef"
	if _, err := Compile(spec, registry); !errors.Is(err, ErrInvalid) {
		t.Fatal("未拒绝端口不匹配")
	}
}

// TestReview 验证互斥出口、跳过后续轮次、非法出口和耗尽上限。
func TestReview(t *testing.T) {
	spec, err := Review(3)
	if err != nil {
		t.Fatal(err)
	}
	normal := Ports{In: map[string]string{"source": "textRef"}, Out: map[string]string{"result": "textRef"}}
	check := Ports{In: normal.In, Out: map[string]string{"result": "textRef", "verdict": "enum"}, Choices: map[string][]string{"verdict": {"pass", "revise"}}}
	p, err := Compile(spec, map[string]Ports{"review.check@1": check, "review.accept@1": normal, "review.revise@1": normal, "review.merge@1": normal})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"pass", "revise", "invalid"} {
		states := map[string]State{}
		for i := 0; i <= len(p.Order); i++ {
			ready, err := p.Advance(states)
			if err != nil {
				if v == "revise" && errors.Is(err, ErrReviewLimit) || v == "invalid" && errors.Is(err, ErrInvalid) {
					break
				}
				t.Fatal(err)
			}
			if len(ready) == 0 {
				if v != "pass" || states["merge"].Phase != Succeeded || states["check3"].Phase != Skipped {
					t.Fatal(states)
				}
				break
			}
			for _, n := range ready {
				states[n.ID] = State{Phase: Succeeded, Values: map[string]string{"verdict": v}}
			}
		}
	}
}

// TestExpansion 验证命名空间展开及递归拒绝。
func TestExpansion(t *testing.T) {
	s := Spec{SchemaVersion: 1, Key: "outer", Version: 1, Inputs: map[string]string{"x": "ref"}, Nodes: []Node{{ID: "sub", Uses: "sub@1", In: map[string]string{"x": "input.x"}}}, Outputs: map[string]string{"y": "sub.y"}}
	if _, err := Expand(s, map[string]Spec{"sub@1": s}); err == nil {
		t.Fatal("接受递归")
	}
	c := s
	c.Nodes = []Node{{ID: "sub", Uses: "read@1", In: map[string]string{"x": "input.x"}}}
	flat, err := Expand(s, map[string]Spec{"sub@1": c})
	if err != nil || flat.Outputs["y"] != "sub__sub.y" {
		t.Fatal(flat, err)
	}
	if _, err := Compile(flat, map[string]Ports{"read@1": {In: s.Inputs, Out: map[string]string{"y": "ref"}}}); err != nil {
		t.Fatal(err)
	}
}
