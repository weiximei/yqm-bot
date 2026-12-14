<script setup lang="ts">
/** 用量私有 CLI 品牌图标，按总览、图例和表格原稿槽位选择现有素材。 */
import { computed } from 'vue'
import { Terminal } from '@lucide/vue'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { AiProvider } from '@/pages/bot/types'
import { DirectoryAgent } from '@/services/ai-agent-directory'
import type { UsageCLI } from '@/services/usage'
import { cliBrand, UsageBrandSlot } from '../../presentation'
import codex from '@/assets/usage/codex.svg'
import claude from '@/assets/usage/claude.svg'
import pi from '@/assets/usage/pi.svg'
import claudeSummary from '@/assets/usage/claude-summary.svg'
import piSummary from '@/assets/usage/pi-summary.svg'
import claudeRow from '@/assets/usage/claude-row.svg'
import piRow from '@/assets/usage/pi-row.svg'

/** CLI 与实际图标区域，默认使用明细图标。 */
const props = withDefaults(
  defineProps<{
    /** 报表已校验的 CLI 身份。 */ cli: UsageCLI
    /** 图标使用位置。 */ slot?: UsageBrandSlot
  }>(),
  { slot: UsageBrandSlot.Row }
)

/** Claude 和 Pi 在原稿中存在独立的分区原图。 */
const local = {
  [AiProvider.Codex]: { summary: codex, legend: codex, row: codex },
  [AiProvider.Claude]: { summary: claudeSummary, legend: claude, row: claudeRow },
  [DirectoryAgent.Pi]: { summary: piSummary, legend: pi, row: piRow }
} as const

/** 目标槽位大小，单位 CSS px。 */
const size = computed(() => (props.slot === UsageBrandSlot.Summary ? 20 : 16))
/** 原稿可用时返回对应原图，其余品牌继承设置中的素材。 */
const source = computed(() => {
  if (
    props.cli === AiProvider.Codex ||
    props.cli === AiProvider.Claude ||
    props.cli === DirectoryAgent.Pi
  )
    return local[props.cli][props.slot]
  return undefined
})
/** 非原稿素材的目录键。 */
const fallback = computed(() => cliBrand[props.cli].icon)
</script>

<template>
  <span
    v-if="source"
    class="inline-flex shrink-0 items-center justify-center"
    :style="{ width: size + 'px', height: size + 'px' }"
    aria-hidden="true"
  >
    <img
      v-if="cli === AiProvider.Claude"
      :src="source"
      alt=""
      class="max-h-full max-w-full object-contain"
    />
    <span
      v-else
      class="size-full bg-current [mask-position:center] [mask-repeat:no-repeat] [mask-size:contain]"
      :style="{ maskImage: 'url(' + JSON.stringify(source) + ')' }"
    />
  </span>
  <SettingsIcon v-else-if="fallback" :name="fallback" :size="size" />
  <Terminal v-else :size="size" :stroke-width="1.5" class="shrink-0" aria-hidden="true" />
</template>
