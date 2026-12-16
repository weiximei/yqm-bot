/** 每次只操作一个真实连接的表达设置。请求由调用方取消，无共享草稿。
 * @example
 * import { feedbackSettings } from '@/services/feedback-model'
 * import { AiProvider } from '@/pages/bot/types'
 * const controller = new AbortController()
 * try { await feedbackSettings({provider:AiProvider.Codex},controller.signal) } finally { controller.abort() }
 */
import type { AiProvider } from '@/pages/bot/types'
import { Method, request, object } from './local-request'
import { AIModelSource, decodeAICatalog, type AICatalog } from './workbench-settings'

/** 当前页面是否已展示额外额度说明。仅用于请求协商，不保存账号、模型或配置。 */
let explained = false

/** 由外壳在提示挂载或恢复确认后开启，卸载时关闭。未展示期间同步使用本地回执。
 * @param visible 已在本窗口展示或上次已确认。
 * @example setFeedbackExplained(true)
 */
export function setFeedbackExplained(visible: boolean): void {
  explained = visible
}

/** 获取本次 v2 新发送的能力头，不阻塞对话等待目录。
 * @returns 已说明时协商异步表达，否则沿用同步协议。
 * @example const headers = feedbackHeaders()
 */
export function feedbackHeaders(): Record<string, string> {
  return explained ? { 'X-YQM-Feedback': 'async-v1' } : {}
}

/** 已保存连接使用稳定 ID，固定品牌只提交 provider。 */
export interface FeedbackTarget {
  /** 固定工具品牌，与命名 UUID 互斥。 */ provider?: AiProvider
  /** 已持久化的命名连接 UUID。 */ connectionId?: string
}
/** 独立于会话模型的轻量设置。 */
export enum FeedbackMode {
  /** 优先选择已核实的轻量系列。 */ Auto = 'auto',
  /** 固定目录中的原始型号。 */ Manual = 'manual',
  /** 明确使用连接默认型号。 */ Default = 'default',
  /** 仅显示本地反馈。 */ Off = 'off'
}
/** Go 的实际选择与暂停状态。 */
export enum FeedbackStatus {
  /** 当前允许一次尝试。 */ Ready = 'ready',
  /** 目录预读中。 */ Discovering = 'discovering',
  /** 无可用型号或能力。 */ Unavailable = 'unavailable',
  /** 连续失败后暂停。 */ Cooldown = 'cooldown',
  /** 主动关闭。 */ Off = 'off'
}
/** 字段草稿，仅手动模式带型号。 */
export interface FeedbackChoice {
  /** 保存的选择方式。 */ mode: FeedbackMode
  /** 手动模式的原始 ID，消失时仍保留。 */ modelId?: string
}
/** 服务端返回的可用性和双重乐观锁。 */
export interface FeedbackView extends FeedbackChoice {
  /** 配置版本，初始为零。 */ revision: number
  /** 当前连接代次。 */ connectionRevision: number
  /** 实际可用性。 */ status: FeedbackStatus
  /** 确认过的具体型号，未确认时为空。 */ effectiveModelId?: string
  /** 暂停恢复 Unix 毫秒。 */ retryAt?: number
  /** 目录来源，尚未预读时为空。 */ catalogSource?: AIModelSource
}
/** 轻量设置路径，不复用主连接保存载荷。 */
const endpoint = '/api/v2/settings/ai/feedback-model'
/** 读取或独立保存设置，按目标和枚举校验响应。
 * @param target 本次固定的连接身份。
 * @param signal 父组件请求生命周期。
 * @param update 存在时带上原修订和提交身份执行保存。
 * @returns 服务端确认的新快照。
 * @throws 取消、服务冲突或返回字段不符合契约时拒绝。
 */
export async function feedbackSettings(
  target: FeedbackTarget,
  signal: AbortSignal,
  update?: {
    /** 首次提交生成的 UUID。 */ requestId: string
    /** 已保存的版本。 */ base: FeedbackView
    /** 本地选择。 */ choice: FeedbackChoice
  }
): Promise<FeedbackView> {
  const raw = object(
    update
      ? await request(endpoint, Method.Put, signal, {
          ...target,
          requestId: update.requestId,
          expectedConnectionRevision: update.base.connectionRevision,
          expectedRevision: update.base.revision,
          mode: update.choice.mode,
          modelId: update.choice.modelId
        })
      : await request(endpoint + '?' + new URLSearchParams({ ...target }), Method.Get, signal)
  )
  const mode = Object.values(FeedbackMode).find((v) => v === raw?.mode)
  const status = Object.values(FeedbackStatus).find((v) => v === raw?.status)
  const catalogSource = Object.values(AIModelSource).find((v) => v === raw?.catalogSource)
  if (
    !raw ||
    !mode ||
    !status ||
    raw.provider !== target.provider ||
    raw.connectionId !== target.connectionId ||
    typeof raw.revision !== 'number' ||
    !Number.isSafeInteger(raw.revision) ||
    raw.revision < 0 ||
    typeof raw.connectionRevision !== 'number' ||
    !Number.isSafeInteger(raw.connectionRevision) ||
    raw.connectionRevision < 0 ||
    (raw.catalogSource !== undefined && !catalogSource) ||
    (mode === FeedbackMode.Manual
      ? typeof raw.modelId !== 'string' || !raw.modelId
      : raw.modelId !== undefined) ||
    (raw.effectiveModelId !== undefined && typeof raw.effectiveModelId !== 'string') ||
    (status === FeedbackStatus.Ready && !raw.effectiveModelId) ||
    (raw.retryAt !== undefined && typeof raw.retryAt !== 'number') ||
    (status === FeedbackStatus.Cooldown && !raw.retryAt)
  )
    throw new Error('轻量模型设置格式无效')
  return {
    mode,
    status,
    catalogSource,
    revision: raw.revision,
    connectionRevision: raw.connectionRevision,
    modelId: typeof raw.modelId === 'string' ? raw.modelId : undefined,
    effectiveModelId: raw.effectiveModelId,
    retryAt: raw.retryAt
  }
}
/** 强制复核当前连接的真实目录，不发送生成请求。
 * @param target 已保存的连接身份。
 * @param signal 组件持有的取消信号。
 * @returns 已校验的完整目录。
 * @throws 探测失败、超时或取消时拒绝。
 */
export async function refreshFeedbackCatalog(
  target: FeedbackTarget,
  signal: AbortSignal
): Promise<AICatalog> {
  const path = target.connectionId
    ? '/api/v1/settings/ai/profiles/' +
      encodeURIComponent(target.connectionId) +
      '/catalog?refresh=1'
    : '/api/v1/settings/ai/catalog?refresh=1&provider=' + target.provider
  return decodeAICatalog(
    await request(path, Method.Post, signal, { model: '', allModels: true }, 50000)
  )
}
