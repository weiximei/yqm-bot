<script setup lang="ts">
/** 需求会话的消息与问题卡。所有进度、原话与生成结果来自持久快照。 */
import { computed } from 'vue'
import { BookOpen } from '@lucide/vue'
import ConversationFileIcon from '@/components/business/conversation/ConversationFileIcon.vue'
import {
  Attachment,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle
} from '@/components/ui/attachment'
import { Message, MessageContent } from '@/components/ui/message'
import { MessageScrollerContent, MessageScrollerItem } from '@/components/ui/message-scroller'
import { Button } from '@/components/ui/button'
import RequirementIcon from './RequirementIcon.vue'
import RequirementAnalysisProgress from './RequirementAnalysisProgress.vue'
import RequirementAssistantMessage from './RequirementAssistantMessage.vue'
import { requirementResultAction, requirementResultLabel } from './requirement-presentation'
import {
  RequirementProgress,
  RequirementPointState,
  RequirementResult,
  type RequirementMessage,
  type RequirementPoint,
  type RequirementSession
} from '@/services/requirement-chat'

/** 会话数据由页面协调，消息区只负责展示。 */
const props = defineProps<{
  /** 当前会话，空白会话的欢迎内容由输入区展示。 */ session?: RequirementSession
  /** 进行写入时阻止重复动作。 */ busy: boolean
  /** 用户暂缓的澄清，本地只收起具体问题。 */ deferred: ReadonlySet<string>
}>()
/** 用户可从一条消息直接继续有关的源文、章节或规则。 */
const emit = defineEmits<{
  /** 按原件及行号查看。 */ source: [sourceId: string, line?: number]
  /** 查看本次提交的分析详情。 */ chapters: [messageId: string]
  /** 定位原始规则并准备回答。 */ answer: [point: RequirementPoint]
  /** 暂时收起问题。 */ defer: [id: string]
  /** 确认可用的预期。 */ confirm: [point: RequirementPoint]
  /** 重试单条回答。 */ retry: [itemId: string]
  /** 从结果打开相关资产。 */ result: [point: RequirementPoint]
  /** 定位当前会话的原始确认回复。 */ confirmation: [messageId: string]
}>()
/** 已处理或进行中的用例任务。 */
const outcomes = computed(
  () => props.session?.points.filter((point) => point.result !== RequirementResult.None) ?? []
)
/** 从实际保存结果计算本轮结果可读摘要。 */
const outcomeSummary = computed(() => {
  const labels = new Map<RequirementResult, [number, string]>([
    [RequirementResult.Existing, [0, '可复用']],
    [RequirementResult.Draft, [0, '已生成草稿']],
    [RequirementResult.Incomplete, [0, '待补齐']],
    [RequirementResult.Failed, [0, '生成失败']],
    [RequirementResult.Generating, [0, '生成中']]
  ])
  for (const point of outcomes.value) {
    const entry = labels.get(point.result)
    if (entry) entry[0]++
  }
  return [...labels.values()]
    .filter(([count]) => count)
    .map(([count, label]) => `${count} 条${label}`)
    .join('，')
})
/** 最近一次问题和答案仍可展开查看。 */
const questions = computed(
  () =>
    props.session?.points.filter(
      (point) =>
        point.state === RequirementPointState.Clarify || point.replyId || point.correctionSource
    ) ?? []
)
/** 同一消息的附件与分析计数在快照更新时各计算一次。 */
const rows = computed(
  () =>
    props.session?.messages.map((message) => ({
      message,
      attachments: files(message),
      analysis: progress(message)
    })) ?? []
)

/** 最近一条资料的进度可与紧邻的测试点摘要合并，较早资料仍可单独打开章节。 */
const summaryAnalysis = computed(() => {
  const last = rows.value.at(-1)
  return props.session?.points.length && last?.analysis.total ? last : undefined
})

/**
 * 获取一条消息实际关联的文件。
 * @param message 用户提交的消息。
 * @returns 按原提交顺序排列的文件状态。
 */
