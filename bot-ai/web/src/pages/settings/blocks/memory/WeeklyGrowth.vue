<script setup lang="ts">
/** 设置页私有每周复用面板，指标下钻使用同一服务范围和时间口径。 */
import { ref, computed, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Metric } from '@/services/insights'
import { useInsights } from '@/components/business/memory/useInsights'
import UsageList from '@/components/business/memory/UsageList.vue'
/** 父级按项目切换时清空。 */
const props = defineProps<{
  /** 服务端项目键。 */ scope: string
  /** 最近一次审核或整理。 */ revision: number
}>()
/** 空值表示最近完整周。 */
const week = ref('')
/** 默认展示本周全部提供。 */
const metric = ref(Metric.All)
/** 仅在当前项目查询周报。 */
const { data, load, busy, error, save, refresh } = useInsights(() => ({
  path: '/growth',
  query: { scope: props.scope, week: week.value, metric: metric.value }
}))
watch(() => props.revision, refresh)
/** 按服务端 ISO 周换算本地日期范围，避免浏览器时区跨日。 */
const dates = computed(() => {
  const key = data.value?.totals.week
  if (!key) return ''
  const [year, num] = key.split('-W').map(Number)
  const start = new Date(Date.UTC(year, 0, 4))
  start.setUTCDate(4 - ((start.getUTCDay() + 6) % 7) + 7 * (num - 1))
  return (
    start.toISOString().slice(0, 10) +
    ' 至 ' +
    new Date(start.getTime() + 6 * 86400000).toISOString().slice(0, 10)
  )
})
/** 两个完整周都至少有二十条评价才比较。 */
const difference = computed(() => {
  const v = data.value
  if (!v || v.current === v.totals.week || Math.min(v.totals.rated, v.previous.rated) < 20)
    return ''
  const change = (v.totals.useful / v.totals.rated - v.previous.useful / v.previous.rated) * 100
  return '相比上周 ' + (change > 0 ? '+' : '') + change.toFixed(1) + ' 个百分点'
})
</script>
<template>
  <section class="settings-card memory-box" aria-label="每周复用">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3>每周复用</h3>
      <div class="flex flex-wrap gap-2">
        <Button size="sm" variant="outline" @click="week = ''">最近完整周</Button>
        <Button size="sm" variant="outline" @click="week = data?.current ?? ''">本周</Button>
        <Button v-if="data" size="sm" variant="outline" @click="week = data.previous.week"
          >前一周</Button
        >
        <Button size="sm" variant="ghost" @click="refresh">刷新周报</Button>
      </div>
    </div>
    <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
    <template v-if="data">
      <p class="settings-caption">{{ dates }} · 截至 {{ new Date(data.at).toLocaleString() }}</p>
      <div class="grid gap-2 sm:grid-cols-3">
        <button
          v-for="item in [
            {
              key: Metric.All,
              label: '已提供',
              value: data.totals.tasks + ' 个任务 · ' + data.totals.count + ' 次'
            },
            {
              key: Metric.Rated,
              label: '评价覆盖',
              value: data.totals.rated + ' / ' + data.totals.count
            },
            {
              key: Metric.Useful,
              label: '有帮助',
              value: data.totals.rated
                ? data.totals.useful + ' / ' + data.totals.rated
                : '暂无可评价记录'
            }
          ]"
          :key="item.key"
          type="button"
          class="grid gap-1 rounded-lg border p-3 text-left focus-visible:ring-2 focus-visible:ring-ring aria-pressed:border-primary"
          :aria-pressed="metric === item.key"
          @click="metric = item.key"
        >
          <span class="text-xs text-muted-foreground">{{ item.label }}</span
          ><strong>{{ item.value }}</strong>
        </button>
      </div>
      <div class="flex flex-wrap gap-1">
        <Button
          size="sm"
          :variant="metric === Metric.Unrated ? 'default' : 'ghost'"
          @click="metric = Metric.Unrated"
          >未评价 {{ data.totals.count - data.totals.rated }}</Button
        >
        <Button
          size="sm"
          :variant="metric === Metric.Unsuitable ? 'default' : 'ghost'"
          @click="metric = Metric.Unsuitable"
          >不适用 {{ data.totals.rated - data.totals.useful }}</Button
        >
      </div>
      <p class="settings-caption">
        {{ difference }} 仅统计可核实的发送和用户评价，不代表任务成功率。
      </p>
      <UsageList :uses="data.uses" :busy="busy" @save="save" />
      <p v-for="summary in data.checkTotals" :key="summary.name">
        {{ summary.name }} · 未决失败 {{ summary.failed }} / {{ summary.total }} · 人工质疑
        {{ summary.questioned }}
      </p>
      <details v-if="data.checks.length">
        <summary>检查回执与反例 · 本页 {{ data.checks.length }}</summary>
        <p v-for="c in data.checks" :key="c.origin + c.name" class="break-all">
          {{ c.name }} · {{ c.failed ? '检查失败' : c.questioned ? '人工质疑' : '验证通过' }} ·
          {{ c.origin }}
        </p>
      </details>
      <Button v-if="data.next" size="sm" variant="outline" @click="load(data.next)"
        >下一页明细</Button
      >
    </template>
  </section>
</template>
