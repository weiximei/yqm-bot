import { ref, watch, type Ref } from 'vue'
import {
  readWorkspaceActivity,
  type Workspace,
  type WorkspaceActivity
} from '@/services/workbench-settings'
import { LocalRequestError } from '@/services/local-request'

/** 在工作空间设置可见时刷新当前已登记目录的 Go 活动，切换或卸载时取消。
 * @param workspace 当前可查询的已保存空间，未选中或正在编辑路径时为空。
 * @returns 当前活动快照和独立的查询错误。
 * @example
 * const { activity, error } = useWorkspaceActivity(selectedSavedWorkspace)
 */
export function useWorkspaceActivity(workspace: Readonly<Ref<Workspace | undefined>>) {
  /** 最近一次有效结果，加载或读取失败时为空。 */
  const activity = ref<WorkspaceActivity>()
  /** 当前身份读取失败的公开说明。 */
  const error = ref('')

  watch(
    workspace,
    (selected, _, onCleanup) => {
      activity.value = undefined
      error.value = ''
      if (!selected) return
      const target = selected
      const controller = new AbortController()
      let timer: ReturnType<typeof setTimeout> | undefined
      onCleanup(() => {
        controller.abort()
        clearTimeout(timer)
      })

      /** 读取当前空间，结算后才安排下次读取。 */
      async function poll(): Promise<void> {
        try {
          const current = await readWorkspaceActivity(target, controller.signal)
          if (controller.signal.aborted) return
          activity.value = current
          error.value = ''
        } catch (failure) {
          if (controller.signal.aborted) return
          activity.value = undefined
          if (failure instanceof LocalRequestError && failure.status === 409) {
            error.value = failure.message
            return
          }
          error.value = '暂时无法读取目录占用，正在重新检查。'
        }
        timer = setTimeout(poll, 2000)
      }
      return poll()
    },
    { immediate: true }
  )

  return { activity, error }
}
