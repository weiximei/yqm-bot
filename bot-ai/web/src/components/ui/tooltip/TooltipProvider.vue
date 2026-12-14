<script setup lang="ts">
/**
 * 公共 TooltipProvider UI 封装，由当前 shadcn-vue CLI 生成并沿用 Reka 的类型化契约。
 * Props / emits 以导入的 Reka 类型为准，默认插槽组合内容；不读取业务路由、IPC 或偏好。
 * 焦点、键盘、开关与监听释放由对应 Reka 原语管理，无额外业务状态或公开方法。
 */
import type { TooltipProviderProps } from 'reka-ui'
import { TooltipProvider } from 'reka-ui'

/** 组件属性；沿用导入的 Reka 契约，仅含本文件声明的样式扩展与默认值。 */
const props = withDefaults(defineProps<TooltipProviderProps>(), {
  /** 提示打开延迟，单位毫秒，默认 0；调用方可显式覆盖。 */
  delayDuration: 0
})
</script>

<template>
  <TooltipProvider v-bind="props">
    <slot />
  </TooltipProvider>
</template>
