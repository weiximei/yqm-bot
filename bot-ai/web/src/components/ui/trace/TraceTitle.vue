<script setup lang="ts">
/** 公共轨迹标题。默认插槽提供标题，宽度不足时自动截断。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开属性及布局配置。 */
const props = defineProps<{
  /** 附加类名，与根主题样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <span data-slot="trace-title" :class="cn('min-w-0 truncate', props.class)">
    <slot />
  </span>
</template>
