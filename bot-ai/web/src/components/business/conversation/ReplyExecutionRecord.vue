<script setup lang="ts">
/** 执行时间线内的一条原始动作。外层控制展开，详情呈现 CLI 公布的日志、退出信息与文件变更。
 * @example <ReplyExecutionRecord v-model:open="open" :record="record" :running="running" />
 */
import { computed } from 'vue'
import ReplyCodeBlock from '@/components/business/bot/ReplyCodeBlock.vue'
import {
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceIcon,
  TraceLine,
  TraceTitle
} from '@/components/ui/trace'
import { ExecutionKind, ExecutionState, type ExecutionRecord } from '@/services/execution-records'
import {
  describeExecution,
  executionStateLabels,
  executionTimeFormatter
} from './execution-display'

/** 从所属回复接收单条公开记录。 */
const props = defineProps<{
  /** Go 保存的工具动作或授权回执。 */ record: ExecutionRecord
  /** 当前动作仍可能在原流收到后续更新。 */ running?: boolean
  /** 处于合并组中时显示原始动作的组内序号，从 1 开始。 */ index?: number
}>()
/** 外层保存的展开状态，授权回执可通过它直接展开本条。 */
const open = defineModel<boolean>('open', { required: true })
/** 公开动作的标题与图标。 */
const presentation = computed(() => describeExecution(props.record))
/** 已结算回复里的非终态工具只能标为未确认。 */
const stateLabel = computed(() =>
  !props.running && [ExecutionState.Pending, ExecutionState.Running].includes(props.record.state)
    ? '执行结果未确认'
    : executionStateLabels[props.record.state]
)
/** 用共享轨迹强调失败及运行中的工具。 */
const traceStatus = computed(() => {
  if (props.record.state === ExecutionState.Failed) return 'error'
  if (!props.running) return undefined
  if (props.record.state === ExecutionState.Pending) return 'pending'
  if (props.record.state === ExecutionState.Running) return 'running'
  return undefined
})
</script>

<template>
  <TraceCollapsible v-model:open="open" :data-record-id="record.id">
    <TraceCollapsibleTrigger>
      <TraceLine :status="traceStatus">
        <TraceIcon><component :is="presentation.icon" /></TraceIcon>
        <TraceTitle :title="presentation.title"
          >{{ index ? index + '. ' : '' }}{{ presentation.title }}</TraceTitle
        >
        <span class="shrink-0 text-xs">{{ stateLabel }}</span>
      </TraceLine>
    </TraceCollapsibleTrigger>
    <TraceCollapsibleContent class="space-y-1 whitespace-pre-wrap">
      <p>更新时间 · <time>{{ executionTimeFormatter.format(record.updatedAt) }}</time></p>
      <p v-if="record.actor">处理人 · {{ record.actor }}</p>
      <p v-if="record.kind === ExecutionKind.Tool && record.updatedAt > record.startedAt">
        耗时 · {{ ((record.updatedAt - record.startedAt) / 1000).toFixed(1) }} 秒
      </p>
      <p v-if="record.detail">
        {{ record.kind === ExecutionKind.Permission ? '权限范围' : '工具' }} · {{ record.detail }}
      </p>
      <p v-if="record.title !== presentation.title && record.title !== record.detail">
        连接上报 · {{ record.title }}
      </p>
      <p v-if="record.exitCode !== undefined || record.exitSignal">
        <span v-if="record.exitCode !== undefined">退出码 {{ record.exitCode }}</span>
        <span v-if="record.exitSignal">
          {{ record.exitCode !== undefined ? ' · ' : '' }}退出信号 {{ record.exitSignal }}
        </span>
      </p>
      <ReplyCodeBlock
        v-if="record.output && record.output !== record.log"
        :code="record.output"
        label="工具输出"
        wrap
      />
      <ReplyCodeBlock
        v-if="record.log"
        :code="record.log"
        :follow-output="running && record.state === ExecutionState.Running"
        label="命令日志"
        wrap
      />
      <p v-if="record.logTruncated" class="text-muted-foreground">已保留最近的命令输出</p>
      <section v-if="record.fileChanges?.length" class="space-y-2" aria-label="文件变更">
        <div v-for="change in record.fileChanges" :key="change.path" class="min-w-0 space-y-1">
          <p class="wrap-break-word font-mono text-foreground">{{ change.path }}</p>
          <ReplyCodeBlock
            v-if="change.before !== undefined"
            :code="change.before"
            label="修改前"
            wrap
          />
          <ReplyCodeBlock
            v-if="change.after !== undefined"
            :code="change.after"
            label="修改后"
            wrap
          />
          <p v-if="change.truncated" class="text-muted-foreground">变更预览已截断</p>
        </div>
      </section>
    </TraceCollapsibleContent>
  </TraceCollapsible>
</template>
