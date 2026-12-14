<script setup lang="ts">
/** 公共设置下拉字段：受控字符串值，选项由父级提供；复用 shadcn-vue Select 的键盘、焦点及 Portal，高度继承所在设置域与全局控件密度，不读取业务存储。update:modelValue 回传有效选项，无公开方法。 */
import type { HTMLAttributes } from 'vue'
import { computed } from 'vue'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import SettingsIcon, { type SettingsIconName } from './SettingsIcon.vue'

/** 简单值与显示标签的设置选项，不表示外部能力已可用。 */
export interface SettingsSelectOption {
  /** 稳定选项值。 */
  value: string
  /** 用户可见名称。 */
  label: string
}
defineOptions({ inheritAttrs: false })

/** 当前值，默认空串；父级负责保存及业务校验。 */
const value = defineModel<string>({ default: '' })
/** 字段展示契约；默认插槽由本组件负责，外部无业务插槽。 */
const props = defineProps<{
  /** 可访问名称，必须与字段语义一致。 */
  label: string
  /** 可选项集合，不在组件内请求数据。 */
  options: readonly SettingsSelectOption[]
  /** 可选原始品牌图标。 */
  icon?: SettingsIconName
  /** 设置行样式透传到真实 SelectTrigger，不落到 headless 根组件。 */
  class?: HTMLAttributes['class']
  /** 是否禁止选择，默认 false。 */
  disabled?: boolean
}>()
/** 实际目录到达后用同一个保存值重新计算显示名称。 */
const selectedLabel = computed(
  () => props.options.find((option) => option.value === value.value)?.label
)
</script>

<template>
  <Select v-model="value" :disabled="disabled">
    <SelectTrigger
      :aria-label="label"
      :class="[
        'w-44 rounded-lg bg-muted text-foreground text-[12px] shadow-none dark:bg-muted dark:hover:bg-hover',
        $props.class
      ]"
    >
      <SettingsIcon v-if="icon" :name="icon" :size="16" />
      <SelectValue class="flex-1 text-left">{{ selectedLabel }}</SelectValue>
      <template #icon
        ><SettingsIcon name="chevron" :size="16" class="text-muted-foreground"
      /></template>
    </SelectTrigger>
    <SelectContent class="settings-select-menu">
      <SelectItem
        class="min-h-[var(--control-height)] text-xs leading-[18px]"
        v-for="option in options"
        :key="option.value"
        :value="option.value"
        >{{ option.label }}</SelectItem
      >
    </SelectContent>
  </Select>
</template>

<style>
/* Select 的 body Portal 不依赖弹窗祖先，字体与小号菜单契约随本设置组件一起传入。 */
.settings-select-menu {
  font-family: 'Noto Sans SC', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
}
</style>
