package workflow

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
)

// TestArtifactGraph 在完全无会话、无模型时实际计算示例 B，并从已完成的检查点复用输出。
func TestArtifactGraph(t *testing.T) {
	file := []byte("artifact")
	spec := graph.Spec{SchemaVersion: 1, Version: 1, Key: "artifact-check", Inputs: map[string]string{"artifact": "blobRef"}, Outputs: map[string]string{"manifest": "manifest.result"}}
	read := graph.Ports{In: map[string]string{"file": "blobRef"}, Out: map[string]string{"result": "ref"}}
	started := make(chan string, 2)
	release := make(chan struct{})
	calls := 0
	var manifest string
	states := map[string]graph.State{}
	var abilities []Ability
	for _, id := range []string{"digest", "size"} {
		spec.Nodes = append(spec.Nodes, graph.Node{ID: id, Uses: id + "@1", In: map[string]string{"file": "input.artifact"}})
		abilities = append(abilities, Ability{Name: id + "@1", Ports: read, Execute: func(ctx context.Context, n graph.Node) (map[string]string, error) {
			started <- n.ID
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			value := strconv.Itoa(len(file))
			if id == "digest" {
				value = fmt.Sprintf("%x", sha256.Sum256(file))
			}
			return map[string]string{"result": value}, nil
		}})
	}
	spec.Nodes = append(spec.Nodes, graph.Node{ID: "manifest", Uses: "merge@1", In: map[string]string{"digest": "digest.result", "size": "size.result"}})
	abilities = append(abilities, Ability{Name: "merge@1", Ports: graph.Ports{In: map[string]string{"digest": "ref", "size": "ref"}, Out: read.Out}, Execute: func(context.Context, graph.Node) (map[string]string, error) {
		calls++
		manifest = states["digest"].Values["result"] + ":" + states["size"].Values["result"]
		return nil, nil
	}})
	reg, err := Register(abilities...)
	if err != nil {
		t.Fatal(err)
	}
	p, err := reg.Compile(spec)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	runtime := New()
	saved := func(graph.Node, graph.State) error { return nil }
	done := make(chan error, 1)
	go func() { done <- runtime.Run(ctx, p, states, reg.Execute, saved) }()
	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("独立分支未并行")
		}
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := runtime.Run(ctx, p, states, reg.Execute, saved); err != nil || calls != 1 || manifest != fmt.Sprintf("%x:8", sha256.Sum256(file)) {
		t.Fatal(err, calls, manifest)
	}
}

// TestDrain 验证暂停时保留已启动工作，恢复只启动尚未领取的节点。
func TestDrain(t *testing.T) {
	spec := graph.Spec{SchemaVersion: 1, Version: 1, Key: "two", Nodes: []graph.Node{{ID: "first", Uses: "read@1"}, {ID: "later", Uses: "read@1"}}, Outputs: map[string]string{"a": "first.x", "b": "later.x"}}
	plan, err := graph.Compile(spec, map[string]graph.Ports{"read@1": {Out: map[string]string{"x": "ref"}}})
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]graph.State{}
	runtime := New()
	execute := func(ctx context.Context, n graph.Node) (map[string]string, error) { return nil, ctx.Err() }
	err = runtime.Run(t.Context(), plan, states, execute, func(n graph.Node, _ graph.State) error {
		if n.ID == "later" {
			return ErrDeferred
		}
		return nil
	})
	if !errors.Is(err, ErrDeferred) || states["first"].Phase != graph.Succeeded || states["later"].Phase != graph.Ready {
		t.Fatal(err, states)
	}
	if err = runtime.Run(t.Context(), plan, states, execute, func(graph.Node, graph.State) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

// TestEffectPolicy 验证外部操作不自动重试，幂等查询失败也不会造成二次发送。
func TestEffectPolicy(t *testing.T) {
	calls := 0
	failed := errors.New("未确认")
	execute := func(context.Context, graph.Node) (map[string]string, error) { calls++; return nil, failed }
	temporary := func(error) bool { return true }
	registry, err := Register(Ability{Name: "send@1", Execute: execute, Temporary: temporary},
		Ability{Name: "known@1", Effect: Idempotent, Execute: execute, Lookup: func(context.Context, graph.Node) (map[string]string, bool, error) {
			return map[string]string{"result": "saved"}, true, nil
		}},
		Ability{Name: "unknown@1", Effect: Idempotent, Execute: execute, Temporary: temporary, Lookup: func(context.Context, graph.Node) (map[string]string, bool, error) { return nil, false, failed }})
	if err != nil {
		t.Fatal(err)
	}
	if effect, _, ok := registry.Describe("send@1"); !ok || effect != External {
		t.Fatal(effect)
	}
	for _, name := range []string{"send@1", "unknown@1"} {
		if _, err := registry.Execute(t.Context(), graph.Node{Uses: name}); !errors.Is(err, failed) {
			t.Fatal(err)
		}
	}
	result, err := registry.Execute(t.Context(), graph.Node{Uses: "known@1"})
	if err != nil || calls != 1 || result["result"] != "saved" {
		t.Fatal(err, calls, result)
	}
}
