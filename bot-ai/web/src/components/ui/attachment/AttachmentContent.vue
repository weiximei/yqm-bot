<script setup lang="ts">
/** 公共附件正文容器。默认插槽放置标题与进度或错误等说明，可随卡片宽度收缩。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开样式属性。 */
const props = defineProps<{
  /** 附加类名，与正文容器样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="attachment-content"
    :class="
      cn(
        'leading-tight group-data-[orientation=vertical]/attachment:px-1 max-w-full min-w-0 flex-1',
        props.class
      )
    "
  >
    <slot />
  </div>
</template>
