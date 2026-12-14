<script setup lang="ts">
/** 公共条目容器。默认插槽组合媒体、正文和操作，根元素属性透传给 Reka Primitive。 */
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import type { ItemVariants } from '.'
import { cn } from '@/lib/utils'
import { Primitive } from 'reka-ui'
import { itemVariants } from '.'

/** 调用方提供的布局及样式属性。 */
const props = withDefaults(
  defineProps<
    PrimitiveProps & {
      /** 额外类名，与组件默认样式合并。 */
      class?: HTMLAttributes['class']
      /** 语义样式，缺省使用默认变体。 */
      variant?: ItemVariants['variant']
      /** 条目密度，缺省使用标准尺寸。 */
      size?: ItemVariants['size']
    }
  >(),
  {
    as: 'div'
  }
)
</script>

<template>
  <Primitive
    data-slot="item"
    :data-variant="variant"
    :data-size="size"
    :as="as"
    :as-child="asChild"
    :class="cn(itemVariants({ variant, size }), props.class)"
  >
    <slot />
  </Primitive>
</template>
