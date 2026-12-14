<script setup lang="ts">
/** shadcn-vue 公共 select 基础组件：透传 Reka 类型化属性、事件和默认插槽；焦点、键盘与释放由 Reka 管理，消费应用根主题，无业务状态或系统能力。 */
import type { SelectValueProps } from 'reka-ui'
import { SelectValue } from 'reka-ui'

/** Reka 属性及可选 class 扩展，默认值见 withDefaults；不读取业务偏好。 */
const props = defineProps<SelectValueProps>()
</script>

<template>
  <SelectValue data-slot="select-value" v-bind="props">
    <slot />
  </SelectValue>
</template>
