<script setup lang="ts">
/** 私有趋势卡片，展示持久运行趋势，无运行时不显示示例数据。 */
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { TestOutcome, type TestRun } from '@/services/testing-types'
import { activeRun } from '../../presentation'

/** 趋势数据由当前项目筛选范围提供。 */
const props = defineProps<{
  /** 当前可见运行。 */ runs: TestRun[]
  /** 项目概览只显示质量卡。 */ qualityOnly: boolean
}>()
/** 切换统计天数，默认近 7 天。 */
const days = ref(7)
/** 当前显示的时段，每个区间按浏览器本地自然日统计。 */
const buckets = computed(() => {
  const now = new Date()
  const failedIds = new Set(
    props.runs
      .filter((run) => run.status === TestOutcome.Failed || run.status === TestOutcome.Blocked)
      .map(({ id }) => id)
  )
  const resolutions = new Map<string, TestRun>()
  for (const run of props.runs) {
    if (run.status !== TestOutcome.Passed || !failedIds.has(run.previous)) continue
    const earlier = resolutions.get(run.previous)
    if (!earlier || run.created < earlier.created) resolutions.set(run.previous, run)
  }
  const resolvedIds = new Set([...resolutions.values()].map(({ id }) => id))
  return Array.from({ length: days.value }, (_, index) => {
    const start = new Date(
      now.getFullYear(),
      now.getMonth(),
      now.getDate() - days.value + 1 + index
    )
    const end = new Date(start.getFullYear(), start.getMonth(), start.getDate() + 1)
    const runs = props.runs.filter((run) => {
      const time = Date.parse(run.created)
      return time >= start.getTime() && time < end.getTime()
    })
    return {
      date: start,
      ok: runs.filter((r) => r.status === TestOutcome.Passed).length,
      failed: runs.filter((r) => r.status === TestOutcome.Failed).length,
      blocked: runs.filter((r) => r.status === TestOutcome.Blocked).length,
      other: runs.filter(
        (r) => r.status === TestOutcome.Canceled || r.status === TestOutcome.Interrupted
      ).length,
      resolved: runs.filter(({ id }) => resolvedIds.has(id)).length,
      total: runs.length,
      ended: runs.filter((r) => !activeRun(r.status)).length
    }
  })
})
/** 纵坐标稳定从零开始。 */
const max = computed(() => Math.max(4, ...buckets.value.map((day) => day.ended)))
/** 当前时段的合计及通过率。 */
const summary = computed(() => {
  const total = buckets.value.reduce((n, bucket) => n + bucket.total, 0)
  const ended = buckets.value.reduce((n, bucket) => n + bucket.ended, 0)
  const passed = buckets.value.reduce((n, bucket) => n + bucket.ok, 0)
  const problems = buckets.value.reduce((n, bucket) => n + bucket.failed + bucket.blocked, 0)
  const resolved = buckets.value.reduce((n, bucket) => n + bucket.resolved, 0)
  const closed = new Set(
    props.runs.filter((run) => run.status === TestOutcome.Passed).map(({ previous }) => previous)
  )
  const open = props.runs.filter(
    (run) =>
      (run.status === TestOutcome.Failed || run.status === TestOutcome.Blocked) &&
      !closed.has(run.id)
  ).length
  return {
    total,
    ended,
    passed,
    problems,
    resolved,
    open,
    ratio: ended ? ((100 * passed) / ended).toFixed(1) + '%' : '—'
  }
})
/** 已完成的自然日通过率绘图点。空白不被误算作零通过率。 */
const qualityDots = computed(() =>
  buckets.value.flatMap((bucket, index) =>
    bucket.ended
      ? [
          {
            x: 24 + (452 * index) / Math.max(1, buckets.value.length - 1),
            y: 84 - (72 * bucket.ok) / bucket.ended
          }
        ]
      : []
  )
)
/** 纵坐标最大日变化量。 */
const changesMax = computed(() =>
  Math.max(2, ...buckets.value.map((day) => Math.max(day.failed + day.blocked, day.resolved)))
)
</script>
<template>
  <article class="testing-panel testing-trend" :class="{ 'testing-hero': !qualityOnly }">
    <div class="flex items-start justify-between gap-2">
      <div>
        <h3>{{ qualityOnly ? '质量趋势' : '运行趋势' }}</h3>
        <p v-if="!qualityOnly" class="mt-1 flex items-baseline gap-2">
          <strong class="text-4xl">{{ summary.total }}</strong
          ><span class="testing-muted">次运行</span>
          <span class="rounded bg-secondary px-2 py-1">{{ summary.ratio }} 通过率</span>
        </p>
      </div>
      <div class="flex rounded-md border bg-background p-0.5" aria-label="趋势时段">
        <Button
          v-for="range in [7, 30]"
          :key="range"
          size="xs"
          :variant="days === range ? 'secondary' : 'ghost'"
          :aria-pressed="days === range"
          @click="days = range"
          >近 {{ range }} 天</Button
        >
      </div>
    </div>
    <div v-if="qualityOnly" class="grid gap-4 pt-3 sm:grid-cols-2">
      <div>
        <p>运行通过率</p>
        <strong class="text-2xl">{{ summary.ratio }}</strong>
        <svg
          class="quality-line"
          viewBox="0 0 500 96"
          preserveAspectRatio="none"
          role="img"
          :aria-label="'通过率 ' + summary.ratio"
        >
          <line
            v-for="height in [12, 48, 84]"
            :key="height"
            x1="24"
            x2="476"
            :y1="height"
            :y2="height"
            stroke="var(--border)"
          />
          <polyline
            v-if="qualityDots.length > 1"
            :points="qualityDots.map(({ x, y }) => x + ',' + y).join(' ')"
            fill="none"
            stroke="var(--success)"
            stroke-width="1.5"
          />
          <circle
            v-for="dot in qualityDots"
            :key="dot.x"
            :cx="dot.x"
            :cy="dot.y"
            r="2"
            fill="var(--success)"
          />
        </svg>
        <p class="testing-muted">{{ summary.passed }} / {{ summary.ended }} 次通过</p>
      </div>
      <div class="border-l pl-4">
        <p>未关闭问题</p>
        <strong class="text-2xl">{{ summary.open }}</strong>
        <div
          class="quality-bars"
          role="img"
          :aria-label="
            '新增 ' + summary.problems + ' 次失败或受阻，复测关闭 ' + summary.resolved + ' 个结果'
          "
        >
          <div v-for="bucket in buckets" :key="bucket.date.toISOString()" class="quality-bar-pair">
            <span
              class="bg-danger"
              :style="{ height: (100 * (bucket.failed + bucket.blocked)) / changesMax + '%' }"
            />
            <span
              class="bg-success"
              :style="{ height: (100 * bucket.resolved) / changesMax + '%' }"
            />
          </div>
        </div>
        <p class="testing-muted">新增 {{ summary.problems }} · 复测关闭 {{ summary.resolved }}</p>
      </div>
    </div>
    <div
      v-if="!qualityOnly"
      class="testing-chart"
      role="img"
      :aria-label="'运行趋势，合计 ' + summary.total + ' 次，通过 ' + summary.passed + ' 次'"
    >
      <div v-for="bucket in buckets" :key="bucket.date.toISOString()" class="testing-chart-day">
        <div
          class="testing-chart-stack"
          :title="bucket.date.toLocaleDateString() + ' · ' + bucket.total + ' 次'"
        >
          <span class="bg-info" :style="{ height: (100 * bucket.ok) / max + '%' }" />
          <span class="bg-danger" :style="{ height: (100 * bucket.failed) / max + '%' }" />
          <span class="bg-warning" :style="{ height: (100 * bucket.blocked) / max + '%' }" />
          <span class="bg-primary" :style="{ height: (100 * bucket.other) / max + '%' }" />
        </div>
        <span
          v-if="days === 7 || bucket.date.getDate() % 5 === 0"
          class="text-[10px] text-muted-foreground"
          >{{ bucket.date.getMonth() + 1 }}/{{ bucket.date.getDate() }}</span
        >
        <span v-else aria-hidden="true">&nbsp;</span>
      </div>
    </div>
    <p v-if="!summary.ended" class="testing-muted mt-3">
      暂无已结束的运行。首次测试完成后会显示统计结果。
    </p>
    <p v-else-if="qualityOnly" class="testing-muted mt-3">
      通过率按已结束运行统计，问题以原运行的通过复测关闭。
    </p>
    <div v-if="!qualityOnly" class="mt-3 flex flex-wrap gap-4 text-xs text-muted-foreground">
      <span><i class="bg-info" />通过 {{ summary.passed }}</span
      ><span
        ><i class="bg-danger" />失败 {{ buckets.reduce((sum, day) => sum + day.failed, 0) }}</span
      >
      <span
        ><i class="bg-warning" />受阻 {{ buckets.reduce((sum, day) => sum + day.blocked, 0) }}</span
      >
      <span
        ><i class="bg-primary" />取消或中断
        {{ buckets.reduce((sum, day) => sum + day.other, 0) }}</span
      >
    </div>
  </article>
