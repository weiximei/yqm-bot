/** Agent 正文和项目侧栏共用的运行阶段。直接读取当前轮次，不持有连接或定时器。
 * @example const phase = agentRunPhase(liveTurn)
 * @example const state = agentHistoryTurnState(savedTurn)
 */
import { BotTurnState } from '@/pages/bot/types'
import type { AgentTurn } from '@/services/agent'
import { isNativeAuthorization } from '@/services/native-conversation'
import { AgentRunPhase, type AgentLiveTurn } from './types'

/** 阶段文案与实际收到的受理、连接和问答事件对应。 */
export const agentRunLabels: Record<AgentRunPhase, string> = {
  [AgentRunPhase.Sending]: '正在提交任务',
  [AgentRunPhase.Connecting]: '任务已受理，等待连接反馈',
  [AgentRunPhase.Waiting]: '已连接，等待首条更新',
  [AgentRunPhase.Working]: '正在处理任务',
  [AgentRunPhase.Permission]: '等待你授权',
  [AgentRunPhase.Answer]: '等待你回答',
  [AgentRunPhase.Stopping]: '正在停止并保存已收到的内容'
}

/** 从实际轮次事件确定当前运行阶段。
 * @param live 当前浏览器持有的轮次，可在不同会话切换时继续更新。
 * @returns 未开始或已结算时返回 undefined。
 */
export function agentRunPhase(live?: AgentLiveTurn): AgentRunPhase | undefined {
  if (!live || live.state) return undefined
  if (live.stopping) return AgentRunPhase.Stopping
  if (live.native?.question)
    return isNativeAuthorization(live.native.question.purpose)
      ? AgentRunPhase.Permission
      : AgentRunPhase.Answer
  if (live.reply || live.native?.executionRecords?.length) return AgentRunPhase.Working
  if (live.promptStarted) return AgentRunPhase.Waiting
  return live.accepted ? AgentRunPhase.Connecting : AgentRunPhase.Sending
}

/** 将终端归档和任意 ACP 连接的在途轮次归一到同一套历史状态。
 * @param turn Go 返回的已保存轮次。
 * @returns 尚无回复的活动轮次为等待回复，其它状态沿用服务确认值。
 */
export function agentHistoryTurnState(turn: AgentTurn): BotTurnState {
  return turn.state === BotTurnState.Running && !turn.reply ? BotTurnState.WaitingReply : turn.state
}
