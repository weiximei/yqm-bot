<script setup lang="ts">
/** 公共消息头像容器。默认插槽使用调用方提供的头像，容器管理尺寸与对齐。 */
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { Primitive } from 'reka-ui'

/** 公开属性含可选根元素设置，由 Reka 负责原生渲染。 */
interface Props extends PrimitiveProps {
  /** 额外类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
}
/** 调用方提供的布局及样式属性。 */
const props = withDefaults(defineProps<Props>(), {
  as: 'div'
})
</script>

<template>
  <Primitive
    data-slot="message-avatar"
    :as="as"
    :as-child="asChild"
    :class="
      cn(
        'min-w-8 group-has-data-[slot=message-footer]/message:-translate-y-8 flex w-fit shrink-0 items-center justify-center self-end overflow-hidden rounded-full bg-muted',
        props.class
      )
    "
  >
    <slot />
  </Primitive>
</template>
