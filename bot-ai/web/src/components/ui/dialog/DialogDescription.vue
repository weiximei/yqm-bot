<script setup lang="ts">
/** 公共对话框说明，转发 Reka 属性并渲染默认说明插槽。无额外事件。 */
import type { DialogDescriptionProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { DialogDescription, useForwardProps } from 'reka-ui'

/** 说明属性及调用方附加的 class。 */
const props = defineProps<DialogDescriptionProps & { class?: HTMLAttributes['class'] }>()

/** 保留透传属性，class 由组件合并。 */
const delegatedProps = reactiveOmit(props, 'class')

/** Reka 实际收到的响应式属性。 */
const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <DialogDescription
    data-slot="dialog-description"
    v-bind="forwardedProps"
    :class="cn('text-muted-foreground text-sm', props.class)"
  >
    <slot />
  </DialogDescription>
</template>
