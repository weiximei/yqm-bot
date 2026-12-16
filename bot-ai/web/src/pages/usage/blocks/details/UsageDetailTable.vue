<script setup lang="ts">
/** 用量私有明细表。会话、CLI、日期三种投影共用表格语义和计量格式；无请求、事件或公开方法。 */
import { computed } from 'vue'
import type { UsageReport } from '@/services/usage'
import {
  cliBrand,
  formatCost,
  formatTokens,
  reportLabel,
  sourceLabels,
  totalTokens,
  UsageGroup
} from '../../presentation'
import UsageBrand from '../shared/UsageBrand.vue'

/** 当前报表、分组方式与空白日期行为。 */
const props = defineProps<{
  /** 同一查询快照。 */ report: UsageReport
  /** 会话、工具或日期。 */ group: UsageGroup
  /** 日期对话框列出所有日期，页内明细默认只展示有调用的日期。 */ includeEmptyDays?: boolean
}>()

/** 表格列名称按当前分组选择。 */
const heading = computed(() =>
  props.group === UsageGroup.Session
    ? '会话 / 项目'
    : props.group === UsageGroup.CLI
      ? 'Agent CLI'
      : '日期'
)
/** 一行的显示投影。会话显示入口与工具，汇总模式显示调用数。 */
const rows = computed(() => {
  if (props.group === UsageGroup.Session) {
    return props.report.rows.map((row) => ({
      id: row.source + ':' + row.id,
      title: row.title,
      source: sourceLabels[row.source],
      clis: row.clis,
      row
    }))
  }
  if (props.group === UsageGroup.CLI) {
    return props.report.providers.map((row) => ({
      id: row.cli,
      title: cliBrand[row.cli].label,
      source: '',
      clis: [row.cli],
      row
    }))
  }
  return props.report.dates
    .filter((row) => props.includeEmptyDays || row.runs > 0)
    .map((row) => ({
      id: row.date,
      title: row.date,
      source: '',
      clis: row.clis.map((item) => item.cli),
      row
    }))
})
/** 不同分组的空白行横跨真实列数。 */
const columns = computed(() =>
  props.group === UsageGroup.Session ? 6 : props.group === UsageGroup.Date ? 6 : 5
)
</script>

<template>
  <div class="overflow-x-auto rounded-lg border bg-surface">
    <table
      class="usage-detail-table w-full table-fixed text-left text-xs"
      :data-group="group"
      :aria-label="heading + '用量明细'"
    >
      <thead class="bg-muted text-muted-foreground">
        <tr>
          <th scope="col">{{ heading }}</th>
          <th v-if="group === UsageGroup.Session" scope="col" class="usage-origin">入口</th>
          <th v-else scope="col" class="usage-origin text-right">调用次数</th>
          <th v-if="group !== UsageGroup.CLI" scope="col" class="usage-provider">Agent CLI</th>
          <th scope="col" class="usage-token text-right">Token</th>
          <th scope="col" class="usage-cost text-right">费用</th>
          <th scope="col" class="usage-data-source">数据来源</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="item in rows" :key="item.id">
          <th scope="row" class="text-sm leading-6">
            <div v-if="group === UsageGroup.CLI && item.clis[0]" class="flex items-center gap-2">
              <UsageBrand :cli="item.clis[0]" />
              <span class="truncate" :title="item.title">{{ item.title }}</span>
            </div>
            <p v-else class="truncate" :title="item.title">{{ item.title }}</p>
            <p
              v-if="item.row.ack || item.row.milestone"
              class="text-xs font-normal text-muted-foreground"
            >
              含回执 {{ item.row.ack ?? 0 }} 次 · 进度 {{ item.row.milestone ?? 0 }} 次
            </p>
          </th>
          <td v-if="group === UsageGroup.Session" class="text-muted-foreground">
            {{ item.source }}
          </td>
          <td v-else class="text-right text-sm tabular-nums">
            {{ item.row.runs.toLocaleString('zh-CN') }}
          </td>
          <td v-if="group !== UsageGroup.CLI">
            <span v-if="!item.clis.length" class="text-muted-foreground">—</span>
            <div
              v-else
              class="flex min-w-0 items-center gap-2"
              :title="item.clis.map((cli) => cliBrand[cli].label).join('、')"
            >
              <UsageBrand v-if="item.clis[0]" :cli="item.clis[0]" />
              <span
                class="text-sm"
                :class="group === UsageGroup.Date ? 'break-words' : 'truncate'"
                >{{ item.clis.map((cli) => cliBrand[cli].label).join('、') }}</span
              >
            </div>
          </td>
          <td
            class="text-right text-sm tabular-nums"
            :class="{ 'text-muted-foreground': totalTokens(item.row) === null }"
            :title="formatTokens(totalTokens(item.row), false)"
          >
            {{
              item.row.runs ? formatTokens(totalTokens(item.row), group !== UsageGroup.Date) : '—'
            }}
          </td>
          <td
            class="text-right text-sm tabular-nums"
            :class="{ 'text-muted-foreground': item.row.costMicroUsd === null }"
          >
            {{ item.row.runs ? formatCost(item.row.costMicroUsd) : '—' }}
          </td>
          <td class="text-muted-foreground">{{ reportLabel(item.row) }}</td>
        </tr>
        <tr v-if="!rows.length">
          <td :colspan="columns" class="text-center text-muted-foreground">
            此筛选范围内暂无用量记录
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.usage-detail-table {
  min-width: 704px;
}
.usage-detail-table[data-group='date'] {
  min-width: 640px;
}
.usage-detail-table th,
.usage-detail-table td {
  padding-inline: 8px;
  font-weight: 400;
}
.usage-detail-table tr > :first-child {
  padding-left: 16px;
}
.usage-detail-table tr > :last-child {
  padding-right: 16px;
}
.usage-detail-table thead tr {
  height: 36px;
}
.usage-detail-table tbody tr {
  height: 45px;
  border-top: 1px solid var(--border);
}
.usage-origin {
  width: 88px;
}
.usage-provider {
  width: 168px;
}
.usage-token {
  width: 120px;
}
.usage-cost {
  width: 128px;
}
.usage-data-source {
  width: 120px;
}
.usage-detail-table[data-group='date'] :is(.usage-token, .usage-cost, .usage-data-source) {
  width: 108px;
}
.usage-detail-table[data-group='date'] .usage-provider {
  width: 176px;
}
</style>
