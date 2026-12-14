<script setup lang="ts">
/**
 * Bot 与 Agent 共用的公开正文与执行过程。按 Go 提供的正文偏移交错呈现公开文本和动作，结算后保留独立正文。
 * 展开值由本组件管理，供实时回复和已存历史使用。无事件或对外暴露方法。
 * @example <ReplyExecutionTimeline :text="message.body" :records="message.executionRecords" :elapsed-ms="message.elapsedMs" />
 */
import { computed, defineAsyncComponent, ref, useTemplateRef, watch } from 'vue'
import { FileText, Shield } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Trace,
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceIcon,
  TraceLine,
  TraceTitle
} from '@/components/ui/trace'
import { ExecutionKind, ExecutionState, type ExecutionRecord } from '@/services/execution-records'
import ReplyExecutionRecord from './ReplyExecutionRecord.vue'
import {
  describeExecution,
  executionStateLabels,
  executionTimeFormatter
} from './execution-display'

/** 有公开正文时按需加载 Markdown 渲染器。 */
const ReplyMarkdown = defineAsyncComponent(
  () => import('@/components/business/conversation/ChatReplyBody.vue')
)
/** 由一条独立 Agent 或 Bot 回复提供事件快照。 */
const props = defineProps<{
  /** 完整公开正文，旧回复和纯文本回复也使用同一入口。 */ text: string
  /** SQLite 或实时流返回的该次执行记录，按首次出现顺序。 */ records?: readonly ExecutionRecord[]
  /** true 时显示动作过程，待完成的工具动作仍可继续更新。 */ running?: boolean
  /** 临时实时报文只显示可视化归档状态，实际卡片在持久化记录接管后挂载。 */ deferVisualizations?: boolean
  /** 结算的耗时，单位毫秒，缺少开始时间时省略。 */ elapsedMs?: number
}>()
/** 用户选择的展开状态，未操作时由实际回复内容决定。 */
const open = ref<boolean>()
/** 当前回复中用户为各记录选择的展开状态，收起整个面板时清空。 */
const expandedRecords = ref(new Map<string, boolean>())
/** 点击授权结果后用于定位相应记录。 */
const panel = useTemplateRef('panel')
/** 等待 Reka 把详情挂载后需要聚焦的授权记录。 */
const revealTarget = ref('')
/** 一行工具或授权摘要及其前面的公开进度。 */
interface TimelineRow {
  /** 摘要身份与比较基准，固定为首个原始动作。 */ first: ExecutionRecord
  /** 从上一个动作到当前动作之间的实际公开文本，可能为空。 */ progress: string
  /** 从首个动作开始连续出现的同类记录。 */ records: ExecutionRecord[]
  /** 用于合并摘要的精简标题和图标。 */ presentation: ReturnType<typeof describeExecution>
}

/** 只合并同名的相邻成功动作。进度段落、失败、待执行和授权各自形成独立行。
 * @param previous 时间线中紧邻的上一行，首条记录时为空。
 * @param next 当前工具动作及它之前到达的正文。
 * @returns 是否可以把当前动作追加到上一行。
 */
function canGroup(previous: TimelineRow | undefined, next: TimelineRow): previous is TimelineRow {
  return (
    previous !== undefined &&
    !next.progress.trim() &&
    previous.first.kind === ExecutionKind.Tool &&
    next.first.kind === ExecutionKind.Tool &&
    previous.first.state === ExecutionState.Completed &&
    next.first.state === ExecutionState.Completed &&
    previous.first.operation === next.first.operation &&
    previous.first.detail === next.first.detail &&
    previous.presentation.title === next.presentation.title
  )
}

/** 按首次出现顺序投影正文和动作，旧记录缺少偏移时仍保留原文和逐条详情。 */
const timeline = computed(() => {
  let offset = 0
  let hasProgress = false
  const rows: TimelineRow[] = []
  for (const record of props.records ?? []) {
    const boundary = record.textOffset
    let progress = ''
    if (boundary !== undefined && boundary >= offset && boundary <= props.text.length) {
      progress = props.text.slice(offset, boundary)
      offset = boundary
      hasProgress ||= !!progress.trim()
    }
    const previous = rows.at(-1)
    const row = {
      first: record,
      progress,
      records: [record],
      presentation: describeExecution(record)
    }
    if (canGroup(previous, row)) previous.records.push(record)
    else rows.push(row)
  }
  return { rows, tail: props.text.slice(offset), hasProgress }
})
/** 实时自动展开；结算后无独立结果时优先保留已有的公开正文。 */
const showProcess = computed(
  () => props.running || (open.value ?? (timeline.value.hasProgress && !timeline.value.tail.trim()))
)
/** 结算时长按整秒呈现，旧数据只显示执行记录入口。 */
const duration = computed(() => {
  if (props.elapsedMs === undefined) return ''
  const seconds = Math.floor(props.elapsedMs / 1000)
  if (seconds < 1) return '用时不到 1 秒'
  const minutes = Math.floor(seconds / 60)
  const remainder = seconds % 60
  return minutes ? `用时 ${minutes} 分 ${remainder} 秒` : `用时 ${seconds} 秒`
})
/** 摘要上的真实工具失败次数，授权拒绝仍由对应回执展示。 */
const failures = computed(
  () =>
    props.records?.filter(
      (record) => record.kind === ExecutionKind.Tool && record.state === ExecutionState.Failed
    ).length ?? 0
)
/** 正文只留最近一次授权结果，其余结果在展开区保留。 */
const receipt = computed(() =>
  props.records?.filter((record) => record.kind === ExecutionKind.Permission).at(-1)
)
/** 控制执行面板。整体收起时清理已经展开的单条详情。
 * @param expanded 是否显示本轮记录。
 */
