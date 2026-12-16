<script setup lang="ts">
/** 主对话内的任务卡。显示目标轮次状态、结果和实际授权记录，定位通过事件交给首页。 */
import McpRecords from '@/components/business/conversation/McpRecords.vue'
import { ChevronDown } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { MainBotPhase, type MainBotStep } from '@/services/main-bot'
import ChatReplyBody from '@/components/business/conversation/ChatReplyBody.vue'

/** 任务卡只读取已核验的服务投影。 */
defineProps<{
  /** 当前要显示的目标任务。 */ step: MainBotStep
  /** 仅当分工说明与用户消息不同时展示。 */ showInstruction: boolean
}>()
/** 页面执行原对话定位。 */
const emit = defineEmits<{ /** 打开当前目标会话。 */ locate: [step: MainBotStep] }>()
/** 有限运行阶段对应的展示文案。 */
const phaseLabels: Record<MainBotPhase, string> = {
  [MainBotPhase.Accepted]: '已受理',
  [MainBotPhase.Planning]: '规划中',
  [MainBotPhase.Paused]: '已暂停',
  [MainBotPhase.Pausing]: '正在暂停',
  [MainBotPhase.Stopping]: '正在停止',
  [MainBotPhase.Cancelled]: '已取消',
  [MainBotPhase.Queued]: '已排队',
  [MainBotPhase.Running]: '执行中',
  [MainBotPhase.Waiting]: '等待处理',
  [MainBotPhase.Succeeded]: '已完成',
  [MainBotPhase.Failed]: '失败',
  [MainBotPhase.Interrupted]: '已中断',
  [MainBotPhase.Unknown]: '待核对'
}
</script>

<template>
  <section
    class="mt-3 min-w-0 border-l border-border pl-3"
    :aria-label="step.targetName + ' 的任务'"
  >
    <div class="flex min-h-7 flex-wrap items-center gap-x-2 text-xs leading-[18px]">
      <h3 class="text-xs font-medium text-foreground">{{ step.targetName }}</h3>
      <span
        :class="
          step.phase === MainBotPhase.Failed
            ? 'text-danger'
            : step.phase === MainBotPhase.Succeeded
              ? 'text-success'
              : step.phase === MainBotPhase.Waiting
                ? 'text-warning'
                : 'text-dim'
        "
        role="status"
        >{{ phaseLabels[step.phase] }}</span
      >
      <Button
        v-if="step.conversationId"
        type="button"
        variant="ghost"
        size="sm"
        class="ml-auto h-7 px-2 text-xs text-muted-foreground"
        @click="emit('locate', step)"
      >
        打开原对话
      </Button>
    </div>
    <p
      v-if="showInstruction"
      class="whitespace-pre-wrap wrap-anywhere text-sm text-muted-foreground"
    >
      {{ step.text }}
    </p>
    <p
      v-for="item in step.skillSelection?.items"
      :key="item.memberId || item.skillId"
      class="text-xs text-muted-foreground"
    >
      平台技能 {{ item.skillId.slice(0, 8) }} · 版本 {{ item.versionId.slice(0, 8) }}
      <span v-if="item.memberId">· 成员 {{ item.memberId.slice(0, 8) }}</span>
    </p>
    <p v-if="step.note" class="text-xs text-muted-foreground">{{ step.note }}</p>
    <ChatReplyBody v-if="step.result" :text="step.result" />
    <details v-if="step.approvals?.length" class="group/approval mt-1 text-xs leading-[18px]">
      <summary
        class="flex min-h-7 w-fit cursor-pointer list-none items-center gap-1 rounded text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        <ChevronDown
          :size="14"
          :stroke-width="1.5"
          aria-hidden="true"
          class="-rotate-90 group-open/approval:rotate-0"
        />
        审批记录 · {{ step.approvals.length }}
      </summary>
      <ul class="grid gap-2 pl-5 text-muted-foreground">
        <li v-for="approval in step.approvals" :key="approval.id" class="grid gap-1">
          <span
            >{{ approval.title }} · {{ approval.submitted ? 'Bot 已提交允许' : '未确认提交' }}</span
          >
          <span v-if="approval.scope" class="wrap-anywhere text-dim">{{ approval.scope }}</span>
        </li>
      </ul>
    </details>
    <McpRecords v-if="step.mcpSelection" :turn="step.id" />
  </section>
</template>
