<script setup lang="ts">
/** 公共附件说明。默认插槽显示元信息、进度或错误，文案和辅助技术状态由调用方提供。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开样式属性。 */
const props = defineProps<{
  /** 附加类名，与说明文字样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <span
    data-slot="attachment-description"
    :class="
      cn(
        'mt-0.5 text-xs block min-w-0 truncate text-muted-foreground group-data-[state=error]/attachment:text-destructive/80',
        'max-w-full',
        props.class
      )
    "
  >
    <slot />
  </span>
</template>
