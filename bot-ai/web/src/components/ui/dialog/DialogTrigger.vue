<script setup lang="ts">
/** 公共对话框触发入口，支持通过 asChild 继承默认插槽元素。 */
import type { DialogTriggerProps } from 'reka-ui'
import { DialogTrigger } from 'reka-ui'

/** 触发器属性，由 Reka 转发默认插槽行为。 */
const props = defineProps<DialogTriggerProps>()
</script>

<template>
  <DialogTrigger data-slot="dialog-trigger" v-bind="props">
    <slot />
  </DialogTrigger>
</template>
