<script setup lang="ts">
/** 用量私有汇总列。费用标题固定，CLI 明细跟随趋势指标。无副作用、事件或公开方法。 */
import { computed } from 'vue'
import type { UsageReport, UsageProviderTotal } from '@/services/usage'
import {
  cliBrand,
  formatCost,
  formatMetric,
  formatTokens,
  metricValue,
  totalTokens,
  UsageBrandSlot,
  UsageMetric
} from '../../presentation'
import UsageBrand from '../shared/UsageBrand.vue'

/** 当前用量和趋势指标。 */
const props = defineProps<{
  /** 当前筛选下的同一报表。 */ report: UsageReport
  /** 决定每个 CLI 的右侧计量。 */ metric: UsageMetric
}>()

/** 使用稳定的品牌展示顺序，不随最新请求而跳动。 */
const providers = computed(() =>
  Object.keys(cliBrand).flatMap((key) => props.report.providers.filter((item) => item.cli === key))
)

/** CLI 第二维度说明及已知量占比。
 * @param item 当前 CLI 的用量。
 * @returns 真实 Token 数、费用覆盖或所选指标占比。
 */
function hint(item: UsageProviderTotal): string {
  const tokens = totalTokens(item)
  const prefix = tokens === null ? 'Token 未上报' : formatTokens(tokens) + ' Token'
  const value = metricValue(item, props.metric)
  const total = metricValue(props.report, props.metric)
  if (props.metric === UsageMetric.Cost && item.costReports < item.runs) {
    return prefix + (item.costReports ? ' · 部分费用上报' : ' · 费用未上报')
  }
  return value !== null && total
    ? prefix + ' · ' + ((value / total) * 100).toFixed(1) + '%'
    : prefix
}
</script>

<template>
  <section aria-labelledby="usage-cost-heading" class="flex min-w-0 flex-col gap-4">
    <div class="space-y-1">
      <h3 id="usage-cost-heading" class="text-xs leading-5 text-muted-foreground">已上报费用</h3>
      <p class="text-[40px] leading-[56px] font-bold break-words tabular-nums">
        {{ formatCost(report.costMicroUsd) }}
      </p>
      <p class="text-xs leading-5 text-muted-foreground">
        {{ report.costSessions }} / {{ report.sessions }} 会话 ·
        {{ report.costReports ? '已知费用均为 USD' : '暂无费用报告' }}
      </p>
    </div>
    <ul v-if="providers.length" class="grid gap-2">
      <li v-for="item in providers" :key="item.cli" class="flex min-h-[52px] flex-col gap-1">
        <div class="flex min-w-0 items-center gap-2 text-base leading-[26px] font-medium">
          <UsageBrand :cli="item.cli" :slot="UsageBrandSlot.Summary" />
          <span class="min-w-0 flex-1 truncate" :title="cliBrand[item.cli].label">{{
            cliBrand[item.cli].label
          }}</span>
          <span
            :class="{ 'text-muted-foreground': metricValue(item, metric) === null }"
            class="shrink-0 tabular-nums"
          >
            {{ formatMetric(metricValue(item, metric), metric) }}
          </span>
        </div>
        <p class="pl-7 text-xs leading-5 text-muted-foreground">{{ hint(item) }}</p>
      </li>
    </ul>
    <p v-else class="text-xs leading-5 text-muted-foreground">当前范围内暂无 CLI 调用记录</p>
  </section>
</template>
