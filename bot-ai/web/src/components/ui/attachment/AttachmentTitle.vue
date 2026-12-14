<script setup lang="ts">
/** 公共附件标题。默认插槽显示文件名，空间不足时按行截断。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开样式属性。 */
const props = defineProps<{
  /** 附加类名，与标题样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <span
    data-slot="attachment-title"
    :class="cn('font-medium block max-w-full min-w-0 truncate', props.class)"
  >
    <slot />
  </span>
</template>
