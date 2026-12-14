<script setup lang="ts">
/** 公共轨迹行。默认插槽提供标题及状态，错误文字使用根主题的 danger 前景色。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开属性及布局配置。 */
const props = defineProps<{
  /** 可选视觉状态，分别强调执行中、失败和等待；缺省使用普通文字。 */
  status?: 'running' | 'error' | 'pending'
  /** 附加类名，与根主题样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <span
    data-slot="trace-line"
    :data-status="status"
    :class="
      cn(
        'gap-2 text-sm flex w-fit max-w-full min-w-0 items-center text-muted-foreground transition-colors in-[a,button]:cursor-pointer in-[a:hover,button:hover]:text-foreground data-[status=error]:text-danger data-[status=error]:in-[a:hover,button:hover]:text-danger data-[status=pending]:opacity-60 data-[status=running]:*:data-[slot=trace-title]:text-primary',
        props.class
      )
    "
  >
    <slot />
  </span>
</template>
