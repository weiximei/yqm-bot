// Package graph 编译有界依赖图。编译和推进只消费调用者提供的值，不持有执行资源。
//
// plan, err := graph.Compile(spec, registry)
// if err != nil { return err }
// ready, err := plan.Advance(states)
package graph

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Phase 是计划修订内单个节点的检查点。
type Phase string

const (
	// Pending 等待前驱。
	Pending Phase = "pending"
	// Ready 满足所有依赖。
	Ready Phase = "ready"
	// Running 已登记执行尝试。
	Running Phase = "running"
	// Waiting 等待人工或外部输入。
	Waiting Phase = "waiting"
	// RetryWait 等待退避到期。
	RetryWait Phase = "retry_wait"
	// Cancelling 等待执行器退出。
	Cancelling Phase = "cancelling"
	// Unknown 操作送达情况待核对。
	Unknown Phase = "unknown"
	// Succeeded 输出已确认。
	Succeeded Phase = "succeeded"
	// Failed 已确认失败。
	Failed Phase = "failed"
	// Cancelled 已确认取消。
	Cancelled Phase = "cancelled"
	// Skipped 条件不满足。
	Skipped Phase = "skipped"
	// Blocked 必需前驱无法完成。
	Blocked Phase = "blocked"
)

// Spec 定义模板及公开端口，输入类型和执行器均由宿主登记。
type Spec struct {
	// SchemaVersion 目前只接受 1。
	SchemaVersion int `json:"schemaVersion"`
	// Key 是模板标识。
	Key string `json:"key"`
	// Version 是模板正版本。
	Version int `json:"version"`
	// Inputs 是外部端口名和类型。
	Inputs map[string]string `json:"inputs"`
	// Nodes 是模板顺序。
	Nodes []Node `json:"nodes"`
	// Outputs 是最终交付端口。
	Outputs map[string]string `json:"outputs"`
}

// Node 表示一次能力调用；输入和控制依赖自动去重。
type Node struct {
	// ID 在图内唯一。
	ID string `json:"id"`
	// Uses 是带版本的注册名。
	Uses string `json:"uses"`
	// In 把必需输入映射至前驱端口。
	In map[string]string `json:"in,omitempty"`
	// OneOf 对互斥分支选择唯一成功输出。
	OneOf map[string][]string `json:"oneOf,omitempty"`
	// After 是附加的必需控制依赖。
	After []string `json:"after,omitempty"`
	// When 可按命名出口选择分支。
	When *Condition `json:"when,omitempty"`
	// Limit 标明耗尽轮数时报告评审上限。
	Limit bool `json:"reviewLimit,omitempty"`
	// Fingerprint 是宿主为实际参数、资源及权限计算的摘要。
	Fingerprint string `json:"fingerprint,omitempty"`
}

// Condition 仅允许比较声明过的离散值。
type Condition struct {
	// Port 是上游命名出口。
	Port string `json:"port"`
	// Equals 是必须匹配的枚举值。
	Equals string `json:"equals"`
}

// Ports 由执行器登记，编译期核对输入输出类型。
type Ports struct {
	// In 必填端口和类型。
	In map[string]string
	// Out 可供引用的输出类型。
	Out map[string]string
	// Choices 可作为分支条件的端口及枚举值。
	Choices map[string][]string
}

// State 是可独立序列化的节点进度。
type State struct {
	// Phase 是已提交的最近阶段。
	Phase Phase
	// Values 保存用于条件选择的离散结果。
	Values map[string]string
}

// Plan 是校验后的稳定拓扑序与依赖索引。
type Plan struct {
	// Order 按原始顺序打破同层平局。
	Order []Node
	// deps 包含数据依赖、条件及显式控制依赖。
	deps map[string][]string
	// choices 保存可用的枚举出口。
	choices map[string][]string
	// outputs 是交付所需的节点。
	outputs map[string]bool
	// hashes 保存绑定上游来源后的传递指纹。
	hashes map[string][32]byte
}

// name 限制节点和端口标识，防止路径歧义。
var name = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_-]{0,95}$")

// ability 要求能力拥有稳定正版本。
var ability = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_.-]*@[1-9][0-9]*$")

