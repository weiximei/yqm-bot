// Package desktoproutes 暴露 MyGo 壳使用的本机只读状态。
package desktoproutes

import (
	"context"
	"log"
	"net/http"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/taskstatus"
)

// TaskReader 将业务域的有界任务摘要适配到同一个桌面响应。
type TaskReader func(context.Context) ([]taskstatus.Task, error)

// RegisterTasks 装配任务接口。仅装配在持有 Desktop 数据目录身份的本机服务。
//
//	desktoproutes.RegisterTasks(mux, dataID, chat.DesktopTasks, agents.DesktopTasks, testing.DesktopTasks)
func RegisterTasks(mux *http.ServeMux, dataID string, sources ...TaskReader) {
	mux.HandleFunc("GET /api/v1/desktop/tasks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("X-Yqm-Desktop-Data-Id") != dataID {
			transport.WriteError(w, http.StatusForbidden, "Desktop 数据目录身份不匹配")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		tasks := make([]taskstatus.Task, 0)
		for _, read := range sources {
			items, err := read(ctx)
			if err != nil {
				log.Printf("读取 Desktop 任务摘要失败: %v", err)
				transport.WriteError(w, http.StatusServiceUnavailable, "暂时无法读取本机任务")
				return
			}
			tasks = append(tasks, items...)
		}
		taskstatus.Sort(tasks)
		w.Header().Set("X-Yqm-Desktop-Data-Id", dataID)
		transport.WriteJSON(w, http.StatusOK, tasks)
	})
}
