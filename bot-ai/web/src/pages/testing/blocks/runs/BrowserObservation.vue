<script setup lang="ts">
/** 私有观察浮层。由运行详情控制实时开关，展示当前画面、历史证据和人工填写。 */
import { computed, ref, watch } from 'vue'
import { Check, Circle } from '@lucide/vue'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { testing } from '@/services/testing'
import {
  TestOutcome,
  type TestLiveFrame,
  type TestManualPrompt,
  type TestRun
} from '@/services/testing-types'
import { activeRun, testDate } from '../../presentation'
import RunState from './RunState.vue'

/** 画面及表单由运行详情协调。 */
const props = defineProps<{
  /** 冻结执行计划和已结束的步骤。 */ run: TestRun
  /** 同一运行中最新的浏览器画面。 */ frame?: TestLiveFrame
  /** 当前运行是否支持开启实时画面。 */ canObserve: boolean
  /** 实时连接已经取得画面，人工静帧不计入。 */ streaming: boolean
  /** 本轮在执行电脑打开独立浏览器。 */ headed: boolean
  /** 当前待人工输入的步骤。 */ manual?: TestManualPrompt
  /** 当前人工输入请求在途。 */ busy: boolean
  /** 连接错误或重新连接提示。 */ failure: string
  /** 人工提交被拒绝时显示的错误。 */ submitError: string
}>()
/** 用户现场输入，交由上层向运行提交。 */
const emit = defineEmits<{ /** 当前步骤的值。 */ submit: [value: string] }>()
/** 由运行详情控制观察浮层。 */
const open = defineModel<boolean>('open', { required: true })
/** 与运行详情共用的实时画面开关。 */
const embedded = defineModel<boolean>('embedded', { required: true })

/** 窗口内比例的有限选择。 */
enum ZoomMode {
  /** 按宽高比适配可见区域。 */ Fit = 'fit',
  /** 以运行视口原始大小呈现。 */ Original = 'original'
}

/** 历史选中步骤在运行计划中的位置。 */
interface Position {
  /** 环节下标。 */ batch: number
  /** 步骤下标。 */ index: number
}

/** 默认跟随执行，点选步骤时锁定历史证据。 */
const selection = ref<Position>()
/** 画面缩放，默认适应窗口。 */
const zoom = ref(ZoomMode.Fit)
/** 本次人工填写的短文本，等待项移除时立即清除。 */
const value = ref('')
/** 观察中的环节和步骤，历史查看独立于实时执行。 */
const selected = computed(() => selection.value ?? props.manual ?? props.frame)
/** 给定步骤的历史现场。 */
const saved = computed(() => {
  if (!selection.value) return props.run.results.filter((item) => !!item.artifact).at(-1)
  const { batch, index } = selection.value
  return props.run.results.find((item) => item.batch === batch && item.index === index)
})
/** 当前预览使用即时画面时才显示实时状态。 */
const current = computed(() => (selection.value ? undefined : props.frame))
/** 展示源仅使用同源证据或内存中的固定格式 JPEG。 */
const image = computed(() =>
  current.value
    ? 'data:image/jpeg;base64,' + current.value.jpeg
    : saved.value?.artifact
      ? testing.artifact(props.run.id, saved.value.artifact)
      : ''
)
/** 该步骤的快照标题。 */
const title = computed(() => {
  if (!selected.value) return ''
  return props.run.batches[selected.value.batch]?.steps[selected.value.index]?.name ?? ''
})
/** 当前步骤在所属环节中的顺序及标题。 */
const positionLabel = computed(() => {
  if (!selected.value || !title.value) return ''
  const count = props.run.batches[selected.value.batch]?.steps.length ?? 0
  return '步骤 ' + (selected.value.index + 1) + ' / ' + count + ' · ' + title.value
})
/** 说明当前画面来源，连接中的静帧仍标为人工现场。 */
const previewLabel = computed(() => {
  if (current.value) return props.streaming ? '实时画面' : '人工步骤现场'
  if (selection.value || !activeRun(props.run.status)) return image.value ? '步骤截图' : '暂无画面'
  if (embedded.value) return props.failure ? '实时画面连接暂不可用' : '正在连接实时画面…'
  return '实时画面已关闭，脚本继续执行。'
})
/** 人工提示标题始终属于当前执行等待项。 */
const manualTitle = computed(() => {
  const pending = props.manual
  return pending && props.run.batches[pending.batch]?.steps[pending.index]?.name
})

watch(
  () => props.manual?.id,
  () => {
    selection.value = undefined
    value.value = ''
  }
)
watch(open, (visible) => {
  if (visible) selection.value = undefined
  else value.value = ''
})
watch(embedded, (enabled) => {
  if (enabled) selection.value = undefined
})

/** 判断侧栏步骤的持久通过状态。
 * @param batch 环节下标。
 * @param index 步骤下标。
 * @returns 该步骤已经通过时为真。
 */
function passed(batch: number, index: number): boolean {
  return props.run.results.some(
    (result) =>
      result.batch === batch && result.index === index && result.status === TestOutcome.Passed
  )
}

