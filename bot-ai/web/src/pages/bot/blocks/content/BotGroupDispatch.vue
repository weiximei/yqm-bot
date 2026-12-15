<script setup lang="ts">
/** 群对话私有的负责人记录，展示直接答复、目标追问、分工和交付状态。 */
import { computed, ref } from 'vue'
import { ChevronDown, LoaderCircle, Sparkles } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  GroupPhase,
  GroupQueueCause,
  GroupStepState,
  type GroupDispatch
} from '@/services/group-dispatch'

/** 由对话区提供公开协调状态，工作区历史也使用同一组件。 */
const props = defineProps<{
  /** 同一条用户消息的负责人记录。 */ dispatch: GroupDispatch
  /** 本轮是否允许用户手动选取接收者。 */ canAssign?: boolean
  /** 是否显示回复之后的交付核对行。 */ conclusion?: boolean
  /** 记录发生时刻，Unix 毫秒。 */ timestamp?: number | null
  /** 当前记录只对应一次独立重处理。 */ retry?: boolean
}>()

/** 用户请求明确选择成员，组件不发起模型执行。 */
const emit = defineEmits<{
  /** 打开成员选择器。 */ assign: []
}>()

/** 分配说明默认收起，随协调进度更新保留展开状态。 */
const expanded = ref(false)
/** 标题行使用当前工作台的小时与分钟格式。 */
const time = computed(() =>
  props.timestamp
    ? new Intl.DateTimeFormat('zh-CN', {
        hour: '2-digit',
        minute: '2-digit',
        hour12: false
      }).format(props.timestamp)
    : ''
)
/** 用服务确认的状态选择短文案。 */
const phaseLabel = computed(() => {
  if (props.conclusion) {
    if (props.dispatch.phase === GroupPhase.Reviewing) return '正在核对交付'
    return props.dispatch.phase === GroupPhase.Complete
      ? props.retry
        ? '本次重处理已完成'
        : '本轮已完成'
      : '需要重新安排'
  }
  switch (props.dispatch.phase) {
    case GroupPhase.Routing:
      return props.dispatch.steps[0]?.state === GroupStepState.Queued ? '已排队' : '分配中'
    case GroupPhase.Assigned:
    case GroupPhase.Reviewing:
    case GroupPhase.Complete:
      return props.retry ? '重新处理' : props.dispatch.steps.length > 1 ? '已安排接力' : '已分配'
    case GroupPhase.Answered:
      return '已答复'
    case GroupPhase.NeedsGoal:
      return '请补充目标'
    case GroupPhase.NeedsMember:
      return '需要指定成员'
    case GroupPhase.Unavailable:
      return '成员不可用'
    case GroupPhase.Incomplete:
      return '本轮待处理'
    case GroupPhase.Cancelled:
      return '本轮已停止'
  }
  return '状态待确认'
})

/** 未完成的交付用警示语义保持用户可见。 */
const needsReassignment = computed(
  () =>
    props.conclusion &&
    props.dispatch.phase !== GroupPhase.Complete &&
    props.dispatch.phase !== GroupPhase.Reviewing
)
/** 第一项等待实际执行资源时，展示具体排队原因。 */
const routingText = computed(() => {
  const first = props.dispatch.steps[0]
  if (first?.queueCause === GroupQueueCause.Member)
    return first.speaker.name + '正在处理其他任务，本次分工已排队。'
  if (first?.queueCause === GroupQueueCause.Capacity) return '本机执行席位已满，本次分工已排队。'
  return '正在安排本轮分工，等待成员接手…'
})
/** 已产生回复时保留原安排，原因跟随独立交付核对行展示。 */
const startedWork = computed(() =>
  props.dispatch.steps.some(
    (step) => step.state === GroupStepState.Complete || step.state === GroupStepState.Failed
  )
)

/** 点击说明同一组件原位展开。 */
function toggleDetails(): void {
  expanded.value = !expanded.value
}
</script>

