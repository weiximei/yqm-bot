<script setup lang="ts">
/** shadcn-vue 公共 select 基础组件：透传 Reka 类型化属性、事件和默认插槽；焦点、键盘与释放由 Reka 管理，消费应用根主题，无业务状态或系统能力。 */
import type { SelectTriggerProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { ChevronDown } from '@lucide/vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { SelectIcon, SelectTrigger, useForwardProps } from 'reka-ui'

/** Reka 属性及可选 class 扩展，默认值见 withDefaults；不读取业务偏好。 */
const props = withDefaults(
  defineProps<
    SelectTriggerProps & {
      /** 追加布局和主题样式。 */
      class?: HTMLAttributes['class']
      /** 触发器尺寸，默认 default；与 sm 共用小号基准，标准密度高 32 CSS px。 */
      size?: 'sm' | 'default'
    }
  >(),
  { size: 'default' }
)

/** 移除本地样式扩展后的响应式 Reka 属性。 */
const delegatedProps = reactiveOmit(props, 'class', 'size')
/** 向 Reka 转发属性，避免创建额外状态。 */
const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <SelectTrigger
    data-slot="select-trigger"
    :data-size="size"
    v-bind="forwardedProps"
    :class="
      cn(
        `border-input data-[placeholder]:text-muted-foreground [&_svg:not([class*='text-'])]:text-muted-foreground focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive dark:bg-input/30 dark:hover:bg-input/50 flex w-fit items-center justify-between gap-2 rounded-md border bg-transparent px-[var(--control-padding-x-sm)] py-1 text-[length:var(--control-font-size)] leading-5 whitespace-nowrap shadow-xs transition-[color,box-shadow] outline-none focus-visible:ring-3 disabled:cursor-not-allowed disabled:opacity-50 data-[size=default]:h-[var(--control-height)] data-[size=sm]:h-[var(--control-height-sm)] *:data-[slot=select-value]:line-clamp-1 *:data-[slot=select-value]:flex *:data-[slot=select-value]:items-center *:data-[slot=select-value]:gap-2 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4`,
        props.class
      )
    "
  >
    <slot />
    <SelectIcon as-child>
      <slot name="icon"><ChevronDown class="size-4 opacity-50" /></slot>
    </SelectIcon>
  </SelectTrigger>
</template>
