<script setup lang="ts">
/** 群对话私有的接力说明，展示上游来源和该条回复向下一位传递的状态。 */
import { computed } from 'vue'
import { Check, CircleAlert, Clock3, RotateCcw, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { GroupQueueCause, GroupStepState, type GroupDispatch } from '@/services/group-dispatch'

/** 当前回复和整轮计划用于同轮关系定位。 */
const props = defineProps<{
  /** 当前回复稳定 ID。 */ replyId: string
  /** 服务确认的本轮接力计划。 */ dispatch: GroupDispatch
  /** 上游来源放在引用栏之后，下一位状态放在完成正文之后。 */ placement: 'source' | 'result'
  /** 归档轮次仍可重新安排时显示操作。 */ canAssign?: boolean
  /** 已结算的回复允许独立建立重处理尝试。 */ canRetry?: boolean
}>()

/** 重新安排事件由对话窗口处理并复用原消息。 */
const emit = defineEmits<{
  /** 打开原消息的重新分配入口。 */ assign: []
  /** 重处理此条已存回复，保留上下游关联。 */ retry: []
}>()

/** 仅按同轮回复身份查找当前步骤。 */
const step = computed(() => props.dispatch.steps.find((entry) => entry.replyId === props.replyId))
/** 当前回复的直接上游。 */
const previous = computed(() =>
  props.dispatch.steps.find((entry) => entry.replyId === step.value?.after)
)
/** 由当前回复触发的下一项任务。 */
const next = computed(() => props.dispatch.steps.find((entry) => entry.after === props.replyId))
/** 下游实际接手后的状态。 */
const accepted = computed(
  () =>
    next.value?.state === GroupStepState.Running ||
    next.value?.state === GroupStepState.Complete ||
    next.value?.state === GroupStepState.Failed
)
</script>

<template>
  <template v-if="placement === 'source'">
    <p
      v-if="
        previous &&
        previous.state === GroupStepState.Complete &&
        step?.state !== GroupStepState.Waiting
      "
      class="mb-2 text-[11px] leading-4 text-muted-foreground"
    >
      接续{{ previous.speaker.name }}的结果
    </p>
    <div
      v-if="step?.state === GroupStepState.Complete || canRetry"
      class="mb-2 flex min-h-7 items-center gap-2"
    >
      <p
        v-if="step?.state === GroupStepState.Complete"
        class="flex items-center gap-2 text-xs leading-[18px] text-success"
      >
        <Check :size="16" :stroke-width="1.5" aria-hidden="true" />已完成
        <span class="text-[11px] text-dim">本次处理已结束</span>
      </p>
      <Button
        v-if="canRetry"
        type="button"
        variant="ghost"
        size="sm"
        class="ml-auto h-7 px-2 text-xs"
        @click="emit('retry')"
      >
        <RotateCcw :size="16" :stroke-width="1.5" aria-hidden="true" />重新处理
      </Button>
    </div>
  </template>
  <div
    v-if="placement === 'result' && step?.state === GroupStepState.Complete && next"
    class="mt-2 space-y-1 text-xs leading-[18px]"
  >
    <p class="wrap-break-word">
      <span class="mr-1 rounded-sm bg-accent px-1 py-0.5 text-primary"
        >@{{ next.speaker.name }}</span
      >{{ next.task }}
    </p>
    <p
      class="flex items-center gap-2 text-[11px] leading-4"
      :class="
        accepted
          ? 'text-success'
          : next.state === GroupStepState.Unavailable
            ? 'text-danger'
            : next.state === GroupStepState.Queued
              ? 'text-warning'
              : 'text-muted-foreground'
      "
      role="status"
    >
      <Check v-if="accepted" :size="16" :stroke-width="1.5" aria-hidden="true" />
      <CircleAlert
        v-else-if="next.state === GroupStepState.Unavailable"
        :size="16"
        :stroke-width="1.5"
        aria-hidden="true"
      />
      <X
        v-else-if="next.state === GroupStepState.Cancelled"
        :size="16"
        :stroke-width="1.5"
        aria-hidden="true"
      />
      <Clock3 v-else :size="16" :stroke-width="1.5" aria-hidden="true" />
      {{ next.speaker.name
      }}{{
        accepted
          ? '已接手'
          : next.state === GroupStepState.Unavailable
            ? '暂不可用'
            : next.state === GroupStepState.Queued
              ? next.queueCause === GroupQueueCause.Member
                ? '忙碌 · 已排队'
                : ' · 已排队'
              : next.state === GroupStepState.Cancelled
                ? '的接力已取消'
                : '等待接手'
      }}
      <span class="text-dim">按群负责人安排</span>
    </p>
    <Button
      v-if="canAssign && next.state === GroupStepState.Unavailable"
      type="button"
      size="sm"
      variant="ghost"
      class="h-7 px-2 text-xs text-muted-foreground"
      @click="emit('assign')"
      >请负责人重新安排</Button
    >
  </div>
</template>
