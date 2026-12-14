<script setup lang="ts">
/** 私有浏览器预览。协调显式实时订阅、历史证据与当前执行器的人工输入。 */
import { computed, onScopeDispose, shallowRef, ref, watch } from 'vue'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { testing } from '@/services/testing'
import {
  TestOutcome,
  TestBrowserMode,
  type TestLiveFrame,
  type TestManualPrompt,
  type TestRun
} from '@/services/testing-types'
import { activeRun } from '../../presentation'
import BrowserObservation from './BrowserObservation.vue'

/** 可见的运行详情和冻结报告。 */
const props = defineProps<{
  /** 当前正在观察的运行。 */ run: TestRun
  /** 当前工作台是否可见。 */ visible: boolean
}>()

/** 扩展观察浮层开关。 */
const open = ref(false)
/** 当前界面明确选择实时画面后才为真，切换运行时复位。 */
const embedded = ref(false)
/** 订阅收到的最新一帧，关闭或终止时释放。 */
const streamedFrame = shallowRef<TestLiveFrame>()
/** 人工提示现场的最近静帧，提示结束时清除。 */
const manualFrame = shallowRef<TestLiveFrame>()
/** 当前等待人工输入的步骤。 */
const manual = shallowRef<TestManualPrompt>()
/** 已自动打开过的等待项，关闭浮层后可手动重开。 */
let openedPrompt = ''
/** 私有请求取消控制。 */
let submission: AbortController | undefined
/** 提交人工输入是否在途。 */
const busy = ref(false)
/** 人工状态暂不可用时显示反馈。 */
const manualFailure = ref('')
/** 实时订阅出错或重连时显示反馈。 */
const streamFailure = ref('')
/** 人工输入被拒绝时保留在同一面板提示。 */
const submitError = ref('')
/** 本轮是否已选择在本机窗口观看实况。 */
const headed = computed(() => props.run.start.browserMode === TestBrowserMode.Headed)
/** 活动的结构化运行支持启停页面内观察。 */
const canObserve = computed(
  () =>
    (props.run.status === TestOutcome.Queued || props.run.status === TestOutcome.Running) &&
    props.run.batches.some(({ steps }) => steps.length > 0)
)
/** 优先显示订阅画面，人工等待仍可查看自己的静帧。 */
const frame = computed(() => streamedFrame.value ?? (manual.value ? manualFrame.value : undefined))
/** 最近保存的证据是否可从观察浮层查看。 */
const hasEvidence = computed(() => props.run.results.some(({ artifact }) => !!artifact))
/** 当前运行等待输入时展示可核对的步骤名称。 */
const pendingTitle = computed(() => {
  const prompt = manual.value
  if (!prompt) return ''
  const steps = props.run.batches[prompt.batch]?.steps
  return steps?.[prompt.index]
    ? '步骤 ' + (prompt.index + 1) + ' / ' + steps.length + ' · ' + steps[prompt.index]?.name
    : ''
})
/** 预览卡只显示正在观看或已经保存的真实画面。 */
const thumbnail = computed(
  () => streamedFrame.value && 'data:image/jpeg;base64,' + streamedFrame.value.jpeg
)
/** 预览卡文案与已观察到的连接状态一致。 */
const status = computed(() => {
  if (manual.value) return pendingTitle.value
  if (streamFailure.value || manualFailure.value) return streamFailure.value || manualFailure.value
  if (embedded.value) return streamedFrame.value ? '实时画面' : '正在连接实时画面…'
  if (headed.value && activeRun(props.run.status)) return '可在本机浏览器窗口观看脚本操作。'
  return hasEvidence.value ? '可查看已保存的步骤截图。' : '可开启平台内实时画面。'
})

watch(open, (visible) => {
  if (!visible) embedded.value = false
})
watch(
  [() => props.run.id, () => props.visible, canObserve],
  () => {
    embedded.value = false
    if (!props.visible) open.value = false
  },
  { flush: 'sync' }
)
watch(
  [
    () => props.visible && props.run.status === TestOutcome.Running && embedded.value,
    () => props.run.id
  ],
  ([enabled, id], _, onCleanup) => {
    streamedFrame.value = undefined
    streamFailure.value = ''
    if (!enabled) return
    const close = testing.observeFrames(
      id,
      (view) => {
        streamedFrame.value = view.frame
        streamFailure.value = ''
        if (!view.active) embedded.value = false
      },
      () => {
        streamedFrame.value = undefined
        streamFailure.value = '暂时无法读取实时画面。已保存的步骤截图仍可查看。'
      }
    )
    onCleanup(close)
  },
  { flush: 'sync' }
)

