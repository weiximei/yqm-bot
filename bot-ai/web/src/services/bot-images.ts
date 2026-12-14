/** Bot 的本机图片上传与原图地址契约，绑定到当前 Bot，不接触本机路径。
 * @example await uploadBotImage(botId, uploadId, file, controller.signal, showProgress)
 */
import { Method, object, request } from './local-request'

/** 用户消息下已发送的图片信息，文件内容通过受控地址读取。 */
export interface BotImage {
  /** 同一 Bot 下的图片稳定地址。 */ id: string
  /** 展示与下载使用的基础文件名。 */ name: string
  /** Go 核实的图片 MIME 类型。 */ mediaType: string
  /** 文件原始字节数。 */ size: number
}

/** 上传图片体量，同 Go 的 2 MiB 单图上限一致。 */
export const botImageByteLimit = 2 * 1024 * 1024

/** 判断浏览器是否把该文件识别为图片，具体格式在 Go 复核。
 * @param file 浏览器用户明确添加的文件。
 * @returns 是否使用图片上传入口。
 */
export function isImageFile(file: File): boolean {
  return file.type.startsWith('image/') || /\.(png|jpe?g|gif|webp|svg|avif|heic)$/i.test(file.name)
}

/** 校验 Go 返回的只读图片摘要。
 * @param raw 未知接口对象。
 * @returns 是否为支持格式且体量合法的图片。
 */
export function isBotImage(raw: unknown): raw is BotImage {
  const image = object(raw)
  return (
    typeof image?.id === 'string' &&
    !!image.id &&
    typeof image.name === 'string' &&
    !!image.name &&
    ['image/png', 'image/jpeg', 'image/gif'].some((media) => media === image.mediaType) &&
    typeof image.size === 'number' &&
    Number.isSafeInteger(image.size) &&
    image.size > 0 &&
    image.size <= botImageByteLimit
  )
}

/** 创建同源的只读、下载或上传地址，参数只使用经过编码的稳定 ID。
 * @param botId 当前 Bot 的稳定 ID。
 * @param id 图片 ID。
 * @param download 指定附件下载，默认直接显示。
 * @returns 可用于本机连接的同源路径。
 */
export function botImageURL(botId: string, id: string, download = false): string {
  const path = '/api/v1/bots/' + encodeURIComponent(botId) + '/images/' + encodeURIComponent(id)
  return download ? path + '?download=1' : path
}

/** 上传一张用户选择的图片。重复同一次失败上传时沿用原 ID。
 * @param botId 当前会话归属的 Bot。
 * @param id 这次图片上传的幂等身份。
 * @param file 浏览器用户已提供的文件。
 * @param signal 草稿关闭、切换或移除时取消。
 * @param progress 每次浏览器确认已上传的百分比。
 * @returns Go 确认保存在当前 Bot 下的图片摘要。
 * @throws Go 校验、网络、超时或取消时拒绝。
 */
export async function uploadBotImage(
  botId: string,
  id: string,
  file: File,
  signal: AbortSignal,
  progress: (percent: number) => void
): Promise<BotImage> {
  signal.throwIfAborted()
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    /** 将草稿的取消传递给上传连接。 */
    const abort = (): void => xhr.abort()
    signal.addEventListener('abort', abort, { once: true })
    xhr.addEventListener('loadend', () => signal.removeEventListener('abort', abort), {
      once: true
    })
    xhr.open('POST', botImageURL(botId, id) + '?name=' + encodeURIComponent(file.name || '图片'))
    xhr.responseType = 'json'
    xhr.timeout = 20_000
    xhr.setRequestHeader('Content-Type', 'application/octet-stream')
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable)
        progress(Math.min(99, Math.round((event.loaded * 100) / event.total)))
    }
    xhr.onload = () => {
      const body: unknown = xhr.response
      if (xhr.status === 201 && isBotImage(body) && body.id === id) resolve(body)
      else {
        const message = object(body)?.message
        reject(new Error(typeof message === 'string' ? message : '图片上传失败，请重试'))
      }
    }
    xhr.onerror = () => reject(new Error('连接已中断，请重试上传'))
    xhr.ontimeout = () => reject(new Error('上传超时，请重试'))
    xhr.onabort = () => reject(new DOMException('已取消上传', 'AbortError'))
    xhr.send(file)
  })
}

/** 移除已放弃的暂存图，已绑定到历史的图片在 Go 中保留。
 * @param botId 草稿归属的 Bot。
 * @param id 这次已移除的上传身份。
 * @returns Go 完成释放后返回。
 * @throws 网络或 Go 请求失败。
 */
export async function releaseBotImage(botId: string, id: string): Promise<void> {
  await request(botImageURL(botId, id), Method.Delete, AbortSignal.timeout(5000))
}