function files(message: RequirementMessage) {
  return props.session?.sources.filter((item) => item.messageId === message.id) ?? []
}

/**
 * 统计一条消息提交的分段进度。
 * @param message 当前资料提交。
 * @returns 实际的已分析、失败和总数。
 */
function progress(message: RequirementMessage) {
  const sections =
    props.session?.sections.filter((item) => message.sourceIds.includes(item.sourceId)) ?? []
  return {
    ready: sections.filter((item) => item.progress === RequirementProgress.Ready).length,
    failed: sections.filter((item) => item.progress === RequirementProgress.Failed).length,
    total: sections.length
  }
}

/**
 * 返回测试点原件身份。
 * @param point 来自模型且能定位的测试点。
 * @returns 当前原件 ID。
 */
function original(point: RequirementPoint): string {
  return props.session?.sections.find((part) => part.id === point.sectionId)?.sourceId ?? ''
}

/**
 * 打开分析明确识别出的另一处冲突证据。
 * @param point 需要比对来源的规则。
 */
function openConflict(point: RequirementPoint): void {
  const conflict = props.session?.points.find((item) => item.id === point.conflictPointId)
  if (conflict) emit('source', original(conflict), conflict.line)
}
</script>

<template>
  <MessageScrollerContent class="requirement-messages">
    <template v-if="session?.messages.length">
      <MessageScrollerItem
        v-for="{ message, attachments, analysis } in rows"
        :key="message.id"
        :message-id="message.id"
        class="space-y-4"
      >
        <Message :id="`requirement-message-${message.id}`" as="article" align="end" tabindex="-1">
          <MessageContent class="requirement-user-bubble text-[13px] leading-[21px]">
            <div v-if="attachments.length" class="flex flex-wrap gap-2">
              <Attachment
                v-for="file in attachments"
                :key="file.id"
                size="sm"
                :state="file.error ? 'error' : 'done'"
                class="min-h-14 w-[248px] max-w-full items-center gap-2 rounded-lg border border-border bg-surface p-2"
              >
                <AttachmentMedia
                  class="size-9 shrink-0 rounded-md"
                  :class="file.error ? 'bg-danger-bg text-danger' : 'bg-accent text-primary'"
                >
                  <ConversationFileIcon :name="file.error ? 'alert' : 'attachment'" />
                </AttachmentMedia>
                <AttachmentContent>
                  <AttachmentTitle :title="file.name">
                    <button
                      v-if="!file.error"
                      type="button"
                      class="block max-w-full truncate text-left hover:underline focus-visible:underline"
                      @click="emit('source', file.id)"
                    >
                      {{ file.name }}
                    </button>
                    <template v-else>{{ file.name }}</template>
                  </AttachmentTitle>
                  <AttachmentDescription
                    class="whitespace-normal"
                    :class="{ 'text-danger': file.error }"
                  >
                    {{ file.error || '原文已保存' }}
                  </AttachmentDescription>
                </AttachmentContent>
              </Attachment>
            </div>
            <p v-if="message.replyTo" class="text-xs text-muted-foreground">
              回复 ·
              {{
                session.points.find((point) => point.id === message.replyTo)?.title || '规则澄清'
              }}
            </p>
            <p v-if="message.text" class="whitespace-pre-wrap">{{ message.text }}</p>
          </MessageContent>
        </Message>
        <RequirementAssistantMessage
          v-if="analysis.total && summaryAnalysis?.message.id !== message.id"
        >
          <RequirementAnalysisProgress v-bind="analysis" @chapters="emit('chapters', message.id)" />
        </RequirementAssistantMessage>
        <div
          v-if="message.replyTo && message.progress !== RequirementProgress.Ready"
          class="flex flex-wrap items-center gap-2 text-xs"
          role="status"
        >
          <span :class="message.error ? 'text-danger' : 'text-muted-foreground'">{{
            message.error || '正在核对这条回答…'
          }}</span>
          <Button
            v-if="message.error"
            size="xs"
            variant="outline"
            :disabled="busy"
            @click="emit('retry', message.id)"
            >重试回答</Button
          >
        </div>
      </MessageScrollerItem>
      <RequirementAssistantMessage v-if="session.points.length">
        <p>
          已整理 {{ session.points.length }} 条测试点，其中
          {{
            session.points.filter((point) => point.state === RequirementPointState.Clarify).length
          }}
          条需要补充规则。
        </p>
        <RequirementAnalysisProgress
          v-if="summaryAnalysis"
          v-bind="summaryAnalysis.analysis"
          @chapters="emit('chapters', summaryAnalysis.message.id)"
        />
        <div class="space-y-2">
          <article
            v-for="point in questions"
            :id="`requirement-question-${point.id}`"
            :key="point.id"
            class="requirement-question"
            tabindex="-1"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span class="requirement-tag" :data-point-state="point.state">{{
                point.state === RequirementPointState.Clarify
                  ? '待确认'
                  : point.state === RequirementPointState.Confirmed
                    ? '已确认'
                    : '请确认'
              }}</span>
              <span class="font-medium">{{ point.title }}</span>
            </div>
            <p v-if="!deferred.has(point.id)" class="mt-2 break-words">
              {{ point.state === RequirementPointState.Clarify ? point.question : point.expected }}
            </p>
            <p
              v-if="point.confirmationId || point.correctionSource"
              class="mt-1 text-xs text-muted-foreground"
            >
              {{ point.correctionSource ? '来自已关联的开发会话' : '已保留用户的确认回复' }}
            </p>
            <div class="mt-2 flex flex-wrap gap-1.5">
              <Button
                size="xs"
                variant="ghost"
                @click="emit('source', original(point), point.line)"
              >
                <BookOpen />查看原文
              </Button>
              <Button
                v-if="point.conflictPointId"
                size="xs"
                variant="outline"
                @click="openConflict(point)"
                >查看冲突原文</Button
              >
              <Button
                v-if="point.confirmationId && !point.correctionSource"
                size="xs"
                variant="ghost"
                @click="emit('confirmation', point.confirmationId)"
                >查看确认回复</Button
              >
              <Button
                v-if="point.state === RequirementPointState.Candidate"
                size="xs"
                :disabled="busy"
                @click="emit('confirm', point)"
                >确认规则</Button
              >
              <Button
                v-if="point.state !== RequirementPointState.Confirmed"
                size="xs"
                variant="secondary"
                @click="emit('answer', point)"
              >
                {{ point.state === RequirementPointState.Candidate ? '纠正' : '回答' }}
              </Button>
              <Button
                v-if="point.state !== RequirementPointState.Confirmed && !deferred.has(point.id)"
                size="xs"
                variant="ghost"
                @click="emit('defer', point.id)"
                >稍后回答</Button
              >
            </div>
          </article>
        </div>
      </RequirementAssistantMessage>
      <RequirementAssistantMessage v-if="outcomes.length">
        <p role="status">用例生成结果 · {{ outcomeSummary }}</p>
        <ul class="requirement-question divide-y divide-border">
          <li
            v-for="point in outcomes"
            :key="point.id"
            class="flex flex-wrap items-center gap-2 py-1.5 first:pt-0 last:pb-0"
          >
            <RequirementIcon name="file" />
            <span class="min-w-0 flex-1 break-words">{{ point.title }}</span>
            <span class="requirement-tag" :data-result="point.result">{{
              requirementResultLabel[point.result]
            }}</span>
            <Button v-if="point.assetId" size="xs" variant="ghost" @click="emit('result', point)">{{
              requirementResultAction(point)
            }}</Button>
          </li>
        </ul>
        <p
          v-if="questions.some((point) => point.state === RequirementPointState.Clarify)"
          class="mt-2 text-xs text-muted-foreground"
        >
          待确认项可以稍后处理。草稿可以先编辑，试跑时选择测试环境。
        </p>
      </RequirementAssistantMessage>
    </template>
  </MessageScrollerContent>
</template>
