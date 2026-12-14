<script setup lang="ts">
/** 公共轨迹详情。默认插槽显示当前记录的正文，class 应用于内层正文。 */
import type { CollapsibleContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { CollapsibleContent } from 'reka-ui'

/** 调用方传入的公开属性及布局配置。 */
const props = defineProps<
  CollapsibleContentProps & {
    /** 附加类名，与组件默认样式合并。 */
    class?: HTMLAttributes['class']
  }
>()

/** 由 Reka 管理的详情属性，排除用于内层正文的类名。 */
const delegatedProps = reactiveOmit(props, 'class')
</script>

<template>
  <CollapsibleContent
    data-slot="trace-collapsible-content"
    v-bind="delegatedProps"
    class="duration-200 min-w-0 overflow-hidden data-[state=closed]:animate-collapsible-up data-[state=open]:animate-collapsible-down"
  >
    <div
      data-slot="trace-collapsible-content-inner"
      :class="
        cn(
          'mt-2 mb-1 ml-[calc(--spacing(2)-1px)] border-l pr-1 pl-4 leading-relaxed min-w-0 wrap-break-word text-muted-foreground',
          props.class
        )
      "
    >
      <slot />
    </div>
  </CollapsibleContent>
</template>
