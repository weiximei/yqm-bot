<script setup lang="ts">
/** 共用的 CLI 实时执行计划。只渲染当前轮次公布的完整快照，无输入动作。
 * @example <CliExecutionPlan :entries="reply.native?.plan" />
 */
import { ExecutionState } from '@/services/execution-records'
import type { NativePlanEntry } from '@/services/native-conversation'

defineProps<{
  /** 当前轮次 CLI 公布的只读计划，缺少或为空时隐藏。 */ entries?: readonly NativePlanEntry[]
}>()

/** 计划仅使用工具明确报告的三种状态。 */
const labels = {
  [ExecutionState.Pending]: '待开始',
  [ExecutionState.Running]: '进行中',
  [ExecutionState.Completed]: '已完成'
} satisfies Record<NativePlanEntry['state'], string>
</script>

<template>
  <section
    v-if="entries?.length"
    aria-label="CLI 执行计划"
    class="rounded-md border border-border px-3 py-2 text-xs"
  >
    <ol class="grid gap-1">
      <li v-for="(entry, index) in entries" :key="index" class="flex gap-2">
        <span class="shrink-0 text-muted-foreground">{{ labels[entry.state] }}</span>
        <span class="min-w-0 break-words">{{ entry.text }}</span>
      </li>
    </ol>
  </section>
</template>
