<script setup lang="ts">
/** 公共消息滚动按钮。根据对应方向是否可滚动选择可访问状态，默认插槽可自定义图标与文案。 */
import type { HTMLAttributes } from 'vue'
import type { MessageScrollerButtonDirection } from './useMessageScroller'
import type { ButtonVariants } from '@/components/ui/button'
import { ArrowDownIcon } from '@lucide/vue'
import { cn } from '@/lib/utils'
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { useMessageScroller, useMessageScrollerScrollable } from './useMessageScroller'

/** 调用方提供的公开属性。 */
const props = withDefaults(
  defineProps<{
    /** 附加类名，与默认样式合并。 */
    class?: HTMLAttributes['class']
    /** 滚动方向，默认末尾。 */
    direction?: MessageScrollerButtonDirection
    /** 原生滚动行为，默认平滑。 */
    behavior?: ScrollBehavior
    /** 按钮的视觉方案。 */
    variant?: ButtonVariants['variant']
    /** 按钮的尺寸。 */
    size?: ButtonVariants['size']
  }>(),
  {
    direction: 'end',
    behavior: 'smooth',
    variant: 'secondary',
    size: 'icon-sm'
  }
)

const { scrollToEnd, scrollToStart } = useMessageScroller()
const scrollable = useMessageScrollerScrollable()

/** 是否可继续向当前方向滚动。 */
const active = computed(() =>
  props.direction === 'start' ? scrollable.value.start : scrollable.value.end
)

/** 滚动到当前按钮对应的边界。
 * @param event 原生按钮点击。
 */
function onClick(event: MouseEvent) {
  if (!active.value) return
  const target = event.currentTarget as HTMLElement | null
  target?.blur()
  if (event.defaultPrevented) return
  if (props.direction === 'start') scrollToStart({ behavior: props.behavior })
  else scrollToEnd({ behavior: props.behavior })
}
</script>

<template>
  <Button
    type="button"
    data-slot="message-scroller-button"
    :data-direction="direction"
    :data-active="active ? 'true' : 'false'"
    :variant="variant"
    :size="size"
    :inert="!active"
    :tabindex="active ? undefined : -1"
    :class="
      cn(
        'absolute inset-s-1/2 -translate-x-1/2 border-border bg-background text-foreground transition-[translate,scale,opacity] duration-200 hover:bg-muted hover:text-foreground data-[active=false]:pointer-events-none data-[active=false]:scale-95 data-[active=false]:opacity-0 data-[active=false]:duration-400 data-[active=false]:ease-[cubic-bezier(0.7,0,0.84,0)] data-[active=true]:translate-y-0 data-[active=true]:scale-100 data-[active=true]:opacity-100 data-[active=true]:ease-[cubic-bezier(0.23,1,0.32,1)] data-[direction=end]:bottom-4 data-[direction=end]:data-[active=false]:translate-y-full data-[direction=start]:top-4 data-[direction=start]:data-[active=false]:-translate-y-full rtl:translate-x-1/2 data-[direction=start]:[&_svg]:rotate-180',
        props.class
      )
    "
    @click="onClick"
  >
    <slot>
      <ArrowDownIcon />
      <span class="sr-only">{{ direction === 'end' ? '返回本页底部' : '返回本页顶部' }}</span>
    </slot>
  </Button>
</template>
