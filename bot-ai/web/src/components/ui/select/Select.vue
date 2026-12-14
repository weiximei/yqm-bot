<script setup lang="ts">
/** shadcn-vue 公共 select 基础组件：透传 Reka 类型化属性、事件和默认插槽；焦点、键盘与释放由 Reka 管理，消费应用根主题，无业务状态或系统能力。 */
import type { SelectRootEmits, SelectRootProps } from 'reka-ui'
import { SelectRoot, useForwardPropsEmits } from 'reka-ui'

/** Reka 属性及可选 class 扩展，默认值见 withDefaults；不读取业务偏好。 */
const props = defineProps<SelectRootProps>()
/** 透传 Reka 原始模型和交互事件，载荷沿用导入类型。 */
const emits = defineEmits<SelectRootEmits>()

/** 向 Reka 转发属性和事件，不注册额外监听。 */
const forwarded = useForwardPropsEmits(props, emits)
</script>

<template>
  <SelectRoot v-slot="slotProps" data-slot="select" v-bind="forwarded">
    <slot v-bind="slotProps" />
  </SelectRoot>
</template>
