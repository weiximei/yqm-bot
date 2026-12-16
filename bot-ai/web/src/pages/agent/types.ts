import type { PendingFeedback } from '@/services/native-feedback'
import type { BotTurnState } from '@/pages/bot/types'
import type { NativeCardState } from '@/services/native-conversation'

/** Agent 页签的新建类型，聊天写入 SQLite，终端由 Go 管理。 */
export enum AgentTabKind {
  /** 持久化对话。 */ Chat = 'chat',
  /** 原生进程视图。 */ Terminal = 'terminal'
}

/** 侧栏会话范围，待处理只包含正在等待用户反馈的会话。 */
export enum AgentFilter {
  /** 全部可见会话。 */ All = 'all',
  /** 仍在执行的会话。 */ Running = 'running',
  /** 当前需要用户授权或回答。 */ Pending = 'pending'
}

/** 本机项目登记方式。 */
export enum AgentProjectAction {
  /** 在明确指定的父目录下新建项目。 */ Create = 'create',
  /** 登记已存在的本机目录。 */ Open = 'open'
}
/** Agent 会话的浏览器流状态，各会话单独接收和结算。 */
export interface AgentLiveTurn {
  /** 尚未收到第一段正文时可补读的消息引用。 */ feedback?: PendingFeedback
  /** 本轮稳定 UUID。 */ id: string
  /** 当前已发送的任务正文。 */ request: string
  /** 已收到的公开正文增量。 */ reply: string
  /** Go 是否已受理。 */ accepted: boolean
  /** 受理后等待具体结果期间显示的服务回执。 */ acknowledgement?: string
  /** ACP 是否已完成连接并提交任务。 */ promptStarted: boolean
  /** 浏览器提交任务的 Unix 毫秒。 */ startedAt: number
  /** 用户已请求停止，等待 Go 结算。 */ stopping: boolean
  /** 原生问题、追加和工具动作。 */ native?: NativeCardState
  /** Go 确认结算后短暂保留，直到历史读回。 */ state?: BotTurnState
}

/** 当前 Agent 流向用户反馈的有限阶段。 */
export enum AgentRunPhase {
  /** HTTP 请求尚未收到受理回执。 */ Sending = 'sending',
  /** 本机服务已受理，等待连接反馈。 */ Connecting = 'connecting',
  /** ACP 已连接，等待第一条公开更新。 */ Waiting = 'waiting',
  /** 已收到正文或实际工具动作。 */ Working = 'working',
  /** 工具等待一次性授权。 */ Permission = 'permission',
  /** 工具等待用户回答。 */ Answer = 'answer',
  /** 等待当前任务停止并保存。 */ Stopping = 'stopping'
}
