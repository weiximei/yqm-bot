package agent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"github.com/google/uuid"
)

// SaveTerminalHistory 接收 PTY 服务确认过归属的公开轮次。首条消息和会话在同一事务保存。
//
//	save := agentService.SaveTerminalHistory // 绑定到 terminalhistory.HistoryCapture.Save
func (service *Service) SaveTerminalHistory(ctx context.Context, source terminalhistory.HistorySession, turns []terminalhistory.HistoryTurn) error {
	if len(turns) == 0 {
		return nil
	}
	if !conversation.ValidID(source.ID) || !ai.ValidProvider(source.Provider) {
		return conversation.ErrInput
	}
	now := time.Now().UnixMilli()
	type testingInput struct {
		turn  terminalhistory.HistoryTurn // 新登记的真实用户输入。
		prior []ai.Text                   // 事务中可见的先前公开发言。
	}
	var newInputs []testingInput
	err := service.repository.write(ctx, func(tx transaction) error {
		owner, deleted, err := tx.terminalOwner(ctx, source.ID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			directory, err := tx.directory(ctx, source.WorkspaceID)
			if err != nil {
				return err
			}
			if source.WorkspaceID != "" && directory != source.Directory {
				return conversation.ErrMissing
			}
			count, err := tx.sessionCount(ctx)
			if err != nil {
				return err
			}
			if count >= 100 {
				return fmt.Errorf("%w: Agent 工作台最多保留 100 个标签", conversation.ErrInput)
			}
			if err := tx.insertSession(ctx, Session{
				ID: source.ID, WorkspaceID: source.WorkspaceID, Provider: source.Provider,
				ConnectionID: source.ConnectionID, Kind: conversation.AgentSessionTerminal,
				Title: sessionTitle(turns[0].Request, directory),
			}, now); err != nil {
				return err
			}
		case err != nil:
			return err
		case owner.Kind != conversation.AgentSessionTerminal || owner.Provider != source.Provider ||
			owner.WorkspaceID != source.WorkspaceID || owner.ConnectionID != source.ConnectionID:
			return conversation.ErrDuplicate
		case deleted:
			// 删除后记录不再接收迟到的消息，原进入数据库的记录也不会被重建。
			return nil
		}
		if source.Resume.NativeID != "" {
			if err := tx.saveTerminalResume(ctx, source.ID, source.Resume); err != nil {
				return err
			}
		}
		for _, turn := range turns {
			if !validTerminalTurnID(turn.ID) || turn.Request == "" {
				return conversation.ErrInput
			}
			state := conversation.TurnWaitingReply
			if turn.Interrupted {
				state = conversation.TurnInterrupted
			} else if turn.Reply != "" {
				state = conversation.TurnCompleted
			}
			if service.terminalTestingCollector != nil {
				found, err := tx.hasTerminalInput(ctx, source.ID, turn.ID)
				if err != nil {
					return err
				}
				if !found {
					previous, err := tx.turns(ctx, source.ID, 6)
					if err != nil {
						return err
					}
					newInputs = append(newInputs, testingInput{turn: turn, prior: terminalTestingPrior(previous)})
				}
			}
			if err := tx.upsertTerminalTurn(ctx, source, turn, state, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && service.terminalTestingCollector != nil {
		for _, input := range newInputs {
			service.terminalTestingCollector(ctx, source.ID, input.turn.ID, input.turn.Request, input.turn.SubmittedAt, input.prior)
		}
	}
	return err
}

// terminalTestingPrior 仅把归档中的同会话用户消息和完整回复作为判定依据。
func terminalTestingPrior(turns []Turn) []ai.Text {
	prior := make([]ai.Text, 0, len(turns)*2)
	for _, turn := range turns {
		if turn.Request != "" {
			prior = append(prior, ai.Text{Role: ai.RoleUser, Body: turn.Request})
		}
		if turn.State == conversation.TurnCompleted && turn.Reply != "" {
			prior = append(prior, ai.Text{Role: ai.RoleAssistant, Body: turn.Reply})
		}
	}
	return prior
}

// validTerminalTurnID 接受归档适配器从原生消息身份派生的规范 UUID v5。
func validTerminalTurnID(value string) bool {
	const nameBasedVersion uuid.Version = 5
	id, err := uuid.Parse(value)
	return err == nil && id.String() == value && id.Variant() == uuid.RFC4122 && id.Version() == nameBasedVersion
}
