<script setup lang="ts">
/** 公共对话框标题，保持 Reka 的可访问名称关联并转发默认插槽。无额外事件。 */
import type { DialogTitleProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { DialogTitle, useForwardProps } from 'reka-ui'

/** 标题属性及调用方附加的 class。 */
const props = defineProps<DialogTitleProps & { class?: HTMLAttributes['class'] }>()

/** 保留透传属性，class 由组件合并。 */
const delegatedProps = reactiveOmit(props, 'class')

/** Reka 实际收到的响应式属性。 */
const forwardedProps = useForwardProps(delegatedProps)
</script>

<template>
  <DialogTitle
    data-slot="dialog-title"
    v-bind="forwardedProps"
    :class="cn('text-lg leading-none font-semibold', props.class)"
  >
    <slot />
  </DialogTitle>
</template>
