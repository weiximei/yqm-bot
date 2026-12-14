<script setup lang="ts">
/** shadcn-vue 公共滑块。透传 Reka 属性和事件，共用主题。Reka 管理焦点、键盘和释放。
 * @example
 * import { Slider } from '@/components/ui/slider'
 * <Slider thumb-label="磨砂强度" :model-value="[blurStrength]" :min="8" :max="40"
 *   :step="4" @update:model-value="updateBlur" />
 */
import type { SliderRootEmits, SliderRootProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { SliderRange, SliderRoot, SliderThumb, SliderTrack, useForwardPropsEmits } from 'reka-ui'

/** Reka 属性及可选 class 扩展，默认值见 withDefaults；不读取业务偏好。 */
const props = defineProps<
  SliderRootProps & {
    /** 追加通用布局类，不耦合业务。 */
    class?: HTMLAttributes['class']
    /** 每个滑块的可访问名称；单滑块由调用方传入具体字段名，默认未指定。 */
    thumbLabel?: string
  }
>()
/** 透传 Reka 原始模型和交互事件，载荷沿用导入类型。 */
const emits = defineEmits<SliderRootEmits>()

/** 移除本地样式扩展后的响应式 Reka 属性。 */
const delegatedProps = reactiveOmit(props, 'class', 'thumbLabel')

/** 向 Reka 转发属性和事件，不注册额外监听。 */
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <SliderRoot
    v-slot="{ modelValue }"
    data-slot="slider"
    :class="
      cn(
        'relative flex w-full touch-none items-center select-none data-[disabled]:opacity-50 data-[orientation=vertical]:h-full data-[orientation=vertical]:min-h-44 data-[orientation=vertical]:w-auto data-[orientation=vertical]:flex-col',
        props.class
      )
    "
    v-bind="forwarded"
  >
    <SliderTrack
      data-slot="slider-track"
      class="bg-muted relative grow overflow-hidden rounded-full data-[orientation=horizontal]:h-1.5 data-[orientation=horizontal]:w-full data-[orientation=vertical]:h-full data-[orientation=vertical]:w-1.5"
    >
      <SliderRange
        data-slot="slider-range"
        class="bg-primary absolute data-[orientation=horizontal]:h-full data-[orientation=vertical]:w-full"
      />
    </SliderTrack>

    <SliderThumb
      v-for="(_, key) in modelValue"
      :key="key"
      data-slot="slider-thumb"
      :aria-label="thumbLabel"
      class="bg-background border-primary ring-ring/50 block size-[var(--control-slider-thumb)] shrink-0 rounded-full border shadow-sm transition-[color,box-shadow] hover:ring-4 focus-visible:ring-4 focus-visible:outline-hidden disabled:pointer-events-none disabled:opacity-50"
    />
  </SliderRoot>
</template>
