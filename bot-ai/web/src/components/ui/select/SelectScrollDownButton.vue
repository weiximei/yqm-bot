<script setup lang="ts">
/** shadcn-vue 公共 select 基础组件：透传 Reka 类型化属性、事件和默认插槽；焦点、键盘与释放由 Reka 管理，消费应用根主题，无业务状态或系统能力。 */
import type { SelectScrollDownButtonProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { ChevronDown } from '@lucide/vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { SelectScrollDownButton, useForwardProps } from 'reka-ui'

/** Reka 属性及可选 class 扩展，默认值见 withDefaults；不读取业务偏好。 */
const props = defineProps<
  SelectScrollDownButtonProps & {
    /** 追加布局和主题样式，使用现有 cn 合并。 */ class?: HTMLAttributes['class']
  }
>()

/** 移除本地样式扩展后的响应式 Reka 属性。 */
const delegatedProps = reactiveOmit(props, 'class')

/** 向 Reka 转发属性，避免创建额外状态。 */
const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <SelectScrollDownButton
    data-slot="select-scroll-down-button"
    v-bind="forwardedProps"
    :class="cn('flex cursor-default items-center justify-center py-1', props.class)"
  >
    <slot>
      <ChevronDown class="size-4" />
    </slot>
  </SelectScrollDownButton>
</template>
