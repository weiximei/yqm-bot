<script setup lang="ts">
/**
 * 公共 UI 输入框：支持 string / number 受控值和 defaultValue，事件为 update:modelValue。
 * 无公开方法或业务插槽；原生输入属性透传，背景消费统一 raised（--muted）语义；默认尺寸继承全局控件密度，显式 class 可覆盖。
 */
import type { HTMLAttributes } from 'vue'
import { useVModel } from '@vueuse/core'
import { cn } from '@/lib/utils'

/** 输入契约；样式由调用方追加，不保存业务数据。 */
const props = defineProps<{
  /** 非受控输入的初始值；未提供时由原生输入保持空值。 */
  defaultValue?: string | number
  /** v-model 绑定值，输入时通过 update:modelValue 通知调用方。 */
  modelValue?: string | number
  /** 调用方追加的输入样式。 */
  class?: HTMLAttributes['class']
}>()

/** 将编辑后的值通知父组件；payload 为原生文本值或调用方传入的数值初始值。 */
const emits = defineEmits<{
  /** 输入值变化通知，不直接修改调用方状态。 */
  (e: 'update:modelValue', payload: string | number): void
}>()

/** 同时支持受控值与默认初始值的输入桥接。 */
const modelValue = useVModel(props, 'modelValue', emits, {
  passive: true,
  defaultValue: props.defaultValue
})
</script>

<template>
  <input
    v-model="modelValue"
    data-slot="input"
    :class="
      cn(
        'file:text-foreground placeholder:text-muted-foreground selection:bg-primary selection:text-primary-foreground border-input h-[var(--control-height)] w-full min-w-0 rounded-md border bg-muted text-foreground px-[var(--control-padding-x-sm)] py-1 text-[length:var(--control-font-size)] leading-5 shadow-xs transition-[color,box-shadow] outline-none file:inline-flex file:h-7 file:border-0 file:bg-transparent file:text-sm file:font-medium disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
        'focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-3',
        'aria-invalid:ring-danger/20 aria-invalid:border-danger',
        props.class
      )
    "
  />
</template>
