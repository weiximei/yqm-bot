<script setup lang="ts">
/** Bot 私有模型入口。读取 Bot 保存的连接并将公共选择器的覆盖项交给当前会话。 */
import { computed, ref, shallowRef, watch } from 'vue'
import ModelSwitcher from '@/components/business/conversation/ModelSwitcher.vue'
import { loadBot } from '@/services/bots'
import { readAIProfiles, type AIProfile } from '@/services/ai-profiles'
import { Effort, readAI, readAIConnections } from '@/services/workbench-settings'
import { aiProviderLabels } from '../../data'
import type { BotEntry, BotModelChoice } from '../../types'

/** 模型只能从当前工作台已配置工具中选择。 */
const props = defineProps<{
  /** 当前会话归属及配置版本。 */ bot: BotEntry
  /** 对话在前台且共享浮层未覆盖时准备连接。 */ preload: boolean
  /** 本轮已开始时禁止变更执行快照。 */ disabled: boolean
}>()
/** 当前会话的覆盖项；缺省使用 Bot 配置。 */
const choice = defineModel<BotModelChoice | undefined>({ required: true })
/** 已保存的 Bot 默认连接与偏好。 */
const defaults = shallowRef<BotModelChoice>()
/** 用户可以选择的正式连接及各自默认值。 */
const connections = shallowRef<BotModelChoice[]>([])
/** 读取连接清单失败时显示可见原因。 */
const error = ref('')
/** 是否正在读取已配置连接。 */
const loading = ref(false)
/** 当前 Bot 的默认配置尚在读取时，等待配置完成再允许选择。 */
const loadingDefaults = ref(true)
/** 读取 Bot 保存的默认设置时出现的错误。 */
const defaultError = ref('')

/** 当前选择及默认配置未读取成功时的品牌回退。 */
const active = computed<BotModelChoice>(
  () =>
    choice.value ??
    defaults.value ?? {
      provider: props.bot.provider,
      label: aiProviderLabels[props.bot.provider],
      modelLabel: '工具默认',
      preferences: { model: '', effort: Effort.Default }
    }
)

/** 为真实命名连接创建一个可选的默认项。
 * @param profile 已保存且可用的连接记录。
 * @returns 模型组及其默认偏好。
 */
function namedChoice(profile: AIProfile): BotModelChoice {
  return {
    provider: profile.provider,
    connectionId: profile.id,
    label: profile.name,
    modelLabel: profile.preferences.model || '工具默认',
    preferences: profile.preferences
  }
}

/** 读取当前 Bot 已保存的默认连接，配置版本变化或卸载时取消。
 * @param signal 调用方生命周期。
 * @returns 本次读取可见，或显示失败提示。
 */
async function loadDefaults(signal: AbortSignal): Promise<void> {
  defaultError.value = ''
  defaults.value = undefined
  loadingDefaults.value = true
  try {
    const bot = await loadBot(props.bot.id, signal)
    if (bot.connectionId) {
      const profiles = await readAIProfiles(signal)
      const match = profiles.profiles.find((profile) => profile.id === bot.connectionId)
      if (!match?.enabled) throw new Error('请在 AI 设置中检查默认连接')
      if (!signal.aborted) defaults.value = namedChoice(match)
      return
    }
    const settings = await readAI(signal, bot.provider)
    if (!signal.aborted)
      defaults.value = {
        provider: bot.provider,
        label: aiProviderLabels[bot.provider],
        modelLabel: settings.preferences.model || settings.defaultModel || '工具默认',
        preferences: settings.preferences
      }
  } catch (failure) {
    if (!signal.aborted) {
      defaults.value = undefined
      defaultError.value = failure instanceof Error ? failure.message : '无法读取当前 Bot 的连接'
    }
  } finally {
    if (!signal.aborted) loadingDefaults.value = false
  }
}

/** 读取已启用的共享及命名连接。允许其中一个接口失败，同时反馈该失败。
 * @param signal 离开对话或覆盖共享浮层时取消。
 * @returns 当前可用连接的选择列表已更新。
 */
async function loadConnections(signal: AbortSignal): Promise<void> {
  loading.value = true
  error.value = ''
  connections.value = []
  const [shared, named] = await Promise.allSettled([
    readAIConnections(signal),
    readAIProfiles(signal)
  ])
  if (signal.aborted) return
  const entries =
    shared.status === 'fulfilled' ? shared.value.connections.filter((entry) => entry.enabled) : []
  // 固定品牌的已存模型也影响档位。各品牌只有一次轻量设置查询，无 CLI 探测。
  const fixed = await Promise.allSettled(
    entries.map(async ({ provider }) => {
      const settings = await readAI(signal, provider)
      return {
        provider,
        label: aiProviderLabels[provider],
        modelLabel: settings.preferences.model || settings.defaultModel || '工具默认',
        preferences: settings.preferences
      }
    })
  )
  if (signal.aborted) return
  const items: BotModelChoice[] = fixed.flatMap((item) =>
    item.status === 'fulfilled' ? [item.value] : []
  )
  if (named.status === 'fulfilled')
    items.push(...named.value.profiles.filter((item) => item.enabled).map(namedChoice))
  if (
    shared.status === 'rejected' ||
    named.status === 'rejected' ||
    fixed.some((item) => item.status === 'rejected')
  )
    error.value = '部分连接无法读取'
  connections.value = items
  loading.value = false
}

watch(
  [() => props.bot.id, () => props.bot.version, () => props.preload],
  async ([_id, _version, preload], _previous, cleanup) => {
    if (!preload) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    await Promise.all([loadDefaults(controller.signal), loadConnections(controller.signal)])
  },
  { immediate: true }
)
</script>

<template>
  <ModelSwitcher
    :key="bot.id + ':' + bot.version"
    :active="active"
    :connections="connections"
    :preload="preload && !loadingDefaults"
    :disabled="disabled"
    :loading="loading"
    :error="error || defaultError"
    :reset-label="choice ? '恢复 Bot 默认连接' : undefined"
    @change="choice = $event"
    @reset="choice = undefined"
  />
</template>