</template>
<style scoped>
.testing-trend {
  min-height: 264px;
}
.testing-chart {
  min-height: 218px;
  display: flex;
  gap: clamp(2px, 1.4vw, 24px);
  padding: 18px 6px 0;
}
.testing-trend i {
  display: inline-block;
  width: 7px;
  height: 7px;
  margin-inline-end: 4px;
  border-radius: 100%;
}
.quality-line {
  height: 96px;
  width: 100%;
}
.quality-bars {
  display: flex;
  gap: 6px;
  height: 84px;
  margin-block: 6px;
  border-bottom: 1px solid var(--border);
}
.quality-bar-pair {
  flex: 1;
  display: flex;
  justify-content: center;
  align-items: end;
  gap: 2px;
}
.quality-bar-pair span {
  width: min(40%, 14px);
  border-radius: 3px 3px 0 0;
}
.testing-chart-day {
  flex: 1;
  min-width: 0;
  align-items: center;
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.testing-chart-stack {
  position: relative;
  display: flex;
  align-items: center;
  flex-direction: column-reverse;
  width: 100%;
  height: 100%;
  border-bottom: 1px solid var(--border);
  background: repeating-linear-gradient(
    to top,
    transparent 0 calc(25% - 1px),
    var(--border) calc(25% - 1px) 25%
  );
}
.testing-chart-stack span {
  width: min(70%, 42px);
  min-width: 1px;
}
</style>