watch(
  [() => props.visible && activeRun(props.run.status), () => props.run.id],
  ([enabled, id], previous, onCleanup) => {
    if (previous?.[1] !== id) {
      open.value = false
      manual.value = undefined
      submission?.abort()
    }
    let timer: ReturnType<typeof setTimeout> | undefined
    const abort = new AbortController()
    let version = 0
    manualFrame.value = undefined
    manualFailure.value = ''
    if (!enabled) {
      manual.value = undefined
      submission?.abort()
      return
    }
    onCleanup(() => {
      abort.abort()
      clearTimeout(timer)
    })

    /** 串行读取人工等待状态和静帧，失败后按相同频率恢复。 */
    async function refresh(): Promise<void> {
      try {
        const value = await testing.live(id, version, abort.signal)
        if (abort.signal.aborted) return
        if (!value.manual) {
          manualFrame.value = undefined
        } else if (value.frameVersion !== version) {
          manualFrame.value = value.frame
        }
        version = value.frameVersion
        manual.value = value.manual
        manualFailure.value = ''
        if (value.manual && openedPrompt !== value.manual.id) {
          openedPrompt = value.manual.id
          submitError.value = ''
          open.value = true
        }
      } catch {
        if (!abort.signal.aborted) manualFailure.value = '暂时无法读取人工步骤状态。'
      } finally {
        if (!abort.signal.aborted) timer = setTimeout(refresh, 500)
      }
    }
    return refresh()
  },
  { immediate: true }
)
onScopeDispose(() => submission?.abort())

/** 提交界面中手动输入的当前值，失效的步骤由 Go 拒绝。
 * @param value 用户刚完成的现场输入。
 */
async function submit(value: string): Promise<void> {
  const prompt = manual.value
  if (!prompt || busy.value) return
  const controller = new AbortController()
  submission = controller
  busy.value = true
  submitError.value = ''
  try {
    await testing.submitManual(props.run.id, prompt.id, value, controller.signal)
    if (!controller.signal.aborted && manual.value?.id === prompt.id) manual.value = undefined
  } catch (error) {
    if (!controller.signal.aborted)
      submitError.value = error instanceof Error ? error.message : '无法提交，请重试。'
  } finally {
    if (submission === controller) {
      submission = undefined
      busy.value = false
    }
  }
}
</script>

<template>
  <article v-if="activeRun(run.status) || hasEvidence" class="testing-panel grid gap-2.5 text-xs">
    <header class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="flex items-center gap-2 !text-sm">
        <TestingActionIcon
          :name="manual ? 'design-monitor-warning' : 'design-monitor-primary'"
          :class="manual ? 'text-warning' : 'text-primary'"
        />
        {{ manual ? '当前步骤等待你的输入' : '浏览器预览' }}
      </h3>
      <span v-if="manual" class="rounded bg-warning-bg px-2 py-1 text-warning">等待输入</span>
    </header>
    <p class="testing-muted" aria-live="polite">{{ status }}</p>
    <label v-if="canObserve && !open" class="flex items-center justify-between gap-2">
      平台内实时画面
      <Switch v-model="embedded" aria-label="平台内实时画面" />
    </label>
    <img
      v-if="thumbnail && !open && !manual"
      :src="thumbnail"
      class="w-full max-h-48 rounded-md border bg-background object-contain"
      alt="被测页面缩略画面"
    />
    <div v-if="manual" class="grid gap-1 rounded-lg border bg-background p-2.5">
      <p>现场静帧</p>
      <p class="testing-muted">打开观察浮层可查看当前步骤画面。</p>
    </div>
    <p v-else-if="embedded && !streamedFrame" class="testing-muted">
      {{ streamFailure ? '可关闭后重新开启。' : '浏览器与脚本在连接期间继续执行。' }}
    </p>
    <div class="flex justify-end">
      <Button size="sm" :variant="manual ? 'default' : 'outline'" @click="open = true">
        <TestingActionIcon :name="manual ? 'design-arrow-right' : 'design-monitor'" />
        {{ manual ? '打开并填写' : '打开大图' }}
      </Button>
    </div>
  </article>
  <BrowserObservation
    v-if="visible"
    v-model:open="open"
    v-model:embedded="embedded"
    :run="run"
    :can-observe="canObserve"
    :frame="frame"
    :manual="manual"
    :busy="busy"
    :failure="streamFailure || manualFailure"
    :headed="headed"
    :streaming="!!streamedFrame"
    :submit-error="submitError"
    @submit="submit"
  />
</template>
