<script setup lang="ts">
/** 公共消息正文容器。默认插槽承载消息行；内部观察正文挂载与尺寸变化，卸载时释放。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { onBeforeUnmount, onMounted, useTemplateRef } from 'vue'
import { useMessageScrollerContext } from './useMessageScroller'

/** 调用方提供的公开属性。 */
const props = defineProps<{
  /** 附加类名，与默认样式合并。 */
  class?: HTMLAttributes['class']
  /** 跟随锚点时内部占位的附加样式。 */
  spacerClass?: HTMLAttributes['class']
}>()

const { handleContentChange, handleResize, setContentElement, setSpacerElement } =
  useMessageScrollerContext()

/** 真实正文节点，由视口引擎读取几何。 */
const contentRef = useTemplateRef<HTMLElement>('content')
/** 维持锚定可滚动范围的内部占位。 */
const spacerRef = useTemplateRef<HTMLElement>('spacer')

/** 只观察正文直系节点的变动。 */
let mutationObserver: MutationObserver | null = null
/** 负责正文或视口尺寸变化，卸载时断开。 */
let resizeObserver: ResizeObserver | null = null
/** 合并同一帧内的尺寸回调，卸载时取消。 */
let resizeFrame = 0

onMounted(() => {
  const content = contentRef.value
  if (!content) return

  setContentElement(content)
  setSpacerElement(spacerRef.value ?? null)
  handleContentChange()

  if (typeof MutationObserver !== 'undefined') {
    mutationObserver = new MutationObserver(() => handleContentChange())
    mutationObserver.observe(content, { childList: true })
  }

  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      window.cancelAnimationFrame(resizeFrame)
      resizeFrame = window.requestAnimationFrame(handleResize)
    })
    resizeObserver.observe(content)
  }
})

onBeforeUnmount(() => {
  window.cancelAnimationFrame(resizeFrame)
  mutationObserver?.disconnect()
  resizeObserver?.disconnect()
  mutationObserver = null
  resizeObserver = null
  setContentElement(null)
  setSpacerElement(null)
})
</script>

<template>
  <div
    ref="content"
    data-slot="message-scroller-content"
    role="log"
    aria-relevant="additions"
    :class="cn('flex h-max min-h-full flex-col gap-8', props.class)"
  >
    <slot />
    <div
      ref="spacer"
      aria-hidden="true"
      data-message-scroller-spacer=""
      hidden
      :class="props.spacerClass"
    />
  </div>
</template>
