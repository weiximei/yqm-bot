<script setup lang="ts">
/** 公共代码框。默认插槽容纳标题、操作按钮和代码，复用根主题的边框与焦点色。 */
import type { HTMLAttributes } from 'vue'
import type { CodeBlockVariants } from '.'
import { cn } from '@/lib/utils'
import { codeBlockVariants } from '.'

/** 调用方传入的公开属性及布局配置。 */
const props = withDefaults(
  defineProps<{
    /** 默认样式或强调失败的 destructive 样式。 */
    variant?: CodeBlockVariants['variant']
    /** 代码框密度，默认 default。 */
    size?: 'default' | 'sm'
    /** 附加类名，与根主题样式合并。 */
    class?: HTMLAttributes['class']
  }>(),
  {
    variant: 'default',
    size: 'default'
  }
)
</script>

<template>
  <div
    data-slot="code-block"
    :data-variant="variant"
    :data-size="size"
    :class="cn(codeBlockVariants({ variant }), props.class)"
  >
    <slot />
  </div>
</template>
