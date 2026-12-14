import { shallowReactive, shallowRef, type InjectionKey, type Ref } from 'vue'
import type { MessageScrollerReadingPosition } from '@/components/ui/message-scroller'
import type { ChatAudience, ChatInput } from '@/services/chat'
import type { PermissionChoice, PermissionTarget } from '@/services/ai-permissions'
import type { NativeCommand } from '@/services/native-conversation'
import { reconcileCLICommands } from '@/stores/cli-commands'
import type { BotActivity, BotMessageQuote, BotModelChoice } from '../types'

/** 当前页面保留的会话草稿，和 SQLite 中的已发送正文分离。 */
export interface BotWindowDraft {
  /** 尚未发送的文本。 */ text: string
  /** 主动附上的旧消息摘要，空值表示未引用。 */ quote?: BotMessageQuote
  /** 仅推荐的群成员快捷项，不视为已点名。 */ suggestedMemberId?: string
  /** 当前草稿指定的群成员。 */ memberIds: string[]
  /** 全员或指定成员的筛选边界，单聊省略。 */ audience?: ChatAudience
  /** 已选择的文本文件。 */ attachments: File[]
  /** 是否开启本轮结果确认。 */ resultRequested: boolean
  /** 未确认是否受理的上一请求。 */ unconfirmed?: ChatInput
  /** 发送或读取轮次结算失败时的最近提示，切回该会话后仍可查看。 */ sendError?: string
}

/** 当前窗口切回会话时需要恢复的业务分页与正文位置。 */
export interface BotWindowReadingPosition {
  /** Go 颁发的分页轨迹，0 表示最新页。 */
  cursors: number[]
  /** 当前页中可恢复的阅读锚点与像素位置。 */
  viewport: MessageScrollerReadingPosition
}

/** Bot 工作台保留当前窗口的对话状态，为侧栏提供按 Bot 区分的活动。 */
export interface BotWindow {
  /** 按 Bot 或群聊 ID 保存仍在运行的公开活动。 */ activities: ReadonlyMap<string, BotActivity>
  /** 只保留仍有工作的对话区，值为会话 ID，尚未取得时为空串。 */ retainedThreads: ReadonlyMap<
    string,
    string
  >
  /** 更新指定 Bot 的侧栏活动，省略活动时清除。 */ updateActivity: (
    botId: string,
    activity?: BotActivity
  ) => void
  /** 按会话保留在途对话区，省略会话 ID 时释放。 */ retain: (botId: string, thread?: string) => void
  /** 显式模型覆盖按 Bot 和会话地址保存，窗口关闭时释放。 */ models: Map<string, BotModelChoice>
  /** 按 Bot 会话地址和目标连接保存本窗口明确选择的权限值。 */ permissions: Map<
    string,
    Record<string, PermissionChoice & PermissionTarget>
  >
  /** 最近访问在前，仅本窗口显式行为写入。 */ visits: Readonly<Ref<readonly string[]>>
  /** 本窗口按会话、回复者和连接保存的 CLI 目录。 */ commandSnapshots: ReadonlyMap<
    string,
    readonly NativeCommand[]
  >
  /** 有变化时替换当前位置的目录并释放最旧的快照。 */ saveCommandSnapshot: (
    key: string,
    commands: readonly NativeCommand[]
  ) => void
  /** 保留一个会话的当前草稿。 */ saveDraft: (
    botId: string,
    thread: string,
    draft: BotWindowDraft
  ) => void
  /** 读取并移除正在恢复的草稿。 */ takeDraft: (
    botId: string,
    thread: string
  ) => BotWindowDraft | undefined
  /** 按 Bot 与会话身份保存有界的窗口阅读位置。 */ saveReadingPosition: (
    botId: string,
    thread: string,
    position: BotWindowReadingPosition
  ) => void
  /** 读取当前窗口中已离开的会话位置，首次访问时为空。 */ readReadingPosition: (
    botId: string,
    thread: string
  ) => BotWindowReadingPosition | undefined
  /** 记录明确访问的会话 ID。 */ visit: (id: string) => void
}

/** Bot 首页向下提供会话范围内状态。 */
export const botWindowKey: InjectionKey<BotWindow> = Symbol('bot-window')

/** 与 Desktop 窗口访问列表保持同样的上限。 */
const visitLimit = 600
/** 当前 Bot 窗口最多保留的会话命令快照数。 */
const commandSnapshotLimit = 64

