import { onScopeDispose, shallowReactive, watch, type Ref } from 'vue'
import { isImageFile, releaseBotImage, uploadBotImage, type BotImage } from '@/services/bot-images'

/** 本窗口中单张图片上传的可见状态。 */
export enum ImageDraftState {
  /** 上传仍在进行或等待 Go 回执。 */ Uploading = 'uploading',
  /** Go 已确认可随消息发送。 */ Ready = 'ready',
  /** 上传失败，用户可以重试或移除。 */ Failed = 'failed'
}

/** 图片在当前草稿的预览与上传进度。 */
export interface BotImageDraft {
  /** 本次上传幂等身份。 */ id: string
  /** 当前 File 的浏览器预览，移除时释放。 */ preview: string
  /** 上行状态。 */ state: ImageDraftState
  /** 当前上传百分比，等待回执时最多 99。 */ progress: number
  /** 上传失败时的提示。 */ error?: string
  /** Go 回执，上传成功后提供。 */ image?: BotImage
}

/** 随用户选择上传图片，关闭草稿时撤销请求并回收预览。
 * @param botId 对话组件当前的固定归属。
 * @param files 用户明确选择的草稿附件。
 * @returns 草稿图片映射、已确认身份和可等待的单图重试。
 * @example const imageDrafts = useBotImageDrafts(botId, attachments)
 */
export function useBotImageDrafts(botId: string, files: Readonly<Ref<readonly File[]>>) {
  /** 按 File 保持当前窗口内的成功回执，删除时释放暂存图。 */
  const entries = shallowReactive(new Map<File, BotImageDraft>())
  /** 当前文件上传请求的取消控制。 */
  const controls = new Map<File, AbortController>()

  /** 新图上传或重试，过期响应不更新新草稿。
   * @param file 当前还在草稿中的原图。
   * @returns 上传成功或失败状态已更新。
   */
  async function retry(file: File): Promise<void> {
    if (!files.value.includes(file) || controls.has(file)) return
    const previous = entries.get(file)
    const entry: BotImageDraft = {
      id: previous?.id ?? crypto.randomUUID(),
      preview: previous?.preview ?? URL.createObjectURL(file),
      state: ImageDraftState.Uploading,
      progress: 0
    }
    const controller = new AbortController()
    controls.set(file, controller)
    entries.set(file, entry)
    try {
      const image = await uploadBotImage(botId, entry.id, file, controller.signal, (progress) => {
        if (!controller.signal.aborted) entries.set(file, { ...entry, progress })
      })
      if (!controller.signal.aborted)
        entries.set(file, { ...entry, state: ImageDraftState.Ready, progress: 100, image })
    } catch (failure) {
      if (!controller.signal.aborted)
        entries.set(file, {
          ...entry,
          state: ImageDraftState.Failed,
          error: failure instanceof Error ? failure.message : '图片上传失败'
        })
    } finally {
      if (controls.get(file) === controller) controls.delete(file)
    }
  }

  /** 释放已离开草稿的图片。服务不可达时，由 Go 的暂存过期机制清理。
   * @param file 已移除的文件。
   * @param entry 当前的预览和上传身份。
   * @returns 本窗口和服务器清理请求已处理。
   */
  async function discard(file: File, entry: BotImageDraft): Promise<void> {
    controls.get(file)?.abort()
    controls.delete(file)
    entries.delete(file)
    URL.revokeObjectURL(entry.preview)
    try {
      await releaseBotImage(botId, entry.id)
    } catch {
      // 连接中断的未绑定暂存图由 Go 在后续上传时清理。
    }
  }

  watch(
    files,
    async (current) => {
      const removed = [...entries].filter(([file]) => !current.includes(file))
      await Promise.all([
        ...removed.map(([file, entry]) => discard(file, entry)),
        ...current.filter((file) => isImageFile(file) && !entries.has(file)).map(retry)
      ])
    },
    { immediate: true, flush: 'sync' }
  )
  onScopeDispose(() => Promise.all([...entries].map(([file, entry]) => discard(file, entry))))

  return { entries, retry }
}
