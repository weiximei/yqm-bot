<script setup lang="ts">
/** 公共代码标题。默认插槽显示语言或文件名，过长时截断。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开属性及布局配置。 */
const props = defineProps<{
  /** 附加类名，与根主题样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="code-block-title"
    :class="
      cn(
        `font-sans text-sm font-medium text-foreground group-data-[variant=destructive]/code-block:text-destructive *:[svg]:me-1.5 [&_svg:not([class*='size-'])]:size-3.5 group-data-[size=sm]/code-block:text-xs min-w-0 truncate [&_svg]:pointer-events-none [&_svg]:inline-block [&_svg]:align-middle`,
        props.class
      )
    "
  >
    <slot />
  </div>
</template>
