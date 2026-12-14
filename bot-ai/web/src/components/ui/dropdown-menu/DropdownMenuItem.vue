<script setup lang="ts">
/**
 * 公共 DropdownMenuItem UI 封装，由当前 shadcn-vue CLI 生成并沿用 Reka 的类型化契约。
 * Props / emits 以导入的 Reka 类型为准，默认插槽组合内容；不读取业务路由、IPC 或偏好；菜单项尺寸继承根控件密度。
 * 焦点、键盘、开关与监听释放由对应 Reka 原语管理，无额外业务状态或公开方法。
 */
import type { DropdownMenuItemProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { DropdownMenuItem, useForwardProps } from 'reka-ui'

/** 组件属性；沿用导入的 Reka 契约，仅含本文件声明的样式扩展与默认值。 */
const props = withDefaults(
  defineProps<
    DropdownMenuItemProps & {
      /** 追加的样式类，由现有 cn 合并。 */ class?: HTMLAttributes['class']
      /** 是否为图标预留左侧缩进，默认不缩进。 */ inset?: boolean
      /** 菜单项语义，默认 default；destructive 使用危险状态色。 */ variant?:
        | 'default'
        | 'destructive'
    }
  >(),
  {
    variant: 'default'
  }
)

/** 移除本地样式扩展后的响应式转发属性。 */
const delegatedProps = reactiveOmit(props, 'inset', 'variant', 'class')

/** 保留上游语义的响应式属性绑定，不额外创建业务状态。 */
const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <DropdownMenuItem
    data-slot="dropdown-menu-item"
    :data-inset="inset ? '' : undefined"
    :data-variant="variant"
    v-bind="forwardedProps"
    :class="
      cn(
        `relative flex cursor-default items-center gap-2 rounded-sm px-2 py-[var(--control-menu-padding-y)] text-[length:var(--control-font-size)] leading-5 outline-hidden select-none focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[inset]:pl-8 data-[variant=destructive]:text-danger data-[variant=destructive]:focus:bg-danger-bg data-[variant=destructive]:focus:text-danger dark:data-[variant=destructive]:focus:bg-danger-bg [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4 [&_svg:not([class*='text-'])]:text-muted-foreground data-[variant=destructive]:*:[svg]:text-danger!`,
        props.class
      )
    "
  >
    <slot />
  </DropdownMenuItem>
</template>
