<script setup lang="ts">
/** Agent 对话的私有运行提示。父级提供真实阶段和提交时间，无操作和对外事件。 */
import { computed, ref } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { LoaderCircle } from '@lucide/vue'
import { AgentRunPhase } from '../../types'
import { agentRunLabels } from '../../run-status'

/** 当前可见轮次的运行快照。 */
const props = defineProps<{
  /** 由已收到的回执、可见动作或停止请求推导。 */ phase: AgentRunPhase
  /** 浏览器提交任务的 Unix 毫秒。 */ startedAt: number
}>()

/** 用于显示等待时长的本地时钟。组件离开页面后由 VueUse 停止。 */
const now = ref(Date.now())
useIntervalFn(() => {
  now.value = Date.now()
}, 1000)
/** 当前轮次已经等待的整秒数。 */
const seconds = computed(() => Math.max(0, Math.floor((now.value - props.startedAt) / 1000)))
</script>

<template>
  <div class="flex min-h-7 flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
    <LoaderCircle
      v-if="phase !== AgentRunPhase.Permission && phase !== AgentRunPhase.Answer"
      class="size-4 shrink-0 motion-safe:animate-spin"
      aria-hidden="true"
    />
    <span role="status">{{ agentRunLabels[phase] }}</span>
    <span v-if="seconds > 0" aria-hidden="true" class="text-dim tabular-nums"
      >已用 {{ seconds }} 秒</span
    >
  </div>
</template>
