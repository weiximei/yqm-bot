<script setup lang="ts">
/**
 * 公共 TooltipContent UI 封装，由当前 shadcn-vue CLI 生成并沿用 Reka 的类型化契约。
 * Props / emits 以导入的 Reka 类型为准，默认插槽组合内容；不读取业务路由、IPC 或偏好。
 * 焦点、键盘、开关与监听释放由对应 Reka 原语管理，无额外业务状态或公开方法。
 */
import type { TooltipContentEmits, TooltipContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { TooltipArrow, TooltipContent, TooltipPortal, useForwardPropsEmits } from 'reka-ui'

defineOptions({
  inheritAttrs: false
})

/** 组件属性；沿用导入的 Reka 契约，仅含本文件声明的样式扩展与默认值。 */
const props = withDefaults(
  defineProps<
    TooltipContentProps & { /** 追加的样式类，由现有 cn 合并。 */ class?: HTMLAttributes['class'] }
  >(),
  {
    /** 与触发器间距，单位 CSS px，默认 4。 */
    sideOffset: 4
  }
)

/** 转发 Reka 原始事件及载荷，不处理业务动作。 */
const emits = defineEmits<TooltipContentEmits>()

/** 移除本地样式扩展后的响应式转发属性。 */
const delegatedProps = reactiveOmit(props, 'class')
/** 保留上游属性和事件语义的绑定对象。 */
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <TooltipPortal>
    <TooltipContent
      data-slot="tooltip-content"
      v-bind="{ ...forwarded, ...$attrs }"
      :class="
        cn(
          'border bg-popover text-popover-foreground animate-in fade-in-0 zoom-in-95 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 z-50 w-fit rounded-md px-3 py-1.5 text-xs text-balance',
          props.class
        )
      "
    >
      <slot />

      <TooltipArrow
        class="bg-popover fill-popover z-50 size-2.5 translate-y-[calc(-50%_-_2px)] rotate-45 rounded-xs"
      />
    </TooltipContent>
  </TooltipPortal>
</template>
