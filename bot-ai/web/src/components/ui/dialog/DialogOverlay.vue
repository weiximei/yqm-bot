<script setup lang="ts">
/** 公共对话框遮罩，沿用应用语义遮罩色。默认插槽由调用方控制。 */
import type { DialogOverlayProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { DialogOverlay } from 'reka-ui'

/** Reka 遮罩属性及调用方附加样式。 */
const props = defineProps<DialogOverlayProps & { class?: HTMLAttributes['class'] }>()

/** 保留透传属性，class 由组件合并。 */
const delegatedProps = reactiveOmit(props, 'class')
</script>

<template>
  <DialogOverlay
    data-slot="dialog-overlay"
    v-bind="delegatedProps"
    :class="
      cn(
        'data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 fixed inset-0 z-50 bg-[var(--settings-overlay)]',
        props.class
      )
    "
  >
    <slot />
  </DialogOverlay>
</template>
