<script setup lang="ts">
/** 公共附件操作按钮。默认插槽提供内容，透传按钮属性及点击事件，动作由调用方执行。 */
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import type { ButtonVariants } from '../button'
import Button from '../button/Button.vue'

/** 继承 Reka 的元素渲染属性，并复用项目按钮的语义样式。 */
interface Props extends PrimitiveProps {
  /** 添加到底层按钮的类名。 */
  class?: HTMLAttributes['class']
  /** 按钮语义样式，默认 ghost。 */
  variant?: ButtonVariants['variant']
  /** 按钮尺寸，默认 icon-xs。 */
  size?: ButtonVariants['size']
}

/** 调用方传入的公开属性与默认值。 */
const props = withDefaults(defineProps<Props>(), {
  variant: 'ghost',
  size: 'icon-xs'
})
</script>

<template>
  <Button
    data-slot="attachment-action"
    type="button"
    :as="as"
    :as-child="asChild"
    :class="props.class"
    :variant="variant"
    :size="size"
  >
    <slot />
  </Button>
</template>