function setPanelOpen(expanded: boolean): void {
  open.value = expanded
  if (!expanded) {
    expandedRecords.value.clear()
    revealTarget.value = ''
  }
}

/** 更新一条记录的受控展开值。
 * @param id Go 分配的回复内记录 ID。
 * @param expanded 是否展开对应的详情。
 */
function setRecordOpen(id: string, expanded: boolean): void {
  expandedRecords.value.set(id, expanded)
}

/** 活动命令产生首段日志时自动展开，用户收起后继续尊重其选择。
 * @param record 当前工具或授权记录。
 * @returns 这条记录当前是否展开。
 */
function isRecordOpen(record: ExecutionRecord): boolean {
  return (
    expandedRecords.value.get(record.id) ??
    Boolean(props.running && record.state === ExecutionState.Running && record.log)
  )
}

/** 展开面板和指定授权记录，详情实际挂载后恢复焦点。
 * @param id 记录稳定身份。
 */
function reveal(id: string): void {
  setPanelOpen(true)
  setRecordOpen(id, true)
  revealTarget.value = id
}

// Reka 的 Presence 在展开后挂载插槽。等真实面板元素出现再定位，避免焦点留在外层按钮。
watch(
  [panel, revealTarget],
  ([element, id]) => {
    if (!element || !id) return
    revealTarget.value = ''
    const record = Array.from(element.querySelectorAll<HTMLElement>('[data-record-id]')).find(
      (item) => item.dataset.recordId === id
    )
    if (!record) return
    record
      .querySelector<HTMLElement>('[data-slot="trace-collapsible-trigger"]')
      ?.focus({ preventScroll: true })
    record.scrollIntoView({ block: 'nearest' })
  },
  { flush: 'post' }
)
</script>

<template>
  <section
    v-if="timeline.rows.length"
    class="my-2 min-w-0 space-y-2 text-xs leading-[18px]"
    aria-label="本次执行记录"
  >
    <div v-if="receipt && !showProcess" class="flex min-h-7 flex-wrap items-center gap-2">
      <Shield :size="16" :stroke-width="1.5" class="text-muted-foreground" aria-hidden="true" />
      <span
        :class="receipt.state === ExecutionState.Allowed ? 'text-success' : 'text-muted-foreground'"
        >{{ executionStateLabels[receipt.state] }}</span
      >
      <time class="text-dim">{{ executionTimeFormatter.format(receipt.updatedAt) }}</time>
      <Button type="button" size="sm" variant="ghost" class="h-7 px-2" @click="reveal(receipt.id)"
        >查看记录</Button
      >
    </div>
    <Trace>
      <TraceCollapsible :open="showProcess" @update:open="setPanelOpen">
        <TraceCollapsibleTrigger v-if="!running">
          <TraceLine>
            <TraceIcon><FileText /></TraceIcon>
            <TraceTitle class="min-w-0">
              {{ duration ? duration + ' · ' : '' }}执行记录 · {{ records?.length }} 项
            </TraceTitle>
            <span v-if="failures" class="shrink-0 text-xs text-danger">
              {{ failures }} 项失败
            </span>
          </TraceLine>
        </TraceCollapsibleTrigger>
        <TraceCollapsibleContent class="mx-0 border-0 px-0">
          <div ref="panel" class="space-y-2">
            <div v-for="row in timeline.rows" :key="row.first.id" class="min-w-0">
              <div v-if="row.progress.trim()" class="mb-2 pt-2 text-foreground">
                <ReplyMarkdown :text="row.progress" :defer-visualizations="deferVisualizations" />
              </div>
              <ReplyExecutionRecord
                v-if="row.records.length === 1"
                :record="row.first"
                :running="running"
                :open="isRecordOpen(row.first)"
                @update:open="setRecordOpen(row.first.id, $event)"
              />
              <TraceCollapsible v-else>
                <TraceCollapsibleTrigger>
                  <TraceLine>
                    <TraceIcon><component :is="row.presentation.icon" /></TraceIcon>
                    <TraceTitle>{{ row.presentation.title }}</TraceTitle>
                    <span class="shrink-0 text-xs">{{ row.records.length }} 次</span>
                  </TraceLine>
                </TraceCollapsibleTrigger>
                <TraceCollapsibleContent class="space-y-1">
                  <ReplyExecutionRecord
                    v-for="(record, index) in row.records"
                    :key="record.id"
                    :record="record"
                    :index="index + 1"
                    :running="running"
                    :open="isRecordOpen(record)"
                    @update:open="setRecordOpen(record.id, $event)"
                  />
                </TraceCollapsibleContent>
              </TraceCollapsible>
            </div>
          </div>
        </TraceCollapsibleContent>
      </TraceCollapsible>
    </Trace>
  </section>
  <ReplyMarkdown
    v-if="timeline.tail.trim()"
    :text="timeline.tail"
    :defer-visualizations="deferVisualizations"
  />
</template>
