<script setup lang="ts">
/** Agent 与 Bot 共用的内联可视化。通过归档 ID 延迟读取，沙箱内运行图表，无对外事件。
 * @example <ChatVisualizationCard :artifact="artifact" />
 */
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useIntersectionObserver } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import { useTheme } from '@/composables/useTheme'
import {
  ChatVisualizationMode,
  readChatVisualization,
  type ChatVisualization
} from '@/services/chat-visualizations'
import { visualizationDocument } from './visualization-document'

/** 当前组件实例绑定一个不可变的归档 ID。调用方以 ID 为 key。 */
const props = defineProps<{
  /** Go 持久化的产物引用。 */ artifact: ChatVisualization
}>()
/** 用于近视口开始读取，避免历史加载所有 HTML。 */
const card = useTemplateRef('card')
/** iframe 的实际实例，用于核验事件来源。 */
const frame = useTemplateRef('frame')
/** 空值在等待进入视口或请求中；成功后为带隔离策略的整个文档。 */
const documentText = ref('')
/** 主文档与静态模块加载后才允许操作图表控件。 */
const ready = ref(false)
/** 读取失败时显示提示并允许重试。 */
const problem = ref('')
/** 当前请求的生命周期，卸载时取消且阻止过期更新。 */
let pending: AbortController | undefined
/** 默认高度在片段完成测量后更新，单位为 CSS 像素。 */
const height = ref(250)
/** 宽模式可以使用更高的交互区域。 */
const wide = computed(() => props.artifact.mode === ChatVisualizationMode.Wide)
/** iframe 的无障碍名称。 */
const title = computed(() => props.artifact.title || '交互式可视化')
/** 与工作台已有主题保持同步，切换时保留 iframe 内的选择。 */
const { currentTheme, resolvedMode } = useTheme()

/** 读取产物并交给隔离容器，响应过期时不更新页面。 */
async function load(): Promise<void> {
  if (pending || documentText.value) return
  const controller = new AbortController()
  pending = controller
  problem.value = ''
  try {
    const fragment = await readChatVisualization(props.artifact.id, controller.signal)
    if (!controller.signal.aborted) documentText.value = visualizationDocument(fragment)
  } catch {
    if (!controller.signal.aborted) problem.value = '可视化结果暂时无法显示。'
  } finally {
    if (pending === controller) pending = undefined
  }
}

/** 进入附近视口后只启动一次，失败后的重试由用户触发。 */
const { stop: stopObserving } = useIntersectionObserver(
  card,
  ([entry]) => {
    if (!entry?.isIntersecting) return
    stopObserving()
    return load()
  },
  { rootMargin: '240px' }
)

/** 向已加载的沙箱发送主题值，目标 iframe 使用不透明源。 */
function syncTheme(): void {
  const styles = getComputedStyle(window.document.documentElement)
  const colors = Object.fromEntries(
    [
      '--background',
      '--foreground',
      '--border',
      '--muted',
      '--muted-foreground',
      '--primary',
      '--primary-foreground'
    ].map((name) => [name, styles.getPropertyValue(name).trim()])
  )
  frame.value?.contentWindow?.postMessage(
    { type: 'yqm-visualization-theme', mode: resolvedMode.value, colors },
    '*'
  )
}

/** iframe 确认主文档加载后同步主题并呈现交互控件。 */
function showFrame(): void {
  syncTheme()
  ready.value = true
}

/** 只接受当前 iframe 的尺寸通知，限制最大高度以保留回复滚动。
 * @param event 浏览器收到的沙箱消息。
 */
function resize(event: MessageEvent): void {
  if (
    !frame.value?.contentWindow ||
    event.source !== frame.value.contentWindow ||
    event.origin !== 'null' ||
    event.data?.type !== 'yqm-visualization-height' ||
    typeof event.data.height !== 'number' ||
    !Number.isFinite(event.data.height)
  )
    return
  height.value = Math.max(100, Math.min(wide.value ? 760 : 560, Math.ceil(event.data.height)))
}

watch([currentTheme, resolvedMode], syncTheme, { flush: 'post' })
onMounted(() => window.addEventListener('message', resize))
onBeforeUnmount(() => {
  window.removeEventListener('message', resize)
  pending?.abort()
})
</script>

<template>
  <figure
    ref="card"
    class="relative my-3 min-w-0 overflow-hidden rounded-lg border border-border bg-background"
  >
    <iframe
      v-if="documentText"
      ref="frame"
      class="w-full border-0"
      :class="ready ? 'block' : 'absolute invisible'"
      :style="{ height: height + 'px' }"
      :title="title"
      :srcdoc="documentText"
      sandbox="allow-scripts"
      referrerpolicy="no-referrer"
      @load="showFrame"
    />
    <div
      v-if="!ready"
      class="flex min-h-20 flex-wrap items-center gap-2 px-3 py-2 text-sm text-muted-foreground"
    >
      <span role="status">{{ problem || '正在加载可视化…' }}</span>
      <Button v-if="problem" type="button" variant="outline" size="sm" @click="load">重试</Button>
    </div>
  </figure>
</template>
