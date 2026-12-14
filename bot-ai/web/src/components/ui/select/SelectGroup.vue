<script setup lang="ts">
/** shadcn-vue 公共 select 基础组件：透传 Reka 类型化属性、事件和默认插槽；焦点、键盘与释放由 Reka 管理，消费应用根主题，无业务状态或系统能力。 */
import type { SelectGroupProps } from 'reka-ui'
import { SelectGroup } from 'reka-ui'

/** Reka 属性及可选 class 扩展，默认值见 withDefaults；不读取业务偏好。 */
const props = defineProps<SelectGroupProps>()
</script>

<template>
  <SelectGroup data-slot="select-group" v-bind="props">
    <slot />
  </SelectGroup>
</template>
