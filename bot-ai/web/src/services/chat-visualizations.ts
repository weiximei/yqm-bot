/** 聊天可视化产物的公开引用和同源读取。执行端路径始终保留在 Go。
 * @example
 * import { readChatVisualization } from '@/services/chat-visualizations'
 * const html = await readChatVisualization(artifactId, controller.signal)
 */
import { Method, object, request } from './local-request'

/** 可视化结果的布局模式。 */
export enum ChatVisualizationMode {
  /** 卡片使用整个回复区域并允许更高的视口。 */ Wide = 'wide'
}

/** 可视化卡片从已保存正文读取的元数据。 */
export interface ChatVisualization {
  /** Go 归档 UUID。 */ id: string
  /** 卡片标题，缺省时使用通用名称。 */ title?: string
  /** 布局缺省为常规。 */ mode?: ChatVisualizationMode
}

/** 回复片段的实际表现类型。 */
export enum ReplyPartKind {
  /** 继续使用已有 Markdown 渲染器。 */ Text = 'text',
  /** 读取已经归档的交互图。 */ Visualization = 'visualization'
}

/** 回复正文与交互图交替出现，偏移用于保留滚动和增量 DOM。 */
export type ChatReplyPart =
  | {
      /** Markdown 片段。 */ kind: ReplyPartKind.Text
      /** 片段起点的 UTF-16 偏移。 */ offset: number
      /** 保留原 Markdown 语法。 */ text: string
    }
  | {
      /** 独立可视化片段。 */ kind: ReplyPartKind.Visualization
      /** 引用起点的 UTF-16 偏移。 */ offset: number
      /** Go 返回的公开引用。 */ artifact: ChatVisualization
    }

/** Go 颁发的随机归档 UUID。 */
const artifactId = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

/** 校验正文中单条可视化引用，拒绝未知格式。
 * @param raw 已截取的 JSON。
 * @returns 通过校验的引用，格式无效时省略。
 */
function parseArtifact(raw: string): ChatVisualization | undefined {
  try {
    const artifact = object(JSON.parse(raw))
    if (typeof artifact?.id !== 'string' || !artifactId.test(artifact.id)) return
    return {
      id: artifact.id,
      title: typeof artifact.title === 'string' ? artifact.title.slice(0, 240) : undefined,
      mode: artifact.mode === ChatVisualizationMode.Wide ? ChatVisualizationMode.Wide : undefined
    }
  } catch {
    return
  }
}

/** 将已归档的引用从流式或历史回复中取出，同时保留其他正文。
 * @param text Go 流式增量合并后的正文或历史正文。
 * @returns 依原始顺序排列的正文和引用。
 * @example const parts = chatReplyParts(reply.body)
 */
export function chatReplyParts(text: string): ChatReplyPart[] {
  const parts: ChatReplyPart[] = []
  let offset = 0
  for (const match of text.matchAll(/\uE200yqm-visualization\uE202([^\uE201]{1,2048})\uE201/g)) {
    const artifact = parseArtifact(match[1] ?? '')
    if (!artifact) continue
    if (match.index > offset)
      parts.push({ kind: ReplyPartKind.Text, offset, text: text.slice(offset, match.index) })
    parts.push({ kind: ReplyPartKind.Visualization, offset: match.index, artifact })
    offset = match.index + match[0].length
  }
  if (offset < text.length)
    parts.push({ kind: ReplyPartKind.Text, offset, text: text.slice(offset) })
  return parts
}

/** 读取单个已归档片段。返回值必须使用隔离的渲染容器。
 * @param id Go 回复中提供的产物 UUID。
 * @param signal 卡片卸载或切换时取消。
 * @returns 不可信 HTML 片段。
 * @throws 归档不存在、服务失败或响应格式不符时拒绝。
 */
export async function readChatVisualization(id: string, signal: AbortSignal): Promise<string> {
  if (!artifactId.test(id)) throw new Error('可视化引用无效')
  const result = object(await request('/api/v1/chat-visualizations/' + id, Method.Get, signal))
  if (typeof result?.html !== 'string' || !result.html || result.html.length > 1024 * 1024)
    throw new Error('可视化结果格式无效')
  return result.html
}
