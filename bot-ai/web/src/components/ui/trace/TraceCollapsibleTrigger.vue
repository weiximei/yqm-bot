<script setup lang="ts">
/** 公共轨迹触发器。默认插槽放置轨迹行，Reka 负责按钮键盘行为和展开语义。 */
import type { CollapsibleTriggerProps } from 'reka-ui'

import type { HTMLAttributes } from 'vue'
import { ChevronRightIcon } from '@lucide/vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { CollapsibleTrigger } from 'reka-ui'
import TraceIcon from './TraceIcon.vue'

/** 调用方传入的公开属性及布局配置。 */
const props = defineProps<
  CollapsibleTriggerProps & {
    /** 附加类名，与组件默认样式合并。 */
    class?: HTMLAttributes['class']
  }
>()

/** 透传触发元素与原生行为配置，排除合并后的类名。 */
const delegatedProps = reactiveOmit(props, 'class')
</script>

<template>
  <CollapsibleTrigger
    data-slot="trace-collapsible-trigger"
    v-bind="delegatedProps"
    :class="
      cn(
        'gap-1 rounded-md focus-visible:ring-3 focus-visible:ring-ring/50 group/trace-collapsible-trigger flex w-fit max-w-full min-w-0 cursor-pointer items-center text-left text-muted-foreground transition-colors outline-none hover:text-foreground has-[[data-status=error]]:text-danger',
        props.class
      )
    "
  >
    <slot />
    <TraceIcon class="transition-transform group-aria-expanded/trace-collapsible-trigger:rotate-90">
      <ChevronRightIcon />
    </TraceIcon>
  </CollapsibleTrigger>
</template>
