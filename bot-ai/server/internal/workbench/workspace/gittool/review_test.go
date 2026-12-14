package gittool

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// reviewFixture 管理独立测试仓库、源 worktree 和目标检出。
type reviewFixture struct {
	// service 是测试用 Git 服务。
	service *Service
	// git 是具备 worktree 支持的真实 Git。
	git string
	// from 是源独立工作区的路径。
	from string
	// into 是目标检出的路径。
	into string
}

// newReviewFixture 创建两个同仓库的检出及一个共享基准。
func newReviewFixture(t *testing.T) reviewFixture {
	t.Helper()
	service := New(t.Context())
	t.Cleanup(service.Close)
	git := service.Check(t.Context(), "")
	if git.Status != Available {
		t.Skip("本机 Git 不可用")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fixture := reviewFixture{service: service, git: git.Path, from: filepath.Join(root, "任务 worktree"), into: filepath.Join(root, "目标 checkout")}
	if err := os.Mkdir(fixture.into, 0700); err != nil {
		t.Fatal(err)
	}
	fixture.run(t, fixture.into, "init", "--quiet", "--initial-branch=main", "--template=")
	fixture.run(t, fixture.into, "config", "--local", "user.name", "Worktree Test")
	fixture.run(t, fixture.into, "config", "--local", "user.email", "worktree@example.invalid")
	fixture.run(t, fixture.into, "config", "--local", "commit.gpgsign", "false")
	fixture.commit(t, fixture.into, "shared.txt", "base\n")
	fixture.run(t, fixture.into, "worktree", "add", "--quiet", "-b", "task", fixture.from, "HEAD")
	return fixture
}

// run 执行夹具自己的 Git 命令，失败时中止测试。
func (fixture reviewFixture) run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	result, err := run(t.Context(), fixture.git, dir, args...)
	if err != nil {
		t.Fatalf("%v: %v %s", args, err, result)
	}
	return strings.TrimSpace(result)
}

// commit 只提交指定夹具文件，保留其他状态。
func (fixture reviewFixture) commit(t *testing.T, dir, file, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	fixture.run(t, dir, "add", "--", file)
	fixture.run(t, dir, "commit", "--quiet", "-m", file)
}

