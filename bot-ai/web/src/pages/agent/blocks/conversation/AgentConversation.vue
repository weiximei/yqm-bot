<script setup lang="ts">
/** Agent 私有消息区。展示公开执行过程和实际待回答的原生问题。项目文件通过事件交给页面预览。 */
import { InsightSession } from '@/services/insights'
import ProjectInbox from '@/components/business/memory/ProjectInbox.vue'
import { useTurnCounts } from '@/components/business/memory/useInsights'
import TurnMemory from '@/components/business/memory/TurnMemory.vue'
import McpRecords from '@/components/business/conversation/McpRecords.vue'
import { computed } from 'vue'
import { FileText } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import NativeInstructions from '@/components/business/conversation/NativeInstructions.vue'
import CliExecutionPlan from '@/components/business/conversation/CliExecutionPlan.vue'
import CliSessionNotices from '@/components/business/conversation/CliSessionNotices.vue'
import NativeConversationControls from '@/components/business/conversation/NativeConversationControls.vue'
import ReplyExecutionTimeline from '@/components/business/conversation/ReplyExecutionTimeline.vue'
import { NativeChannel } from '@/services/native-conversation'
import { agentArtifactPaths, agentAttachmentUrl } from '@/services/agent-attachments'
import { BotTurnState } from '@/pages/bot/types'
import { AgentTurnIssue, type AgentSession, type AgentTurn } from '@/services/agent'
import type { AgentLiveTurn } from '../../types'
import { agentHistoryTurnState, agentRunPhase } from '../../run-status'
import AgentBrand from '@/components/business/conversation/AgentBrand.vue'
import ConversationRunCard from '@/components/business/testing/ConversationRunCard.vue'
import { useConversationRuns } from '@/components/business/testing/useConversationRuns'
import { TestSource } from '@/services/testing-types'
import AgentRunStatus from './AgentRunStatus.vue'

/** 当前会话消息及状态，不修改传入数据。 */
const props = defineProps<{
  /** 当前已保存会话及归属。 */ session: AgentSession
  /** 工作台可见时才读取会话测试进度。 */ active: boolean
  /** 连接或品牌的实际展示名。 */ label: string
  /** 已存轮次，时间递增。 */ turns: AgentTurn[]
  /** 当前浏览器的流式回复。 */ live?: AgentLiveTurn
  /** 项目可查看明确引用的相对文本文件。 */ project: boolean
}>()
/** 只在前台按历史页批量核对已结算轮次。 */
const memoryCounts = useTurnCounts(
  InsightSession.AgentSession,
  () => (props.project && props.active && !props.session.archived ? props.session.id : ''),
  () => props.turns.filter((v) => v.id !== props.live?.id).map((v) => v.id)
)
/** 项目文件操作由父页面负责。 */
const emit = defineEmits<{
  /** 用户选择查看某个相对项目文件。 */ artifact: [path: string]
}>()

/** 显示实际受理及连接反馈，收到工具动作后即使还没有正文也进入处理阶段。 */
const phase = computed(() => agentRunPhase(props.live))
/** 当前 Agent 会话按原消息索引的运行提案与读取状态。 */
const {
  runs,
  stale,
  updated: testingUpdated
} = useConversationRuns(
  TestSource.Agent,
  () => props.session.id,
  () => props.active
)
</script>

