<script setup lang="ts">
/** AI 设置私有控制器，负责一个已保存连接的独立读写与冲突草稿，无插槽、事件和暴露方法。 */
import { watch, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import { useModelCatalogsStore } from '@/stores/model-catalogs'
import { LocalRequestError } from '@/services/local-request'
import {
  feedbackSettings,
  refreshFeedbackCatalog,
  FeedbackMode,
  FeedbackStatus,
  type FeedbackTarget,
  type FeedbackChoice,
  type FeedbackView
} from '@/services/feedback-model'
import type { AICatalog } from '@/services/workbench-settings'
import FeedbackModelField from './FeedbackModelField.vue'
/** 连接和目录由上层确认，修订变化重新查询。 */
const props = defineProps<{
  /** 单一固定品牌或命名连接。 */ target: FeedbackTarget
  /** 连接上次保存修订。 */ version: number
  /** 当前已加载的工具目录。 */ catalog?: AICatalog
  /** 主连接正在变更。 */ disabled: boolean
}>()
/** 用户首次在设置中启用可用型号时，回到对话仍需展示额外额度说明。 */
const catalogs = useModelCatalogsStore()
/** 服务端已确认的设置。 */
const saved = shallowRef<FeedbackView>()
watch(saved, (view) => {
  if (view?.status === FeedbackStatus.Ready) catalogs.feedbackAvailable = true
})
/** 冲突或网络失败时保留用户选择。 */
const draft = shallowRef<FeedbackChoice>({ mode: FeedbackMode.Auto })
/** 显式刷新后的同连接目录。 */
const refreshed = shallowRef<AICatalog>()
/** 请求进行时禁止重复提交。 */
const busy = ref(false)
/** 保存或读取的可见错误。 */
const failure = ref('')
/** 待重试的提交 ID，重放时复用。 */
const attempt = ref('')
/** 当前连接生命周期，切换或卸载时终止请求。 */
let life: AbortController
/** 可取消的目录状态补读。 */
let timer: ReturnType<typeof setTimeout> | undefined
/** 查询当前连接，显式刷新不会改写失败草稿。
 * @param force 是否重新核验工具目录。
 * @returns 完成时应用同代次快照，异常展示本地错误。
 */
async function load(force = false): Promise<void> {
  const { signal } = life
  const target = props.target
  clearTimeout(timer)
  busy.value = true
  try {
    if (force) {
      const catalog = await refreshFeedbackCatalog(target, signal)
      if (signal.aborted) return
      refreshed.value = catalog
    }
    const result = await feedbackSettings(target, signal)
    if (signal.aborted) return
    saved.value = result
    if (!attempt.value) {
      draft.value = result
      failure.value = ''
    }
    if (result.status === FeedbackStatus.Discovering || result.status === FeedbackStatus.Cooldown) {
      timer = setTimeout(
        () => load(),
        result.retryAt ? Math.max(1000, result.retryAt - Date.now()) : 1000
      )
    }
  } catch (error) {
    if (!signal.aborted) failure.value = error instanceof Error ? error.message : '读取轻量模型失败'
  } finally {
    if (!signal.aborted) busy.value = false
  }
}
/** 独立提交，409 时读取新修订并保留原选择供用户明确重试。
 * @param choice 选中的模式和可选型号，省略时重试现有草稿。
 * @returns 应用新快照或展示失败，不向外传播请求异常。
 */
async function save(choice?: FeedbackChoice): Promise<void> {
  if (!saved.value || busy.value) return
  const { signal } = life
  clearTimeout(timer)
  if (choice) {
    draft.value = choice
    attempt.value = crypto.randomUUID()
  }
  busy.value = true
  try {
    const result = await feedbackSettings(props.target, signal, {
      requestId: attempt.value,
      base: saved.value,
      choice: draft.value
    })
    if (signal.aborted) return
    saved.value = draft.value = result
    failure.value = attempt.value = ''
  } catch (error) {
    if (signal.aborted) return
    if (error instanceof LocalRequestError && error.status === 409) {
      failure.value = '连接或型号已变化，已保留选择。请核对后重试。'
      attempt.value = crypto.randomUUID()
      await load()
    } else failure.value = error instanceof Error ? error.message : '轻量模型保存失败'
  } finally {
    if (!signal.aborted) busy.value = false
  }
}
watch(
  [() => props.target.connectionId, () => props.target.provider, () => props.version],
  (_, prior, cleanup) => {
    life = new AbortController()
    cleanup(() => {
      life.abort()
      clearTimeout(timer)
    })
    if (!prior || prior[0] !== props.target.connectionId || prior[1] !== props.target.provider) {
      saved.value = refreshed.value = undefined
      failure.value = attempt.value = ''
      draft.value = { mode: FeedbackMode.Auto }
    }
    return load()
  },
  { immediate: true }
)
</script>
<template>
  <div class="col-span-full grid min-w-0 gap-2">
    <FeedbackModelField
      :catalog="refreshed ?? catalog"
      :status="saved"
      :model-value="draft"
      :busy="busy || disabled"
      @refresh="load(true)"
      @update:model-value="save"
    />
    <div v-if="failure" role="alert" class="flex flex-wrap items-center gap-2 text-xs text-danger">
      {{ failure }}
      <Button
        v-if="attempt"
        type="button"
        size="sm"
        variant="outline"
        :disabled="busy || disabled"
        @click="save()"
        >重试保存</Button
      >
    </div>
  </div>
</template>
