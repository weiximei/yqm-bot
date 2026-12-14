<script setup lang="ts">
/** 需求对话私有模型入口。复用全局目录和选择浮层，受控值仅影响当前需求会话的后续操作。 */
import { computed, ref, shallowRef, watch } from 'vue'
import ModelSwitcher from '@/components/business/conversation/ModelSwitcher.vue'
import type { ModelChoice } from '@/components/business/conversation/model-choice'
import { Button } from '@/components/ui/button'
import { aiProviderLabels } from '@/pages/bot/data'
import {
  AiExecutionAccess,
  readAIRuntimeChoices,
  type AIConnectionChoice
} from '@/services/ai-runtime'
import type { RequirementModelSelection } from '@/services/requirement-chat'
import { Effort } from '@/services/workbench-settings'

/** 会话容器提供可见性以及写入保护。 */
const props = defineProps<{
  /** 当前工作台可见时读取工作台的最新连接偏好。 */ active: boolean
  /** 会话加载或提交时禁止更改。 */ disabled: boolean
}>()
/** 会话保存的连接和偏好，空连接始终跟随工作台默认。 */
const selection = defineModel<RequirementModelSelection>({ required: true })
/** 与非交互后台分析匹配的连接项，首项为工作台的可用默认。 */
const connections = shallowRef<ModelChoice[]>([])
/** 初次读取或返回工作台时的连接读取状态。 */
const loading = ref(true)
/** 读取失败时的可见提示，空串表示无失败。 */
const error = ref('')
/** 已选连接与会话覆盖。已停用的显式连接需要用户重新选择。 */
const current = computed(() => {
  const { connection, preferences } = selection.value
  const baseline = connection
    ? connections.value.find((item) => (item.connectionId || item.provider) === connection)
    : connections.value[0]
  if (!baseline || !preferences) return baseline
  return { ...baseline, preferences, modelLabel: preferences.model || baseline.modelLabel }
})

/** 把服务端连接转换成全局模型选择器可展示的默认项。
 * @param connection Go 已核对执行能力的连接及保存偏好。
 * @returns 带原始偏好和可读标签的连接选项。
 */
function option(connection: AIConnectionChoice): ModelChoice {
  return {
    provider: connection.provider,
    connectionId: connection.id || undefined,
    label: connection.name || aiProviderLabels[connection.provider],
    modelLabel: connection.preferences?.model || connection.defaultModel || '工具默认',
    preferences: connection.preferences ?? { model: '', effort: Effort.Default }
  }
}

/** 保存当前会话覆盖，等待提交时由会话写入。
 * @param value 用户在公共菜单中选择的连接、模型和档位。
 */
function choose(value: ModelChoice): void {
  selection.value = {
    connection: value.connectionId || value.provider,
    preferences: value.preferences
  }
}

/** 清除会话选择，后续操作跟随公共默认。 */
function reset(): void {
  selection.value = { connection: '' }
}

watch(
  () => props.active,
  async (active, _previous, cleanup) => {
    if (!active) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    loading.value = true
    error.value = ''
    try {
      const items = await readAIRuntimeChoices(controller.signal, AiExecutionAccess.Restricted)
      if (!controller.signal.aborted) connections.value = items.map(option)
    } catch {
      if (controller.signal.aborted) return
      connections.value = []
      error.value = '未能读取 AI 连接'
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true }
)
</script>

<template>
  <ModelSwitcher
    v-if="current"
    :active="current"
    :connections="connections"
    :preload="active && !loading"
    :disabled="disabled"
    :reset-label="selection.connection ? '恢复工作台默认' : undefined"
    @change="choose"
    @reset="reset"
  />
  <Button
    v-else-if="!loading && selection.connection && !error"
    type="button"
    variant="outline"
    size="sm"
    :disabled="disabled"
    title="当前连接已不可用"
    @click="reset"
    >恢复工作台默认</Button
  >
  <span v-else role="status" class="text-xs text-muted-foreground">
    {{ loading ? '正在读取 AI 连接…' : error || '请在 AI 设置启用可用连接' }}
  </span>
</template>
