<script setup lang="ts">
/** 公共消息滚动容器。默认插槽承载滚动视口与滚动按钮，外层约束尺寸。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { useMessageScrollerContext } from './useMessageScroller'

/** 调用方提供的公开属性。 */
const props = defineProps<{
  /** 附加类名，与默认样式合并。 */
  class?: HTMLAttributes['class']
}>()

const { autoscrolling, scrollableAttr } = useMessageScrollerContext()
</script>

<template>
  <div
    data-slot="message-scroller"
    :data-scrollable="scrollableAttr"
    :data-autoscrolling="autoscrolling ? '' : undefined"
    :class="
      cn(
        'group/message-scroller relative flex size-full min-h-0 flex-col overflow-hidden',
        props.class
      )
    "
  >
    <slot />
  </div>
</template>
