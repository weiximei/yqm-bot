<script setup lang="ts">
/**
 * 公共 DropdownMenuLabel UI 封装，由当前 shadcn-vue CLI 生成并沿用 Reka 的类型化契约。
 * Props / emits 以导入的 Reka 类型为准，默认插槽组合内容；不读取业务路由、IPC 或偏好。
 * 焦点、键盘、开关与监听释放由对应 Reka 原语管理，无额外业务状态或公开方法。
 */
import type { DropdownMenuLabelProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { DropdownMenuLabel, useForwardProps } from 'reka-ui'

/** 组件属性；沿用导入的 Reka 契约，仅含本文件声明的样式扩展与默认值。 */
const props = defineProps<
  DropdownMenuLabelProps & {
    /** 追加的样式类，由现有 cn 合并。 */ class?: HTMLAttributes['class']
    /** 是否为图标预留左侧缩进，默认不缩进。 */ inset?: boolean
  }
>()

/** 移除本地样式扩展后的响应式转发属性。 */
const delegatedProps = reactiveOmit(props, 'class', 'inset')
/** 保留上游语义的响应式属性绑定，不额外创建业务状态。 */
const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <DropdownMenuLabel
    data-slot="dropdown-menu-label"
    :data-inset="inset ? '' : undefined"
    v-bind="forwardedProps"
    :class="cn('px-2 py-1.5 text-sm font-medium data-[inset]:pl-8', props.class)"
  >
    <slot />
  </DropdownMenuLabel>
</template>
