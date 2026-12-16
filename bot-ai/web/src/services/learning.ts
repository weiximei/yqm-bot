/** 知识整理的运行时契约与动作。复用本机鉴权和超时，更新失败由调用者保留草稿。
 * @example
 * import { learningWrite, LearningAction } from '@/services/learning'
 * await learningWrite({scope:'session:main',action:LearningAction.Organize,version:0},crypto.randomUUID())
 */
import { z } from 'zod'
import { Method, request } from './local-request'
import { ResultSchema } from './memory'

/** LearningAction 仅限当前范围的整理动作。 */
export enum LearningAction {
  /** SetPlan 配置独立授权。 */ SetPlan = 'configure',
  /** Organize 立即整理。 */ Organize = 'run',
  /** StopJob 取消指定作业。 */ StopJob = 'cancel',
  /** Acknowledge 核对不明调用。 */ Acknowledge = 'acknowledge',
  /** Accept 确认并独立保存。 */ Accept = 'accept',
  /** Reject 驳回并删除候选正文。 */ Reject = 'reject',
  /** Verify 核实本次成功复用。 */ Verify = 'verify',
  /** Counter 登记反例。 */ Counter = 'counter',
  /** ResolveCounter 解除已核对反例。 */ ResolveCounter = 'resolve',
  /** ArchiveDraft 标记草案已处理。 */ ArchiveDraft = 'archive'
}
/** JobState 持久化的整理作业状态。 */
export enum JobState {
  /** Queued 等待领取。 */ Queued = 'queued',
  /** Running 持有短租约。 */ Running = 'running',
  /** RetryWait 等待重试。 */ RetryWait = 'retry_wait',
  /** NeedsReview 调用结果待核对。 */ NeedsReview = 'needs_review',
  /** Cancelled 用户取消或授权变化。 */ Cancelled = 'cancelled',
  /** Failed 本地处理失败。 */ Failed = 'failed',
  /** Succeeded 已原子提交。 */ Succeeded = 'succeeded'
}
/** ReviewState 知识候选与流程的审核状态。 */
export enum ReviewState {
  /** 两个独立执行回执支持的项目记忆。 */ Adopted = 'adopted',
  /** 待复查的暂停记忆。 */ Suspended = 'suspended',
  /** Pending 未确认。 */ Pending = 'pending',
  /** Accepted 用户独立保存。 */ Accepted = 'accepted',
  /** Rejected 已拒绝或过期。 */ Rejected = 'rejected',
  /** Verified 人工核实步骤或工具报告成功。 */ Verified = 'verified',
  /** Disputed 存在未决反例。 */ Disputed = 'disputed',
  /** Archived 草案已处理或自动记忆已转为人工管理。 */ Archived = 'archived'
}
/** 服务确认的开发检查，仅用于说明，不执行命令。 */
export enum Check {
  /** Go 回归测试。 */ GoTest = 'go test ./...',
  /** npm 测试。 */ NPMTest = 'npm test',
  /** npm 类型检查。 */ NPMTypes = 'npm run typecheck',
  /** npm 规范检查。 */ NPMLint = 'npm run lint',
  /** pnpm 测试。 */ PNPMTest = 'pnpm test',
  /** pnpm 类型检查。 */ PNPMTypes = 'pnpm typecheck',
  /** pnpm 规范检查。 */ PNPMLint = 'pnpm lint'
}
/** Kind 是待审结论，模型无权提出已验证流程。 */
export enum Kind {
  /** Preference 用户明确的长期偏好。 */ Preference = 'preference',
  /** Correction 用户对先前做法的纠正。 */ Correction = 'correction',
  /** Decision 项目约定或明确决定。 */ Decision = 'decision',
  /** Fact 有待确认的项目事实。 */ Fact = 'fact',
  /** Experience 含条件和处理方法的经验。 */ Experience = 'experience',
  /** Episode 工作记录，不代表成功验证。 */ Episode = 'episode',
  /** Procedure 有独立验证记录的流程草案。 */ Procedure = 'procedure'
}
/** 模型有明确回执时才返回实际用量。 */
const UsageSchema = z
  .object({
    /** 输入令牌。 */ input_tokens: z.number(),
    /** 输出令牌。 */ output_tokens: z.number(),
    /** 未知费用为空。 */ cost_usd: z.number().nullable()
  })
  .nullable()
