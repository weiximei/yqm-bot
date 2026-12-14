<script setup lang="ts">
/** 用量页私有明细区。父级控制分组与分页，明细只使用已确认的报表。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import type { UsageReport } from '@/services/usage'
import { UsageGroup } from '../../presentation'
import UsageIcon, { type UsageIconName } from '../shared/UsageIcon.vue'
import UsageDetailTable from './UsageDetailTable.vue'

/** 明细所用的同一查询快照。 */
const props = defineProps<{
  /** 报表含全部日与工具合计，只有会话分页。 */ report: UsageReport
  /** 请求期间禁止翻页，分组仍可操作。 */ busy: boolean
}>()

/** 当前明细投影由页面持有。 */
const group = defineModel<UsageGroup>('group', { required: true })

/** 翻页只影响会话明细，筛选时页面会归回第一页。 */
const emit = defineEmits<{
  /** 请求指定的会话页，已在本组件限制页码。 */ page: [number]
}>()

/** 明细标题和原稿的三个切换按钮。 */
const groups: readonly { value: UsageGroup; title: string; label: string; icon: UsageIconName }[] =
  [
    { value: UsageGroup.Session, title: '会话明细', label: '按会话', icon: 'message' },
    { value: UsageGroup.CLI, title: 'CLI 明细', label: '按 CLI', icon: 'terminalMuted' },
    { value: UsageGroup.Date, title: '日期明细', label: '按日期', icon: 'calendar' }
  ]

/** 包括空结果首页的最大有效页码。 */
const lastPage = computed(() =>
  Math.max(1, Math.ceil(props.report.sessions / props.report.pageSize))
)
</script>

<template>
  <section aria-labelledby="usage-detail-heading" class="grid min-w-0 gap-3">
    <div class="flex min-h-9 flex-wrap items-center justify-between gap-2">
      <h3 id="usage-detail-heading" class="text-base leading-[26px] font-medium">
        {{ groups.find((item) => item.value === group)?.title }}
      </h3>
      <div role="group" aria-label="明细分组" class="flex items-center gap-2">
        <Button
          v-for="item in groups"
          :key="item.value"
          variant="ghost"
          class="gap-1 rounded-[calc(var(--radius)/2)] border px-2 leading-[18px] font-normal"
          :class="
            group === item.value
              ? 'border-border bg-muted text-foreground hover:bg-muted'
              : 'border-transparent text-muted-foreground'
          "
          :aria-pressed="group === item.value"
          @click="group = item.value"
        >
          <UsageIcon :name="item.icon" />{{ item.label }}
        </Button>
      </div>
    </div>
    <UsageDetailTable :report="report" :group="group" />
    <nav
      v-if="group === UsageGroup.Session && lastPage > 1"
      class="flex items-center justify-end gap-2 text-xs text-muted-foreground"
      aria-label="会话明细分页"
    >
      <span>第 {{ report.page }} / {{ lastPage }} 页</span>
      <Button
        variant="outline"
        :disabled="busy || report.page <= 1"
        @click="emit('page', report.page - 1)"
        >上一页</Button
      >
      <Button
        variant="outline"
        :disabled="busy || report.page >= lastPage"
        @click="emit('page', report.page + 1)"
        >下一页</Button
      >
    </nav>
  </section>
</template>
