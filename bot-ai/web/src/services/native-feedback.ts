/** 原生流与有序消息的短订阅桥。每个作用域共享一个连接，最后一位订阅者退出时释放。
 * @example
 * import { followFeedback } from '@/services/native-feedback'
 * const stop = followFeedback(started.feedback,scope,turnId,display)
 * // 正文、问题、切换会话或离开页面时调用。
 * stop()
 */
import { object, request, Method } from './local-request'
import { subscribeMainBot, MessageKind } from './main-bot'

/** 首帧可选的未结消息身份。 */
export interface PendingFeedback {
  /** 真实会话范围。 */ conversationId: string
  /** 固定为该轮的回执消息。 */ messageId: string
  /** 受理事务高水位。 */ cursor: string
  /** 服务端候选截止 Unix 毫秒，客户端另留传输余量。 */ deadlineAt: number
}
/** 仅接受已协商的待发状态。 */
enum InitialState {
  /** 受理后仍需补读。 */ Pending = 'pending'
}
/** 核对旧服务可能省略的首帧字段，未知协议保持本地等待。
 * @param value 未信任的可选对象。
 * @returns 已校验引用，无法确认时不订阅。
 */
export function parsePending(value: unknown): PendingFeedback | undefined {
  const v = object(value)
  if (
    v?.state === InitialState.Pending &&
    typeof v.messageId === 'string' &&
    typeof v.conversationId === 'string' &&
    typeof v.cursor === 'string' &&
    /^\d+$/.test(v.cursor) &&
    typeof v.deadlineAt === 'number' &&
    Number.isSafeInteger(v.deadlineAt)
  )
    return {
      messageId: v.messageId,
      conversationId: v.conversationId,
      cursor: v.cursor,
      deadlineAt: v.deadlineAt
    }
}
/** 只向等待相同会话的监听者广播已提交的公开消息。 */
interface Channel {
  /** 最后一个监听者离开时终止拉流。 */ life: AbortController
  /** 监听者自行检查轮次归属。 */ listeners: Set<(message: unknown) => void>
}
/** 仅持有尚未结束的短订阅。 */
const channels = new Map<string, Channel>()
/** 跟随当前轮次，断流或游标过期时仍保留一次快照补读机会。
 * @param pending 已校验的首帧引用。
 * @param scope 根据本地会话计算的预期作用域。
 * @param id 当前轮次 ID。
 * @param display 仅交付一次有明确引用的回执。
 * @returns 释放计时器、快照和本会话监听的幂等函数。
 */
export function followFeedback(
  pending: PendingFeedback | undefined,
  scope: string,
  id: string,
  display: (text: string) => void
): () => void {
  if (!pending || pending.conversationId !== scope || pending.messageId !== id + ':ack')
    return () => {}
  const life = new AbortController()
  const channel = channels.get(scope) ?? {
    life: new AbortController(),
    listeners: new Set<(message: unknown) => void>()
  }
  const timer = setTimeout(
    recover,
    Math.max(0, Math.min(2000, pending.deadlineAt + 1200 - Date.now()))
  )
  /** 仅对同一用户输入的已发布回执更新视图。
   * @param raw 事件或快照中的公开消息。
   */
  function receive(raw: unknown): void {
    const m = object(raw)
    if (life.signal.aborted || m?.taskId !== id || m.replyTo !== id) return
    if (m.kind === MessageKind.Final || m.kind === MessageKind.Question) {
      stop()
      return
    }
    if (m.kind === MessageKind.Ack && m.messageId === id + ':ack' && typeof m.text === 'string') {
      stop()
      display(m.text)
    }
  }
  /** 清理当前轮次，保留同会话的其他监听者。 */
  function stop(): void {
    if (life.signal.aborted) return
    life.abort()
    clearTimeout(timer)
    detach()
  }
  /** 补读前结束当前订阅，保持读快照的独立取消能力。 */
  function detach(): void {
    channel.listeners.delete(receive)
    if (!channel.listeners.size) {
      channel.life.abort()
      if (channels.get(scope) === channel) channels.delete(scope)
    }
  }
  /** 订阅结束仍无结果时补读一次快照，失败继续等待正式正文。
   * @returns 补读及资源释放完成。
   */
  async function recover(): Promise<void> {
    detach()
    try {
      const page = object(
        await request(
          '/api/v2/conversations/' + encodeURIComponent(scope) + '/snapshot',
          Method.Get,
          life.signal,
          undefined,
          2000
        )
      )
      if (!Array.isArray(page?.messages)) return
      for (const m of [...page.messages].reverse())
        if (object(m)?.conversationId === scope) receive(m)
    } catch {
      /* 正式流继续控制正文与错误。 */
    } finally {
      stop()
    }
  }
  channel.listeners.add(receive)
  if (Date.now() >= pending.deadlineAt + 1200) return stop
  if (!channels.has(scope)) {
    channels.set(scope, channel)
    subscribeMainBot(
      pending.cursor,
      channel.life.signal,
      (data) => {
        for (const m of data.messages) for (const listen of channel.listeners) listen(m)
      },
      () => {},
      scope
    ).catch(() => {
      /* 由已登记的快照计时器处理断线。 */
    })
  }
  return stop
}
