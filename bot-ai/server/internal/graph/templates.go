package graph

import (
	"fmt"
	"strings"
)

// Expand 将命名子图替换为父域内的节点，校验递归、嵌套和绑定。
// 返回值交给 Compile 核对最终端口，子图使用静态的输入绑定与单一出口引用。
//
// flat, err := graph.Expand(spec, templates)
func Expand(spec Spec, templates map[string]Spec) (Spec, error) {
	return expand(spec, templates, map[string]bool{}, 0)
}

// expand 在进入下一层之前限制深度，禁止子图从父域隐式读取资源。
func expand(spec Spec, templates map[string]Spec, path map[string]bool, depth int) (Spec, error) {
	if depth > 4 || len(spec.Nodes) > 64 || spec.SchemaVersion != 1 || spec.Version < 1 || len(spec.Outputs) == 0 {
		return Spec{}, ErrInvalid
	}
	result := spec
	result.Nodes = nil
	references := map[string]string{}
	owners := map[string][]string{}
	for _, n := range spec.Nodes {
		if _, ok := owners[n.ID]; ok || !name.MatchString(n.ID) || n.ID == "input" {
			return Spec{}, ErrInvalid
		}
		child, ok := templates[n.Uses]
		if !ok {
			owners[n.ID] = []string{n.ID}
			result.Nodes = append(result.Nodes, n)
			continue
		}
		if path[n.Uses] || n.When != nil || len(n.OneOf) > 0 || len(n.In) != len(child.Inputs) || !ability.MatchString(n.Uses) {
			return Spec{}, ErrInvalid
		}
		path[n.Uses] = true
		sub, err := expand(child, templates, path, depth+1)
		delete(path, n.Uses)
		if err != nil || len(sub.Nodes) == 0 || len(result.Nodes)+len(sub.Nodes) > 64 {
			return Spec{}, ErrInvalid
		}
		for key := range child.Inputs {
			if n.In[key] == "" {
				return Spec{}, ErrInvalid
			}
		}
		prefix := n.ID + "__"
		bind := func(ref string) string {
			if key, ok := strings.CutPrefix(ref, "input."); ok {
				return n.In[key]
			}
			return prefix + ref
		}
		for _, inner := range sub.Nodes {
			item := rewrite(inner, bind, func(id string) []string { return []string{prefix + id} })
			item.ID = prefix + inner.ID
			item.After = append(item.After, n.After...)
			item.Fingerprint = fmt.Sprintf("%q/%q/%q", n.Uses, n.Fingerprint, inner.Fingerprint)
			owners[n.ID] = append(owners[n.ID], item.ID)
			result.Nodes = append(result.Nodes, item)
		}
		for key, ref := range sub.Outputs {
			references[n.ID+"."+key] = bind(ref)
		}
	}
	resolve := func(ref string) string {
		if replacement, ok := references[ref]; ok {
			return replacement
		}
		return ref
	}
	for i, item := range result.Nodes {
		result.Nodes[i] = rewrite(item, resolve, func(id string) []string {
			if ids, ok := owners[id]; ok {
				return ids
			}
			return []string{id}
		})
	}
	result.Outputs = map[string]string{}
	for key, ref := range spec.Outputs {
		result.Outputs[key] = resolve(ref)
	}
	return result, nil
}

// rewrite 拷贝节点可变字段，避免模板在复用时被之前的展开污染。
func rewrite(n Node, bind func(string) string, after func(string) []string) Node {
	copy := n
	copy.In = map[string]string{}
	copy.OneOf = map[string][]string{}
	copy.After = nil
	for k, v := range n.In {
		copy.In[k] = bind(v)
	}
	for k, vs := range n.OneOf {
		for _, v := range vs {
			copy.OneOf[k] = append(copy.OneOf[k], bind(v))
		}
	}
	for _, id := range n.After {
		copy.After = append(copy.After, after(id)...)
	}
	if c := n.When; c != nil {
		copy.When = &Condition{Port: bind(c.Port), Equals: c.Equals}
	}
	return copy
}

// Review 生成有限评审模板。检查器输出合格正文或修正要求，最后一轮仍需修正时返回 review_limit。
// 宿主为 check、revise、accept 和 merge 注册对应的版本化执行器。
//
// spec, err := graph.Review(3)
func Review(maxIterations int) (Spec, error) {
	if maxIterations < 1 || maxIterations > 3 {
		return Spec{}, ErrInvalid
	}
	s := Spec{SchemaVersion: 1, Version: 1, Key: "review", Inputs: map[string]string{"source": "textRef"}, Outputs: map[string]string{"result": "merge.result"}}
	source := "input.source"
	var choices []string
	for i := 1; i <= maxIterations; i++ {
		check := fmt.Sprintf("check%d", i)
		accept := fmt.Sprintf("accept%d", i)
		test := Node{ID: check, Uses: "review.check@1", In: map[string]string{"source": source}}
		if i > 1 {
			test.When = &Condition{Port: fmt.Sprintf("check%d.verdict", i-1), Equals: "revise"}
		}
		s.Nodes = append(s.Nodes, test, Node{ID: accept, Uses: "review.accept@1", In: map[string]string{"source": check + ".result"}, When: &Condition{Port: check + ".verdict", Equals: "pass"}})
		choices = append(choices, accept+".result")
		if i < maxIterations {
			revise := fmt.Sprintf("revise%d", i)
			s.Nodes = append(s.Nodes, Node{ID: revise, Uses: "review.revise@1", In: map[string]string{"source": check + ".result"}, When: &Condition{Port: check + ".verdict", Equals: "revise"}})
			source = revise + ".result"
		}
	}
	s.Nodes = append(s.Nodes, Node{ID: "merge", Uses: "review.merge@1", OneOf: map[string][]string{"source": choices}, Limit: true})
	return s, nil
}

// Diff 以拓扑顺序区分可复用交付、未确认操作和需要重新计算的节点。
func (p *Plan) Diff(previous *Plan, states map[string]State) (reuse, verify, rebuild []string) {
	for _, n := range p.Order {
		state := states[n.ID]
		switch state.Phase {
		case Running, Waiting, Cancelling, Unknown:
			verify = append(verify, n.ID)
		case Succeeded:
			if p.Reusable(previous, n.ID, state) {
				reuse = append(reuse, n.ID)
				continue
			}
			fallthrough
		default:
			rebuild = append(rebuild, n.ID)
		}
	}
	return
}
