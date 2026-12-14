<script setup lang="ts">
/** 公共消息气泡。默认插槽容纳 BubbleContent，样式使用根主题语义颜色。 */
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import type { BubbleVariants } from '.'
import { cn } from '@/lib/utils'
import { Primitive } from 'reka-ui'
import { bubbleVariants } from '.'

/** 公开属性含可选根元素设置，由 Reka 负责原生渲染。 */
interface Props extends PrimitiveProps {
  /** 语义样式，缺省使用默认变体。 */
  variant?: BubbleVariants['variant']
  /** 消息在阅读方向上的对齐，默认行首。 */
  align?: 'start' | 'end'
  /** 额外类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
}

/** 调用方提供的布局及样式属性。 */
const props = withDefaults(defineProps<Props>(), {
  variant: 'default',
  align: 'start',
  as: 'div'
})
</script>

<template>
  <Primitive
    data-slot="bubble"
    :data-variant="variant"
    :data-align="align"
    :as="as"
    :as-child="asChild"
    :class="cn(bubbleVariants({ variant }), props.class)"
  >
    <slot />
  </Primitive>
</template>