// ErrInvalid 表示定义、端口或检查点无效。
var ErrInvalid = errors.New("工作流定义或检查点无效")

// ErrReviewLimit 表示评审轮数已耗尽。
var ErrReviewLimit = errors.New("review_limit")

// Compile 冻结拓扑并拒绝未知执行器、端口、循环和超限输入。
func Compile(spec Spec, registry map[string]Ports) (*Plan, error) {
	if spec.SchemaVersion != 1 || spec.Key == "" || spec.Version < 1 || len(spec.Nodes) == 0 || len(spec.Nodes) > 64 || len(spec.Outputs) == 0 {
		return nil, ErrInvalid
	}
	encoded, err := json.Marshal(spec)
	if err != nil || len(encoded) > 256<<10 {
		return nil, ErrInvalid
	}
	// 冻结调用者可能继续编辑的字典和切片。
	var frozen Spec
	if err = json.Unmarshal(encoded, &frozen); err != nil {
		return nil, err
	}
	spec = frozen
	plan := &Plan{choices: map[string][]string{}, outputs: map[string]bool{}, deps: map[string][]string{}, hashes: map[string][32]byte{}}
	ports := map[string]Ports{"input": {Out: spec.Inputs}}
	for key, t := range spec.Inputs {
		if !name.MatchString(key) || t == "" {
			return nil, ErrInvalid
		}
	}
	for _, n := range spec.Nodes {
		desc, ok := registry[n.Uses]
		if _, exists := ports[n.ID]; !name.MatchString(n.ID) || exists || !ok || len(n.In)+len(n.OneOf) != len(desc.In) {
			return nil, fmt.Errorf("%w: %s (%s)", ErrInvalid, n.ID, n.Uses)
		}
		if !ability.MatchString(n.Uses) {
			return nil, ErrInvalid
		}
		for k, v := range desc.Out {
			if !name.MatchString(k) || v == "" {
				return nil, ErrInvalid
			}
		}
		for k, vs := range desc.Choices {
			if desc.Out[k] == "" || len(vs) == 0 {
				return nil, ErrInvalid
			}
			seen := map[string]bool{}
			for _, v := range vs {
				if v == "" || seen[v] {
					return nil, ErrInvalid
				}
				seen[v] = true
			}
			plan.choices[n.ID+"."+k] = slices.Clone(vs)
		}
		ports[n.ID] = desc
	}
	edges := 0
	for _, n := range spec.Nodes {
		seen := map[string]bool{}
		for _, id := range n.After {
			if _, ok := ports[id]; !ok || id == "input" {
				return nil, ErrInvalid
			}
			seen[id] = true
		}
		for key, typ := range ports[n.ID].In {
			refs, one := n.OneOf[key]
			if !one {
				refs = []string{n.In[key]}
			}
			if !name.MatchString(key) || len(refs) == 0 || typ == "" {
				return nil, ErrInvalid
			}
			for _, ref := range refs {
				id, port, _ := strings.Cut(ref, ".")
				if ports[id].Out[port] != typ {
					return nil, fmt.Errorf("%w: %s.%s <- %s", ErrInvalid, n.ID, key, ref)
				}
				if id != "input" {
					seen[id] = true
				}
			}
		}
		if c := n.When; c != nil {
			id, port, _ := strings.Cut(c.Port, ".")
			found := false
			for _, v := range ports[id].Choices[port] {
				if v == c.Equals {
					found = true
				}
			}
			if !found || ports[id].Out[port] == "" {
				return nil, ErrInvalid
			}
			seen[id] = true
		}
		for id := range seen {
			plan.deps[n.ID] = append(plan.deps[n.ID], id)
		}
		sort.Strings(plan.deps[n.ID])
		edges += len(seen)
	}
	if edges > 256 {
		return nil, ErrInvalid
	}
	for len(plan.Order) < len(spec.Nodes) {
		start := len(plan.Order)
		for _, n := range spec.Nodes {
			if _, done := plan.hashes[n.ID]; done {
				continue
			}
			upstream := make([][32]byte, 0, len(plan.deps[n.ID]))
			for _, id := range plan.deps[n.ID] {
				if h, ok := plan.hashes[id]; ok {
					upstream = append(upstream, h)
				}
			}
			if len(upstream) != len(plan.deps[n.ID]) {
				continue
			}
			data, err := json.Marshal([]any{n, upstream})
			if err != nil {
				return nil, err
			}
			plan.hashes[n.ID] = sha256.Sum256(data)
			plan.Order = append(plan.Order, n)
		}
		if len(plan.Order) == start {
			return nil, fmt.Errorf("%w: 存在循环依赖", ErrInvalid)
		}
	}
	required := map[string]bool{}
	for key, ref := range spec.Outputs {
		if !name.MatchString(key) {
			return nil, ErrInvalid
		}
		id, port, _ := strings.Cut(ref, ".")
		if id == "input" || ports[id].Out[port] == "" {
			return nil, ErrInvalid
		}
		required[id] = true
		plan.outputs[id] = true
	}
	for i := len(plan.Order) - 1; i >= 0; i-- {
		id := plan.Order[i].ID
		if !required[id] {
			return nil, fmt.Errorf("%w: 未引用的节点 %s", ErrInvalid, id)
		}
		for _, dep := range plan.deps[id] {
			required[dep] = true
		}
	}
	return plan, nil
}

