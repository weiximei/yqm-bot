<script setup lang="ts">
/** 公共消息注册项。默认插槽渲染消息；稳定 ID 用于跳转和恢复定位。 */
import { Primitive } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { computed, onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue'
import { useMessageScrollerRegister } from './useMessageScroller'

/** 调用方提供的公开属性。 */
const props = withDefaults(
  defineProps<{
    /** 用于注册和定位的稳定消息身份。 */
    messageId?: string
    /** 新增时是否主动锚定，默认关闭。 */
    scrollAnchor?: boolean
    /** 附加类名，与默认样式合并。 */
    class?: HTMLAttributes['class']
    /** 由插槽首个元素承载消息语义，默认使用容器 div。 */
    asChild?: boolean
  }>(),
  {
    scrollAnchor: false
  }
)

const register = useMessageScrollerRegister()

/** 消息实际注册的根节点。 */
const itemRef = useTemplateRef('item')
/** Reka 渲染后的原生根节点，可作为定位和交互目标。 */
const itemEl = computed(() => {
  const element: unknown = itemRef.value?.$el
  return element instanceof HTMLElement ? element : null
})

onMounted(() => {
  if (props.messageId && itemEl.value) register(props.messageId, itemEl.value, null)
})

watch(
  () => props.messageId,
  (messageId, previousMessageId) => {
    const element = itemEl.value
    if (!element) return
    if (previousMessageId) register(previousMessageId, null, element)
    if (messageId) register(messageId, element, null)
  }
)

onBeforeUnmount(() => {
  if (props.messageId && itemEl.value) register(props.messageId, null, itemEl.value)
})
</script>

<template>
  <Primitive
    ref="item"
    :as-child="asChild"
    data-slot="message-scroller-item"
    :data-message-id="messageId"
    :data-scroll-anchor="scrollAnchor ? 'true' : 'false'"
    :class="
      cn(
        'min-w-0 shrink-0 [contain-intrinsic-size:auto_10rem] [content-visibility:auto]',
        props.class
      )
    "
  >
    <slot />
  </Primitive>
</template>
