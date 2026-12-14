/** 公共 AI 设置的等级选项适配。所有标识使用统一前缀编码，支持 CLI 自定义标识和空的工具默认。
 * @example
 * import { buildEffortChoices, effortSelectValue } from './effort-select'
 * const options = buildEffortChoices(catalog.efforts, preferences.effort)
 * const selected = effortSelectValue(preferences.effort)
 */
import { Effort, type AIOption } from '@/services/workbench-settings'

/** 让 Reka 选择器接受默认空串，避免原始 CLI 值与默认选项冲突。
 * @param value CLI 原始档位值。
 * @returns 仅用于界面选择器的值。
 */
export function effortSelectValue(value: string): string {
  return 'effort:' + value
}

/** 构造实际档位与工具默认，并保留已存但当前不在目录中的值。
 * @param available CLI 公布的档位，或新连接草稿提供的预设。
 * @param saved 当前偏好，空串使用工具默认。
 * @returns 用于选择控件的非空值选项，名称保留原样。
 */
export function buildEffortChoices(available: readonly AIOption[], saved?: string): AIOption[] {
  const choices = [{ value: Effort.Default, label: '工具默认' }, ...available]
  if (saved && !choices.some((option) => option.value === saved))
    choices.push({ value: saved, label: saved + '（已保存）' })
  return choices.map((option) => ({ ...option, value: effortSelectValue(option.value) }))
}

/** 将已登记的界面选项还原为原始标识，拒绝目录外的输入。
 * @param value 选择控件提交的值。
 * @param options 当前允许的选项。
 * @returns 原始标识，无法匹配时为 undefined。
 */
export function selectedEffort(value: string, options: readonly AIOption[]): string | undefined {
  if (options.some((option) => option.value === value))
    return value.slice(effortSelectValue('').length)
  return undefined
}
