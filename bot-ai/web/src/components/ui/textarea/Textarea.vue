<script setup lang="ts">
/** 公共 Textarea UI：原生多行文本输入，受控值通过 update:modelValue 回传，不提供业务插槽。
 * 使用应用根主题，不读取业务数据、偏好或 IPC；响应式桥接由 Vue 管理，无公开方法。
 */
import type { HTMLAttributes } from 'vue'
import { useVModel } from '@vueuse/core'
import { cn } from '@/lib/utils'

/** 受控属性，保持上游默认值；本地样式扩展通过 cn 合并。 */
const props = defineProps<{
  /** 追加样式，通过现有 cn 合并。 */
  class?: HTMLAttributes['class']
  /** 非受控初值，未提供为空。 */
  defaultValue?: string | number
  /** 受控文本或数字初值；用户编辑后回传文本。 */
  modelValue?: string | number
}>()

/** 原样转发上游事件及载荷，不修改业务状态。 */
const emits = defineEmits<{
  /** 用户编辑后的文本；不表示提交或持久化。 */
  (e: 'update:modelValue', payload: string | number): void
}>()

/** 受控文本与默认值桥接；编辑只通知父级，不持久化。 */
const modelValue = useVModel(props, 'modelValue', emits, {
  passive: true,
  defaultValue: props.defaultValue
})
</script>

<template>
  <textarea
    v-model="modelValue"
    data-slot="textarea"
    :class="
      cn(
        'border-input placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive dark:bg-input/30 flex field-sizing-content min-h-14 w-full rounded-md border bg-transparent px-[var(--control-padding-x-sm)] py-1.5 text-[length:var(--control-font-size)] leading-[18px] shadow-xs transition-[color,box-shadow] outline-none focus-visible:ring-3 disabled:cursor-not-allowed disabled:opacity-50',
        props.class
      )
    "
  />
</template>
