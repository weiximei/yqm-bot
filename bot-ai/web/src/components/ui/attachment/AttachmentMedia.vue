<script setup lang="ts">
/** 公共附件媒体容器。默认插槽放置图标或图片，媒体地址和释放由调用方管理。 */
import type { HTMLAttributes } from 'vue'
import type { AttachmentMediaVariants } from '.'
import { cn } from '@/lib/utils'
import { attachmentMediaVariants } from '.'

/** 调用方传入的媒体属性。 */
const props = defineProps<{
  /** 附加类名，与媒体样式合并。 */
  class?: HTMLAttributes['class']
  /** 媒体使用图标或图片样式，缺省为图标。 */
  variant?: AttachmentMediaVariants['variant']
}>()
</script>

<template>
  <div
    data-slot="attachment-media"
    :data-variant="variant"
    :class="cn(attachmentMediaVariants({ variant }), props.class)"
  >
    <slot />
  </div>
</template>
