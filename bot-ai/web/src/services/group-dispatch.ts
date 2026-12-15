import { BotAvatarKind } from '@/pages/bot/types'
import type { ChatSpeaker } from './chat'

/** 群负责人的公开协调状态，由服务端确定。 */
export enum GroupPhase {
  /** 等待执行成员接手。 */ Routing = 'routing',
  /** 有成员实际开始处理。 */ Assigned = 'assigned',
  /** 正在核对结果。 */ Reviewing = 'reviewing',
  /** 所有步骤已交付。 */ Complete = 'complete',
  /** 负责人已直接答复，本轮没有成员分工。 */ Answered = 'answered',
  /** 负责人请用户继续说明任务目标，本轮没有成员分工。 */ NeedsGoal = 'needs-goal',
  /** 请用户指定成员。 */ NeedsMember = 'needs-member',
  /** 执行成员暂不可用。 */ Unavailable = 'unavailable',
  /** 步骤未全部完成。 */ Incomplete = 'incomplete',
  /** 整轮已中止。 */ Cancelled = 'cancelled'
}

/** 一项群任务的接手和结算状态。 */
export enum GroupStepState {
  /** 等待依赖或首次接手。 */ Waiting = 'waiting',
  /** 正等待执行席位。 */ Queued = 'queued',
  /** 已接手并开始处理。 */ Running = 'running',
  /** 已保存结果。 */ Complete = 'complete',
  /** 结果未完成。 */ Failed = 'failed',
  /** 当前成员暂时无法接手。 */ Unavailable = 'unavailable',
  /** 已停止或依赖未完成。 */ Cancelled = 'cancelled'
}

/** 接力排队的实际阻塞来源。 */
export enum GroupQueueCause {
  /** 本机模型额度已用完。 */ Capacity = 'capacity',
  /** 指定成员正在处理其他任务。 */ Member = 'member'
}

/** 服务确认的一项分工及其直接依赖。 */
export interface GroupStep {
  /** 助手回复 ID。 */ replyId: string
  /** 实际执行成员。 */ speaker: ChatSpeaker
  /** 公开分工文字。 */ task: string
  /** 同轮直接上游回复 ID，第一项省略。 */ after?: string
  /** 步骤当前进度。 */ state: GroupStepState
  /** 排队的实际原因，其他进度省略。 */ queueCause?: GroupQueueCause
}

/** 消息流与历史页共用的负责人协调记录。 */
export interface GroupDispatch {
  /** 本轮协调进度。 */ phase: GroupPhase
  /** 按依赖顺序排列的步骤。 */ steps: GroupStep[]
  /** 负责人直接答复的正文，或需进一步处理的公开原因。 */ reason?: string
}

/** 校验消息流和历史页返回的协调状态。
 * @param value Go 返回的协调快照。
 * @returns 是否为可展示的固定协议。
 * @example if (isGroupDispatch(value)) console.log(value.steps.length)
 */
export function isGroupDispatch(value: unknown): value is GroupDispatch {
  if (!value || typeof value !== 'object' || !('phase' in value) || !('steps' in value))
    return false
  if (
    !Object.values(GroupPhase).some((phase) => phase === value.phase) ||
    !Array.isArray(value.steps) ||
    value.steps.length > 4
  )
    return false
  if ('reason' in value && typeof value.reason !== 'string') return false
  if (
    (value.phase === GroupPhase.Answered || value.phase === GroupPhase.NeedsGoal) &&
    (value.steps.length !== 0 || !('reason' in value) || !value.reason)
  )
    return false
  if (!value.steps.every(isGroupStep)) return false
  const ids = new Set<string>()
  for (const step of value.steps) {
    if (ids.has(step.replyId) || (step.after && !ids.has(step.after))) return false
    ids.add(step.replyId)
  }
  return true
}

/** 校验单项分工的身份、头像和状态。
 * @param value Go 返回的步骤。
 * @returns 是否可以加入分工视图。
 */
function isGroupStep(value: unknown): value is GroupStep {
  if (!value || typeof value !== 'object' || !('speaker' in value)) return false
  const speaker = value.speaker
  return (
    !!speaker &&
    typeof speaker === 'object' &&
    'id' in speaker &&
    typeof speaker.id === 'string' &&
    !!speaker.id &&
    'name' in speaker &&
    typeof speaker.name === 'string' &&
    'avatar' in speaker &&
    Object.values(BotAvatarKind).some((avatar) => avatar === speaker.avatar) &&
    'replyId' in value &&
    typeof value.replyId === 'string' &&
    !!value.replyId &&
    'task' in value &&
    typeof value.task === 'string' &&
    'state' in value &&
    Object.values(GroupStepState).some((state) => state === value.state) &&
    (!('queueCause' in value) ||
      Object.values(GroupQueueCause).some((cause) => cause === value.queueCause)) &&
    (!('after' in value) || (typeof value.after === 'string' && !!value.after))
  )
}
