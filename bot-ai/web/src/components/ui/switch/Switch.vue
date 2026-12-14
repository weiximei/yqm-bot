<script setup lang="ts">
/** shadcn-vue 公共开关。透传 Reka 类型化属性和事件，通过根主题和密度变量呈现轨道与滑块。
 * Reka 管理焦点、键盘和释放。调用方用布尔模型保存业务值，并提供标签；禁用时由 Reka 阻止改变。
 * @example
 * import { Switch } from '@/components/ui/switch'
 * <Switch v-model="form.context" aria-label="携带对话上下文" />
 */
import type { SwitchRootEmits, SwitchRootProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { SwitchRoot, SwitchThumb, useForwardPropsEmits } from 'reka-ui'

/** Reka 属性及可选 class 扩展，默认值见 withDefaults；不读取业务偏好。 */
const props = defineProps<
  SwitchRootProps & {
    /** 追加布局和主题样式，使用现有 cn 合并。 */ class?: HTMLAttributes['class']
  }
>()

/** 透传 Reka 原始模型和交互事件，载荷沿用导入类型。 */
const emits = defineEmits<SwitchRootEmits>()

/** 移除本地样式扩展后的响应式 Reka 属性。 */
const delegatedProps = reactiveOmit(props, 'class')

/** 向 Reka 转发属性和事件，不注册额外监听。 */
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <SwitchRoot
    v-slot="slotProps"
    data-slot="switch"
    v-bind="forwarded"
    :class="
      cn(
        'peer data-[state=checked]:bg-primary data-[state=unchecked]:bg-input focus-visible:border-ring focus-visible:ring-ring/50 dark:data-[state=unchecked]:bg-input/80 inline-flex h-[var(--control-switch-height)] w-[var(--control-switch-width)] shrink-0 items-center rounded-full border border-transparent shadow-xs transition-all outline-none focus-visible:ring-3 disabled:cursor-not-allowed disabled:opacity-50',
        props.class
      )
    "
  >
    <SwitchThumb
      data-slot="switch-thumb"
      :class="
        cn(
          'bg-background dark:data-[state=unchecked]:bg-foreground dark:data-[state=checked]:bg-primary-foreground pointer-events-none block size-[var(--control-switch-thumb)] rounded-full ring-0 transition-transform data-[state=checked]:translate-x-[calc(var(--control-switch-width)-var(--control-switch-thumb)-2px)] data-[state=unchecked]:translate-x-0'
        )
      "
    >
      <slot name="thumb" v-bind="slotProps" />
    </SwitchThumb>
  </SwitchRoot>
</template>