/** 用户显式提交一次手工输入。 */
function submit(): void {
  const entered = value.value.trim()
  if (entered && !props.busy) emit('submit', entered)
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent
      :show-close-button="false"
      class="flex max-h-[90dvh] w-[calc(100%-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-[1224px]"
    >
      <header class="flex min-h-[60px] shrink-0 items-center gap-2.5 border-b px-4 py-2">
        <TestingActionIcon name="design-monitor-primary" class="text-primary" />
        <div class="min-w-0 flex-1">
          <DialogTitle>浏览器观察</DialogTitle>
          <DialogDescription class="truncate text-xs">{{ run.name }}</DialogDescription>
        </div>
        <span
          v-if="manual"
          class="hidden rounded bg-warning/10 px-2 py-1 text-xs text-warning sm:inline"
        >
          等待人工输入
        </span>
        <RunState v-else :status="run.status" />
        <Button variant="outline" size="sm" @click="open = false"
          ><TestingActionIcon name="cancel" />关闭</Button
        >
      </header>
      <div class="grid min-h-0 flex-1 overflow-y-auto md:grid-cols-[minmax(0,306px)_minmax(0,1fr)]">
        <aside
          class="scrollbar-visible max-h-28 overflow-auto border-b bg-background px-3.5 py-3 md:max-h-none md:min-h-0 md:border-r md:border-b-0"
        >
          <h3 class="mb-2 text-sm font-medium">执行步骤</h3>
          <section v-for="(batch, group) in run.batches" :key="group" class="mb-4">
            <h4 class="mb-1 truncate text-xs font-medium text-muted-foreground">
              {{ batch.name }}
            </h4>
            <Button
              v-for="(step, index) in batch.steps"
              :key="index"
              :variant="
                selected?.batch === group && selected.index === index ? 'secondary' : 'ghost'
              "
              size="sm"
              class="w-full justify-start"
              @click="selection = { batch: group, index }"
            >
              <Check v-if="passed(group, index)" class="text-success" />
              <Circle v-else class="text-muted-foreground" />
              <span class="truncate">{{ step.name }}</span>
            </Button>
          </section>
        </aside>
        <div class="flex min-h-0 min-w-0 flex-col gap-2 p-3">
          <div
            class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b pb-2 text-xs"
          >
            <span
              class="rounded px-1.5 py-1"
              :class="current && streaming ? 'bg-success-bg text-success' : 'text-muted-foreground'"
              aria-live="polite"
              >{{ previewLabel }}</span
            >
            <label v-if="canObserve" class="flex items-center gap-2">
              平台内实时画面
              <Switch v-model="embedded" aria-label="平台内实时画面" />
            </label>
          </div>
          <div class="flex flex-wrap items-center gap-1 text-xs">
            <Button
              :variant="selection ? 'ghost' : 'secondary'"
              :class="{ 'bg-accent text-accent-foreground': !selection }"
              size="xs"
              :aria-pressed="!selection"
              @click="selection = undefined"
              >跟随执行</Button
            >
            <Button
              :variant="zoom === ZoomMode.Fit ? 'secondary' : 'ghost'"
              size="xs"
              :aria-pressed="zoom === ZoomMode.Fit"
              @click="zoom = ZoomMode.Fit"
              >适应窗口</Button
            >
            <Button
              :variant="zoom === ZoomMode.Original ? 'secondary' : 'ghost'"
              size="xs"
              :aria-pressed="zoom === ZoomMode.Original"
              @click="zoom = ZoomMode.Original"
              >100%</Button
            >
            <span v-if="current" class="ml-auto text-muted-foreground"
              >{{ current.width }} × {{ current.height }} · {{ testDate(current.captured) }}</span
            >
            <span v-else-if="saved?.capturedAt" class="ml-auto text-muted-foreground">{{
              testDate(saved.capturedAt)
            }}</span>
          </div>
          <p v-if="positionLabel" class="testing-muted">{{ positionLabel }}</p>
          <div
            class="scrollbar-visible flex min-h-[min(36dvh,18rem)] flex-1 overflow-auto rounded-lg border bg-background"
          >
            <img
              v-if="image"
              :src="image"
              :class="
                zoom === ZoomMode.Fit
                  ? 'm-auto max-h-[56dvh] max-w-full object-contain'
                  : 'm-auto max-w-none shrink-0'
              "
              alt="被测页面画面"
            />
            <p v-else class="testing-muted m-auto px-4 py-6">
              {{
                failure ||
                (embedded && !selection ? '正在等待实时画面。' : '可查看已保存的步骤截图。')
              }}
            </p>
          </div>
          <p v-if="failure && image" role="status" class="testing-muted">{{ failure }}</p>
          <p v-if="headed && embedded && activeRun(run.status)" class="testing-muted">
            大图同步显示执行电脑上的同一网页。
          </p>
          <form
            v-if="manual"
            class="shrink-0 rounded-md border bg-card p-3"
            @submit.prevent="submit"
          >
            <p class="mb-2 text-sm font-medium" role="status">等待人工输入 · {{ manualTitle }}</p>
            <label class="testing-field">
              验证码或本轮要求的现场输入
              <Input
                v-model="value"
                maxlength="64"
                autocomplete="off"
                spellcheck="false"
                :disabled="busy"
                required
              />
            </label>
            <p v-if="submitError" role="alert" class="mt-2 text-sm text-danger">
              {{ submitError }}
            </p>
            <Button type="submit" size="sm" class="mt-2" :disabled="busy || !value.trim()">
              {{ busy ? '提交中' : '提交并继续' }}
            </Button>
          </form>
        </div>
      </div>
    </DialogContent>
  </Dialog>
</template>
