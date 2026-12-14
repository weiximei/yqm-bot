/** Bot、Agent 与需求对话的模型切换器契约。连接和偏好由调用方持有，无共享可变状态。
 * @example
 * import type { ModelChoice } from '@/components/business/conversation/model-choice'
 * import { AiProvider } from '@/pages/bot/types'
 * import { Effort } from '@/services/workbench-settings'
 * const active: ModelChoice = {
 *   provider: AiProvider.Codex, label: 'Codex', modelLabel: '工具默认',
 *   preferences: { model: '', effort: Effort.Default }
 * }
 */
import type { AiProvider } from '@/pages/bot/types'
import type { AIPreferences, AICatalog } from '@/services/workbench-settings'

/** 当前连接及其默认或明确选中的模型。 */
export interface ModelChoice {
  /** Go 登记的连接品牌。 */ provider: AiProvider
  /** 命名连接的 UUID；缺省使用该品牌的固定连接。 */ connectionId?: string
  /** 完整连接名称，用于读屏、搜索和目录标题。 */ label: string
  /** 已知的模型显示名称；空模型 ID 使用工具默认提示。 */ modelLabel: string
  /** 传给 Go 的模型和思考等级原始值。 */ preferences: AIPreferences
}

/** 从当前模型目录查找原始标签，缺失时显示标识。
 * @param effort 原始档位标识或空串。
 * @param catalog 当前连接和模型对应的目录。
 * @returns 可见标签，空串且无 CLI 当前值时显示「默认」。
 * @example
 * const title = modelEffortLabel('focus+', catalog)
 */
export function modelEffortLabel(effort: string, catalog?: AICatalog): string {
  const id = effort || catalog?.currentEffort
  return catalog?.efforts.find((option) => option.value === id)?.label || id || '默认'
}
