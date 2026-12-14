<script setup lang="ts">
/** 用量私有指标组。展示计量和会话数的不同口径，无事件、状态写入或公开方法。 */
import { computed } from 'vue'
import type { UsageReport } from '@/services/usage'
import { formatTokens, totalTokens } from '../../presentation'

/** 当前筛选已确认的完整快照。 */
const props = defineProps<{
  /** 全日期范围的汇总。 */ report: UsageReport
}>()

/** 设计定义的五列指标，缓存属于输入。 */
const metrics = computed(() => [
  { label: '总 Token', value: formatTokens(totalTokens(props.report)), hint: '含缓存读取' },
  { label: '输入 Token', value: formatTokens(props.report.inputTokens), hint: '含缓存读取' },
  { label: '缓存读取', value: formatTokens(props.report.cachedTokens), hint: '输入的一部分' },
  { label: '输出 Token', value: formatTokens(props.report.outputTokens), hint: '工具上报' },
  {
    label: '会话数',
    value: formatTokens(props.report.sessions, false),
    hint: 'Bot ' + props.report.botSessions + ' · Agent ' + props.report.agentSessions
  }
])
</script>

<template>
  <section class="grid gap-2" aria-label="Token 与会话总览">
    <dl class="grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-3 lg:grid-cols-5">
      <div v-for="item in metrics" :key="item.label" class="min-w-0 space-y-1">
        <dt class="text-xs leading-5 text-muted-foreground">{{ item.label }}</dt>
        <dd class="text-[28px] leading-10 font-bold break-words tabular-nums">{{ item.value }}</dd>
        <dd class="text-[11px] leading-[18px] text-muted-foreground">{{ item.hint }}</dd>
      </div>
    </dl>
    <p class="text-xs leading-5 text-muted-foreground">
      输入 Token 已包含缓存读取；费用只汇总已上报记录，未上报部分显示未知。
    </p>
  </section>
</template>
