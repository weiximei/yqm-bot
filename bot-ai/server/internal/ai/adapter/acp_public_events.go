package adapter

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// commandSnapshotBytes 为 Web 的 512 KiB 流式事件上限预留外层字段和已转义文本的空间。
const commandSnapshotBytes = 480 << 10

// InspectCommands 通过隔离临时会话查看当前连接声明的命令，无模型请求或历史写入。
// 不支持 ACP 命令的连接返回空列表，启动失败返回可展示的错误。
//
//	commands, err := adapter.InspectCommands(ctx, model, selectedModel)
func InspectCommands(ctx context.Context, model ai.Model, selectedModel string) ([]ai.NativeCommand, error) {
	empty := []ai.NativeCommand{}
	local, ok := WithAgentTools(model).(*acpModel)
	if !ok {
		return empty, nil
	}
	dir, err := os.MkdirTemp("", "yqm-acp-commands-")
	if err != nil {
		return nil, ai.ErrUnavailable
	}
	defer os.RemoveAll(dir)
	return inspectACPCommands(ctx, local, dir, selectedModel)
}

// inspectACPCommands 读取指定工作目录的首份 ACP 命令，支持启动早到事件和主动取消。
func inspectACPCommands(ctx context.Context, local *acpModel, dir, selectedModel string) ([]ai.NativeCommand, error) {
	startup, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	commands := make(chan []ai.NativeCommand, 1)
	client := &textACPClient{commandsSink: commands}
	opened, err := local.openSession(startup, dir, client)
	if err != nil {
		if startup.Err() != nil {
			return nil, startup.Err()
		}
		return nil, err
	}
	defer opened.close()
	if selectedModel != "" && selectedModel != local.model {
		if _, err := local.applyOptions(startup, opened.connection, opened.session, ai.Preferences{Model: selectedModel}); err != nil {
			return nil, err
		}
	}
	if err := client.bind(opened.session.SessionId); err != nil {
		return nil, err
	}
	// 个别适配器在建会话回执后才发送目录。没有通知时返回空列表，由聊天流接收后续更新。
	timer := time.NewTimer(1500 * time.Millisecond)
	defer timer.Stop()
	select {
	case items := <-commands:
		return items, nil
	case <-startup.Done():
		return nil, startup.Err()
	case <-timer.C:
		return []ai.NativeCommand{}, nil
	}
}

// updateCommands 保留适配器公布的原始调用名称。超出传输空间时保留上次目录，
// 避免部分目录被误认为完整快照。调用方持有客户端锁。
func (c *textACPClient) updateCommands(session acp.SessionId, commands []acp.AvailableCommand) error {
	if session == "" || (c.session != "" && session != c.session) {
		return nil
	}
	if c.session == "" && len(c.earlyCommands) >= 4 {
		if _, exists := c.earlyCommands[session]; !exists {
			return nil
		}
	}
	items := make([]ai.NativeCommand, 0, len(commands))
	seen := make(map[string]bool, cap(items))
	for _, command := range commands {
		valid := isCLIInvocationName(command.Name)
		if strings.HasPrefix(command.Name, "$") {
			valid = c.codexSkills && isCodexSkillCommand(command.Name)
		}
		if !valid || seen[command.Name] {
			continue
		}
		seen[command.Name] = true
		item := ai.NativeCommand{Name: command.Name, Description: publicToolText(command.Description, 240)}
		if command.Input != nil && command.Input.Unstructured != nil {
			item.Hint = publicToolText(command.Input.Unstructured.Hint, 120)
		}
		items = append(items, item)
	}
	// 单次公布只交付完整目录，且编码后的目录可以和其所属轮次放在同一帧。
	if encoded, err := json.Marshal(items); err != nil || len(encoded) > commandSnapshotBytes {
		return nil
	}
	if c.session == "" {
		if c.earlyCommands == nil {
			c.earlyCommands = make(map[acp.SessionId][]ai.NativeCommand)
		}
		c.earlyCommands[session] = items
		return nil
	}
	c.failure = c.publishCommands(items)
	return c.failure
}

// publishCommands 按当前客户端用途交付命令快照。调用者持有客户端锁。
func (c *textACPClient) publishCommands(items []ai.NativeCommand) error {
	if c.commandsSink != nil {
		select {
		case c.commandsSink <- items:
		default:
		}
	}
	if c.consent != nil {
		return c.consent.Publish(ai.NativeEvent{Kind: ai.NativeCommands, Commands: items})
	}
	return nil
}

// publicPlan 将 ACP 完整计划投影为有界公开快照。未知状态跳过，客户端以本次快照替换旧计划。
func publicPlan(entries []acp.PlanEntry) []ai.NativePlanEntry {
	result := make([]ai.NativePlanEntry, 0, min(32, len(entries)))
	for _, entry := range entries[:min(32, len(entries))] {
		var state ai.ExecutionState
		switch entry.Status {
		case acp.PlanEntryStatusPending:
			state = ai.ExecutionPending
		case acp.PlanEntryStatusInProgress:
			state = ai.ExecutionRunning
		case acp.PlanEntryStatusCompleted:
			state = ai.ExecutionCompleted
		default:
			continue
		}
		if value := publicToolText(entry.Content, 320); value != "" {
			result = append(result, ai.NativePlanEntry{Text: value, State: state})
		}
	}
	return result
}

// publicNotice 只保留 ACP 用户可见的短标题和描述。未知等级不进入回复。
func publicNotice(update *acp.SessionUpdateNotice) *ai.NativeSessionNotice {
	notice := ai.NativeSessionNotice{Title: publicToolText(update.Title, 160)}
	if notice.Title == "" {
		return nil
	}
	switch update.Severity {
	case acp.NoticeSeverityInfo:
		notice.Level = ai.NativeNoticeInfo
	case acp.NoticeSeverityWarning:
		notice.Level = ai.NativeNoticeWarning
	case acp.NoticeSeverityError:
		notice.Level = ai.NativeNoticeError
	default:
		return nil
	}
	if update.Description != nil {
		notice.Description = publicToolText(*update.Description, 640)
	}
	return &notice
}