<template>
  <section
    class="grid w-full grid-cols-[40px_minmax(0,1fr)] gap-4 py-1 max-sm:gap-2"
    :aria-label="conclusion ? '群负责人交付核对' : '群负责人分配'"
  >
    <span class="flex h-7 items-center justify-center text-muted-foreground" aria-hidden="true">
      <LoaderCircle
        v-if="
          (dispatch.phase === GroupPhase.Routing &&
            dispatch.steps[0]?.state !== GroupStepState.Queued) ||
          (dispatch.phase === GroupPhase.Reviewing && conclusion)
        "
        :size="16"
        :stroke-width="1.5"
        class="motion-safe:animate-spin"
      />
      <Sparkles v-else :size="16" :stroke-width="1.5" />
    </span>
    <div class="flex min-w-0 flex-col gap-1 text-xs leading-[18px]">
      <div class="flex min-h-7 flex-wrap items-center gap-2">
        <span class="text-muted-foreground">群负责人</span>
        <span
          class="text-[11px] leading-4"
          :class="
            conclusion && dispatch.phase === GroupPhase.Complete
              ? 'text-success'
              : needsReassignment || dispatch.steps[0]?.state === GroupStepState.Queued
                ? 'text-warning'
                : 'text-dim'
          "
          role="status"
          >{{ phaseLabel }}</span
        >
        <Button
          v-if="dispatch.steps.length && !conclusion"
          type="button"
          variant="ghost"
          size="sm"
          class="ml-auto h-7 gap-1 px-2 text-xs text-muted-foreground"
          :aria-expanded="expanded"
          @click="toggleDetails"
        >
          <ChevronDown
            :size="16"
            :stroke-width="1.5"
            :class="{ 'rotate-180': expanded }"
            aria-hidden="true"
          />分配说明
        </Button>
        <span
          v-if="time"
          class="text-[11px] leading-4 text-dim"
          :class="{ 'ml-auto': conclusion || !dispatch.steps.length }"
          >{{ time }}</span
        >
      </div>
      <p v-if="conclusion" class="text-muted-foreground">
        {{
          dispatch.phase === GroupPhase.Reviewing
            ? '正在核对本轮交付结果。'
            : needsReassignment
              ? dispatch.reason || '部分分工尚未完成，已有结果已保留。'
              : dispatch.reason || `已核对 ${dispatch.steps.length} 项分工，结果已交付。`
        }}
      </p>
      <template v-else>
        <p v-if="dispatch.phase === GroupPhase.Routing" class="text-muted-foreground">
          {{ routingText }}
        </p>
        <p
          v-else-if="dispatch.reason && !startedWork"
          class="whitespace-pre-line wrap-anywhere text-muted-foreground"
        >
          {{ dispatch.reason }}
        </p>
        <p
          v-else-if="dispatch.steps.length"
          class="flex flex-wrap items-center gap-x-1 gap-y-1 text-foreground"
        >
          <template v-for="(step, index) in dispatch.steps" :key="step.replyId">
            <span>{{ index === 0 ? '由' : '再交给' }}</span>
            <span class="rounded-sm bg-accent px-1 py-0.5 text-primary"
              >@{{ step.speaker.name }}</span
            >
            <span class="max-w-full truncate" :title="step.task">{{ step.task }}</span>
          </template>
        </p>
        <ol
          v-if="expanded"
          class="grid gap-1 border-l border-border pl-2 text-[11px] leading-4 text-muted-foreground"
        >
          <li v-for="(step, index) in dispatch.steps" :key="step.replyId">
            {{ index + 1 }}. {{ step.speaker.name }} · {{ step.task }}
          </li>
        </ol>
      </template>
      <Button
        v-if="
          canAssign &&
          (dispatch.phase === GroupPhase.NeedsMember ||
            dispatch.phase === GroupPhase.Unavailable ||
            dispatch.phase === GroupPhase.Incomplete ||
            dispatch.phase === GroupPhase.Cancelled)
        "
        type="button"
        variant="outline"
        size="sm"
        class="mt-1 h-7 self-start"
        @click="emit('assign')"
      >
        {{ dispatch.phase === GroupPhase.NeedsMember ? '@ 指定成员' : '重新分配' }}
      </Button>
    </div>
  </section>
</template>