// Reusable 仅在节点及全部前驱执行指纹相同且已有结果时允许复用。
func (p *Plan) Reusable(previous *Plan, id string, state State) bool {
	hash, ok := p.hashes[id]
	return ok && previous != nil && previous.hashes[id] == hash && state.Phase == Succeeded
}

// Advance 按拓扑推进依赖与分支，返回可领取节点；未知阶段拒绝推进。
func (p *Plan) Advance(states map[string]State) ([]Node, error) {
	if states == nil {
		return nil, ErrInvalid
	}
	for id, state := range states {
		if _, ok := p.hashes[id]; !ok {
			return nil, ErrInvalid
		}
		if state.Phase == Skipped && p.outputs[id] {
			return nil, ErrInvalid
		}
	}
	var ready []Node
	for _, n := range p.Order {
		state := states[n.ID]
		switch state.Phase {
		case "", Pending, Ready:
			phase, err := p.next(n, states)
			if err != nil {
				return nil, err
			}
			if phase == Skipped && p.outputs[n.ID] {
				return nil, ErrInvalid
			}
			states[n.ID] = State{Phase: phase}
			if phase == Ready {
				ready = append(ready, n)
			}
		case Running, Waiting, RetryWait, Cancelling, Unknown, Succeeded, Failed, Cancelled, Skipped, Blocked:
		default:
			return nil, ErrInvalid
		}
	}
	return ready, nil
}

// next 计算单个节点的全部必需依赖与互斥分支。
func (p *Plan) next(n Node, states map[string]State) (Phase, error) {
	for _, id := range p.deps[n.ID] {
		switch states[id].Phase {
		case Failed, Cancelled, Blocked:
			return Blocked, nil
		case Succeeded, Skipped:
		default:
			return Pending, nil
		}
	}
	if c := n.When; c != nil {
		id, port, _ := strings.Cut(c.Port, ".")
		value, ok := states[id].Values[port]
		if states[id].Phase == Skipped {
			return Skipped, nil
		}
		if !ok || !slices.Contains(p.choices[c.Port], value) {
			return "", ErrInvalid
		}
		if value != c.Equals {
			return Skipped, nil
		}
	}
	for _, id := range n.After {
		if states[id].Phase == Skipped {
			return Blocked, nil
		}
	}
	for _, ref := range n.In {
		id, _, _ := strings.Cut(ref, ".")
		if states[id].Phase == Skipped {
			return Blocked, nil
		}
	}
	for _, refs := range n.OneOf {
		count := 0
		for _, ref := range refs {
			id, _, _ := strings.Cut(ref, ".")
			if id == "input" || states[id].Phase == Succeeded {
				count++
			}
		}
		if count == 0 && n.Limit {
			return "", ErrReviewLimit
		}
		if count != 1 {
			return "", fmt.Errorf("%w: %s 分支结果不唯一", ErrInvalid, n.ID)
		}
	}
	return Ready, nil
}
