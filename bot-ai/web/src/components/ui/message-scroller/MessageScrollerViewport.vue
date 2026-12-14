<script setup lang="ts">
/** 公共消息视口。默认插槽放置正文，使用全局细滚动条。
 * 支持原生滚轮、触摸和键盘滚动，卸载时释放观察器。
 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue'
import { SCROLL_KEYS, useMessageScrollerContext } from './useMessageScroller'

/** 调用方提供的公开属性。 */
const props = withDefaults(
  defineProps<{
    /** 附加类名，与默认样式合并。 */
    class?: HTMLAttributes['class']
    /** 向同一正文前插内容时保持阅读位置，默认开启。 */
    preserveScrollOnPrepend?: boolean
  }>(),
  {
    preserveScrollOnPrepend: true
  }
)

const {
  autoscrolling,
  handleResize,
  scrollableAttr,
  setPreserveScrollOnPrepend,
  setViewportElement,
  syncAfterScroll,
  userScrollIntent
} = useMessageScrollerContext()

/** 原生滚动视口，由引擎测量及控制。 */
const viewportEl = useTemplateRef<HTMLElement>('viewport')

watch(() => props.preserveScrollOnPrepend, setPreserveScrollOnPrepend, { immediate: true })

/** 同步原生可滚动按键产生的阅读意图。
 * @param event 视口收到的键盘事件。
 */
function onKeyDown(event: KeyboardEvent) {
  if (SCROLL_KEYS.has(event.key)) userScrollIntent()
}

/** 负责正文或视口尺寸变化，卸载时断开。 */
let resizeObserver: ResizeObserver | null = null
/** 合并同一帧内的尺寸回调，卸载时取消。 */
let resizeFrame = 0

onMounted(() => {
  const viewport = viewportEl.value
  setViewportElement(viewport)
  if (!viewport || typeof ResizeObserver === 'undefined') return
  resizeObserver = new ResizeObserver(() => {
    window.cancelAnimationFrame(resizeFrame)
    resizeFrame = window.requestAnimationFrame(handleResize)
  })
  resizeObserver.observe(viewport)
})

onBeforeUnmount(() => {
  window.cancelAnimationFrame(resizeFrame)
  resizeObserver?.disconnect()
  resizeObserver = null
  setViewportElement(null)
})
</script>

<template>
  <div
    ref="viewport"
    data-slot="message-scroller-viewport"
    role="region"
    aria-label="Messages"
    :tabindex="0"
    :data-scrollable="scrollableAttr"
    :data-autoscrolling="autoscrolling ? '' : undefined"
    :class="
      cn(
        'scrollbar-visible scrollbar-slim size-full min-h-0 min-w-0 scrollbar-gutter-stable overflow-y-auto overscroll-contain contain-content',
        props.class
      )
    "
    @scroll="syncAfterScroll()"
    @pointerdown.self="userScrollIntent()"
    @wheel="userScrollIntent()"
    @touchmove="userScrollIntent()"
    @keydown="onKeyDown"
  >
    <slot />
  </div>
</template>
