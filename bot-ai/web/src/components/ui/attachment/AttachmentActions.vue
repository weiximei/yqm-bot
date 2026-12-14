<script setup lang="ts">
/** 公共附件操作容器。默认插槽放置重试和移除等按钮，跟随附件的排列方向。 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

/** 调用方传入的公开样式属性。 */
const props = defineProps<{
  /** 附加类名，与操作区样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="attachment-actions"
    :class="
      cn(
        'group-data-[orientation=vertical]/attachment:absolute group-data-[orientation=vertical]/attachment:top-3 group-data-[orientation=vertical]/attachment:right-3 relative z-20 group-data-[orientation=vertical]/attachment:gap-1 flex shrink-0 items-center',
        props.class
      )
    "
  >
    <slot />
  </div>
</template>
