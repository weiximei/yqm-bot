<script setup lang="ts">
/** 公共条目正文区。默认插槽承载标题与细节，并占用剩余空间。 */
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
    data-slot="item-content"
    :class="cn('flex flex-1 flex-col gap-1 [&+[data-slot=item-content]]:flex-none', props.class)"
  >
    <slot />
  </div>
</template>
