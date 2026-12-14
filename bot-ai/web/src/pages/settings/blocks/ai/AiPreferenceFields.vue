<script setup lang="ts">
/** AI 设置私有表单字段，供总览三列和连接展开区复用。父级持有草稿、目录和保存。 */
import { computed, useId } from 'vue'
import { Input } from '@/components/ui/input'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import type { SettingsIconName } from '@/components/business/settings/SettingsIcon.vue'
import { buildEffortChoices, effortSelectValue, selectedEffort } from './effort-select'
import { SettingsConnection } from '@/services/conversation-settings'
import { type AICatalog, type AIPreferences, type AISettings } from '@/services/workbench-settings'

/** 当前品牌的 Go 连接与可选项。 */
const props = defineProps<{
  /** 已确认的连接模式和工具预设。 */ settings: AISettings
  /** 当前模型的 ACP 可选项，未读取时为空。 */ catalog?: AICatalog
  /** 目录请求进行中，暂停等级变更。 */ catalogBusy: boolean
  /** 普通读写进行中，避免重复编辑。 */ busy: boolean
  /** 在连接下展开时使用行布局。 */ expanded?: boolean
  /** 当前品牌的原始 Figma 图标，可为空。 */ icon?: SettingsIconName
}>()
/** 只修改受控模型草稿，写入由 Go 负责。 */
const draft = defineModel<AIPreferences>()
/** 同页唯一的 HTTP 文本输入关联。 */
const inputId = useId()
/** Reka 使用非空项表示工具默认。 */
const defaultValue = '__tool_default__'
/** 展开区和总览采用各自稿件上的字段标签。 */
const modelLabel = computed(() => (props.expanded ? '模型' : '默认模型'))
/** 目录加载前保留当前保存项，加载后更新为真实名称。 */
const modelOptions = computed(() => {
  const list = props.catalog?.models ?? []
  const current = draft.value?.model
  const fallback = { value: defaultValue, label: props.settings.defaultModel || '工具默认' }
  return current && !list.some((option) => option.value === current)
    ? [fallback, ...list, { value: current, label: `${current}（已保存）` }]
    : [fallback, ...list]
})
/** 当前模型声明的等级，保留暂未加载或已失效的保存值。 */
const effortOptions = computed(() =>
  buildEffortChoices(props.catalog?.efforts ?? [], draft.value?.effort)
)

/** 更新模型草稿，空值使用服务或工具默认。
 * @param value 真实模型 ID 或默认项。
 */
function updateModel(value: string): void {
  if (draft.value) draft.value = { ...draft.value, model: value === defaultValue ? '' : value }
}

/** 把适配器认可的等级写入待保存草稿。
 * @param value 实际等级或工具默认项。
 */
function updateEffort(value: string): void {
  const effort = selectedEffort(value, effortOptions.value)
  if (draft.value && effort !== undefined) draft.value = { ...draft.value, effort }
}
</script>

<template>
  <div class="ai-preference-field" :class="{ 'ai-preference-row': expanded }">
    <label v-if="settings.mode === SettingsConnection.HTTP" :for="inputId">{{ modelLabel }}</label>
    <span v-else>{{ modelLabel }}</span>
    <Input
      v-if="settings.mode === SettingsConnection.HTTP"
      :id="inputId"
      :model-value="draft?.model ?? ''"
      :placeholder="settings.defaultModel || '工具默认'"
      :maxlength="160"
      :disabled="busy"
      @update:model-value="updateModel(String($event))"
    />
    <SettingsSelect
      v-else
      :label="modelLabel"
      :icon="icon"
      class="w-full"
      :model-value="draft?.model || defaultValue"
      :options="modelOptions"
      :disabled="busy || (catalogBusy && !catalog)"
      @update:model-value="updateModel"
    />
  </div>
  <div
    v-if="settings.mode === SettingsConnection.ACP"
    class="ai-preference-field"
    :class="{ 'ai-preference-row': expanded }"
  >
    <span>思考等级</span>
    <SettingsSelect
      label="思考等级"
      class="w-full"
      :model-value="effortSelectValue(draft?.effort ?? '')"
      :options="effortOptions"
      :disabled="busy || catalogBusy"
      @update:model-value="updateEffort"
    />
  </div>
</template>
