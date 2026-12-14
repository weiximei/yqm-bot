<script setup lang="ts">
/** 公共轨迹折叠项。透传 Reka 的 open、defaultOpen、disabled 和 update:open。默认插槽暴露 Reka 的折叠状态。 */
import type { CollapsibleRootEmits, CollapsibleRootProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { useForwardPropsEmits } from 'reka-ui'
import { CollapsibleRoot as Collapsible } from 'reka-ui'

/** 调用方传入的公开属性及布局配置。 */
const props = defineProps<
  CollapsibleRootProps & {
    /** 附加类名，与组件默认样式合并。 */
    class?: HTMLAttributes['class']
  }
>()
/** 当触发器改变展开状态时，将布尔值回传受控调用方。 */
const emits = defineEmits<CollapsibleRootEmits>()

/** 交给 Reka 处理的折叠属性，排除本地样式。 */
const delegatedProps = reactiveOmit(props, 'class')
/** 转发折叠属性与更新事件。 */
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <Collapsible
    v-slot="slotProps"
    data-slot="trace-collapsible"
    v-bind="forwarded"
    :class="cn('flex w-full min-w-0 flex-col', props.class)"
  >
    <slot v-bind="slotProps" />
  </Collapsible>
</template>
