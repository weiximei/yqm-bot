<script setup lang="ts">
/** 公共气泡正文容器。默认插槽容纳文字和附件，可保留链接及附件按钮的原生交互。 */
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
    data-slot="bubble-content"
    :as="as"
    :as-child="asChild"
    :class="
      cn(
        'rounded-xl border border-transparent px-3 py-2 text-sm leading-relaxed [button,a]:outline-none [button,a]:focus-visible:border-ring [button,a]:focus-visible:ring-3 [button,a]:focus-visible:ring-ring/50 group-data-[align=end]/bubble:self-end w-fit max-w-full min-w-0 overflow-hidden wrap-break-word [button]:text-left [button,a]:transition-colors',
        props.class
      )
    "
  >
    <slot />
  </Primitive>
</template>