/** 独立于前台读取的学习授权。 */
export const LearningPlanSchema = z.object({
  /** 仅授权当前项目内的固定检查方法，默认关闭。 */ autoAdopt: z.boolean().default(false),
  /** 授权起始毫秒，由服务端维护。 */ adoptSince: z.number().int().optional(),
  /** Version 范围策略修订，初始零。 */ version: z.number(),
  /** Automatic 自动处理新内容，默认关闭。 */ automatic: z.boolean(),
  /** Connection 显式授权的连接修订，空时仅本地规则。 */ connection: z.string(),
  /** Model 受限模型标识，不跟随主模型。 */ model: z.string(),
  /** Limit 每日最大调用次数，默认五次。 */ limit: z.number(),
  /** Bytes 每日最大输入字节，默认65536。 */ bytes: z.number()
})
/** 已校验的LearningPlan。 */
export type LearningPlan = z.infer<typeof LearningPlanSchema>
/** 一次带幂等身份的操作。 */
export interface LearningCommand {
  /** Scope 当前目录中的范围键。 */ scope: string
  /** Action 本次请求的唯一动作。 */ action: LearningAction
  /** ID 目标作业或候选标识。 */ id?: string
  /** Version 预期修订。 */ version: number
  /** Plan 配置时使用的完整授权。 */ plan?: LearningPlan
  /** Since 主动回填起点毫秒，零表示仅增量。 */ since?: number
  /** Title 确认时的名称或核验条件。 */ title?: string
  /** Statement 确认正文或有序步骤。 */ statement?: string
}
/** 一个可恢复批次的公开进度。 */
export const JobSchema = z.object({
  /** 已预留的模型名称，空表示未外发。 */ model: z.string(),
  /** 当次连接修订。 */ connection: z.string(),
  /** ID 批次标识。 */ id: z.string(),
  /** State 当前状态。 */ state: z.nativeEnum(JobState),
  /** At 创建毫秒。 */ at: z.number(),
  /** Since 回填起点毫秒，零为增量。 */ since: z.number(),
  /** Attempts 本地尝试次数。 */ attempts: z.number(),
  /** Added 新增候选数。 */ added: z.number(),
  /** 本批按任务和检查去重的有效回执数。 */ checks: z.number().default(0),
  /** Merged 合并数。 */ merged: z.number(),
  /** Skipped 跳过的普通候选数。 */ skipped: z.number(),
  /** Bytes 已预留的输入字节。 */ bytes: z.number(),
  /** Usage 模型实际用量，空表示未知或未调用。 */ usage: UsageSchema,
  /** Note 降级或需核对原因，无原文。 */ note: z.string()
})
/** 已校验的Job。 */
export type Job = z.infer<typeof JobSchema>
/** 当前范围的一项复盘，确认前不参与召回。 */
export const ReviewSchema = z.object({
  /** 工具回执绑定的检查，无回执时缺省。 */ check: z.nativeEnum(Check).optional(),
  /** 仅本机可查看的原始证据，回复不代表验证成功。 */
  evidence: z.array(
    z.object({
      /** 轮次身份。 */ origin: z.string(),
      /** 原任务时间。 */ at: z.number(),
      /** 用户原文。 */ input: z.string(),
      /** 公开结果摘录，脱敏或缺失时为空。 */ outcome: z.string(),
      /** 请求是否失败。 */ failed: z.boolean()
    })
  ),
  /** ID 主题标识。 */ id: z.string(),
  /** Version 审核版本。 */ version: z.number(),
  /** State 审核状态。 */ state: z.nativeEnum(ReviewState),
  /** Kind 提炼类别。 */ kind: z.nativeEnum(Kind),
  /** Statement 建议正文或流程预览。 */ statement: z.string(),
  /** At 最近变更毫秒。 */ at: z.number(),
  /** Condition 人工核验条件或工具检查类别。 */ condition: z.string(),
  /** Steps 人工核验的顺序步骤或固定检查名。 */ steps: z.string(),
  /** Origins 对应原始轮次。 */ origins: z.array(z.string()),
  /** Failed 原任务或对应检查失败，不能视为验证。 */ failed: z.boolean(),
  /** Semantic 是否使用模型建议。 */ semantic: z.boolean(),
  /** Job 提炼批次标识。 */ job: z.string()
})
/** 已校验的Review。 */
export type Review = z.infer<typeof ReviewSchema>
/** 按证据日期聚合的成长记录。 */
export const SummarySchema = z.object({
  /** 原始任务失败数。 */ failures: z.number(),
  /** 同一结论额外的证据数。 */ repeated: z.number(),
  /** Window 本地日或周。 */ window: z.string(),
  /** Total 已复盘原始任务。 */ total: z.number(),
  /** Confirmed 已确认条数。 */ confirmed: z.number(),
  /** Verified 独立验证数。 */ verified: z.number(),
  /** Negative 未解决反例数。 */ negative: z.number()
})
/** 已校验的Summary。 */
export type Summary = z.infer<typeof SummarySchema>
/** 按范围只读返回近期作业与审核清单。 */
export const LearningViewSchema = z.object({
  /** 下次计划时间，毫秒，零为暂停。 */ due: z.number(),
  /** Next 下一页游标，零表示末页。 */ next: z.number(),
  /** Plan 当前学习策略。 */ plan: LearningPlanSchema,
  /** Jobs 最近批次。 */ jobs: z.array(JobSchema),
  /** Reviews 可见候选和流程。 */ reviews: z.array(ReviewSchema),
  /** Reports 按日和周归纳。 */ reports: z.array(SummarySchema),
  /** Count 本次可处理条数，上限二十。 */ count: z.number(),
  /** Used 本日已调用次数。 */ used: z.number(),
  /** Bytes 本日已预留字节。 */ bytes: z.number()
})
/** 已校验的LearningView。 */
export type LearningView = z.infer<typeof LearningViewSchema>
/** 仅提交当前范围的一次明确操作，不因关闭页面而报告撤回。
 * @param command 用户核对后的操作。
 * @param requestId 相同输入的重试键。
 * @returns 已提交的操作引用。
 * @throws 权限变化、版本冲突或响应无效时拒绝。
 */
