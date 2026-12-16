package feedback

import (
	"strings"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// TestMilestoneWindow 用固定时间核对首个阶段、相邻阶段、最后一步和中断后的反馈。
func TestMilestoneWindow(t *testing.T) {
	first := task.Step{Phase: task.Succeeded, TargetName: "需求分析"}
	next := task.Step{Phase: task.Running, TargetName: "技术评估"}
	r := task.Record{View: task.View{Phase: task.Running, At: 1000, Steps: []task.Step{first, next}}}
	p := persona.Default()
	start := r.At + (30 * time.Second).Milliseconds()
	if text := Milestone(r, p, first, start-1); text != "" {
		t.Fatal("普通模式过早播报", text)
	}
	if text := Milestone(r, p, first, start); !strings.Contains(text, first.TargetName) || !strings.Contains(text, "1 项") {
		t.Fatal("缺少已交付来源或剩余数量", text)
	}
	r.LastFeedback = start
	r.Steps[1].Phase = task.Succeeded
	r.Steps = append(r.Steps, task.Step{Phase: task.Queued, TargetName: "汇总"})
	later := start + time.Minute.Milliseconds()
	if text := Milestone(r, p, r.Steps[1], later-1); text != "" {
		t.Fatal("未合并近期反馈", text)
	}
	if text := Milestone(r, p, r.Steps[1], later); !strings.Contains(text, next.TargetName) {
		t.Fatal(text)
	}
	p.Frequency = persona.Focused
	if text := Milestone(r, p, r.Steps[1], later); text != "" {
		t.Fatal("专注模式意外播报", text)
	}
	p.Frequency = persona.Detailed
	if text := Milestone(r, p, r.Steps[1], start+1); text == "" {
		t.Fatal("详细模式遗漏已完成阶段")
	}
	if text := Milestone(r, p, r.Steps[2], later); text != "" {
		t.Fatal("排队中生成了结果", text)
	}
	r.StopIntent = true
	if text := Milestone(r, p, first, later); text != "" {
		t.Fatal("停止后仍生成阶段消息", text)
	}
	r.StopIntent = false
	r.Steps[2].Phase = task.Succeeded
	if text := Milestone(r, p, r.Steps[2], later); text != "" {
		t.Fatal("最后一项完成时应由最终消息结算", text)
	}
}
