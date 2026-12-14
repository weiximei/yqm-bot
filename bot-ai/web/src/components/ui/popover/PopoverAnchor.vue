<script setup lang="ts">
/** 公共 PopoverAnchor UI：按当前 shadcn-vue／Reka 契约封装，Props 和事件见导入的类型，默认插槽透传。
 * 使用应用根主题，不读取业务数据、偏好或 IPC；焦点、键盘和监听释放交由 Reka／Vue 管理，无公开方法。
 */
import type { PopoverAnchorProps } from 'reka-ui'
import { PopoverAnchor } from 'reka-ui'

/** 受控属性，保持上游默认值，不直接修改调用方状态。 */
const props = defineProps<PopoverAnchorProps>()
</script>

<template>
  <PopoverAnchor data-slot="popover-anchor" v-bind="props">
    <slot />
  </PopoverAnchor>
</template>
