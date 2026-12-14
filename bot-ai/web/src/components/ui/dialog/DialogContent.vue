<script setup lang="ts">
/**
 * 公共 Dialog 内容区：透传 Reka DialogContent Props / emits 和默认插槽，默认显示关闭按钮。
 * 开关由外层 Dialog 管理，无额外暴露方法；通过 Portal 渲染至 body 并继承根主题 surface。
 * Reka 负责焦点圈定、Esc 关闭及卸载清理；本组件不创建主题副本或读取存储。
 * 根内容区使用 scrollbar-visible；调用方设置 overflow-auto 时，溢出内容显示可拖动轨道。
 * 内部独立滚动区需自行添加该样式，避免影响工作台或其他子区域的滚动约定。
 */
import type { DialogContentEmits, DialogContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { X } from '@lucide/vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { DialogClose, DialogContent, DialogPortal, useForwardPropsEmits } from 'reka-ui'
import DialogOverlay from './DialogOverlay.vue'

defineOptions({
  inheritAttrs: false
})

/** Reka 内容属性及样式扩展；showCloseButton 默认 true，false 时调用方提供关闭入口。 */
const props = withDefaults(
  defineProps<
    DialogContentProps & {
      /** 追加内容区样式，与基础主题及布局类合并。 */
      class?: HTMLAttributes['class']
      /** 是否显示内置关闭按钮，默认 true；false 时由调用方提供关闭入口。 */
      showCloseButton?: boolean
      /** 可选遮罩样式，仅覆盖当前弹窗；默认沿用公共遮罩。 */
      overlayClass?: HTMLAttributes['class']
    }
  >(),
  {
    showCloseButton: true
  }
)
/** 透传 Reka 焦点、外部交互、Esc 等事件及原始事件载荷。 */
const emits = defineEmits<DialogContentEmits>()

/** 向 Reka 转发的响应式属性，class、overlayClass、showCloseButton 留给本地渲染。 */
const delegatedProps = reactiveOmit(props, 'class', 'overlayClass', 'showCloseButton')

/** 保留 Reka 的属性与事件行为，不持有额外监听资源。 */
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <DialogPortal>
    <DialogOverlay :class="overlayClass" />
    <DialogContent
      data-slot="dialog-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'scrollbar-visible bg-popover text-popover-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 fixed top-[50%] left-[50%] z-50 grid w-full max-w-[calc(100%-2rem)] translate-x-[-50%] translate-y-[-50%] gap-4 rounded-lg border p-6 shadow-lg duration-200 sm:max-w-lg',
          props.class
        )
      "
    >
      <slot />

      <DialogClose
        v-if="showCloseButton"
        data-slot="dialog-close"
        class="ring-offset-background focus:ring-ring data-[state=open]:bg-accent data-[state=open]:text-muted-foreground absolute top-4 right-4 rounded-xs opacity-70 transition-opacity hover:opacity-100 focus:ring-2 focus:ring-offset-2 focus:outline-hidden disabled:pointer-events-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4"
      >
        <X />
        <span class="sr-only">关闭</span>
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
