<script setup lang="ts">
/** 公共对话框边界，转发 Reka 的受控开关、更新事件与默认插槽。 */
import type { DialogRootEmits, DialogRootProps } from 'reka-ui'
import { DialogRoot, useForwardPropsEmits } from 'reka-ui'

/** 受控和默认开关由 Reka 维护。 */
const props = defineProps<DialogRootProps>()
/** Reka 的开关更新事件。 */
const emits = defineEmits<DialogRootEmits>()

/** 转发根对话框的开关契约。 */
const forwarded = useForwardPropsEmits(props, emits)
</script>

<template>
  <DialogRoot v-slot="slotProps" data-slot="dialog" v-bind="forwarded">
    <slot v-bind="slotProps" />
  </DialogRoot>
</template>
