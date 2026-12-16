/** 主 Bot 每日日程服务，读写均由调用方管理取消，错误交由界面处理。
 * @example
 * import { readDaily } from '@/services/proactive'
 * const daily=await readDaily(new AbortController().signal)
 */
import { z } from 'zod'
import { Method, request } from './local-request'
/** Mode 选择每日交流或仅新进展。 */
export enum Mode {
  /** 每日一条。 */ Daily = 'daily',
  /** 无材料则跳过。 */ Updates = 'updates_only'
}
/** Action 用户可执行的动作。 */
export enum Action {
  /** 保存日程。 */ Configure = 'configure',
  /** 关注用户消息。 */ Follow = 'follow',
  /** 结束跟进。 */ Resolve = 'resolve',
  /** 不再跟进。 */ Mute = 'mute',
  /** 暂停日程。 */ Pause = 'pause',
  /** 确认已读。 */ Seen = 'seen'
}
/** Plan 按本机用户独立配置。 */
export const PlanSchema = z.object({
  /** 开启后才调度。 */ enabled: z.boolean(),
  /** 每日或有更新时。 */ mode: z.nativeEnum(Mode),
  /** 发送时间，HH:mm。 */ at: z.string(),
  /** IANA 时区或 Local。 */ zone: z.string(),
  /** 免打扰起点，HH:mm。 */ from: z.string(),
  /** 免打扰终点，与起点相同表示全天可发。 */ until: z.string(),
  /** 历史问题回访。 */ revisit: z.boolean(),
  /** 工作进展跟进。 */ work: z.boolean(),
  /** 允许补充对比资料。 */ research: z.boolean(),
  /** 无话题时日常交流。 */ chat: z.boolean(),
  /** 允许读取订阅。 */ online: z.boolean(),
  /** 用户选择的公开 HTTPS 订阅地址，最多三个。 */ feeds: z
    .array(z.string())
    .nullable()
    .transform((v) => v ?? []),
  /** 后台授权连接与修订，空表示仅本地模板。 */ connection: z.string(),
  /** 受限表达型号，空表示连接默认。 */ model: z.string(),
  /** 设置修订，零为尚未保存。 */ version: z.number().int(),
  /** 自动选题起始毫秒，服务器生成。 */ since: z.number().int()
})
/** 已核验的Plan 按本机用户独立配置。 */
export type Plan = z.infer<typeof PlanSchema>
/** View 主对话设置概况。 */
export const ViewSchema = z.object({
  /** 已提交设置。 */ plan: PlanSchema,
  /** 下次计划毫秒，关闭为零。 */ next: z.number().int(),
  /** 最近投递结果。 */ last: z.string(),
  /** 已读水位。 */ seen: z.string().regex(/^\d+$/),
  /** 存在尚未阅读的主动消息。 */ unread: z.boolean(),
  /** 用户手动关注的消息标识。 */ following: z
    .array(z.string())
    .nullable()
    .transform((v) => v ?? [])
})
/** 已核验的View 主对话设置概况。 */
export type View = z.infer<typeof ViewSchema>
/** DailyNote 主对话主动交流的来源说明，仅保存公开引用。 */
export const DailyNoteSchema = z.object({
  /** 选题说明。 */ why: z.string(),
  /** 原始用户消息 ID，无则空。 */ source: z.string(),
  /** 用户关注的公开资料链接，可空。 */ url: z
    .string()
    .refine((v) => !v || v.startsWith('https://'))
})
/** 已核验的DailyNote 主对话主动交流的来源说明，仅保存公开引用。 */
export type DailyNote = z.infer<typeof DailyNoteSchema>

/** 主会话独立偏好入口。 */
const path = '/api/v2/conversations/main-bot/proactive'
/** 读取主会话订阅和未读状态。
 * @param signal 页面取消信号。
 * @returns 已校验的日程。
 * @throws 网络或响应结构错误。
 */
export async function readDaily(signal: AbortSignal): Promise<View> {
  return ViewSchema.parse(await request(path, Method.Get, signal))
}
/** 写入用户显式选择，同一请求可以安全重试。
 * @param action 设置或话题操作。
 * @param signal 调用方取消信号。
 * @param id 来源或气泡 ID。
 * @param plan 提交的新日程。
 * @param requestId 本次请求身份。
 * @returns 已提交后结束。
 * @throws 操作冲突或服务不可用。
 */
export async function changeDaily(
  action: Action,
  signal: AbortSignal,
  id = '',
  plan?: Plan,
  requestId = crypto.randomUUID()
): Promise<void> {
  const config = action === Action.Configure
  await request(config ? path : path + '/actions', config ? Method.Put : Method.Post, signal, {
    action,
    id,
    plan,
    requestId
  })
}
