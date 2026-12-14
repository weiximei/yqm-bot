<script setup lang="ts">
/** 公共 PopoverContent UI：按当前 shadcn-vue／Reka 契约封装，Props 和事件见导入的类型，默认插槽透传。
 * 使用应用根主题，不读取业务数据、偏好或 IPC；焦点、键盘和监听释放交由 Reka／Vue 管理，无公开方法。
 */
import type { PopoverContentEmits, PopoverContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { PopoverContent, PopoverPortal, useForwardPropsEmits } from 'reka-ui'

defineOptions({
  inheritAttrs: false
})

/** 受控属性，保持上游默认值；本地样式扩展通过 cn 合并。 */
const props = withDefaults(
  defineProps<
    PopoverContentProps & {
      /** 追加浮层布局和主题样式，不读取业务状态。 */ class?: HTMLAttributes['class']
    }
  >(),
  {
    align: 'center',
    sideOffset: 4
  }
)
/** 原样转发上游事件及载荷，不修改业务状态。 */
const emits = defineEmits<PopoverContentEmits>()

/** 移除本地 class 后透传的响应式属性。 */
const delegatedProps = reactiveOmit(props, 'class')

/** 保留 Reka 事件和属性语义的转发绑定。 */
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <PopoverPortal>
    <PopoverContent
      data-slot="popover-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'bg-popover text-popover-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 z-50 w-72 max-w-(--reka-popover-content-available-width) rounded-md border p-4 shadow-md origin-(--reka-popover-content-transform-origin) outline-hidden',
          props.class
        )
      "
    >
      <slot />
    </PopoverContent>
  </PopoverPortal>
</template>
