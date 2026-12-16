package workflow

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
)

// Single 为已有领域内独立结算的单个操作提供相同的并发控制和图入口。
// 调用者负责将真实结果持久化，执行失败直接传播。
//
// err := runtime.Single(ctx, "read", read)
func (r *Runtime) Single(ctx context.Context, id string, run func(context.Context) error) error {
	const uses = "single@1"
	reg, err := Register(Ability{Name: uses, Ports: graph.Ports{Out: map[string]string{"result": "ref"}}, Execute: func(ctx context.Context, _ graph.Node) (map[string]string, error) { return nil, run(ctx) }})
	if err != nil {
		return err
	}
	plan, err := reg.Compile(graph.Spec{SchemaVersion: 1, Version: 1, Key: id, Nodes: []graph.Node{{ID: id, Uses: uses}}, Outputs: map[string]string{"result": id + ".result"}})
	if err != nil {
		return err
	}
	return r.Run(ctx, plan, map[string]graph.State{}, reg.Execute, func(graph.Node, graph.State) error { return nil })
}
