package center

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// fixture 创建含中文空格路径、二进制模板、空目录和脚本的个人库。
func fixture(t *testing.T) (*Service, string, Item) {
	t.Helper()
	root := t.TempDir()
	ctx := t.Context()
	db, err := sqlite.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	l := skills.New(root)
	dir := filepath.Join(root, "skill", "weekly")
	if err = os.MkdirAll(filepath.Join(dir, "空 目录"), 0700); err != nil {
		t.Fatal(err)
	}
	for file, data := range map[string]string{"SKILL.md": "# 周报\n\n任务说明", "模板 1": "\x00原内容", "check.sh": "#!/bin/sh\nexit 0"} {
		if err = os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(ctx, db, l)
	if err != nil {
		t.Fatal(err)
	}
	s.ResolveTarget = func(_ context.Context, v contract.Target) (contract.Target, error) { return v, nil }
	started := time.Now()
	items, err := s.List(ctx)
	if err != nil || len(items) != 1 {
		t.Fatal(err, items)
	}
	t.Log("首次登记耗时", time.Since(started))
	return s, dir, items[0]
}

// begin 模拟聊天受理事务，失败回滚不得进入真实执行。
func begin(t *testing.T, s *Service, a *Attempt) {
	t.Helper()
	tx, err := s.repo.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = Register(t.Context(), tx, a); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// TestPublication 验证外部修改、预览冲突、权限变化、旧版重试与回滚。
func TestPublication(t *testing.T) {
	ctx := t.Context()
	s, dir, first := fixture(t)
	target := contract.Target{Owner: "bot"}
	sel, err := s.Resolve(ctx, target, "$platform:weekly 本周", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "模板 1"), []byte("新版"), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx)
	if err != nil || list[0].Pending == nil || list[0].VersionID != first.VersionID {
		t.Fatal(err, list)
	}
	release := Release{Action: Publish, Expected: first.VersionID, Digest: list[0].Pending.Digest}
	if runtime.GOOS != "windows" {
		if err = os.Chmod(filepath.Join(dir, "check.sh"), 0700); err != nil {
			t.Fatal(err)
		}
		if !errors.Is(s.Release(ctx, first.SkillID, release), skills.ErrStale) {
			t.Fatal("执行位变化必须使旧预览失效")
		}
		list, err = s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		release.Digest = list[0].Pending.Digest
	}
	if err = s.Release(ctx, first.SkillID, release); err != nil {
		t.Fatal(err)
	}
	if err = s.Release(ctx, first.SkillID, release); !errors.Is(err, skills.ErrStale) {
		t.Fatal(err)
	}
	// 客户端只能回传公开引用，不能指定内部解析结果。
	external := &contract.Selection{Mode: contract.Explicit, Items: sel.Items}
	if _, err = s.Resolve(ctx, target, "任务", sel); !errors.Is(err, skills.ErrInput) {
		t.Fatal("不得接受客户端伪造的接收上下文")
	}
	if _, err = s.Resolve(ctx, target, "任务", external); !errors.Is(err, skills.ErrStale) {
		t.Fatal("新请求不能悄悄使用过期版本")
	}
	a := s.AttemptFor("queued", target, sel)
	begin(t, s, a)
	now := time.Now()
	_, bundle, err := s.Prepare(ctx, a, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("排队版本准备耗时", time.Since(now))
	staged, clear, err := bundle.Stage(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer clear()
	if raw, err := os.ReadFile(filepath.Join(staged, "模板 1")); err != nil || string(raw) != "\x00原内容" {
		t.Fatal(err, string(raw))
	}
	if _, err = os.Stat(filepath.Join(staged, "空 目录")); err != nil {
		t.Fatal(err)
	}
	a.Finish(ctx, true)
	a.Finish(ctx, false)
	if err = s.Rate(ctx, a.ID, Corrected); err != nil {
		t.Fatal(err)
	}
	uses, err := s.Uses(ctx, "queued")
	if err != nil || len(uses) != 1 || uses[0].Phase != Delivered || uses[0].Feedback != Corrected {
		t.Fatal(err, uses)
	}
	past, err := s.Versions(ctx, first.SkillID)
	if err != nil || len(past) != 2 {
		t.Fatal(err, past)
	}
	if err = s.Release(ctx, first.SkillID, Release{Action: Rollback, Expected: past[0].VersionID, Previous: first.VersionID}); err != nil {
		t.Fatal(err)
	}
	current, err := s.List(ctx)
	if err != nil || current[0].Pending != nil || current[0].Retained == nil || current[0].Retained.Digest != release.Digest || current[0].Digest != first.Digest || current[0].VersionID == first.VersionID {
		t.Fatal(err, current)
	}
	var size int
	if err = s.repo.db.QueryRow("SELECT sum(length(bundle)) FROM skill_versions").Scan(&size); err != nil {
		t.Fatal(err)
	}
	t.Log("三次发布存档总字节", size)
}

// TestPolicy 兼容旧请求，拒绝冲突、越权和过期范围。
func TestPolicy(t *testing.T) {
	ctx := t.Context()
	s, _, v := fixture(t)
	target := contract.Target{Owner: "bot", Conversation: "thread", Workspace: "project"}
	personal := Policy{Scope: "user", Rules: []Rule{{SkillID: v.SkillID, Mode: Default}}}
	if err := s.Bind(ctx, target, personal); err != nil {
		t.Fatal(err)
	}
	if err := s.Bind(ctx, target, personal); !errors.Is(err, skills.ErrStale) {
		t.Fatal(err)
	}
	catalog, err := s.CatalogFor(ctx, target)
	if err != nil || len(catalog.Defaults) != 1 {
		t.Fatal(catalog, err)
	}
	for _, in := range []*contract.Selection{nil, {Mode: contract.None}} {
		if sel, err := s.Resolve(ctx, target, "任务", in); err != nil || sel != nil {
			t.Fatal(sel, err)
		}
	}
	inherit := &contract.Selection{Mode: contract.Inherit, Preview: catalog.Preview}
	selection, err := s.Resolve(ctx, target, "任务", inherit)
	if err != nil || selection.Items[0].SkillID != v.SkillID {
		t.Fatal(selection, err)
	}
	if err = s.Bind(ctx, target, Policy{Scope: "workspace:other"}); !errors.Is(err, skills.ErrInput) {
		t.Fatal(err)
	}
	a := s.AttemptFor("revoked", target, selection)
	begin(t, s, a)
	if err = s.Bind(ctx, target, Policy{Scope: "workspace:project", Rules: []Rule{{Mode: Deny, SkillID: v.SkillID}}}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []*contract.Selection{{Mode: contract.Explicit, Items: selection.Items}, inherit, nil} {
		if _, err = s.Resolve(ctx, target, "$platform:weekly", in); err == nil {
			t.Fatal("显式快捷词不得绕过禁用")
		}
	}
	if _, _, err = s.Prepare(ctx, a, true, nil); err == nil {
		t.Fatal("排队后撤权仍可交付")
	}
	a.Finish(ctx, false)
	if err = s.Rate(ctx, a.ID, Adopted); err == nil {
		t.Fatal("阻断的调用不得标记采纳")
	}
	if _, err = s.Resolve(ctx, contract.Target{Owner: "group", Member: "bot"}, "$platform:weekly", nil); err != nil {
		t.Fatal(err)
	}
}

// TestIdentityAndRecovery 同名重建不复用旧绑定，未知结果不重放。
func TestIdentityAndRecovery(t *testing.T) {
	ctx := t.Context()
	s, _, v := fixture(t)
	target := contract.Target{Owner: "owner"}
	sel, err := s.Resolve(ctx, target, "$platform:weekly", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bind(ctx, target, Policy{Scope: "user", Rules: []Rule{{Mode: Default, SkillID: v.SkillID}}}); err != nil {
		t.Fatal(err)
	}
	a := s.AttemptFor("interrupted", target, sel)
	begin(t, s, a)
	if _, _, err = s.Prepare(ctx, a, false, nil); err == nil {
		t.Fatal("文本通道不可丢附件")
	}
	if err = s.repo.recover(ctx); err != nil {
		t.Fatal(err)
	}
	uses, err := s.Uses(ctx, "interrupted")
	if err != nil || uses[0].Phase != Unknown {
		t.Fatal(err, uses)
	}
	d, err := s.library.Detail(ctx, v.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Delete(ctx, v.Slug, d.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = s.library.Publish(ctx, skills.Package{ID: v.Slug, Files: []skills.File{{Path: skills.MainFile, Data: []byte("# 重建")}}}, skills.SourceImported); err != nil {
		t.Fatal(err)
	}
	current, err := s.List(ctx)
	if err != nil || current[0].SkillID == v.SkillID {
		t.Fatal(err, current)
	}
	if _, err = s.Resolve(ctx, target, "任务", &contract.Selection{Mode: contract.Explicit, Items: sel.Items}); err == nil {
		t.Fatal("旧引用误跳至新包")
	}
	rules, err := s.Bindings(ctx)
	if err != nil || len(rules) != 1 || len(rules[0].Rules) != 0 {
		t.Fatal(rules, err)
	}
	rules[0].Rules = []Rule{{SkillID: current[0].SkillID, Mode: Recommend}}
	if err = s.Bind(ctx, target, rules[0]); err != nil {
		t.Fatal(err)
	}
}

// TestConflict 覆盖同级冲突、手动快捷输入、纠错降级、固定版本与缺失依赖。
func TestConflict(t *testing.T) {
	ctx := t.Context()
	s, _, v := fixture(t)
	target := contract.Target{Owner: "bot"}
	if _, err := s.library.Publish(ctx, skills.Package{ID: "daily", Files: []skills.File{{Path: skills.MainFile, Data: []byte("# 日报")}}}, skills.SourceImported); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatal(err, list)
	}
	p := Policy{Scope: "user"}
	for _, item := range list {
		p.Rules = append(p.Rules, Rule{Mode: Default, SkillID: item.SkillID, VersionID: item.VersionID})
	}
	if err = s.Bind(ctx, target, p); err != nil {
		t.Fatal(err)
	}
	c, err := s.CatalogFor(ctx, target)
	if err != nil || len(c.Defaults) != 2 {
		t.Fatal(err, c)
	}
	in := &contract.Selection{Mode: contract.Inherit, Preview: c.Preview}
	if _, err = s.Resolve(ctx, target, "任务", in); !errors.Is(err, skills.ErrStale) {
		t.Fatal(err)
	}
	if other, err := s.Resolve(ctx, target, "/native", in); err != nil || other != nil {
		t.Fatal(other, err)
	}
	chosen, err := s.Resolve(ctx, target, "$platform:weekly 写", in)
	if err != nil || chosen.Items[0].VersionID != v.VersionID {
		t.Fatal(err, chosen)
	}
	a := s.AttemptFor("correction", target, chosen)
	begin(t, s, a)
	if _, _, err = s.Prepare(ctx, a, true, nil); err != nil {
		t.Fatal(err)
	}
	a.Finish(ctx, true)
	if err = s.Rate(ctx, a.ID, Corrected); err != nil {
		t.Fatal(err)
	}
	c, err = s.CatalogFor(ctx, target)
	if err != nil || len(c.Defaults) != 1 || c.Defaults[0].SkillID == v.SkillID {
		t.Fatal(err, c)
	}
	r := Release{Action: Publish, Expected: v.VersionID, Digest: v.Digest, Requires: Dependencies{File: "missing"}}
	if err = s.Release(ctx, v.SkillID, r); !errors.Is(err, skills.ErrMissing) {
		t.Fatal(err)
	}
	r.Requires = Dependencies{MCP: "missing"}
	if err = s.Release(ctx, v.SkillID, r); !errors.Is(err, skills.ErrInput) {
		t.Fatal("缺失服务器不应允许新发布", err)
	}
	// 模拟发布时已配置，随后服务器被删除；旧固定版本仍应可用。
	const serverID = "95d3b48a-b820-4511-9326-3c5627050ffc"
	s.ValidMCP = func(_ context.Context, id, tool string) bool { return id == serverID && tool == "weekly" }
	r.Requires = Dependencies{MCP: serverID, Tool: "weekly"}
	if err = s.Release(ctx, v.SkillID, r); err != nil {
		t.Fatal(err)
	}
	if locked, err := s.Resolve(ctx, target, "$platform:weekly", nil); err != nil || locked.Items[0].VersionID != v.VersionID {
		t.Fatal(locked, err)
	}
	rules, err := s.Bindings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rules[0].Rules = nil
	if err = s.Bind(ctx, target, rules[0]); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Resolve(ctx, target, "$platform:weekly", nil); !errors.Is(err, skills.ErrInput) {
		t.Fatal(err)
	}
}

// TestReplacedDirectory 防止执行端移走副本后清理误删同名新目录。
func TestReplacedDirectory(t *testing.T) {
	ctx := t.Context()
	s, _, v := fixture(t)
	b, err := s.library.ChatSkill(ctx, v.Slug)
	if err != nil {
		t.Fatal(err)
	}
	dir, clear, err := b.Stage(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer clear()
	if err = os.Rename(dir, dir+".original"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	clear()
	if _, err = os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}
