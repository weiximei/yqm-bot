<script setup lang="ts">
/** 公共消息正文。默认插槽承载气泡、引用或其他正文块，长内容可换行。 */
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
    data-slot="message-content"
    :as="as"
    :as-child="asChild"
    :class="
      cn(
        'gap-2.5 group-data-[align=end]/message:*:data-slot:self-end flex w-full min-w-0 flex-col wrap-break-word',
        props.class
      )
    "
  >
    <slot />
  </Primitive>
</template>
