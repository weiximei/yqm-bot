<script setup lang="ts">
/** 主 Bot 私有模型入口。将可用于受限文本规划的已配置连接接入公共模型选择器。 */
import { computed, ref, shallowRef, watch } from 'vue'
import ModelSwitcher from '@/components/business/conversation/ModelSwitcher.vue'
import { Button } from '@/components/ui/button'
import { AiExecutionAccess, readAIRuntimeChoices } from '@/services/ai-runtime'
import { Effort } from '@/services/workbench-settings'
import { aiProviderLabels } from '../../data'
import type { BotModelChoice } from '../../types'

/** 父对话控制读取生命周期及发送状态。 */
const props = defineProps<{
  /** 主对话可见时加载连接和目录。 */ preload: boolean
  /** 正在提交一轮时锁定模型选择。 */ disabled: boolean
}>()
/** 缺少可用模型时由页面打开全局 AI 设置。 */
const emit = defineEmits<{
  /** Go 已确认的默认连接，未完成或失败时为空。 */ resolved: [choice?: BotModelChoice]
  /** 用户打开 AI 设置。 */ settings: []
}>()
/** 本窗口的主对话模型覆盖项，清空后使用工作台默认连接。 */
const choice = defineModel<BotModelChoice | undefined>({ required: true })
/** 受限规划可用的连接。首项是 Go 解析的实际默认。 */
const connections = shallowRef<BotModelChoice[]>([])
/** 读取连接期间展示加载状态。 */
const loading = ref(true)
/** 连接接口失败时保留原选择并展示错误。 */
const error = ref('')
/** 模型选择按钮显示当前覆盖项或默认项。 */
const active = computed(() => choice.value ?? connections.value[0])

watch(
  () => props.preload,
  async (preload, _previous, cleanup) => {
    emit('resolved', undefined)
    if (!preload) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    loading.value = true
    error.value = ''
    try {
      const items = await readAIRuntimeChoices(controller.signal, AiExecutionAccess.Restricted)
      if (controller.signal.aborted) return
      connections.value = items.map((item) => ({
        provider: item.provider,
        connectionId: item.id || undefined,
        label: item.name || aiProviderLabels[item.provider],
        modelLabel: item.preferences?.model || item.defaultModel || '工具默认',
        preferences: item.preferences ?? { model: '', effort: Effort.Default }
      }))
      emit('resolved', connections.value[0])
    } catch (failure) {
      if (!controller.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法读取模型连接'
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true }
)
</script>

<template>
  <ModelSwitcher
    v-if="active"
    :active="active"
    :connections="connections"
    :preload="preload"
    :disabled="disabled"
    :loading="loading"
    :error="error"
    :reset-label="choice ? '恢复工作台默认模型' : undefined"
    @change="choice = $event"
    @reset="choice = undefined"
  />
  <Button
    v-else
    size="sm"
    variant="outline"
    :disabled="loading"
    :title="error || undefined"
    @click="emit('settings')"
  >
    {{ loading ? '正在读取模型…' : '配置模型' }}
  </Button>
</template>
