// Package dialogue 提供有序消息、任务投影和命令幂等边界。数据库由宿主管理。
//
// repo := dialogue.New(db, nil)
// page, err := repo.Snapshot(ctx, dialogue.Main, 0)
package dialogue

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// Main 为置顶会话的固定作用域。
const Main = "main-bot"

// ErrMissing 表示对象不存在或不属于请求范围。
var ErrMissing = errors.New("会话、资料或任务不存在")

// Kind 是公开消息类型。
type Kind string

const (
	// User 用户输入。
	User Kind = "user"
	// Ack 已受理。
	Ack Kind = "ack"
	// Finding 阶段发现。
	Finding Kind = "finding"
	// Question 需要用户处理。
	Question Kind = "question"
	// Answer 进度查询答复。
	Answer Kind = "answer"
	// Final 正式结论。
	Final Kind = "final"
)

// Message 是会话中的单条已持久化发言。
type Message struct {
	// Proactive 仅由本机每日任务生成，普通发言留空。
	Proactive *DailyNote `json:"proactive,omitempty"`
	// ID 为去重键。
	ID string `json:"messageId"`
	// Scope 为会话范围。
	Scope string `json:"conversationId"`
	// Sequence 决定显示顺序。
	Sequence int64 `json:"sequence,string"`
	// TaskID 关联实际任务。
	TaskID string `json:"taskId,omitempty"`
	// ReplyTo 指向触发消息。
	ReplyTo string `json:"replyTo,omitempty"`
	// Kind 为消息类别。
	Kind Kind `json:"kind"`
	// Text 为公开正文。
	Text string `json:"text"`
	// At 为毫秒时间。
	At int64 `json:"at"`
	// Speaker 是发言身份快照。
	Speaker string `json:"speaker"`
}

// Page 携带同一快照内的消息、任务与游标。
type Page struct {
	// Messages 按正序排列。
	Messages []Message `json:"messages"`
	// Tasks 包含所有在途任务及本页关联任务。
	Tasks []task.View `json:"tasks"`
	// Before 为向前分页游标。
	Before int64 `json:"before,string"`
	// Cursor 用于后续事件订阅。
	Cursor int64 `json:"cursor,string"`
	// Preferences 为当前偏好。
	Preferences persona.Preferences `json:"preferences"`
}

// Result 是可重放的受理回执。
type Result struct {
	// Feedback 为首次受理时的可选待发快照。
	Feedback *conversation.PendingFeedback `json:"feedback,omitempty"`
	// ID 为命令唯一身份。
	ID string `json:"requestId"`
	// Scope 表示来源。
	Scope string `json:"conversationId"`
	// Messages 为新写入消息。
	Messages []Message `json:"messages"`
	// Task 为当时任务摘要。
	Task *task.View `json:"task,omitempty"`
	// Delivery 表示动作受理状态。
	Delivery task.Delivery `json:"delivery,omitempty"`
}

// Attachment 是对话内不可变文件版本。
type Attachment struct {
	// File 为发送所需引用。
	File task.File `json:"file"`
	// Name 为显示名。
	Name string `json:"name"`
	// Size 为字节数。
	Size int `json:"size"`
	// Media 为已检测类型。
	Media string `json:"type"`
}

// Fingerprint 对明确类型的受理参数生成稳定指纹。
func Fingerprint(v any) (string, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// Intent 仅将明确指令转交控制入口，歧义由上层结合引用处理。
func Intent(text string) task.Action {
	value := strings.Trim(strings.TrimSpace(text), "。？?!！")
	switch value {
	case "先停一下", "停止", "停止任务", "别做了", "先不用分析了", "取消任务", "停掉这个任务":
		return task.Stop
	case "暂停", "暂停一下":
		return task.Pause
	case "继续", "继续执行", "好的，继续":
		return task.Resume
	case "进度", "进度如何", "分析得怎么样了", "现在做到哪里了", "现在做到哪了", "做到哪了", "进展如何":
		return task.Query
	}
	for _, prefix := range []string{"同时看看", "顺便", "补充一下", "再加", "对了，", "只需要", "还有，"} {
		if strings.HasPrefix(value, prefix) {
			return task.Amend
		}
	}
	return ""
}
