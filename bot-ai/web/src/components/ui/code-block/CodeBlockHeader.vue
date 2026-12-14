<script setup lang="ts">
/** 公共代码标题栏。默认插槽接收标题及复制等操作。 */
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
    data-slot="code-block-header"
    :class="
      cn(
        'gap-2 px-3 pt-3 text-muted-foreground group-data-[variant=destructive]/code-block:text-destructive group-data-[size=sm]/code-block:px-2.5 group-data-[size=sm]/code-block:pt-2.5 flex min-w-0 shrink-0 items-center *:has-[>[data-slot=code-block-title]]:min-w-0',
        props.class
      )
    "
  >
    <slot />
  </div>
</template>
