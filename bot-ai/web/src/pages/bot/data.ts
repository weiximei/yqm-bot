import {
  AiProvider,
  BotAvatarKind,
  BotKind,
  BotTemplateCategory,
  type BotConfiguration,
  type BotEntry
} from './types'
import type { BotIconName } from './blocks/shared/BotIcon.vue'

/** 工具展示用名称，与传输值独立。 */
export const aiProviderLabels: Record<AiProvider, string> = {
  [AiProvider.Codex]: 'Codex',
  [AiProvider.Claude]: 'Claude Code',
  [AiProvider.Google]: 'Google Antigravity',
  [AiProvider.External]: '外部 Agent'
}

/** 模板分类中文文案。 */
export const templateCategories: Record<BotTemplateCategory, string> = {
  [BotTemplateCategory.All]: '全部',
  [BotTemplateCategory.Coding]: '编程',
  [BotTemplateCategory.Research]: '研究',
  [BotTemplateCategory.Writing]: '写作',
  [BotTemplateCategory.Personal]: '个人助理'
}

/** 将服务返回的工具值解析为对应的原设计图标。
 * @param provider 已校验的工具类型。
 * @returns 对应图标身份。
 */
export function botProviderIcon(provider: AiProvider): BotIconName {
  const icons: Record<AiProvider, BotIconName> = {
    [AiProvider.Codex]: 'codex',
    [AiProvider.Claude]: 'claude',
    [AiProvider.Google]: 'antigravity',
    [AiProvider.External]: 'action-plug'
  }
  return icons[provider]
}

/** 填充独立助手新建表单的默认展示值。
 * @returns 独立、未保存的表单副本。
 */
export function defaultForm(): BotConfiguration {
  return {
    kind: BotKind.Assistant,
    name: '',
    purpose: '',
    instructions: '',
    avatar: BotAvatarKind.Moon,
    provider: AiProvider.Codex,
    directory: '',
    members: [],
    version: 0
  }
}

/** 为群头像查找 Go 返回的有序成员。
 * @param group 群聊或助手记录。
 * @param bots 当前服务目录。
 * @returns 当前成员的展示对象。
 */
export function resolveGroupMembers(group: BotEntry, bots: readonly BotEntry[]): BotEntry[] {
  return group.members.flatMap((id) => bots.find((bot) => bot.id === id) ?? [])
}

/** 将关联成员投影成标题所用的中文短文案。
 * @param members 当前群聊成员。
 * @returns 成员数量和姓名。
 */
export function summarizeGroupMembers(members: readonly BotEntry[]): string {
  const names = members
    .slice(0, 2)
    .map((item) => item.name)
    .join('、')
  return names ? `${members.length} 位 Bot · ${names}${members.length > 2 ? '等' : ''}` : '0 位 Bot'
}

/** 将 Unix 毫秒格式化为侧栏时间。
 * @param timestamp 服务的最近活动时间。
 * @param withDay 当天时间是否带日期标记，默认只显示时分。
 * @returns 当天时分或较早日期。
 */
export function formatActivity(timestamp: number, withDay = false): string {
  const date = new Date(timestamp)
  return date.toDateString() === new Date().toDateString()
    ? (withDay ? '今天 · ' : '') +
        date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
    : date.toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' })
}
