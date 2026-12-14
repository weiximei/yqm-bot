<script setup lang="ts">
/** 公共附件卡片。默认插槽容纳媒体、标题和操作；状态由调用方提供，组件负责呈现。 */
import type { HTMLAttributes } from 'vue'
import type { AttachmentVariants } from '.'
import { cn } from '@/lib/utils'
import { attachmentVariants } from '.'

/** 附件卡片的尺寸、方向和呈现状态。 */
interface Props {
  /** 卡片密度，默认 default。 */
  size?: AttachmentVariants['size']
  /** 媒体与正文排列方向，默认横向。 */
  orientation?: AttachmentVariants['orientation']
  /** 附件的视觉状态，默认 done；上传、处理或失败时由调用方更新。 */
  state?: 'idle' | 'uploading' | 'processing' | 'error' | 'done'
  /** 附加类名，与组件默认样式合并。 */
  class?: HTMLAttributes['class']
}

/** 调用方传入的公开属性与默认值。 */
const props = withDefaults(defineProps<Props>(), {
  state: 'done',
  size: 'default',
  orientation: 'horizontal'
})
</script>

<template>
  <div
    data-slot="attachment"
    :data-state="state"
    :data-size="size"
    :data-orientation="orientation"
    :class="cn(attachmentVariants({ size, orientation }), props.class)"
  >
    <slot />
  </div>
</template>
