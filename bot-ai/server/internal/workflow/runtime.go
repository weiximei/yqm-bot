// Package workflow 在宿主的检查点边界内运行图，执行器持有实际资源。
// 每个数据根创建一个 Runtime，关闭由调用者取消上下文并等待 Run 返回。
//
// runtime := workflow.New()
// err := runtime.Run(ctx, plan, states, execute, checkpoint)
package workflow

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
)

// Runtime 限制同一进程所有图同时执行的节点数。
type Runtime struct {
	// slots 仅在节点真正运行时持有，规划与等待输入不占子节点席位。
	slots chan struct{}
}

// New 返回八席共享运行时，单图最多同时启动三项。
func New() *Runtime { return &Runtime{slots: make(chan struct{}, 8)} }

// Execute 调用宿主校验后的能力，返回已确认的离散出口及执行结果。
type Execute func(context.Context, graph.Node) (map[string]string, error)

// Checkpoint 串行保存节点状态，调用者在返回前须完成持久化。
type Checkpoint func(graph.Node, graph.State) error

// outcome 是单次执行回到调度协程的有界结果。
type outcome struct {
	// node 是冻结的节点副本。
	node graph.Node
	// values 只含具名离散结果。
	values map[string]string
	// err 传递实际失败。
	err error
}

// ErrDeferred 表示宿主暂缓新领取，在途调用仍正常结算。
var ErrDeferred = errors.New("等待下一次调度")

// Run 按图依赖推进，领取成功后才调用外部能力。取消时先等在途执行结算。
func (r *Runtime) Run(ctx context.Context, plan *graph.Plan, states map[string]graph.State, execute Execute, save Checkpoint) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan outcome, 3)
	var failures error
	active := 0
	for {
		ready, err := plan.Advance(states)
		if err != nil {
			failures = errors.Join(failures, err)
			cancel()
		}
		if ctx.Err() != nil || errors.Is(failures, ErrDeferred) {
			ready = nil
		}
		if len(ready) == 0 && active == 0 {
			if failures != nil || ctx.Err() != nil {
				return errors.Join(failures, ctx.Err())
			}
			for _, n := range plan.Order {
				switch states[n.ID].Phase {
				case graph.Succeeded, graph.Skipped:
				default:
					return graph.ErrInvalid
				}
			}
			return nil
		}
		var slot chan struct{}
		if len(ready) > 0 && active < cap(results) {
			slot = r.slots
		}
		// 取消后仍读完在途结果，避免调用者释放执行器时还有未确认操作。
		var done <-chan struct{}
		if slot != nil {
			done = ctx.Done()
		}
		select {
		case <-done:
			continue
		case slot <- struct{}{}:
			n := ready[0]
			if ctx.Err() != nil {
				<-slot
				continue
			}
			state := graph.State{Phase: graph.Running}
			if err := save(n, state); err != nil {
				<-slot
				failures = errors.Join(failures, err)
				if !errors.Is(err, ErrDeferred) {
					cancel()
				}
				continue
			}
			states[n.ID] = state
			active++
			go func() {
				values, err := execute(ctx, n)
				<-r.slots
				results <- outcome{node: n, values: values, err: err}
			}()
		case result := <-results:
			active--
			phase := graph.Succeeded
			if result.err != nil {
				phase = graph.Failed
				if errors.Is(result.err, context.Canceled) {
					phase = graph.Cancelled
				}
				failures = errors.Join(failures, result.err)
			}
			state := graph.State{Phase: phase, Values: result.values}
			states[result.node.ID] = state
			if err := save(result.node, state); err != nil {
				failures = errors.Join(failures, err)
				cancel()
			}
		}
	}
}

// Registry 以版本化名称冻结执行器。重名和空实现使构造失败。
type Registry struct {
	// entries 在构造完成后只读。
	entries map[string]Ability
}

// Effect 限定失败后是否可以再次调用，未声明时采用最保守的外部操作级别。
type Effect string

