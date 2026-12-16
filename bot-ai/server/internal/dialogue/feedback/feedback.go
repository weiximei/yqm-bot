// Package feedback 将已提交的步骤状态转换为用户可见事实，不发起执行。
//
// status := feedback.Progress(record.View)
package feedback

import (
	"fmt"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// Progress 汇总真实状态与阻塞；不估算模型完成百分比。
func Progress(v task.View) string {
	if !v.Live() {
		return v.Summary
	}
	switch v.Phase {
	case task.Accepted, task.Planning:
		return "已收到请求，正在梳理任务。"
	case task.Paused:
		return "已暂停，可以随时继续。"
	case task.Pausing:
		return "正在等待当前步骤到达暂停点。"
	case task.Stopping:
		return "正在停止，等待执行结束。"
	}
	if v.Reason == task.Material {
		return "正在等你补充文档。"
	}
	var parts []string
	for _, s := range v.Steps {
		switch s.Phase {
		case task.Succeeded:
			parts = append(parts, s.TargetName+" 已完成")
		case task.Running:
			parts = append(parts, s.TargetName+" 正在执行")
		case task.Waiting:
			parts = append(parts, s.TargetName+" "+s.Note)
		case task.Failed:
			parts = append(parts, s.TargetName+" 执行失败")
		}
	}
	if len(parts) == 0 {
		return "任务已排队。"
	}
	return strings.Join(parts, "，") + "。"
}

// Milestone 只在有新的真实结果并达到频率限制时生成阶段消息。
func Milestone(r task.Record, p persona.Preferences, step task.Step, now int64) string {
	if !r.Live() || r.StopIntent || step.Phase != task.Succeeded || p.Frequency == persona.Focused {
		return ""
	}
	if p.Frequency != persona.Detailed && (now-r.At < 30000 || r.LastFeedback > 0 && now-r.LastFeedback < time.Minute.Milliseconds()) {
		return ""
	}
	left := 0
	for _, s := range r.Steps {
		if s.Phase == task.Queued || s.Phase == task.Running || s.Phase == task.Waiting {
			left++
		}
	}
	if left == 0 {
		return ""
	}
	return fmt.Sprintf("%s 已完成，结果已保存。还有 %d 项待处理。", step.TargetName, left)
}
