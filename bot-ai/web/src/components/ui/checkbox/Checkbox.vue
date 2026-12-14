<script setup lang="ts">
/** 公共 Checkbox UI：按当前 shadcn-vue／Reka 契约封装，Props 和事件见导入的类型，默认插槽透传。
 * 使用应用根主题，不读取业务数据、偏好或 IPC；焦点、键盘和监听释放交由 Reka／Vue 管理，无公开方法。
 */
import type { CheckboxRootEmits, CheckboxRootProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { Check } from '@lucide/vue'
import { reactiveOmit } from '@vueuse/core'
import { cn } from '@/lib/utils'
import { CheckboxIndicator, CheckboxRoot, useForwardPropsEmits } from 'reka-ui'

/** 受控属性，保持上游默认值；本地样式扩展通过 cn 合并。 */
const props = defineProps<
  CheckboxRootProps & { /** 追加复选框布局和主题样式。 */ class?: HTMLAttributes['class'] }
>()
/** 原样转发上游事件及载荷，不修改业务状态。 */
const emits = defineEmits<CheckboxRootEmits>()

/** 移除本地 class 后透传的响应式属性。 */
const delegatedProps = reactiveOmit(props, 'class')

/** 保留 Reka 事件和属性语义的转发绑定。 */
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <CheckboxRoot
    v-slot="slotProps"
    data-slot="checkbox"
    v-bind="forwarded"
    :class="
      cn(
        'peer border-input data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground data-[state=checked]:border-primary focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive size-4 shrink-0 rounded-[4px] border shadow-xs transition-shadow outline-none focus-visible:ring-3 disabled:cursor-not-allowed disabled:opacity-50',
        props.class
      )
    "
  >
    <CheckboxIndicator
      data-slot="checkbox-indicator"
      class="grid place-content-center text-current transition-none"
    >
      <slot v-bind="slotProps">
        <Check class="size-3.5" />
      </slot>
    </CheckboxIndicator>
  </CheckboxRoot>
</template>
