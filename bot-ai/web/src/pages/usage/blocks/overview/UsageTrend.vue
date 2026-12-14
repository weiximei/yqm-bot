<script setup lang="ts">
/** 用量私有趋势图。按服务日期序列渲染堆叠柱。查看每日数据打开有键盘焦点管理的明细对话框。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger
} from '@/components/ui/dialog'
import type { UsageDay, UsageReport } from '@/services/usage'
import {
  cliBrand,
  cliTone,
  formatMetric,
  formatTokens,
  metricLabels,
  metricValue,
  shortDate,
  UsageBrandSlot,
  UsageGroup,
  UsageMetric
} from '../../presentation'
import UsageDetailTable from '../details/UsageDetailTable.vue'
import UsageBrand from '../shared/UsageBrand.vue'
import UsageIcon from '../shared/UsageIcon.vue'

/** 每日图的报表和口径。 */
const props = defineProps<{
  /** 完整时间范围的报表。 */ report: UsageReport
  /** 费用、Token 或调用量。 */ metric: UsageMetric
}>()

/** 对话框在页面切走时由入口关闭。 */
const dailyOpen = defineModel<boolean>('open', { required: true })

/** 与 CLI 汇总使用相同顺序，费用与 Token 均保留未知的工具图例。 */
const providers = computed(() =>
  Object.keys(cliBrand).flatMap((key) => props.report.providers.filter((item) => item.cli === key))
)
/** 日期序列单柱的最大堆叠值。 */
const maximum = computed(() =>
  Math.max(0, ...props.report.dates.map((day) => metricValue(day, props.metric) ?? 0))
)
/** 四等分刻度，按计量单位进位以覆盖最大值。 */
const step = computed(() => {
  if (!maximum.value) return props.metric === UsageMetric.Cost ? 250000 : 1
  const quarter = maximum.value / 4
  const unit = Math.max(1, 5 * 10 ** (Math.floor(Math.log10(quarter)) - 1))
  return Math.ceil(quarter / unit) * unit
})
/** 从上到下的图表刻度。 */
const ticks = computed(() => [4, 3, 2, 1, 0].map((index) => index * step.value))
/** 费用的轴刻度随精度变动，保留很小的已报告金额。 */
const costAxis = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 6
})
/** 使用实际数据生成日期提示，显示每个已出现 CLI 的用量及未知状态。
 * @param day 一天的完整报表。
 * @returns 柱的可访问描述。
 */
function describe(day: UsageDay): string {
  const segments = day.clis.map(
    (item) =>
      cliBrand[item.cli].label + ' ' + formatMetric(metricValue(item, props.metric), props.metric)
  )
  return day.date + ' · ' + (segments.length ? segments.join(' · ') : '无调用')
}

/** 按固定品牌顺序读取有柱高的分段。
 * @param day 一天的工具分组。
 * @returns 可绘制的正值分段。
 */
function segments(day: UsageDay) {
  return providers.value.flatMap(({ cli }) => {
    const item = day.clis.find((entry) => entry.cli === cli)
    const value = item ? metricValue(item, props.metric) : null
    return value && value > 0 ? [{ cli, value }] : []
  })
}

/** 显示与当前指标匹配的刻度。
 * @param value 原始刻度值。
 * @returns 轴标签文案。
 */
function axisLabel(value: number): string {
  return props.metric === UsageMetric.Cost ? costAxis.format(value / 1e6) : formatTokens(value)
}
</script>

