<script setup lang="ts">
/** 用量私有筛选栏。受控选择统一交由页面刷新，日期文案展示最近一次匹配筛选的结果。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { UsageSource } from '@/services/agent'
import { UsageWindow, type UsageCLI, type UsageQuery } from '@/services/usage'
import { cliBrand, metricLabels, UsageMetric } from '../../presentation'
import UsageIcon, { type UsageIconName } from '../shared/UsageIcon.vue'

/** 筛选栏读取的已选条件与日期显示。 */
const props = defineProps<{
  /** 当前筛选快照。 */ query: UsageQuery
  /** 当前图表计量口径。 */ metric: UsageMetric
  /** 已知可选工具。 */ clis: readonly UsageCLI[]
  /** 当次实际报表的日期范围，加载时可为空。 */ dateRange: string
  /** 当前是否正在请求。 */ busy: boolean
}>()

/** 一组操作由页面校验和触发。 */
const emit = defineEmits<{
  /** 入口选择，空字符串表示全部。 */ source: [value: string]
  /** CLI 选择，空字符串表示全部。 */ cli: [value: string]
  /** 图表用量口径。 */ metric: [value: string]
  /** 时间窗口。 */ days: [value: string]
  /** 手动刷新当前范围。 */ refresh: []
}>()

/** Select 不将空字符串作为选项身份。 */
const all = 'all'
/** 同一设计样式复用四类筛选控件。 */
const filters = computed(
  () =>
    [
      {
        label: '用量入口',
        width: 'min-w-[114px]',
        icon: 'grid',
        value: props.query.source || all,
        items: [
          { value: all, label: '全部入口' },
          ...Object.values(UsageSource).map((value) => ({
            value,
            label: value === UsageSource.Bot ? 'Bot' : 'Agent'
          }))
        ],
        change: (value: string) => emit('source', value === all ? '' : value)
      },
      {
        label: '用量 CLI',
        width: 'min-w-[111px]',
        icon: 'terminal',
        value: props.query.cli || all,
        items: [
          { value: all, label: '全部 CLI' },
          ...props.clis.map((value) => ({ value, label: cliBrand[value].label }))
        ],
        change: (value: string) => emit('cli', value === all ? '' : value)
      },
      {
        label: '用量指标',
        width: 'min-w-[90px]',
        icon: 'coins',
        value: props.metric,
        items: Object.values(UsageMetric).map((value) => ({ value, label: metricLabels[value] })),
        change: (value: string) => emit('metric', value)
      },
      {
        label: '用量时间范围',
        width: 'min-w-[109px]',
        icon: 'calendarDays',
        value: props.query.days,
        items: [
          { value: UsageWindow.Week, label: '近 7 天' },
          { value: UsageWindow.Month, label: '近 30 天' }
        ],
        change: (value: string) => emit('days', value)
      }
    ] satisfies {
      label: string
      icon: UsageIconName
      width: string
      value: string
      items: { value: string; label: string }[]
      change: (value: string) => void
    }[]
)
</script>

<template>
  <header class="flex min-h-14 flex-wrap items-center justify-between gap-x-6 gap-y-3">
    <div class="min-w-0">
      <h2 class="mb-1 text-xl leading-[30px] font-medium">用量概览</h2>
      <p class="text-xs leading-5 text-muted-foreground">
        {{ dateRange ? dateRange + ' · 本机统计' : '本机统计' }}
      </p>
    </div>
    <div class="flex min-w-0 flex-wrap items-center gap-2" role="group" aria-label="统计筛选">
      <Select
        v-for="filter in filters"
        :key="filter.label"
        :model-value="filter.value"
        @update:model-value="typeof $event === 'string' && filter.change($event)"
      >
        <SelectTrigger
          :aria-label="filter.label"
          :class="filter.width"
          class="max-w-full gap-1 rounded-sm border-border bg-muted px-[var(--control-padding-x)] py-0 leading-[18px] text-foreground shadow-none hover:bg-hover dark:bg-muted dark:hover:bg-hover"
        >
          <UsageIcon :name="filter.icon" />
          <SelectValue>{{
            filter.items.find((item) => item.value === filter.value)?.label
          }}</SelectValue>
          <template #icon><UsageIcon name="chevron" /></template>
        </SelectTrigger>
        <SelectContent align="end">
          <SelectItem
            v-for="item in filter.items"
            :key="item.value"
            :value="item.value"
            class="min-h-[var(--control-height)] text-xs"
          >
            {{ item.label }}
          </SelectItem>
        </SelectContent>
      </Select>
      <Tooltip>
        <TooltipTrigger as-child>
          <Button
            size="icon"
            variant="ghost"
            aria-label="刷新用量"
            :disabled="busy"
            @click="emit('refresh')"
          >
            <UsageIcon name="refresh" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>刷新用量</TooltipContent>
      </Tooltip>
    </div>
  </header>
</template>
