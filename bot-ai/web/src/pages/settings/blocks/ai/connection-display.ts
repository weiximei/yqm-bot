import type { SettingsIconName } from '@/components/business/settings/SettingsIcon.vue'
import { AiProvider } from '@/pages/bot/types'
import { DirectoryAgent } from '@/services/ai-agent-directory'
import { SettingsConnection } from '@/services/conversation-settings'

/** AI 设置区共用连接名称旁的品牌原稿及接入方式名称。无数据读写或资源初始化。
 * @example
 * import { aiConnectionIcon } from './connection-display'
 * import { AiProvider } from '@/pages/bot/types'
 * const icon = aiConnectionIcon(AiProvider.Codex)
 */

/** 未有专用原稿的连接使用公共 AI 图标。 */
const brandIcons: Record<AiProvider, SettingsIconName> = {
  [AiProvider.Codex]: 'codex',
  [AiProvider.Claude]: 'claude',
  [AiProvider.Google]: 'antigravity',
  [AiProvider.External]: 'navigationAi'
}

/** 连接列表和管理表单共用的展示文案，底层仍按 Go 返回的方式值处理。 */
export const aiConnectionModeLabels: Record<SettingsConnection, string> = {
  [SettingsConnection.ACP]: 'CLI',
  [SettingsConnection.CLI]: 'CLI',
  [SettingsConnection.AppServer]: '旧接入方式',
  [SettingsConnection.SDK]: '旧接入方式',
  [SettingsConnection.HTTP]: '旧接入方式',
  [SettingsConnection.Unavailable]: '未配置'
}

/** 获取设置页使用的品牌图标。
 * @param provider 当前连接品牌。
 * @returns 已存在的 Figma 原始图标标识。
 */
export function aiConnectionIcon(provider: AiProvider): SettingsIconName {
  return brandIcons[provider]
}

/** Figma 完整目录使用的品牌图标，由目录、管理行与确认页复用。
 * @example
 * import { directoryAgentIcons } from './connection-display'
 * import { DirectoryAgent } from '@/services/ai-agent-directory'
 * const icon = directoryAgentIcons[DirectoryAgent.Pi]
 */
export const directoryAgentIcons: Record<DirectoryAgent, SettingsIconName> = {
  [DirectoryAgent.Codex]: 'codex',
  [DirectoryAgent.Claude]: 'claude',
  [DirectoryAgent.Gemini]: 'gemini',
  [DirectoryAgent.OpenCode]: 'opencode',
  [DirectoryAgent.Copilot]: 'copilot',
  [DirectoryAgent.Qwen]: 'qwen',
  [DirectoryAgent.Kimi]: 'kimi',
  [DirectoryAgent.Pi]: 'pi'
}