// review 通过当前服务入口读取完整审查快照。
func (fixture reviewFixture) review(t *testing.T) Review {
	t.Helper()
	view, err := fixture.service.ReviewWorktree(t.Context(), fixture.from, fixture.into)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

// confirm 按已取得的快照请求实际合并。
func (fixture reviewFixture) confirm(t *testing.T, view Review) (Review, error) {
	t.Helper()
	return fixture.service.ConfirmWorktreeMerge(t.Context(), fixture.from, fixture.into, Confirmation{
		Key: view.Key, SourceCommit: view.Source.Commit, TargetCommit: view.Target.Commit,
	}, nil)
}

// TestReviewAndMergeWorktree 验证显式快进、陈旧确认、脏工作区及重复确认。
func TestReviewAndMergeWorktree(t *testing.T) {
	fixture := newReviewFixture(t)
	fixture.commit(t, fixture.from, "agent.txt", "task result\n")
	view := fixture.review(t)
	if view.State != PendingReview || !strings.Contains(view.Diff, "+task result") {
		t.Fatalf("待审查快照错误: %+v", view)
	}
	if tip := fixture.run(t, fixture.into, "rev-parse", "HEAD"); tip != view.Target.Commit {
		t.Fatalf("审查阶段变更了目标: %s", tip)
	}

	draft := filepath.Join(fixture.into, "untracked.txt")
	if err := os.WriteFile(draft, []byte("local\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := fixture.confirm(t, view); err != nil || result.State != TargetDirty {
		t.Fatalf("目标未提交改动应阻止合并: %+v %v", result, err)
	}
	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	fixture.commit(t, fixture.from, "more.txt", "new change\n")
	if _, err := fixture.confirm(t, view); !errors.Is(err, ErrReviewChanged) {
		t.Fatalf("过期确认: %v", err)
	}
	view = fixture.review(t)
	if result, err := fixture.confirm(t, view); err != nil || result.State != Merged || result.Target.Commit != view.Source.Commit {
		t.Fatalf("快进失败: %+v %v", result, err)
	}
	if err := os.WriteFile(filepath.Join(fixture.from, "draft.txt"), []byte("next draft\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := fixture.confirm(t, view); err != nil || result.State != Merged {
		t.Fatalf("重复确认应读到结果: %+v %v", result, err)
	}
}

// TestReviewReportsConflict 验证冲突不接触目标文件，处理后的独立改动可合并。
func TestReviewReportsConflict(t *testing.T) {
	fixture := newReviewFixture(t)
	fixture.commit(t, fixture.from, "shared.txt", "task line\n")
	fixture.commit(t, fixture.into, "shared.txt", "target line\n")
	view := fixture.review(t)
	result, err := fixture.confirm(t, view)
	if err != nil || result.State != MergeConflict || !slices.Contains(result.Conflicts, "shared.txt") {
		t.Fatalf("冲突结果错误: %+v %v", result, err)
	}
	if tip := fixture.run(t, fixture.into, "rev-parse", "HEAD"); tip != view.Target.Commit {
		t.Fatalf("冲突影响了目标提交: %s", tip)
	}
	if dirty := fixture.run(t, fixture.into, "status", "--porcelain"); dirty != "" {
		t.Fatalf("冲突影响了目标文件: %s", dirty)
	}
	if tip := fixture.run(t, fixture.from, "rev-parse", "HEAD"); tip != view.Source.Commit {
		t.Fatalf("冲突影响了源提交: %s", tip)
	}
}

// TestReviewMergesDivergedBranches 验证无冲突分支以两父提交合并。
func TestReviewMergesDivergedBranches(t *testing.T) {
	fixture := newReviewFixture(t)
	fixture.commit(t, fixture.from, "agent.txt", "task line\n")
	fixture.commit(t, fixture.into, "target.txt", "target line\n")
	view := fixture.review(t)
	result, err := fixture.confirm(t, view)
	if err != nil || result.State != Merged {
		t.Fatalf("三方合并失败: %+v %v", result, err)
	}
	if parents := fixture.run(t, fixture.into, "show", "-s", "--format=%P", "HEAD"); parents != view.Target.Commit+" "+view.Source.Commit {
		t.Fatalf("合并提交的父提交错误: %s", parents)
	}
}

// TestReviewRechecksTargetAndUsage 验证已变化的目标和正在使用的目录不会被更新。
func TestReviewRechecksTargetAndUsage(t *testing.T) {
	fixture := newReviewFixture(t)
	fixture.commit(t, fixture.from, "agent.txt", "task line\n")
	stale := fixture.review(t)
	fixture.commit(t, fixture.into, "target.txt", "new target\n")
	if _, err := fixture.confirm(t, stale); !errors.Is(err, ErrReviewChanged) {
		t.Fatalf("应重新审查已前移的目标: %v", err)
	}
	current := fixture.review(t)
	_, err := fixture.service.ConfirmWorktreeMerge(t.Context(), fixture.from, fixture.into, Confirmation{
		Key: current.Key, SourceCommit: current.Source.Commit, TargetCommit: current.Target.Commit,
	}, func(_, _ string) bool { return true })
	if !errors.Is(err, ErrReviewBusy) {
		t.Fatalf("应阻止仍在使用的目录: %v", err)
	}
	if tip := fixture.run(t, fixture.into, "rev-parse", "HEAD"); tip != current.Target.Commit {
		t.Fatalf("等待中的确认修改了目标: %s", tip)
	}
}

// TestReviewLineAnchorsUseActualOldAndNewPaths 验证重命名及发散目标的真实比较基准。
func TestReviewLineAnchorsUseActualOldAndNewPaths(t *testing.T) {
	fixture := newReviewFixture(t)
	oldPath, newPath := "旧文件 quote.txt", "新文件 quote.txt"
	if err := os.WriteFile(filepath.Join(fixture.into, oldPath), []byte("base line\n"+strings.Repeat("same unchanged content\n", 24)), 0600); err != nil {
		t.Fatal(err)
	}
	fixture.run(t, fixture.into, "add", "--", oldPath)
	fixture.run(t, fixture.into, "commit", "-qm", "review base")
	base := fixture.run(t, fixture.into, "rev-parse", "HEAD")
	fixture.run(t, fixture.from, "merge", "--ff-only", "main")
	fixture.run(t, fixture.from, "mv", "--", oldPath, newPath)
	fixture.commit(t, fixture.from, newPath, "replacement\n"+strings.Repeat("same unchanged content\n", 24))
	fixture.commit(t, fixture.into, "other.txt", "target only\n")
	view := fixture.review(t)
	if view.BaseCommit != base || view.BaseCommit == view.Target.Commit {
		t.Fatalf("base = %s; target = %s; want %s", view.BaseCommit, view.Target.Commit, base)
	}
	if len(view.Lines) != 2 {
		t.Fatalf("lines = %#v", view.Lines)
	}
	for index, want := range []struct {
		side          ReviewSide
		path, snippet string
	}{{ReviewBefore, oldPath, "base line"}, {ReviewAfter, newPath, "replacement"}} {
		line := view.Lines[index]
		patch := strings.Split(view.Diff, "\n")
		if line.LineAnchor != (LineAnchor{Side: want.side, Line: 1, Path: want.path}) ||
			line.Snippet != want.snippet || line.DisplayPath != newPath ||
			len(patch[line.PatchIndex]) == 0 || patch[line.PatchIndex][1:] != want.snippet {
			t.Fatalf("line = %+v; want %+v", line, want)
		}
	}
}

// TestReviewLinesRejectsTruncatedTail 只允许可完整解码的差异行作为锚点。
func TestReviewLinesRejectsTruncatedTail(t *testing.T) {
	patch := "diff --git a/a b/b\n--- \"a/old\\tname\"\n+++ \"b/new\\tname\"\n@@ -4 +7 @@\n-old\n+incomplete"
	lines := reviewLines(patch)
	if len(lines) != 1 || lines[0].LineAnchor != (LineAnchor{Side: ReviewBefore, Line: 4, Path: "old\tname"}) ||
		lines[0].DisplayPath != "new\tname" {
		t.Fatalf("lines = %#v", lines)
	}
}
