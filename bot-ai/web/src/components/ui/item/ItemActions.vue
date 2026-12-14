<script setup lang="ts">
/** 公共条目操作区。默认插槽放置一个或多个按钮，动作由调用方处理。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方提供的布局及样式属性。 */
const props = defineProps<{
  /** 额外类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div data-slot="item-actions" :class="cn('flex items-center gap-2', props.class)">
    <slot />
  </div>
</template>
