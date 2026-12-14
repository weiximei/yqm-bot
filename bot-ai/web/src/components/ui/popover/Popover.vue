<script setup lang="ts">
/** 公共 Popover UI：按当前 shadcn-vue／Reka 契约封装，Props 和事件见导入的类型，默认插槽透传。
 * 使用应用根主题，不读取业务数据、偏好或 IPC；焦点、键盘和监听释放交由 Reka／Vue 管理，无公开方法。
 */
import type { PopoverRootEmits, PopoverRootProps } from 'reka-ui'
import { PopoverRoot, useForwardPropsEmits } from 'reka-ui'

/** 受控属性，保持上游默认值，不直接修改调用方状态。 */
const props = defineProps<PopoverRootProps>()
/** 原样转发上游事件及载荷，不修改业务状态。 */
const emits = defineEmits<PopoverRootEmits>()

/** 保留 Reka 事件和属性语义的转发绑定。 */
const forwarded = useForwardPropsEmits(props, emits)
</script>

<template>
  <PopoverRoot v-slot="slotProps" data-slot="popover" v-bind="forwarded">
    <slot v-bind="slotProps" />
  </PopoverRoot>
</template>
