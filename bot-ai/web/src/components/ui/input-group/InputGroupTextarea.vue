<script setup lang="ts">
/** 公共 Input Group 多行控件。将 v-model、原生属性和事件透传给 Textarea。
 * 浏览器按可见行自动增高，最多显示十行，超出时在正文内纵向滚动。无公开方法和插槽。
 * @example
 * import { InputGroup, InputGroupTextarea } from '@/components/ui/input-group'
 * // 模板：<InputGroup><InputGroupTextarea v-model="draft" aria-label="消息内容" /></InputGroup>
 */
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import { Textarea } from '@/components/ui/textarea'

/** 调用方传入的公开样式属性。 */
const props = defineProps<{
  /** 附加类名，与组内文本框的样式合并。 */
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <Textarea
    data-slot="input-group-control"
    :class="
      cn(
        'max-h-[10lh] min-w-0 flex-1 resize-none overflow-x-hidden overflow-y-auto rounded-none border-0 bg-transparent py-0 whitespace-pre-wrap wrap-anywhere shadow-none focus-visible:ring-0 dark:bg-transparent',
        props.class
      )
    "
  />
</template>
