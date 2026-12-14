<script setup lang="ts">
/** 工作台聊天及 Skill 创建共用的 Agent 品牌图标。通过 provider、name 和 size 控制展示，无事件、插槽或公开方法。
 * @example
 * import AgentBrand from '@/components/business/conversation/AgentBrand.vue'
 * // <AgentBrand :provider="connection.provider" :name="connection.name" />
 */
import { computed } from 'vue'
import { Terminal } from '@lucide/vue'
import claude from '@/assets/agent/claude.svg'
import pi from '@/assets/agent/pi.svg'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { AiProvider } from '@/pages/bot/types'

/** 固定品牌或有实际名称的外部连接。 */
const props = defineProps<{
  /** Go 保存的厂商品牌。 */ provider: AiProvider
  /** 外部连接名，用于可辨认的原厂品牌。 */ name?: string
  /** 图标尺寸，CSS px，缺省 16。 */ size?: number
}>()
/** 外部工具目录的现有品牌素材。 */
const external = {
  pi: 'pi',
  gemini: 'gemini',
  opencode: 'opencode',
  qwen: 'qwen',
  kimi: 'kimi',
  copilot: 'copilot'
} as const
/** 已知品牌返回原始资源键，未识别的连接使用语义终端图标。 */
const icon = computed(() => {
  if (props.provider !== AiProvider.External) return props.provider
  const tool = props.name
    ?.trim()
    .toLowerCase()
    .split(/[\s·-]/, 1)[0]
  return Object.entries(external).find(([name]) => name === tool)?.[1]
})
</script>

<template>
  <img
    v-if="icon === 'claude'"
    :src="claude"
    alt=""
    class="shrink-0"
    :style="{ transform: 'scale(' + (size ?? 16) / 16 + ')' }"
    width="16"
    height="16"
  />
  <span
    v-else-if="icon === 'pi'"
    class="inline-block shrink-0 bg-current [mask-size:contain] [mask-repeat:no-repeat]"
    aria-hidden="true"
    :style="{
      width: (size ?? 16) + 'px',
      height: (size ?? 16) + 'px',
      maskImage: 'url(' + JSON.stringify(pi) + ')'
    }"
  />
  <SettingsIcon v-else-if="icon" :name="icon" :size="size ?? 16" />
  <Terminal v-else :size="size ?? 16" class="shrink-0" :stroke-width="1.5" aria-hidden="true" />
</template>