/** 创建仅由当前 Bot 首页拥有的窗口状态。对话区释放后清除活动；首页卸载时一并释放其余状态。
 * @returns 按 Bot 区分的在途对话、命令快照、访问记录、草稿及阅读位置。
 * @example
 * import { provide } from 'vue'
 * import { botWindowKey, useBotWindow } from './useBotWindow'
 * provide(botWindowKey, useBotWindow())
 */
export function useBotWindow(): BotWindow {
  /** 本窗口明确访问的会话。 */ const visits = shallowRef<readonly string[]>([])
  /** 非空草稿按归属与会话地址保存。 */ const drafts = new Map<string, BotWindowDraft>()
  /** 分页与滚动坐标仅在当前窗口保留，最早离开的会话优先释放。 */
  const readingPositions = new Map<string, BotWindowReadingPosition>()
  /** 只观察活动快照的替换，不修改快照中的成员状态。 */
  const activities = shallowReactive(new Map<string, BotActivity>())
  /** 前台可随意切换，仍需处理流和写入的实例保持挂载。 */
  const retainedThreads = shallowReactive(new Map<string, string>())
  /** 输入框随 Bot 切换释放时，仍保留对应会话最后确认的目录。 */
  const commandSnapshots = shallowReactive(new Map<string, readonly NativeCommand[]>())
  return {
    visits,
    activities,
    retainedThreads,
    commandSnapshots,
    models: new Map(),
    permissions: shallowReactive(new Map()),
    /** 仅在内容变化时保存会话命令。满额时释放最早写入的目录。
     * @param key 已匹配的会话、回复者及连接缓存键。
     * @param commands CLI 最新上报的完整目录。
     */
    saveCommandSnapshot(key, commands) {
      const previous = commandSnapshots.get(key)
      const next = reconcileCLICommands(previous, commands)
      if (previous === next) return
      commandSnapshots.delete(key)
      commandSnapshots.set(key, next)
      if (commandSnapshots.size > commandSnapshotLimit) {
        const oldest = commandSnapshots.keys().next().value
        if (oldest !== undefined) commandSnapshots.delete(oldest)
      }
    },
    /** 更新一行的在途活动，其他 Bot 保持自己的状态。
     * @param botId 产生流的 Bot 或群聊 ID。
     * @param activity 当前公开摘要，省略时删除该项。
     */
    updateActivity(botId, activity) {
      if (activity) activities.set(botId, activity)
      else activities.delete(botId)
    },
    /** 注册需要继续运行的实例，或在收尾后释放。
     * @param botId 会话所属的 Bot 或群聊。
     * @param thread 当前会话 ID，尚未取得时为空串，省略表示工作已结束。
     */
    retain(botId, thread) {
      if (thread === undefined) retainedThreads.delete(botId)
      else retainedThreads.set(botId, thread)
    },
    /** 保存未发送内容，空草稿不占用条目。
     * @param botId 归属 Bot。
     * @param thread 会话 ID，未保存会话为空。
     * @param draft 当前可编辑状态。
     */
    saveDraft(botId, thread, draft) {
      if (
        draft.text ||
        draft.quote ||
        draft.memberIds.length ||
        draft.audience ||
        draft.attachments.length ||
        draft.resultRequested ||
        draft.unconfirmed ||
        draft.sendError
      )
        drafts.set(botId + ':' + thread, draft)
    },
    /** 将对应内容交回正在显示的会话。
     * @param botId 归属 Bot。
     * @param thread 会话 ID。
     * @returns 已暂存的草稿。
     */
    takeDraft(botId, thread) {
      const key = botId + ':' + thread
      const draft = drafts.get(key)
      drafts.delete(key)
      return draft
    },
    /** 保留当前会话离开时的阅读位置。
     * @param botId 会话所属 Bot。
     * @param thread Go 保存的会话 ID。
     * @param position 同一会话的分页轨迹与正文坐标。
     */
    saveReadingPosition(botId, thread, position) {
      const key = botId + ':' + thread
      readingPositions.delete(key)
      readingPositions.set(key, position)
      if (readingPositions.size > visitLimit) {
        const first = readingPositions.keys().next().value
        if (first) readingPositions.delete(first)
      }
    },
    /** 读取对应会话的分页与视口状态。
     * @param botId 会话所属 Bot。
     * @param thread Go 保存的会话 ID。
     * @returns 同一窗口记录的位置，否则为 undefined。
     */
    readReadingPosition(botId, thread) {
      return readingPositions.get(botId + ':' + thread)
    },
    /** 合并重复访问并将记录移到顶部。
     * @param id 已保存的会话地址。
     */
    visit(id) {
      if (!id || visits.value[0] === id) return
      visits.value = [id, ...visits.value.filter((item) => item !== id)].slice(0, visitLimit)
    }
  }
}