const (
	// External 可能产生外部变更，不自动重试。
	External Effect = "external"
	// Pure 读取不可变数据或执行纯计算。
	Pure Effect = "pure"
	// Idempotent 按原操作键向目标查证后才允许再次调用。
	Idempotent Effect = "idempotent"
)

// Lookup 用节点绑定的稳定操作身份查询真实交付，错误表明无法确定，禁止继续调用。
type Lookup func(context.Context, graph.Node) (values map[string]string, found bool, err error)

// Ability 绑定编译端口和实际执行能力。
type Ability struct {
	// Name 为版本化名称。
	Name string
	// Ports 声明输入与结果。
	Ports graph.Ports
	// Effect 由宿主声明，模型不能改变副作用等级。
	Effect Effect
	// Timeout 是单个节点含退避的总上限，零沿用宿主期限。
	Timeout time.Duration
	// Temporary 仅允许已确认的瞬时错误。空值关闭重试。
	Temporary func(error) bool
	// Lookup 幂等策略必须提供原操作的查询入口。
	Lookup Lookup
	// Execute 是执行策略。
	Execute Execute
}

// Register 冻结本次运行使用的能力集合。
func Register(abilities ...Ability) (Registry, error) {
	reg := Registry{entries: make(map[string]Ability)}
	for _, a := range abilities {
		if a.Name == "" || a.Execute == nil || reg.entries[a.Name].Execute != nil {
			return Registry{}, graph.ErrInvalid
		}
		if a.Effect == "" {
			a.Effect = External
		}
		if a.Timeout < 0 || a.Effect != Pure && a.Effect != External && a.Effect != Idempotent || a.Effect == Idempotent && a.Lookup == nil {
			return Registry{}, graph.ErrInvalid
		}
		a.Ports.In = maps.Clone(a.Ports.In)
		a.Ports.Out = maps.Clone(a.Ports.Out)
		a.Ports.Choices = maps.Clone(a.Ports.Choices)
		for key, values := range a.Ports.Choices {
			a.Ports.Choices[key] = slices.Clone(values)
		}
		reg.entries[a.Name] = a
	}
	return reg, nil
}

// Describe 读取冻结策略的等级和超时，未知版本不提供默认执行器。
func (r Registry) Describe(name string) (Effect, time.Duration, bool) {
	a, ok := r.entries[name]
	return a.Effect, a.Timeout, ok
}

// Compile 仅允许已注册的执行器。
func (r Registry) Compile(spec graph.Spec) (*graph.Plan, error) {
	ports := make(map[string]graph.Ports, len(r.entries))
	for key, a := range r.entries {
		ports[key] = a.Ports
	}
	return graph.Compile(spec, ports)
}

// Execute 按冻结名称找到策略，拒绝未知版本。
func (r Registry) Execute(ctx context.Context, n graph.Node) (map[string]string, error) {
	a, ok := r.entries[n.Uses]
	if !ok {
		return nil, graph.ErrInvalid
	}
	if a.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, a.Timeout)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.Effect == External {
		return a.Execute(ctx, n)
	}
	var values map[string]string
	var unverified bool
	err := RetryRead(ctx, func() error {
		if a.Effect == Idempotent {
			foundValues, found, err := a.Lookup(ctx, n)
			if err != nil {
				unverified = true
				return err
			}
			if found {
				values = foundValues
				return nil
			}
		}
		var err error
		values, err = a.Execute(ctx, n)
		return err
	}, func(err error) bool {
		return !unverified && a.Temporary != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && a.Temporary(err)
	})
	return values, err
}

// RetryRead 仅重试宿主明确认定的瞬时只读错误，等待时响应取消。
func RetryRead(ctx context.Context, read func() error, temporary func(error) bool) error {
	for _, d := range []time.Duration{time.Second, 4 * time.Second} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := read(); err == nil || !temporary(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return read()
}