<template>
  <div class="grid gap-4">
    <ProjectInbox
      v-if="project && active && !session.archived"
      :key="session.id"
      :kind="InsightSession.AgentSession"
      :session="session.id"
      :revision="turns.at(-1)?.id"
    />
    <article
      v-for="item in turns.filter((entry) => entry.id !== live?.id)"
      :key="item.id"
      :id="'agent-testing-source-' + item.id"
      tabindex="-1"
      class="grid gap-4"
    >
      <p class="agent-message-request">{{ item.request }}</p>
      <McpRecords :turn="item.id" />
      <TurnMemory
        v-if="project && active && !session.archived"
        :session="session.id"
        :kind="InsightSession.AgentSession"
        :turn="item.id"
        :count="memoryCounts[item.id] ?? 0"
      />
      <template v-for="proposal in runs.get(item.id)" :key="proposal?.id">
        <ConversationRunCard
          v-if="proposal"
          :kind="TestSource.Agent"
          :session-id="session.id"
          :proposal="proposal"
          :stale="stale"
          :updated="testingUpdated"
        />
      </template>
      <div
        v-if="item.attachments.length"
        class="flex flex-wrap justify-end gap-2"
        aria-label="本轮附件"
      >
        <a
          v-for="file in item.attachments"
          :key="file.id"
          :href="agentAttachmentUrl(session.id, file.id, true)"
          class="grid max-w-36 gap-1 rounded-md border bg-surface p-2 text-xs hover:bg-hover"
          :download="file.name"
        >
          <img
            v-if="file.mediaType.startsWith('image/')"
            :src="agentAttachmentUrl(session.id, file.id)"
            :alt="file.name"
            loading="lazy"
            class="max-h-28 max-w-full rounded object-contain"
          />
          <span class="truncate">{{ file.name }}</span>
        </a>
      </div>
      <div class="grid min-w-0 grid-cols-[24px_minmax(0,1fr)] items-start gap-4">
        <AgentBrand :provider="session.provider" :name="label" :size="22" />
        <div class="grid min-w-0 gap-2">
          <span class="text-xs text-muted-foreground">{{ label }}</span>
          <ReplyExecutionTimeline
            :text="item.reply"
            :records="item.executionRecords"
            :elapsed-ms="item.elapsedMs"
            :running="item.state === BotTurnState.Running"
          />
          <NativeInstructions :items="item.nativeInputs" />
          <p v-if="item.issue === AgentTurnIssue.ToolProtocol" class="text-sm text-warning">
            当前连接返回了无法识别的工具调用，本轮未完成。原任务已保留，可以检查连接和模型后继续。
          </p>
          <p v-else-if="item.issue === AgentTurnIssue.ManualApproval" class="text-sm text-warning">
            Claude Code 未确认手动审批，本轮任务未提交。
          </p>
          <p
            v-else-if="item.issue === AgentTurnIssue.PermissionUnconfirmed"
            class="text-sm text-warning"
          >
            工具未确认所选权限模式，本轮任务未提交。请重新选择权限后发送。
          </p>
          <p
            v-else-if="item.state !== BotTurnState.Completed"
            class="text-xs text-muted-foreground"
          >
            {{
              item.state === BotTurnState.Interrupted
                ? '已中断'
                : agentHistoryTurnState(item) === BotTurnState.WaitingReply
                  ? '等待回复'
                  : item.state === BotTurnState.Failed
                    ? '执行失败'
                    : '等待确认终态'
            }}
          </p>
          <div
            v-if="project && agentArtifactPaths(item.reply).length"
            class="flex flex-wrap gap-1"
            aria-label="项目文件"
          >
            <Button
              v-for="path in agentArtifactPaths(item.reply)"
              :key="path"
              type="button"
              variant="link"
              class="h-7 px-0"
              @click="emit('artifact', path)"
              ><FileText />{{ path }}</Button
            >
          </div>
        </div>
      </div>
    </article>
    <article v-if="live" :id="'agent-testing-source-' + live.id" tabindex="-1" class="grid gap-4">
      <p class="agent-message-request">{{ live.request }}</p>
      <template v-for="proposal in runs.get(live.id)" :key="proposal?.id">
        <ConversationRunCard
          v-if="proposal"
          :kind="TestSource.Agent"
          :session-id="session.id"
          :proposal="proposal"
          :stale="stale"
          :updated="testingUpdated"
        />
      </template>
      <div class="grid min-w-0 grid-cols-[24px_minmax(0,1fr)] items-start gap-4">
        <AgentBrand :provider="session.provider" :name="label" :size="22" />
        <div class="grid min-w-0 gap-2">
          <span class="text-xs text-muted-foreground">{{ label }}</span>
          <p
            v-if="
              live.acknowledgement &&
              !live.reply &&
              !live.state &&
              !live.stopping &&
              !live.native?.question
            "
            role="status"
            class="text-sm text-muted-foreground"
          >
            {{ live.acknowledgement }}
          </p>
          <AgentRunStatus v-if="phase" :phase="phase" :started-at="live.startedAt" />
          <CliExecutionPlan :entries="live.native?.plan" />
          <CliSessionNotices :notices="live.native?.notices" />
          <ReplyExecutionTimeline
            :text="live.reply"
            defer-visualizations
            :records="live.native?.executionRecords"
            :running="!live.state"
          />
        </div>
      </div>
      <NativeConversationControls
        v-if="!live.state && !live.stopping && live.native?.question"
        :state="live.native"
        :target="{ channel: NativeChannel.Agent, owner: session.id, reply: live.id }"
        running
      />
      <NativeInstructions v-else :items="live.native?.instructions" />
    </article>
  </div>
</template>

<style scoped>
.agent-message-request {
  justify-self: end;
  max-width: 90%;
  border-radius: 18px;
  background: var(--muted);
  padding: 12px 16px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 14px;
  line-height: 24px;
}
</style>
