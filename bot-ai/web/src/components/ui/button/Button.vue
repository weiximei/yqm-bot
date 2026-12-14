<script setup lang="ts">
/** 公共 UI 按钮，默认转发原生按钮属性，使用默认插槽承载内容。 */
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import type { ButtonVariants } from '.'
import { cn } from '@/lib/utils'
import { Primitive } from 'reka-ui'
import { buttonVariants } from '.'

/** shadcn-vue 按钮属性；原生按钮属性透传，默认渲染为 button。 */
interface Props extends PrimitiveProps {
  /** 语义样式，未指定时使用 default 主按钮。 */
  variant?: ButtonVariants['variant']
  /** 按钮尺寸，未指定时使用 default。 */
  size?: ButtonVariants['size']
  /** 调用方追加的类名，通过统一工具合并。 */
  class?: HTMLAttributes['class']
}

/** 调用方传入的尺寸、语义样式及 Reka 属性。 */
const props = withDefaults(defineProps<Props>(), {
  as: 'button'
})
</script>

<template>
  <Primitive
    data-slot="button"
    :data-variant="variant"
    :data-size="size"
    :as="as"
    :as-child="asChild"
    :class="cn(buttonVariants({ variant, size }), props.class)"
  >
    <slot />
  </Primitive>
</template>
