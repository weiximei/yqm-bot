/** 「用量」页面私有的枚举、工具映射和计量格式。 */
import { AiProvider } from '@/pages/bot/types'
import { DirectoryAgent } from '@/services/ai-agent-directory'
import { UsageSource } from '@/services/agent'
import type { UsageCLI, UsageTotals } from '@/services/usage'
import type { SettingsIconName } from '@/components/business/settings/SettingsIcon.vue'

/** 图表与 CLI 摘要共用的统计口径。 */
export enum UsageMetric {
  /** 默认，仅计算已上报的美元费用。 */ Cost = 'cost',
  /** 仅计算已上报的输入与输出。 */ Tokens = 'tokens',
  /** 统计调用覆盖率及次数。 */ Runs = 'runs'
}

/** 明细区分组方式，互斥。 */
export enum UsageGroup {
  /** 默认，每个真实会话一行。 */ Session = 'session',
  /** 每个 CLI 一行。 */ CLI = 'cli',
  /** 每个当地日历日一行。 */ Date = 'date'
}

/** 原图占位按三种设计区域区分。 */
export enum UsageBrandSlot {
  /** 20px 的工具摘要。 */ Summary = 'summary',
  /** 16px 的趋势图图例。 */ Legend = 'legend',
  /** 16px 的明细列表。 */ Row = 'row'
}

/** 厂商展示名称与本地品牌素材，未知品牌以终端图标显示。 */
export const cliBrand: Record<UsageCLI, { label: string; icon?: SettingsIconName }> = {
  [AiProvider.Codex]: { label: 'Codex', icon: 'codex' },
  [AiProvider.Claude]: { label: 'Claude Code', icon: 'claude' },
  [AiProvider.Google]: { label: 'Google Antigravity', icon: 'antigravity' },
  [AiProvider.External]: { label: '外部 Agent' },
  [DirectoryAgent.Pi]: { label: 'Pi', icon: 'pi' },
  [DirectoryAgent.Gemini]: { label: 'Gemini CLI', icon: 'gemini' },
  [DirectoryAgent.OpenCode]: { label: 'OpenCode', icon: 'opencode' },
  [DirectoryAgent.Copilot]: { label: 'GitHub Copilot CLI', icon: 'copilot' },
  [DirectoryAgent.Qwen]: { label: 'Qwen Code', icon: 'qwen' },
  [DirectoryAgent.Kimi]: { label: 'Kimi Code CLI', icon: 'kimi' }
}

/** 配色依据工具语义，从项目根主题消费颜色。 */
export const cliTone: Record<UsageCLI, string> = {
  [AiProvider.Codex]: 'var(--primary)',
  [AiProvider.Claude]: 'var(--orange)',
  [AiProvider.Google]: 'var(--info)',
  [AiProvider.External]: 'var(--muted-foreground)',
  [DirectoryAgent.Pi]: 'var(--muted-foreground)',
  [DirectoryAgent.Gemini]: 'var(--info)',
  [DirectoryAgent.OpenCode]: 'var(--foreground)',
  [DirectoryAgent.Copilot]: 'var(--success)',
  [DirectoryAgent.Qwen]: 'var(--primary)',
  [DirectoryAgent.Kimi]: 'var(--orange)'
}

/** 图表与筛选器的可读标题。 */
export const metricLabels = {
  [UsageMetric.Cost]: '费用',
  [UsageMetric.Tokens]: 'Token',
  [UsageMetric.Runs]: '调用次数'
}

/** Bot 和 Agent 在用量明细中的名称。 */
export const sourceLabels = {
  [UsageSource.Bot]: 'Bot',
  [UsageSource.Agent]: 'Agent'
}

/** 以本机中文格式展示实际数量。 */
const integer = new Intl.NumberFormat('zh-CN')
/** 万为单位时最多保留一位小数。 */
const compact = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 })
/** 美元金额通常显示两位小数，小额保留到实际存储精度。 */
const decimal = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 6
})

/** 当前分组的已上报总 Token，输入量已经包含缓存。
 * @param row 用量合计。
 * @returns 有报告的输入和输出合计，两个都未知时返回 null。
 */
export function totalTokens(row: UsageTotals): number | null {
  if (row.inputTokens === null && row.outputTokens === null) return null
  return (row.inputTokens ?? 0) + (row.outputTokens ?? 0)
}

/** 根据趋势口径读取对应的汇总。
 * @param row 用量合计。
 * @param metric 当前趋势指标。
 * @returns 此指标的已报告计量。
 */
export function metricValue(row: UsageTotals, metric: UsageMetric): number | null {
  if (metric === UsageMetric.Cost) return row.costMicroUsd
  if (metric === UsageMetric.Tokens) return totalTokens(row)
  return row.runs
}

/** 格式化已上报的美元金额。
 * @param value 百万分之一美元；空值表示未知。
 * @returns 美元金额或未知说明。
 */
export function formatCost(value: number | null): string {
  if (value === null) return '未知'
  return (
    'US$' +
    (value >= 10000
      ? (value / 1e6).toLocaleString('en-US', {
          minimumFractionDigits: 2,
          maximumFractionDigits: 2
        })
      : decimal.format(value / 1e6))
  )
}

/** 保留空值及零值含义的 Token 展示。
 * @param value 已上报 Token 数。
 * @param short 是否按万缩写。
 * @returns 本地化计量或未上报说明。
 */
export function formatTokens(value: number | null, short = true): string {
  if (value === null) return '未上报'
  return short && value >= 10000 ? compact.format(value / 10000) + ' 万' : integer.format(value)
}

/** 展示给定指标的图表值。
 * @param value 数值或未上报。
 * @param metric 图表口径。
 * @returns 格式化的值。
 */
export function formatMetric(value: number | null, metric: UsageMetric): string {
  return metric === UsageMetric.Cost
    ? formatCost(value)
    : formatTokens(value, metric === UsageMetric.Tokens)
}

/** 给明细行提供统一的字段来源描述。
 * @param value 用量计量及上报覆盖。
 * @returns 包含部分上报或未知费用的说明。
 */
export function reportLabel(value: UsageTotals): string {
  if (!value.runs) return '无调用'
  if (value.costReports === value.runs) return '工具报告'
  if (value.costReports) return '部分费用上报'
  return value.tokenReports ? '费用未上报' : '未上报'
}

/** 由 ISO 日期生成图表的 MM/DD 标签，不重新解释时区。
 * @param value 服务返回的日历日。
 * @returns 短日期。
 */
export function shortDate(value: string): string {
  return value.slice(5).replace('-', '/')
}
