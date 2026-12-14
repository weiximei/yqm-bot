<script setup lang="ts">
/** 公共条目标题。默认插槽显示标题文字及内联状态。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方提供的布局及样式属性。 */
const props = defineProps<{
  /** 额外类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="item-title"
    :class="cn('flex w-fit items-center gap-2 text-sm leading-snug font-medium', props.class)"
  >
    <slot />
  </div>
</template>
