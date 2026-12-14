<script setup lang="ts">
/** 公共条目摘要。默认插槽显示辅助说明，缺省最多显示两行。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方提供的布局及样式属性。 */
const props = defineProps<{
  /** 额外类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <p
    data-slot="item-description"
    :class="
      cn(
        'text-muted-foreground line-clamp-2 text-sm leading-normal font-normal text-balance',
        '[&>a:hover]:text-primary [&>a]:underline [&>a]:underline-offset-4',
        props.class
      )
    "
  >
    <slot />
  </p>
</template>
