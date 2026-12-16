package builtin_test

import (
	"context"
	"encoding/json"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"net/http"
	"strings"
	"testing"
)

// TestIndependentPackages 无测试工作台依赖，验证独立资源、组合包、真实代理、升级与撤销。
func TestIndependentPackages(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	db, e := sqlite.Open(ctx, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	target := contract.Target{Owner: "bot", Conversation: "session", Connection: "test"}
	svc := mcpservers.New(db, dir)
	defer svc.Gate.Close()
	svc.Target = func(context.Context, contract.Target) (contract.Target, error) { return target, nil }
	c, e := center.New(ctx, db, skills.New(dir))
	if e != nil {
		t.Fatal(e)
	}
	c.ResolveTarget = svc.Target
	svc.SkillAvailable = c.AvailableFor
	c.HasMCP = func(context.Context, contract.Target, string) bool { return true }
	files := []skills.File{{Path: "SKILL.md", Data: []byte("# 独立包\n\n官方说明")}}
	schema := map[string]any{"type": "object", "additionalProperties": false}
	invoke := func(ctx context.Context, scope builtin.Scope, _ json.RawMessage) (any, error) {
		if scope.CallID == "" || scope.Target != target || scope.Turn != "turn" {
			t.Error("真实身份丢失")
		}
		return map[string]any{}, ctx.Err()
	}
	tool := builtin.Tool{Declaration: &mcp.Tool{Name: "echo", InputSchema: schema, OutputSchema: schema}, ReadOnly: true, Handle: invoke}
	tools := map[string]builtin.Tool{"echo": tool}
	a := builtin.Package{ID: "docs", Name: "示例技能", Version: "1", SkillID: uuid.NewString(), Files: files}
	b := builtin.Package{ID: "echo", Name: "示例工具", Version: "1", ServerID: uuid.NewString(), Tools: tools}
	d := builtin.Package{ID: "combo", Name: "组合", Version: "1", ServerID: uuid.NewString(), SkillID: uuid.NewString(), Tools: tools, Files: files, Requires: "echo"}
	if e = builtin.Register(ctx, []builtin.Package{a, b, d}, svc, c); e != nil {
		t.Fatal(e)
	}
	for _, p := range []builtin.Package{a, d} {
		selection, e := c.Resolve(ctx, target, "$builtin:"+p.ID+" 任务", nil)
		if e != nil || selection.Items[0].SkillID != p.SkillID {
			t.Fatal(e)
		}
		if _, e = c.Resolve(ctx, target, "$platform:"+p.ID+" 任务", nil); e == nil {
			t.Fatal("个人别名冒用内置来源")
		}
	}
	for _, p := range []builtin.Package{b, d} {
		entries, e := svc.List(ctx)
		if e != nil {
			t.Fatal(e)
		}
		for _, entry := range entries {
			if entry.ID != p.ServerID {
				continue
			}
			current, e := svc.SavePolicy(ctx, entry.ID, entry.Revision, policy.Rules{"echo": {Digest: entry.Check.Digests["echo"], Bots: []string{"bot"}, ReadOnly: true}})
			if e != nil {
				t.Fatal(e)
			}
			sel, e := svc.Select(ctx, target, nil, "$mcp:"+policy.Alias(entry.ID), nil)
			if e != nil {
				t.Fatal(e)
			}
			servers, e := svc.Prepare(ctx, target, "turn", sel)
			if e != nil || len(servers) != 1 {
				t.Fatal(e)
			}
			proxy := servers[0]
			req, e := http.NewRequestWithContext(ctx, http.MethodPost, proxy.URL, strings.NewReader(`{"jsonrpc":"2.0","method":"tools/call","id":1,"params":{"name":"echo","arguments":{}}}`))
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Authorization", proxy.Credentials["Authorization"])
			response, e := http.DefaultClient.Do(req)
			if e != nil {
				t.Fatal(e)
			}
			data, e := io.ReadAll(response.Body)
			response.Body.Close()
			if e != nil || !strings.Contains(string(data), "result") {
				t.Fatal(string(data), e)
			}
			if p.ID == d.ID {
				picked, err := c.Resolve(ctx, target, "$builtin:combo 查看", nil)
				if err != nil {
					t.Fatal(err)
				}
				scope := builtin.Scope{Skill: picked.Items[0], Target: target, Selection: sel.Items[0]}
				if !svc.Authorized(ctx, scope) {
					t.Fatal("有效技能与授权未通过")
				}
				if err = c.Bind(ctx, target, center.Policy{Scope: "user", Rules: []center.Rule{{SkillID: p.SkillID, Mode: center.Deny}}}); err != nil {
					t.Fatal(err)
				}
				if svc.Authorized(ctx, scope) {
					t.Fatal("停用技能后仍能确认")
				}
				scope.Skill = contract.Ref{}
				if !svc.Authorized(ctx, scope) {
					t.Fatal("独立工具授权被改变")
				}
			}
			if p.ID == b.ID {
				// 用户允许私聊不等于允许群聊。单独授权后仍需检查改派后的执行者。
				group := contract.Target{Owner: "group", Member: target.Owner, Conversation: "members", Connection: target.Connection}
				allowed := func() bool {
					entries, err := svc.Catalog(ctx, group)
					if err != nil {
						t.Fatal(err)
					}
					for _, item := range entries {
						if item.Server == entry.ID {
							return len(item.Tools) == 1
						}
					}
					t.Fatal("缺少内置项")
					return false
				}
				if allowed() {
					t.Fatal("私聊授权被群继承")
				}
				current, e = svc.SavePolicy(ctx, current.ID, current.Revision, policy.Rules{"echo": {Digest: entry.Check.Digests["echo"], Bots: []string{target.Owner}, Groups: []string{group.Owner}, ReadOnly: true}})
				if e != nil || !allowed() {
					t.Fatal("群授权未生效", e)
				}
				group.Member = "other"
				if allowed() {
					t.Fatal("改派后沿用旧成员授权")
				}
				if _, e = svc.SavePolicy(ctx, current.ID, current.Revision, nil); e != nil {
					t.Fatal(e)
				}
				if _, e = svc.Prepare(ctx, target, "turn", sel); e == nil {
					t.Fatal("撤权后选择仍有效")
				}
			}
		}
	}
	d.Version = "2"
	d.Tools = map[string]builtin.Tool{"echo": {Declaration: tool.Declaration, Handle: invoke}}
	if e = builtin.Register(ctx, []builtin.Package{d}, svc, c); e != nil {
		t.Fatal(e)
	}
	if sel, e := svc.Select(ctx, target, nil, "", nil); e != nil || sel != nil {
		t.Fatal("风险变化应撤销旧授权", e)
	}
	d.Tools = tools
	if e = builtin.Register(ctx, []builtin.Package{d}, svc, c); e == nil {
		t.Fatal("同版异文未拒绝")
	}
}