export async function learningWrite(command: LearningCommand, requestId: string) {
  return ResultSchema.parse(
    await request('/api/v1/memory/jobs', Method.Post, new AbortController().signal, {
      ...command,
      requestId
    })
  )
}
/** 维护预览契约，禁止客户端传入目录或要删除的文件。 */
export const MaintenanceSchema = z.object({
  /** 策略修订。 */ version: z.number(),
  /** 每日空闲清理。 */ automatic: z.boolean(),
  /** 自动备份。 */ backup: z.boolean(),
  /** 最近清理日期。 */ cleaned: z.string(),
  /** 上次清理项数。 */ removed: z.number(),
  /** 最近备份日期。 */ saved: z.string(),
  /** 最近一次备份失败。 */ failed: z.boolean(),
  /** 当批候选摘要。 */ token: z.string(),
  /** 当批对象数。 */ count: z.number(),
  /** 预计减少的库内字节。 */ bytes: z.number()
})
/** 已核实的本机维护预览。 */
export type Maintenance = z.infer<typeof MaintenanceSchema>
/** 保存设置或执行一次清理。请求结束后重读实际结果。
 * @param version 预览版本。
 * @param automatic 自动清理偏好。
 * @param backup 每日自动备份偏好。
 * @param token 清理摘要，空表示仅改设置。
 * @param signal 本次请求的取消信号。
 * @returns 事务提交成功后完成。
 * @throws 请求失败或预览变化时拒绝。
 */
export async function maintenanceWrite(
  version: number,
  automatic: boolean,
  backup: boolean,
  token: string,
  signal: AbortSignal
) {
  await request('/api/v1/memory/maintenance', Method.Post, signal, {
    version,
    automatic,
    backup,
    token
  })
}
