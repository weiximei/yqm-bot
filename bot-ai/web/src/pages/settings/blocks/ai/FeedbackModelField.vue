<script setup lang="ts">
/** AI 设置页私有受控字段。只发出选择和刷新，不持有请求、插槽或公开方法。 */
import { computed } from 'vue'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import { Button } from '@/components/ui/button'
import {
  FeedbackMode,
  FeedbackStatus,
  type FeedbackChoice,
  type FeedbackView
} from '@/services/feedback-model'
import type { AICatalog } from '@/services/workbench-settings'
/** 当前连接的服务快照及本地草稿。 */
const props = defineProps<{
  /** 待保存的选择。 */ modelValue: FeedbackChoice
  /** 已经读取的同一连接目录。 */ catalog?: AICatalog
  /** 当前真实状态，尚未读取时省略。 */ status?: FeedbackView
  /** 请求期间锁定重复操作。 */ busy: boolean
}>()
/** 受控字段不直接提交配置。 */
const emit = defineEmits<{
  /** 选择需要保存的新策略。 */ 'update:modelValue': [choice: FeedbackChoice]
  /** 重新读取当前连接。 */ refresh: []
}>()
/** 使用独立前缀，允许型号 ID 与模式同名。 */
const manual = 'model/'
/** 已保存但消失的型号仍可见。 */
const options = computed(() => {
  const models = (props.catalog?.models ?? []).map((m) => ({
    value: manual + m.value,
    label: m.label
  }))
  const id = props.modelValue.modelId
  if (id && !models.some((m) => m.value === manual + id))
    models.push({ value: manual + id, label: id + '（已保存）' })
  return [
    { value: FeedbackMode.Auto, label: '自动选择（推荐）' },
    ...models,
    { value: FeedbackMode.Default, label: '使用连接默认模型' },
    { value: FeedbackMode.Off, label: '关闭轻量模型' }
  ]
})
/** 根据实际状态展示当前选择，未知型号不冒充工具默认。 */
const hint = computed(() => {
  const v = props.status
  switch (v?.status) {
    case FeedbackStatus.Ready:
      return '当前匹配到 ' + v.effectiveModelId
    case FeedbackStatus.Off:
      return '已关闭额外调用，继续使用本地回复。'
    case FeedbackStatus.Cooldown:
      return '暂停至 ' + new Date(v.retryAt ?? 0).toLocaleString() + '，期间使用本地回复。'
    case FeedbackStatus.Discovering:
      return '正在读取目录，暂时使用本地回复。'
    case FeedbackStatus.Unavailable:
      return v.mode === FeedbackMode.Manual
        ? '已选型号不可用，当前使用本地回复。'
        : '未确认可用轻量模型，当前连接仅使用本地回复。'
    default:
      return '正在读取设置…'
  }
})
/** 只提交当前菜单中存在的选项。
 * @param value 内部模式值或带前缀的原始 ID。
 */
function choose(value: string): void {
  if (!options.value.some((m) => m.value === value)) return
  if (value.startsWith(manual))
    emit('update:modelValue', { mode: FeedbackMode.Manual, modelId: value.slice(manual.length) })
  else {
    const mode = Object.values(FeedbackMode).find((item) => item === value)
    if (mode) emit('update:modelValue', { mode })
  }
}
</script>
<template>
  <div class="grid min-w-0 gap-2 text-sm">
    <div class="flex min-w-0 flex-wrap items-center gap-2">
      <span>轻量模型</span>
      <SettingsSelect
        label="轻量模型"
        class="min-w-0 flex-1 basis-40"
        :disabled="busy || !status"
        :model-value="
          modelValue.mode === FeedbackMode.Manual ? manual + modelValue.modelId : modelValue.mode
        "
        :options="options"
        @update:model-value="choose"
      />
      <Button
        type="button"
        variant="ghost"
        size="sm"
        aria-label="刷新轻量模型目录"
        :disabled="busy"
        @click="emit('refresh')"
        >刷新模型目录</Button
      >
    </div>
    <p v-if="status" role="status" class="text-xs wrap-anywhere text-muted-foreground">
      {{ hint }}
    </p>
    <p v-if="modelValue.mode !== FeedbackMode.Off" class="text-xs text-muted-foreground">
      仅用于即时回复和进度表达，可能额外消耗账号额度。<span
        v-if="modelValue.mode === FeedbackMode.Default"
        >使用连接默认模型可能较慢或消耗更多额度。</span
      >
    </p>
  </div>
</template>
