<script setup lang="ts">
/** Web 用量工作台。页面入口组织筛选、最新报表、趋势对话框及分组明细，隐藏或卸载时取消请求。 */
import { computed, ref, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import SystemUsage from '@/components/business/workbench/SystemUsage.vue'
import { UsageSource } from '@/services/agent'
import {
  isUsageCLI,
  readUsageReport,
  UsageWindow,
  type UsageQuery,
  type UsageReport
} from '@/services/usage'
import { UsageGroup, UsageMetric } from './presentation'
import UsageDetails from './blocks/details/UsageDetails.vue'
import UsageMetrics from './blocks/overview/UsageMetrics.vue'
import UsageSummary from './blocks/overview/UsageSummary.vue'
import UsageToolbar from './blocks/overview/UsageToolbar.vue'
import UsageTrend from './blocks/overview/UsageTrend.vue'

/** 应用外壳传入当前工作台的可见性。 */
const props = defineProps<{
  /** 当前页面是否显示。 */ active: boolean
}>()

/** 服务端筛选和会话分页条件。 */
const query = shallowRef<UsageQuery>({ days: UsageWindow.Month, source: '', cli: '', page: 1 })
/** 趋势计量口径，本地切换无需重新读库。 */
const metric = ref(UsageMetric.Cost)
/** 明细分组投影，日期和 CLI 各自使用完整的聚合结果。 */
const group = ref(UsageGroup.Session)
/** 每日数据对话框的开关。 */
const dailyOpen = ref(false)
/** 手动刷新计数，重复点击由控件禁用。 */
const revision = ref(0)
/** 当前请求是否进行中。 */
const busy = ref(false)
/** 当前请求的可公开错误。 */
const error = ref('')
/** 最近一次成功的服务结果及发出时的查询。 */
const snapshot = shallowRef<{ query: UsageQuery; report: UsageReport }>()
/** 当前筛选必须与确认结果一致；翻页和刷新期间保留当前明细以稳定滚动。 */
const report = computed(() => {
  const prior = snapshot.value
  if (
    prior &&
    prior.query.days === query.value.days &&
    prior.query.source === query.value.source &&
    prior.query.cli === query.value.cli
  )
    return prior.report
  return undefined
})
/** 当前可选 CLI，保留已选项以便在无结果时仍可清除。 */
const availableCLIs = computed(() => {
  const available = new Set(snapshot.value?.report.clis)
  if (query.value.cli) available.add(query.value.cli)
  return [...available]
})
/** 统计范围沿用服务的当地日期，不受浏览器 UTC 转换影响。 */
const dateRange = computed(() => {
  const dates = report.value?.dates
  const start = dates?.[0]?.date
  const end = dates?.at(-1)?.date
  if (!start || !end) return ''
  const tail = start.slice(0, 4) === end.slice(0, 4) ? end.slice(5) : end
  return start.replaceAll('-', '.') + ' — ' + tail.replaceAll('-', '.')
})

watch(
  [() => props.active, query, revision],
  async ([active, current], _previous, cleanup) => {
    if (!active) {
      dailyOpen.value = false
      busy.value = false
      return
    }
    const controller = new AbortController()
    cleanup(() => controller.abort())
    error.value = ''
    busy.value = true
    try {
      const result = await readUsageReport(current, controller.signal)
      if (!controller.signal.aborted) snapshot.value = { query: current, report: result }
    } catch (failure) {
      if (!controller.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法读取用量'
    } finally {
      if (!controller.signal.aborted) busy.value = false
    }
  },
  { immediate: true }
)

/** 请求刷新当前过滤范围与页码。 */
function refresh(): void {
  revision.value++
}

/** 选择入口，新范围从第一页读取。
 * @param value 下拉框选择的 Bot、Agent 或空值。
 */
function chooseSource(value: string): void {
  if (value === '' || value === UsageSource.Bot || value === UsageSource.Agent)
    query.value = { ...query.value, source: value, page: 1 }
}

/** 选择实际工具并刷新第一页。
 * @param value 已知 CLI 或空值。
 */
function chooseCLI(value: string): void {
  if (value === '' || isUsageCLI(value)) query.value = { ...query.value, cli: value, page: 1 }
}

/** 更新合法的 7 或 30 天窗口。
 * @param value 当前选择值。
 */
function chooseDays(value: string): void {
  if (value === UsageWindow.Week || value === UsageWindow.Month)
    query.value = { ...query.value, days: value, page: 1 }
}

/** 切换趋势指标，明细与总览继续展示各自的计量。
 * @param value 费用、Token、调用次数选项。
 */
function chooseMetric(value: string): void {
  const selected = Object.values(UsageMetric).find((item) => item === value)
  if (selected) metric.value = selected
}

/** 请求会话明细页。
 * @param value 表格从 1 开始的页码。
 */
function choosePage(value: number): void {
  query.value = { ...query.value, page: value }
}
</script>

<template>
  <main class="usage-workspace" aria-label="用量工作台">
    <header class="usage-titlebar">
      <h1 class="text-base leading-[26px] font-medium">用量</h1>
      <SystemUsage :active="active" />
    </header>
    <div class="usage-body scrollbar-visible">
      <UsageToolbar
        :query="query"
        :clis="availableCLIs"
        :metric="metric"
        :date-range="dateRange"
        :busy="busy"
        @source="chooseSource"
        @cli="chooseCLI"
        @days="chooseDays"
        @metric="chooseMetric"
        @refresh="refresh"
      />
      <p v-if="busy && !report" role="status" class="text-sm text-muted-foreground">
        正在读取用量…
      </p>
      <div v-if="error" role="alert" class="flex flex-wrap items-center gap-2 text-sm text-danger">
        <p>{{ error }}</p>
        <Button variant="outline" :disabled="busy" @click="refresh">重试</Button>
      </div>
      <template v-if="report">
        <div class="usage-overview">
          <UsageSummary :report="report" :metric="metric" />
          <UsageTrend v-model:open="dailyOpen" :report="report" :metric="metric" />
        </div>
        <UsageMetrics :report="report" />
        <UsageDetails v-model:group="group" :report="report" :busy="busy" @page="choosePage" />
      </template>
    </div>
  </main>
</template>

<style scoped>
.usage-workspace {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--background);
}
.usage-titlebar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 36px;
  flex: none;
  padding-inline: 24px;
}
:where([data-inset-traffic-lights]) .usage-titlebar {
  --app-region: drag;
  min-height: max(36px, var(--workspace-window-controls-height));
  padding-left: calc(24px + var(--workspace-window-controls-width));
}
.usage-body {
  display: flex;
  flex-direction: column;
  gap: 24px;
  min-height: 0;
  flex: 1;
  overflow: auto;
  padding: 24px clamp(22px, 6vw, 64px);
}
.usage-body > * {
  flex: none;
}
.usage-overview {
  display: grid;
  grid-template-columns: minmax(224px, 324px) minmax(0, 1fr);
  gap: clamp(24px, 4vw, 48px);
  min-height: 300px;
}
@media (max-width: 1030px) {
  .usage-overview {
    grid-template-columns: minmax(196px, 28%) minmax(0, 1fr);
  }
}
@media (max-width: 800px) {
  .usage-overview {
    grid-template-columns: minmax(0, 1fr);
    gap: 24px;
  }
}
@media (max-width: 640px) {
  .usage-titlebar {
    align-items: flex-start;
    flex-direction: column;
    gap: 10px;
    padding: 12px 16px 0;
  }
  :where([data-inset-traffic-lights]) .usage-titlebar {
    padding-left: calc(16px + var(--workspace-window-controls-width));
  }
  .usage-body {
    padding: 16px;
  }
}
</style>
