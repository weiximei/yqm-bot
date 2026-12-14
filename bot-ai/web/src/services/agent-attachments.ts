/** 浏览器处理用户已选择的 Agent 附件。所有原始内容均在用户明确提交后交给 Go。
 * @example
 * const upload = await encodeAttachment(file, signal)
 */
import { object } from './local-request'

/** 可在终态或已保存草稿中读取的附件目录项。 */
export interface AgentAttachment {
  /** 稳定附件 UUID。 */ id: string
  /** 基础文件名。 */ name: string
  /** Go 检测的媒体类型。 */ mediaType: string
  /** 文件字节数。 */ size: number
}

/** 本次提交的原始附件，在 JSON 中使用 base64。 */
export interface AgentUpload {
  /** 原文件名。 */ name: string
  /** 不含 URL 前缀的 base64。 */ data: string
}

/** 判断 Go 返回的公开附件格式。
 * @param value 同源返回的原始对象。
 * @returns 是否可安全用于已登记路由。
 */
export function isAttachment(value: unknown): value is AgentAttachment {
  const item = object(value)
  return (
    typeof item?.id === 'string' &&
    typeof item.name === 'string' &&
    typeof item.mediaType === 'string' &&
    Number.isSafeInteger(item.size)
  )
}

/** 读取响应内的可选附件目录。
 * @param value 业务响应字段，旧版可缺省。
 * @returns 经过运行时校验的附件。
 * @throws 响应格式无效。
 */
export function parseAttachments(value: unknown): AgentAttachment[] {
  if (value === undefined) return []
  if (!Array.isArray(value) || !value.every(isAttachment)) throw new Error('Agent 附件格式无效')
  return value
}

/** 生成当前会话附件的同源地址。
 * @param session 存储附件的会话 UUID。
 * @param id Go 分配的附件 UUID。
 * @param download 是否下载原件，缺省图像可内联。
 * @returns 安全编码后的地址。
 */
export function agentAttachmentUrl(session: string, id: string, download = false): string {
  return (
    '/api/v1/agent/sessions/' +
    encodeURIComponent(session) +
    '/attachments/' +
    encodeURIComponent(id) +
    (download ? '?download=1' : '')
  )
}

/** 对已选文件进行同源接口所需的编码。
 * @param file 用户选择的文件。
 * @param signal 读取生命周期。
 * @returns 待提交的文件原件。
 * @throws 读取或取消失败。
 */
export async function encodeAttachment(file: File, signal: AbortSignal): Promise<AgentUpload> {
  signal.throwIfAborted()
  const reader = new FileReader()
  return new Promise((resolve, reject) => {
    /** 读完后取消额外的生命周期监听。 */
    function cleanup(): void {
      signal.removeEventListener('abort', abort)
    }
    /** 关闭正在读的文件。 */
    function abort(): void {
      reader.abort()
    }
    reader.onloadend = cleanup
    reader.onabort = () => reject(signal.reason ?? new Error('附件读取已取消'))
    reader.onerror = () => reject(reader.error ?? new Error('附件读取失败'))
    reader.onload = () => {
      const data = typeof reader.result === 'string' ? reader.result.split(',', 2)[1] : undefined
      if (data === undefined) reject(new Error('附件读取失败'))
      else resolve({ name: file.name, data })
    }
    signal.addEventListener('abort', abort, { once: true })
    reader.readAsDataURL(file)
  })
}

/** 从同源的归属地址取回用户持有的已存原文件。
 * @param url 由工作台服务生成的原件地址。
 * @param attachment 已验证的名称和大小。
 * @param signal 关闭当前会话或交接时取消。
 * @returns 可供用户继续编辑或转交的原文件。
 * @throws 原件不存在、超时或大小异常。
 */
export async function readAttachmentFile(
  url: string,
  attachment: AgentAttachment,
  signal: AbortSignal
): Promise<File> {
  const response = await fetch(url, {
    signal: AbortSignal.any([signal, AbortSignal.timeout(8000)])
  })
  if (!response.ok) throw new Error('读取原文件失败：' + attachment.name)
  const blob = await response.blob()
  if (blob.size !== attachment.size || blob.size > 2 * 1024 * 1024) throw new Error('附件大小无效')
  return new File([blob], attachment.name, { type: attachment.mediaType })
}

/** 只提取 Markdown 中明确引用的本地文本路径，服务端仍重新限制归属与类型。
 * @param text 已保存的对话回复。
 * @returns 最多 8 个唯一的相对文本路径。
 */
export function agentArtifactPaths(text: string): string[] {
  const paths = Array.from(text.matchAll(/\]\(([^()\r\n]+)\)/g), (match) => match[1]?.trim() ?? '')
  return [
    ...new Set(
      paths.filter(
        (path) =>
          /^[\p{L}\p{N}_][\p{L}\p{N}_. /-]{0,200}\.(?:md|txt|csv|json|ya?ml|log)$/iu.test(path) &&
          !path.split('/').includes('..')
      )
    )
  ].slice(0, 8)
}
