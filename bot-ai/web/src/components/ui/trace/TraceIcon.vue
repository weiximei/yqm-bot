<script setup lang="ts">
/** 公共轨迹图标。默认插槽放置装饰图标，隐藏于辅助技术。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开属性及布局配置。 */
const props = defineProps<{
  /** 附加类名，与根主题样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <span
    data-slot="trace-icon"
    aria-hidden="true"
    :class="
      cn(
        `size-4 [&_svg:not([class*='size-'])]:size-4 [[data-slot=trace-title]~&]:-ml-1 flex shrink-0 items-center justify-center [&_svg]:pointer-events-none`,
        props.class
      )
    "
  >
    <slot />
  </span>
</template>
