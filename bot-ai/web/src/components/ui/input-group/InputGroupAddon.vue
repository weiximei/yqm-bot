<script setup lang="ts">
/** 公共 Input Group 附属区。默认插槽容纳按钮或辅助内容，点击空白处聚焦组内正文。 */
import type { HTMLAttributes } from 'vue'
import type { InputGroupVariants } from '.'
import { cn } from '@/lib/utils'
import { inputGroupAddonVariants } from '.'

/** 调用方传入的对齐及样式属性。 */
const props = withDefaults(
  defineProps<{
    /** 附属区在控件周围的位置，默认行首。 */
    align?: InputGroupVariants['align']
    /** 附加类名，与组件默认样式合并。 */
    class?: HTMLAttributes['class']
  }>(),
  {
    align: 'inline-start'
  }
)

/** 点击附属区的空白或静态内容时聚焦正文，保留原生操作控件的点击和焦点。
 * @param event 附属区收到的原生点击。
 */
function handleInputGroupAddonClick(event: MouseEvent): void {
  if (
    event.target instanceof Element &&
    event.target.closest('button, a[href], input, select, textarea, label')
  )
    return
  if (event.currentTarget instanceof HTMLElement) {
    event.currentTarget.parentElement
      ?.querySelector<HTMLElement>('[data-slot="input-group-control"]')
      ?.focus()
  }
}
</script>

<template>
  <div
    role="group"
    data-slot="input-group-addon"
    :data-align="props.align"
    :class="cn(inputGroupAddonVariants({ align: props.align }), props.class)"
    @click="handleInputGroupAddonClick"
  >
    <slot />
  </div>
</template>
