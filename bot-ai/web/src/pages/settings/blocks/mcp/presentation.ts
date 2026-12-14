/** MCP 设置区块共享的显示格式与设计素材映射。 */
import type { McpDraft } from '@/services/mcp-servers'
import type { McpIconName } from './McpIcon.vue'

/** 服务器目录图标身份，由原稿图层定义。 */
const icons = new Map<string, McpIconName>([
  ['github', 'code'],
  ['linear', 'sliders'],
  ['sentry', 'sentry'],
  ['vercel', 'arrowUp'],
  ['notion', 'fileText']
])

/** 解析目录图标，手动添加沿用提供的反馈图标。
 * @param id 稳定目录身份，缺省为手动添加。
 * @param fallback 手动添加或未知目录时使用的素材。
 * @returns 对应素材的标识。
 */
export function catalogIcon(id?: string, fallback: McpIconName = 'localFile'): McpIconName {
  return (id && icons.get(id)) || fallback
}

/** 显示浏览器时区的检查时间。
 * @param time Unix 毫秒。
 * @returns 中文日期和分钟精度时间。
 */
export function checkTime(time: number): string {
  return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }).format(time)
}

/** 显示可公开的连接目标，远程条目只展示主机名。
 * @param draft 正在预览的配置。
 * @returns 主机或本地程序，目标缺少时为空。
 */
export function shortTarget(draft: McpDraft): string {
  if (!draft.url) return draft.command ?? ''
  return URL.canParse(draft.url) ? new URL(draft.url).host : draft.url
}
