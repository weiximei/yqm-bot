/**
 * 用例库私有的用例与编排 YAML 编辑状态。资产编辑器提供草稿来源和更新函数。
 * 本实例管理校验与同步请求，关闭浮层、切换资产或卸载时释放请求。
 * @example
 * import { useAssetYAML } from './useAssetYAML'
 * const yaml = useAssetYAML(() => draft.value, (value) => (draft.value.draft = value))
 */
import { onScopeDispose, ref, watch } from 'vue'
import { testing } from '@/services/testing'
import {
  AssetKind,
  type TestAsset,
  type TestAssetYAMLEdit,
  type TestDefinition
} from '@/services/testing-types'

/** 保留条目在原有 YAML 中的节点位置，供跨表单和原文编辑使用。
 * @param asset 读取当前资产编辑副本。
 * @param applyDraft 将已校验的 YAML 解析结果交给表单。
 * @returns 浮层、请求状态及本次保存的 YAML 信息。
 */
export function useAssetYAML(asset: () => TestAsset, applyDraft: (value: TestDefinition) => void) {
  /** YAML 浮层开关。 */ const open = ref(false)
  /** 可在浮层继续修复的原文。 */ const text = ref('')
  /** 远程原文或校验请求是否在途。 */ const busy = ref(false)
  /** 当前浮层可恢复的失败反馈。 */ const error = ref('')
  /** 源文件已在外部更新，应用后才允许覆盖该修订。 */ const changed = ref(false)
  /** 相对数据根的源文件位置，未保存时为空。 */ const path = ref('')
  /** 供表单修改步骤或环节时一起移动的原下标。 */
  const stepOrder = ref(positions(asset().kind, asset().draft))
  /** 已应用的原文，后续表单继续以该文本为合并基准。 */
  let applied: Omit<TestAssetYAMLEdit, 'stepOrder'> | undefined
  /** 本次浮层读取到的源文件令牌。 */ let fingerprint: string | undefined
  /** 当前浮层请求的取消控制。 */ let request: AbortController | undefined

  /** 结束过期请求并释放忙碌状态。 */
  function cancel(): void {
    request?.abort()
    request = undefined
    busy.value = false
  }

  /** 在资产保存回写或切换时丢弃前一用例的原文基准。 */
  function reset(): void {
    cancel()
    open.value = false
    applied = undefined
    fingerprint = undefined
    path.value = ''
    stepOrder.value = positions(asset().kind, asset().draft)
  }

  watch(open, (active) => {
    if (!active) cancel()
  })
  onScopeDispose(cancel)

  /** 执行一次浮层请求，已取消的响应不覆盖新用例或错误状态。
   * @param work 本次读取和校验动作。
   * @returns 已完成或已反馈的请求。
   */
  async function load(work: (signal: AbortSignal) => Promise<void>): Promise<void> {
    cancel()
    const controller = new AbortController()
    request = controller
    busy.value = true
    error.value = ''
    try {
      await work(controller.signal)
    } catch (reason) {
      if (!controller.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '无法读取或校验用例 YAML。'
    } finally {
      if (request === controller) {
        request = undefined
        busy.value = false
      }
    }
  }

  /** 打开源编辑器，按当前表单更新源文，外部修改时显示磁盘中的原文。
   * @param reload 为真时显式重新读取磁盘，保留表单直到用户应用。
   * @returns 源文显示或错误反馈完成。
   */
  function show(reload = false): Promise<void> {
    const current = asset()
    const kind = current.kind === AssetKind.Flow ? AssetKind.Flow : AssetKind.Case
    open.value = true
    changed.value = false
    if (!reload) text.value = applied?.text ?? ''
    return load(async (signal) => {
      const source =
        current.id && (reload || !applied)
          ? await testing.readAssetYAML(current.projectId, current.id, signal)
          : undefined
      if (signal.aborted) return
      if (source && source.revision !== current.revision)
        throw new Error('测试定义已在其他编辑器保存，请刷新页面后重新打开。')
      fingerprint = source?.fingerprint ?? applied?.fingerprint
      if (source) path.value = source.path
      const base = source?.text ?? applied?.text ?? ''
      text.value = base
      changed.value = source?.changed ?? false
      if (source && (reload || source.changed)) {
        return
      }
      const preview = await testing.previewAssetYAML(
        {
          kind,
          text: base,
          draft: {
            ...current.draft,
            name:
              current.draft.name.trim() || (kind === AssetKind.Flow ? '未命名编排' : '未命名用例')
          },
          stepOrder: stepOrder.value
        },
        signal
      )
      if (!signal.aborted) text.value = preview.text
    })
  }

  /** 校验编辑后的 YAML，将原文与表单保持在同一个草稿，正式保存仍走资产按钮。
   * @returns 校验完成并应用，或保留原文显示错误。
   */
  function apply(): Promise<void> {
    const kind = asset().kind === AssetKind.Flow ? AssetKind.Flow : AssetKind.Case
    return load(async (signal) => {
      const preview = await testing.previewAssetYAML({ kind, text: text.value }, signal)
      if (signal.aborted) return
      applyDraft(preview.draft)
      applied = { text: preview.text, fingerprint }
      stepOrder.value = positions(kind, preview.draft)
      open.value = false
    })
  }

  /** 获取本次表单保存需要的 YAML 信息。
   * @returns 原文并发令牌和原步骤下标，供服务保留注释。
   */
  function edits(): TestAssetYAMLEdit {
    return { ...applied, stepOrder: [...stepOrder.value] }
  }

  return { open, text, busy, error, changed, path, stepOrder, reset, show, apply, edits }
}

/** 为原文重置时的每一步或环节建立位置。
 * @param kind 当前用例库的资产类别。
 * @param definition 从服务读取的定义。
 * @returns 与定义条目一一对应的原位置。
 */
function positions(kind: AssetKind, definition: TestDefinition): number[] {
  const items = kind === AssetKind.Flow ? definition.members : definition.steps
  return items.map((_, index) => index)
}
