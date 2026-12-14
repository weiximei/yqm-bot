<script setup lang="ts">
/** 公共条目媒体。默认插槽放置图标或图片，尺寸取决于视觉变体。 */
import type { HTMLAttributes } from 'vue'
import type { ItemMediaVariants } from '.'
import { cn } from '@/lib/utils'
import { itemMediaVariants } from '.'

/** 调用方提供的布局及样式属性。 */
const props = defineProps<{
  /** 额外类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
  /** 语义样式，缺省使用默认变体。 */
  variant?: ItemMediaVariants['variant']
}>()
</script>

<template>
  <div
    data-slot="item-media"
    :data-variant="props.variant"
    :class="cn(itemMediaVariants({ variant }), props.class)"
  >
    <slot />
  </div>
</template>
