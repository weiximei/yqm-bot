/** 工作台 MCP 选择、审批和审计接口，调用者负责取消请求，无共享凭据。
 * @example
 * import { mcpRead, capabilities } from '@/services/mcp-center'
 * const info = await mcpRead('/capabilities', capabilities, new AbortController().signal)
 */
import { z } from 'zod'
import { Method, request } from './local-request'
import type { SelectionMode } from './skill-center'
/** 选定服务器的工具子集。 */
export interface McpItem {
  /** 群成员，单聊省略。 */ memberId?: string
  /** 配置 UUID。 */ serverId: string
  /** 所见配置版本。 */ revision: number
  /** 工具原名，至少选择一个。 */ tools: string[]
}
/** 本轮选择与技能使用相同的三态语义。 */
export interface McpSelection {
  /** 全部关闭、指定或继承。 */ mode: SelectionMode
  /** 关闭时省略的目标预览。 */ previewId?: string
  /** 指定时的工具子集。 */ items?: McpItem[]
}
/** 服务器保存的单项工具授权。 */
export const ruleSchema = z.object({
  /** 绑定声明摘要。 */ digest: z.string().length(64),
  /** 当前范围内的 Agent。 */ agent: z.boolean(),
  /** 允许的 Bot 身份。 */ bots: z
    .array(z.string())
    .nullable()
    .transform((v) => v ?? []),
  /** 系统工具需额外授权的群组。 */ groups: z.array(z.string()).default([]),
  /** 即使成员本人已授权也排除的群。 */ excludedGroups: z.array(z.string()).default([]),
  /** 已核验只读时免审批。 */ readOnly: z.boolean()
})
/** 名称精确匹配的策略集合。 */
export type McpRules = Record<string, z.infer<typeof ruleSchema>>
/** 旧服务不支持受管工具时隐藏新入口。 */
export const capabilities = z.object({ /** 支持结构化工具选择。 */ selection: z.literal(true) })
/** 可用性原因。 */
export enum McpReason {
  /** 服务未启用。 */ Disabled = 'disabled',
  /** 没有适用授权。 */ Scope = 'out_of_scope',
  /** 需要重新检查。 */ Check = 'check_required',
  /** 上游拒绝认证。 */ Auth = 'needs_auth'
}
/** 公开候选，永不包含凭据。 */
export const previewSchema = z.object({
  /** 目标摘要。 */ previewId: z.string(),
  /** 显式选择的 Skill 版本声明，工具缺省表示任一工具。 */ requirements: z
    .array(
      z.object({
        /** 群内接收者。 */ memberId: z.string().optional(),
        /** 配置 UUID 或旧平台别名。 */ serverId: z.string(),
        /** 必需工具原名。 */ tool: z.string().optional()
      })
    )
    .optional(),
  /** 每个成员各自的候选。 */ entries: z.array(
    z.object({
      /** 程序发布的系统版本。 */ packageVersion: z.string().optional(),
      /** 系统包资源及声明摘要。 */ packageDigest: z.string().optional(),
      /** 官方包身份，未授权时不抢占 CLI 菜单。 */ packageId: z.string().optional(),
      /** 服务器 UUID，校验后才可转换为聊天快捷引用。 */ serverId: z.uuid(),
      /** 回复者。 */ memberId: z.string().optional(),
      /** 名称。 */ name: z.string(),
      /** 修订。 */ revision: z.number().int(),
      /** 允许项。 */ tools: z.array(z.string()),
      /** 不可用原因。 */ reason: z.enum(McpReason).optional()
    })
  )
})
/** 授权变更影响。 */
export const impactSchema = z.object({
  /** 已发布版本。 */ dependencies: z.array(z.string()).nullable(),
  /** 活动许可数。 */ active: z.number()
})
/** 一次性确认，正文只保留在打开的窗口。 */
export const questions = z.array(
  z.object({
    /** 确认 ID。 */ id: z.string(),
    /** 目标。 */ target: z.object({
      /** 执行主体。 */ ownerId: z.string(),
      /** 群成员。 */ memberId: z.string().optional()
    }),
    /** 服务名称。 */ name: z.string(),
    /** 申请的工具。 */ tools: z.array(z.string()).nullable(),
    /** 待核对内容。 */ text: z.string(),
    /** 是否为分享。 */ share: z.boolean(),
    /** 需要交给同轮下一位成员，限六千字。 */ relay: z.boolean(),
    /** 分享范围。 */ audience: z.string()
  })
)
/** 与代理流水对应的展示阶段。 */
export enum McpPhase {
  /** 尚未交付。 */ Selected = 'selected',
  /** 模型已接收。 */ Offered = 'offered',
  /** 等待确认。 */ Pending = 'pending',
  /** 拒绝。 */ Denied = 'denied',
  /** 已转发。 */ Running = 'running',
  /** 上游成功。 */ Succeeded = 'succeeded',
  /** 工具报告失败。 */ Failed = 'failed',
  /** 发送前取消。 */ Cancelled = 'cancelled',
  /** 操作结果不确定。 */ Unknown = 'unknown'
}
/** 流水只含脱敏身份和时间。 */
export const calls = z.array(
  z.object({
    /** 尝试 ID，选择阶段为空。 */ attempt: z.string(),
    /** 稳定配置 ID。 */ serverId: z.string(),
    /** 调用 ID。 */ id: z.string(),
    /** 发起消息。 */ turn: z.string(),
    /** 工具列表。 */ tools: z.array(z.string()),
    /** 当时名称。 */ name: z.string(),
    /** 实际主体。 */ target: z.object({
      /** 所有者。 */ ownerId: z.string(),
      /** 可选成员。 */ memberId: z.string().optional()
    }),
    /** 开始时间，毫秒。 */ created: z.number(),
    /** 结算时间，毫秒。 */ updated: z.number(),
    /** 授权修订已失效，保留实际调用结果。 */ revoked: z.boolean(),
    /** 最后状态。 */ phase: z.enum(McpPhase)
  })
)
/** 校验读取结果，复杂查询使用 POST。
 * @param path 相对于 MCP 接口的路径。
 * @param schema 响应校验器。
 * @param signal 生命周期。
 * @param body 可选查询。
 * @returns 已验证的响应。
 * @throws 请求、取消或解析失败。
 */
export async function mcpRead<T>(
  path: string,
  schema: z.ZodType<T>,
  signal: AbortSignal,
  body?: object
): Promise<T> {
  return schema.parse(
    await request('/api/v2/mcp' + path, body ? Method.Post : Method.Get, signal, body)
  )
}
/** 用户对本次确认单的唯一答复，超时不重试。
 * @param id 本次确认 ID。
 * @param allow 是否明确允许。
 * @param text 确认过的汇总，调用审批时为空。
 * @param signal 页面生命周期。
 * @returns 成功时无返回内容。
 * @throws 过期、取消或请求失败。
 */
export async function answerMcp(id: string, allow: boolean, text: string, signal: AbortSignal) {
  await request('/api/v2/mcp/questions/' + encodeURIComponent(id), Method.Post, signal, {
    allow,
    text
  })
}