<template>
  <section class="min-w-0" aria-labelledby="usage-trend-heading">
    <div class="mb-2 flex min-h-8 flex-wrap items-center justify-between gap-x-3">
      <div class="flex items-center gap-3">
        <h3 id="usage-trend-heading" class="text-base leading-[26px] font-medium">
          每日{{ metricLabels[metric] }}
        </h3>
        <span class="text-xs leading-5 text-muted-foreground">
          {{
            metric === UsageMetric.Cost
              ? 'USD · 工具报告'
              : metric === UsageMetric.Tokens
                ? '工具报告'
                : '本机统计'
          }}
        </span>
      </div>
      <Dialog v-model:open="dailyOpen">
        <DialogTrigger as-child>
          <Button variant="ghost" class="gap-1 px-2 font-normal text-muted-foreground">
            <UsageIcon name="calendar" />查看每日数据
          </Button>
        </DialogTrigger>
        <DialogContent class="max-h-[min(760px,calc(100dvh-2rem))] overflow-auto sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>每日数据</DialogTitle>
            <DialogDescription>按当地日期展示当前筛选范围内的报告。</DialogDescription>
          </DialogHeader>
          <UsageDetailTable :report="report" :group="UsageGroup.Date" :include-empty-days="true" />
        </DialogContent>
      </Dialog>
    </div>

    <ul
      v-if="providers.length"
      class="flex min-h-5 flex-wrap items-center gap-x-4 gap-y-1 pl-0 text-xs leading-5 text-muted-foreground sm:pl-[76px]"
    >
      <li v-for="item in providers" :key="item.cli" class="flex items-center gap-2">
        <span
          class="size-1.5 rounded-full"
          :style="{ backgroundColor: cliTone[item.cli] }"
          aria-hidden="true"
        />
        <UsageBrand :cli="item.cli" :slot="UsageBrandSlot.Legend" class="text-foreground" />
        <span>
          {{ cliBrand[item.cli].label
          }}<template v-if="metric === UsageMetric.Cost && !item.costReports"> · 费用未知</template>
        </span>
      </li>
    </ul>

    <div class="overflow-x-auto pt-2 pb-1">
      <div
        class="usage-chart"
        :class="{ 'usage-chart--month': report.dates.length > 7 }"
        role="img"
        :aria-label="'每日' + metricLabels[metric] + '趋势，精确值见每日数据'"
      >
        <div class="usage-grid" aria-hidden="true">
          <div v-for="tick in ticks" :key="tick" class="usage-gridline">
            <span>{{ axisLabel(tick) }}</span>
          </div>
        </div>
        <div class="usage-bars" :style="{ '--usage-days': report.dates.length }" aria-hidden="true">
          <div
            v-for="(day, index) in report.dates"
            :key="day.date"
            class="usage-day"
            :title="describe(day)"
          >
            <div class="usage-stack">
              <span
                v-for="item in segments(day)"
                :key="item.cli"
                :style="{
                  backgroundColor: cliTone[item.cli],
                  height: (item.value / (4 * step)) * 100 + '%'
                }"
              />
            </div>
            <span
              v-if="
                report.dates.length <= 7 ||
                (index % 5 === 0 && index < report.dates.length - 4) ||
                index === report.dates.length - 1
              "
              class="usage-date"
              >{{ shortDate(day.date) }}</span
            >
          </div>
        </div>
        <p v-if="!maximum" class="usage-chart-message">
          {{
            report.runs
              ? metricValue(report, metric) === null
                ? metricLabels[metric] + '未上报'
                : '当前范围内无' + metricLabels[metric] + '消耗'
              : '当前范围内暂无调用记录'
          }}
        </p>
      </div>
    </div>
  </section>
</template>

<style scoped>
.usage-chart {
  position: relative;
  margin: 0 2px 24px 76px;
  height: 200px;
  min-width: 240px;
}
.usage-chart--month {
  min-width: 493px;
}
.usage-grid,
.usage-bars {
  position: absolute;
  inset: 0;
}
.usage-grid {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
}
.usage-gridline {
  position: relative;
  height: 1px;
  background: var(--border);
}
.usage-gridline span {
  position: absolute;
  right: calc(100% + 12px);
  transform: translateY(-50%);
  color: var(--muted-foreground);
  font-size: 12px;
  line-height: 20px;
}
.usage-bars {
  display: grid;
  grid-template-columns: repeat(var(--usage-days), minmax(0, 1fr));
  gap: 6px;
  padding-inline: 8px;
}
.usage-day {
  position: relative;
  min-width: 0;
}
.usage-stack {
  display: flex;
  flex-direction: column-reverse;
  margin-inline: auto;
  width: 100%;
  max-width: 24px;
  height: 100%;
  border-radius: 3px 3px 0 0;
  overflow: hidden;
}
.usage-stack span {
  display: block;
  position: relative;
}
.usage-stack span:first-child {
  border-radius: 0 0 3px 3px;
}
.usage-stack span:last-child {
  border-top-left-radius: 3px;
  border-top-right-radius: 3px;
}
.usage-date {
  position: absolute;
  bottom: -28px;
  left: 50%;
  transform: translateX(-50%);
  white-space: nowrap;
  color: var(--muted-foreground);
  font-size: 12px;
  line-height: 20px;
}
.usage-chart-message {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  padding: 4px 8px;
  border-radius: 6px;
  background: var(--background);
  color: var(--muted-foreground);
  text-align: center;
  font-size: 12px;
}
@media (max-width: 640px) {
  .usage-chart {
    margin-left: 54px;
  }
}
</style>
