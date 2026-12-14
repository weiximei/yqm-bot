package testingworkbench

import (
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/taskstatus"
)

// TestDesktopTasksUsesPersistedRun 确认进度和定位来自真实持久报告，任务完成后更新分类。
func TestDesktopTasksUsesPersistedRun(t *testing.T) {
	service, executor, project, asset := setupService(t)
	ctx := t.Context()
	run, err := service.StartRun(ctx, Start{
		ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, AssetID: asset.ID, Version: 1, Viewport: Desktop,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, service, run.ID, Running)
	read := func(state taskstatus.State, steps int) {
		t.Helper()
		items, err := service.DesktopTasks(ctx)
		if err != nil || len(items) != 1 {
			t.Fatalf("任务摘要 = %+v, %v", items, err)
		}
		item := items[0]
		if item.ID != run.ID || item.Owner != project.ID || item.Source != taskstatus.Testing ||
			item.State != state || item.Steps != 1 || item.Completed != steps || item.Detail != "独立测试项目 · QA" {
			t.Fatalf("运行投影未与报告匹配: %+v", item)
		}
	}
	read(taskstatus.Running, 0)
	executor.release <- struct{}{}
	awaitStatus(t, service, run.ID, Passed)
	read(taskstatus.Done, 1)
}
