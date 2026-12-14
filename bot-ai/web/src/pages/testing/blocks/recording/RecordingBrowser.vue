<script setup lang="ts">
/** 录制私有浏览器画面。坐标按真实视口换算，输入只随本次控制事件传递。 */
import { ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  TestRecordingAction,
  TestRecordingState,
  type TestRecording,
  type TestRecordingControl
} from '@/services/testing-recording'

/** 受控浏览器当前快照及鼠标用途。 */
const props = defineProps<{
  /** 当前会话。 */ view?: TestRecording
  /** 本机正在处理上一条控制。 */ busy: boolean
  /** 点击只取候选。 */ picking: boolean
  /** 已登记站点，用于显示来源。 */ origin: string
}>()
/** 向会话控制器交付用户操作。 */
const emit = defineEmits<{ /** 当前鼠标或表单动作。 */ control: [value: TestRecordingControl] }>()
/** 站内导航输入，默认跟随当前页面。 */
const path = ref('/')
/** 临时现场输入，提交后清空。 */
const value = ref('')
watch(
  () => props.view?.path,
  (next) => {
    if (next) path.value = next
  },
  { immediate: true }
)

/** 将图片上的像素位置转换为 Chromium 的视口坐标。
 * @param event 本轮鼠标或触控点击。
 */
function point(event: MouseEvent): void {
  const frame = props.view?.frame
  if (!frame || props.busy || !(event.currentTarget instanceof HTMLElement)) return
  const box = event.currentTarget.getBoundingClientRect()
  if (!box.width || !box.height) return
  const x = Math.min(
    frame.width - 1,
    Math.max(0, Math.floor(((event.clientX - box.left) * frame.width) / box.width))
  )
  const y = Math.min(
    frame.height - 1,
    Math.max(0, Math.floor(((event.clientY - box.top) * frame.height) / box.height))
  )
  emit('control', {
    action: props.picking ? TestRecordingAction.Pick : TestRecordingAction.Click,
    x,
    y
  })
}

/** 仅向本次浏览器命令提供现场输入。 */
function fill(): void {
  emit('control', { action: TestRecordingAction.Input, text: value.value })
  value.value = ''
}

/** 固定浏览器视口内的纵向滚动，不将滚动写成测试步骤。
 * @param event 用户滚轮事件。
 */
function scroll(event: WheelEvent): void {
  if (!props.busy && event.deltaY)
    emit('control', {
      action: TestRecordingAction.Scroll,
      delta: Math.round(Math.max(-1000, Math.min(event.deltaY, 1000)))
    })
}
</script>

<template>
  <article class="testing-panel min-w-0">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3>{{ picking ? '当前页面' : '受控 Chromium' }}</h3>
      <span class="testing-muted"
        >{{ origin }} ·
        {{ view?.frame ? `${view.frame.width} × ${view.frame.height}` : '本机浏览器' }}</span
      >
    </div>
    <form
      class="my-3 flex items-center gap-2"
      @submit.prevent="emit('control', { action: TestRecordingAction.Navigate, text: path })"
    >
      <Input v-model="path" aria-label="站内相对路径" :disabled="busy || !view?.frame" />
      <Button type="submit" size="sm" variant="outline" :disabled="busy || !view?.frame"
        >打开页面</Button
      >
    </form>
    <button
      v-if="view?.frame"
      type="button"
      aria-label="受控浏览器画面"
      class="relative block w-full overflow-hidden rounded-md border p-0 focus-visible:outline-2 focus-visible:outline-ring"
      :class="picking ? 'cursor-crosshair' : 'cursor-pointer'"
      :aria-busy="busy"
      @click="point"
      @wheel.prevent="scroll"
    >
      <img
        class="block w-full"
        :src="`data:image/jpeg;base64,${view.frame.jpeg}`"
        alt="被测站点实时画面"
        draggable="false"
      />
    </button>
    <p v-else class="testing-empty rounded-md border" role="status">
      {{ view?.state === TestRecordingState.Failed ? '浏览器连接失败' : '正在读取真实浏览器画面…' }}
    </p>
    <form v-if="view?.frame" class="mt-3 flex flex-wrap items-center gap-2" @submit.prevent="fill">
      <Input
        v-model="value"
        class="min-w-32 flex-1"
        aria-label="选中控件的现场输入"
        :type="view.state === TestRecordingState.Login ? 'password' : 'text'"
        autocomplete="off"
        placeholder="点击页面输入框后填写"
        :disabled="busy"
      />
      <Button type="submit" size="sm" variant="outline" :disabled="busy">填入选中控件</Button>
      <Button
        size="sm"
        variant="ghost"
        :disabled="busy"
        @click="emit('control', { action: TestRecordingAction.Scroll, delta: -480 })"
        >向上滚动</Button
      >
      <Button
        size="sm"
        variant="ghost"
        :disabled="busy"
        @click="emit('control', { action: TestRecordingAction.Scroll, delta: 480 })"
        >向下滚动</Button
      >
    </form>
  </article>
</template>
