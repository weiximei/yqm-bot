package conversation

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestWorkspaceAdmissionUsesPhysicalDirectory 验证同一目录的登记别名及并发请求共用占用。
func TestWorkspaceAdmissionUsesPhysicalDirectory(t *testing.T) {
	budget := NewBudget()
	root := t.TempDir()
	alias := root
	if runtime.GOOS != "windows" {
		alias = filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(root, alias); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		release func()
		err     error
	}
	var wait sync.WaitGroup
	start := make(chan struct{})
	results := make(chan result, 2)
	for index, path := range []string{root, alias} {
		wait.Go(func() {
			owner := WorkspaceAgent
			if index == 1 {
				owner = WorkspaceTerminal
			}
			<-start
			release, err := budget.ReserveWorkspaces(owner, WorkspaceTarget{Directory: path})
			results <- result{release: release, err: err}
		})
	}
	close(start)
	wait.Wait()
	close(results)
	var accepted, denied int
	for result := range results {
		if result.err == nil {
			accepted++
			defer result.release()
			continue
		}
		var occupied WorkspaceOccupied
		if !errors.As(result.err, &occupied) {
			t.Fatalf("并发拒绝应保留目录冲突：%v", result.err)
		}
		denied++
	}
	if accepted != 1 || denied != 1 {
		t.Fatalf("同一目录应只受理一次：受理 %d，拒绝 %d", accepted, denied)
	}
	separate, err := budget.ReserveWorkspaces(WorkspaceBot, WorkspaceTarget{Directory: t.TempDir()})
	if err != nil {
		t.Fatalf("独立目录应可同时受理：%v", err)
	}
	separate()
}

// TestTaskWorkspaceLeaseKeepsIndependentTasksParallel 验证同一任务互斥、独立任务并行及维护结算。
func TestTaskWorkspaceLeaseKeepsIndependentTasksParallel(t *testing.T) {
	budget := NewBudget()
	first, err := budget.TryTaskWorkspace("first")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := budget.TryTaskWorkspace("first"); !errors.Is(err, ErrBusy) {
		t.Fatalf("任务执行中应拒绝重入：%v", err)
	}
	second, err := budget.TryTaskWorkspace("second")
	if err != nil {
		t.Fatal(err)
	}
	if release := budget.TryMaintenance(); release != nil {
		t.Fatal("任务未结算时不应发起维护")
	}
	second()
	first()
	maintenance := budget.TryMaintenance()
	if maintenance == nil {
		t.Fatal("任务已结算后应允许维护")
	}
	defer maintenance()
	if _, err := budget.TryTaskWorkspace("first"); !errors.Is(err, ErrBusy) {
		t.Fatalf("维护时不应受理任务：%v", err)
	}
}

// TestTerminalSharesModelBudget 验证终端占用同一额度，工具维护等待进程结束，Git 可继续核对独立目录。
func TestTerminalSharesModelBudget(t *testing.T) {
	budget := NewBudget()
	terminal, ok := budget.TryAcquireTerminal()
	if !ok {
		t.Fatal("空闲时终端应取得模型额度")
	}
	var turns []func()
	for range 3 {
		release, ok := budget.TryAcquire()
		if !ok {
			t.Fatal("终端占用一席，仍应有三席供轮次使用")
		}
		turns = append(turns, release)
	}
	if _, ok := budget.TryAcquire(); ok {
		t.Fatal("终端与轮次合计应受四席额度限制")
	}
	for _, release := range turns {
		release()
	}
	if release := budget.TryMaintenance(); release != nil {
		t.Fatal("工具维护必须等待原生终端退出")
	}
	workspace := budget.TryWorkspaceMaintenance()
	if workspace == nil {
		t.Fatal("项目维护应在锁内核对相关目录，不能被其他终端独占")
	}
	if _, ok := budget.TryAcquireTerminal(); ok {
		t.Fatal("项目维护期间应拒绝新终端")
	}
	workspace()
	terminal()
	maintenance := budget.TryMaintenance()
	if maintenance == nil {
		t.Fatal("终端退出后应允许工具维护")
	}
	maintenance()
}

// TestWorkspaceActivityIncludesBothOwners 验证活动计数按真实路径聚合并在注销后恢复。
func TestWorkspaceActivityIncludesBothOwners(t *testing.T) {
	budget := NewBudget()
	root, err := ai.WorkspacePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "child")
	bot := budget.TrackWorkspace(root, WorkspaceBot)
	agent := budget.TrackWorkspace(root, WorkspaceAgent)
	if view := budget.WorkspaceActivity(child); view != (WorkspaceActivity{Bot: 1, Agent: 1}) {
		t.Fatalf("子目录活动应涵盖父目录：%+v", view)
	}
	if view := budget.WorkspaceActivity(root + "-other"); view != (WorkspaceActivity{}) {
		t.Fatalf("相同字符串前缀不能视为目录重叠：%+v", view)
	}
	bot()
	agent()
	if view := budget.WorkspaceActivity(root); view != (WorkspaceActivity{}) {
		t.Fatalf("结算后仍有活动：%+v", view)
	}
}
