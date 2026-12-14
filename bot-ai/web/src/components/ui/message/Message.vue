<script setup lang="ts">
/** 公共消息容器。默认插槽组合角色头像和正文，原生标签、无障碍属性和事件透传。 */
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { Primitive } from 'reka-ui'

/** 公开属性含可选根元素设置，由 Reka 负责原生渲染。 */
interface Props extends PrimitiveProps {
  /** 额外类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
  /** 消息在阅读方向上的对齐，默认行首。 */
  align?: 'start' | 'end'
}
/** 调用方提供的布局及样式属性。 */
const props = withDefaults(defineProps<Props>(), {
  align: 'start',
  as: 'div'
})
</script>

<template>
  <Primitive
    data-slot="message"
    :data-align="align"
    :as="as"
    :as-child="asChild"
    :class="
      cn(
        'text-sm gap-2 group/message relative flex w-full min-w-0 data-[align=end]:flex-row-reverse',
        props.class
      )
    "
  >
    <slot />
  </Primitive>
</template>
