<script setup lang="ts">
/** Bot 首页私有主对话区块。管理发送草稿、本轮模型和停止操作，消息及页游标由首页提供。 */
import type { McpSelection } from '@/services/mcp-center'
import MainBotInput from './MainBotInput.vue'
import { TargetKind, type DispatchTarget, type SkillSelection } from '@/services/skill-center'
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { Message, MessageAvatar, MessageContent } from '@/components/ui/message'
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerViewport,
  provideMessageScroller
} from '@/components/ui/message-scroller'
import ProfileSmile from '@/components/business/navigation/ProfileSmile.vue'
import { Button } from '@/components/ui/button'
import ChatReplyBody from '@/components/business/conversation/ChatReplyBody.vue'
import BotComposerFooter from '../content/BotComposerFooter.vue'
import BotReplyProgress from '../content/BotReplyProgress.vue'
import BotThinkingIndicator from '../content/BotThinkingIndicator.vue'
import BotUserMessageBubble from '../content/BotUserMessageBubble.vue'
import { formatActivity } from '../../data'
import {
  MainBotPhase,
  sendMainBot,
  controlTask,
  TaskAction,
  uploadDocument,
  type FileRef,
  type TargetChoice,
  type TaskView,
  type ConversationData,
  type Preferences,
  type MainBotStep,
  type MainBotTurn
} from '@/services/main-bot'
import type { BotEntry, BotModelChoice } from '../../types'
import { AtSign, MessageSquarePlus, Paperclip, Pause } from '@lucide/vue'
import BotIcon from '../shared/BotIcon.vue'
import { isLive } from '../../composables/useMainBot'
import MainBotAdoption from './MainBotAdoption.vue'
import MainBotPreferences from './MainBotPreferences.vue'
import MainBotModelMenu from './MainBotModelMenu.vue'
import DailyPreferences from './DailyPreferences.vue'
import DailyBubble from './DailyBubble.vue'
import { Action as DailyAction, readDaily, changeDaily } from '@/services/proactive'
import MainBotTask from './MainBotTask.vue'

/** 当前输入独有的技能引用，确认受理后清除。 */
const selectedSkill = ref<SkillSelection>()
/** 随当前请求冻结的工具范围。 */
const selectedMcp = ref<McpSelection>()
/** 仅绑定新任务，补充已有任务时不改派。 */
const recipient = ref<DispatchTarget>()

/** 显示状态和标识由页面提供。 */
const props = defineProps<{
  /** 工作台现有 Bot 和群聊目录，供输入框补全。 */ catalog: readonly BotEntry[]
  /** 主对话标题。 */ name: string
  /** 可见时才跟随滚动。 */ visible: boolean
  /** 已加载的持久消息。 */ turns: readonly MainBotTurn[]
  /** 普通 Bot 目录为空且可操作时，提供新建入口。 */ canCreateBot: boolean
  /** 读取历史失败说明。 */ error: string
  /** 可用的向前分页游标，0 表示没有旧记录。 */ before: string
  /** 会话级回复配置。 */ preferences?: Preferences
  /** 是否正在加载更早的记录。 */ paging: boolean
  /** 发送或停止后读取一次服务快照。 */ refresh: () => Promise<void>
}>()
/** 页面协调历史加载、原始 Bot 会话定位及新建普通 Bot。 */
const emit = defineEmits<{
  /** 服务端主动消息未读标记。 */ dailyUnread: [value: boolean]
  /** 已受理消息及变更。 */ merge: [data: ConversationData]
  /** 风格编辑成功。 */ configure: [value: Preferences]
  /** 打开目标 Bot 的原会话。 */ locate: [step: MainBotStep]
  /** 读取更早消息。 */ older: []
  /** 打开设置，检查默认 AI 连接。 */ settings: []
  /** 打开工作台的新建 Bot 对话框。 */ create: []
}>()
/** 尚未发出的消息正文。 */
const draft = ref('')
/** 输入草稿当前引用的任务。 */
const referenced = shallowRef<TaskView>()
/** 文件选择入口。 */
const picker = ref<HTMLInputElement>()
/** 已在本地保存的资料及显示名。 */
const attached = shallowRef<{ name: string; file: FileRef }>()
/** 准备资料期间暂缓发送。 */
const uploading = ref(false)
/** 正在进行的控制动作。 */
const pending = ref(new Set<string>())
/** 将文件选择交给本机服务，失败时保留原草稿。
 * @returns 上传成功后绑定引用，失败时显示原因。
 */
async function attach(): Promise<void> {
  const file = picker.value?.files?.[0]
  if (!file || uploading.value) return
  uploading.value = true
  actionError.value = ''
  try {
    const ref = await uploadDocument(file, lifetime.signal)
    if (!lifetime.signal.aborted) attached.value = { name: file.name, file: ref }
  } catch (failure) {
    if (!lifetime.signal.aborted)
      actionError.value = failure instanceof Error ? failure.message : '附件准备失败'
  } finally {
    if (!lifetime.signal.aborted) {
      uploading.value = false
      if (picker.value) picker.value.value = ''
    }
  }
}
/** 当前窗口的模型和思考等级覆盖项，缺省使用工作台默认值。 */
const modelChoice = shallowRef<BotModelChoice>()
/** 当前展示的已解析默认连接。尚未取得时由服务沿用原默认流程并使用模板。 */
const resolvedChoice = shallowRef<BotModelChoice>()
/** 本次客户端动作的错误。 */
const actionError = ref('')
/** 请求尚未确认受理时禁止重复点击。 */
const sending = ref(false)
/** 本窗口发起但尚未出现在服务快照中的请求 ID。 */
const unseenTurns = ref(new Set<string>())
/** 停止已请求但未确认终态的轮次。 */
const stopping = ref(new Set<string>())
/** 从本地发送到服务端规划沿用同一行，快照重连时也能恢复尚未有输出的任务。 */
const thinkingTurns = computed(() => {
  const rows = new Map<string, TaskView | undefined>()
  for (const turn of props.turns) {
    if (awaitingReply(turn)) rows.set(turn.id, turn.task)
  }
  for (const id of unseenTurns.value) rows.set(id, undefined)
  return rows
})
/** 没有正文或任务明细时，给服务确认的异常终态保留可见反馈。 */
const emptyTurnStatus: Partial<Record<MainBotPhase, string>> = {
  [MainBotPhase.Failed]: '回复失败',
  [MainBotPhase.Interrupted]: '回复已中断',
  [MainBotPhase.Unknown]: '回复状态待确认'
}
/** 复用 Bot 消息视口的阅读位置和自动跟随。 */
const { context: messageScrolling } = provideMessageScroller({
  get autoScroll() {
    return props.visible
  }
})
/** 组件卸载后取消网络读取。 */
const lifetime = new AbortController()
/** 网络受理未知时，一致的正文和模型继续使用首次请求 ID。 */
let requestIdentity: { fingerprint: string; id: string } | undefined

/** 判断主 Bot 服务快照是否包含可展示内容。
 * @param turn 服务已确认的用户轮次。
 * @returns 有主回复或任务明细时为 true。
 */
function hasOutput(turn: MainBotTurn): boolean {
  return !!(turn.reply?.trim() || turn.steps?.length)
}

/** 服务确认已受理时可能还没有任何可读内容。首条回执、步骤或人工交互出现才显示回复区。
 * @param turn 合并服务事件后的轮次。
 * @returns 仅无可见输出且仍在执行的轮次使用输入框上方的等待行。
 */
function awaitingReply(turn: MainBotTurn): boolean {
  if (!turn.task || turn.task.needsInput || turn.task.choices?.length || hasOutput(turn))
    return false
  return [
    MainBotPhase.Accepted,
    MainBotPhase.Queued,
    MainBotPhase.Planning,
    MainBotPhase.Running,
    MainBotPhase.Waiting
  ].includes(turn.phase)
}

/** 选择要补充的当前任务，清除仅适用于新派发的目标和技能。
 * @param task 本轮服务确认的任务。
 */
function amend(task: TaskView): void {
  recipient.value = undefined
  selectedSkill.value = undefined
  selectedMcp.value = undefined
  referenced.value = task
}

watch(
  () => props.turns,
  (turns) => {
    for (const turn of turns) unseenTurns.value.delete(turn.id)
  },
  { flush: 'sync' }
)

/** 上次已读的服务端序号，加载后才观察可见气泡。 */
const seenDaily = ref<bigint>()
/** 仅在当前用户实际看到比已读水位新的消息时确认。
 * @param sequence 消息十进制序号。
 * @returns 需要开始可见性观察。
 */
function observeDaily(sequence: string) {
  return seenDaily.value !== undefined && BigInt(sequence) > seenDaily.value
}
/** 当前关注的主对话消息 ID。 */
const follows = ref<string[]>([])
/** 显式引用的主动消息。 */
const selectedDaily = ref('')
/** 用户已关闭的自动引用身份。 */
const dismissedDaily = ref('')
/** 话题状态操作提示，空值不展示。 */
const dailyNotice = ref('')
/** 未完成的日程读取。 */
let dailyRead: AbortController | undefined
/** 输入时仅关联最后一条可接话气泡，显式任务优先。 */
const dailyReference = computed(() => {
  if (
    recipient.value ||
    referenced.value ||
    draft.value.trim().startsWith('@') ||
    draft.value.trim().startsWith('$')
  )
    return undefined
  const last = props.turns.at(-1)?.replies.at(-1)
  if (selectedDaily.value) return props.turns.find((t) => t.id === selectedDaily.value)?.replies[0]
  return last?.proactive && dismissedDaily.value !== last.messageId ? last : undefined
})
/** 读取最新未读标记和显式关注列表。
 * @returns 失败保留对话与原标记。
 */
async function refreshDaily() {
  dailyRead?.abort()
  const { signal } = (dailyRead = new AbortController())
  try {
    const value = await readDaily(signal)
    if (!signal.aborted) {
      seenDaily.value = BigInt(value.seen)
      follows.value = value.following
      emit('dailyUnread', value.unread)
    }
  } catch {
    if (!signal.aborted) dailyNotice.value = '每日消息状态暂时无法读取'
  }
}
/** 提交气泡操作，失败不会替用户确认已读。
 * @param action 用户动作。
 * @param id 目标身份。
 * @returns 读回日程或显示错误。
 */
async function dailyAction(action: DailyAction, id: string) {
  try {
    await changeDaily(action, lifetime.signal, id)
    if (lifetime.signal.aborted) return
    if (action !== DailyAction.Seen)
      dailyNotice.value =
        action === DailyAction.Follow
          ? '已关注，开启每日消息后将跟进。'
          : action === DailyAction.Pause
            ? '每日消息已暂停。'
            : '已结束这个话题的跟进。'
    await refreshDaily()
  } catch (e) {
    if (!lifetime.signal.aborted && action !== DailyAction.Seen)
      dailyNotice.value = e instanceof Error ? e.message : '未能更新跟进状态'
  }
}
window.addEventListener('focus', refreshDaily)
onScopeDispose(() => window.removeEventListener('focus', refreshDaily))
watch(
  () => (props.turns.at(-1)?.replies.at(-1)?.proactive ? props.turns.at(-1)?.id : ''),
  (_id, prior) => {
    if (prior !== undefined && !selectedDaily.value && draft.value.trim())
      dismissedDaily.value = _id ?? ''
    return refreshDaily()
  },
  { immediate: true }
)
onScopeDispose(() => dailyRead?.abort())
/** 快捷词只能交给用户明确选中的已有接收者。 */
const missingRecipient =
  '请在新任务中使用 @ 指定已有 Bot、Agent 会话或具体群成员，再确认本轮 MCP 工具。'
watch([recipient, draft], () => {
  if (actionError.value === missingRecipient) actionError.value = ''
})

/** 提交同一草稿一次，并在 Go 确认受理后清空。
 * @returns 消息受理并读回快照后结束；请求失败时保留草稿并展示原因。
 */
async function send(): Promise<void> {
  const text = draft.value.trim()
  if ((!text && !attached.value) || sending.value || uploading.value) return
  const addressee = recipient.value
  if (
    text.startsWith('$mcp:') &&
    (referenced.value ||
      !addressee ||
      addressee.newConversation ||
      (addressee.kind === TargetKind.Group && !addressee.memberIds?.length))
  ) {
    actionError.value = missingRecipient
    return
  }
  sending.value = true
  actionError.value = ''
  const choice = modelChoice.value ?? resolvedChoice.value
  const modelSelection = choice && {
    id: choice.connectionId ?? '',
    provider: choice.provider,
    preferences: choice.preferences
  }
  const proactiveMessageId = dailyReference.value?.messageId
  const taskId = referenced.value?.taskId
  const attachments = attached.value ? [attached.value.file] : undefined
  const target = taskId ? undefined : recipient.value
  const mcpSelection = target ? selectedMcp.value : undefined
  const skillSelection = target ? selectedSkill.value : undefined
  const fingerprint = JSON.stringify([
    proactiveMessageId,
    text,
    modelSelection,
    taskId,
    attachments,
    target,
    skillSelection,
    mcpSelection
  ])
  if (requestIdentity?.fingerprint !== fingerprint)
    requestIdentity = { fingerprint, id: crypto.randomUUID() }
  const requestId = requestIdentity.id
  if (!props.turns.some((turn) => turn.id === requestId)) unseenTurns.value.add(requestId)
  try {
    const accepted = await sendMainBot(
      {
        requestId,
        proactiveMessageId,
        target,
        skillSelection,
        mcpSelection,
        taskId,
        attachments,
        text,
        modelSelection
      },
      lifetime.signal
    )
    if (lifetime.signal.aborted) return
    selectedDaily.value = ''
    dailyNotice.value = ''
    emit('merge', accepted)
    unseenTurns.value.delete(requestId)
    if (draft.value.trim() === text) draft.value = ''
    attached.value = undefined
    recipient.value = undefined
    selectedSkill.value = undefined
    selectedMcp.value = undefined
    referenced.value = undefined
    requestIdentity = undefined
    await nextTick()
    if (props.visible) messageScrolling.scrollToEnd()
  } catch (failure) {
    if (!lifetime.signal.aborted) {
      unseenTurns.value.delete(requestId)
      actionError.value = failure instanceof Error ? failure.message : '未确认 Bot 已受理'
    }
  } finally {
    if (!lifetime.signal.aborted) sending.value = false
  }
}

/** 提交针对当前修订的操作，冲突后读回真实状态。
 * @param task 对应的任务投影。
 * @param action 本次动作。
 * @param choice 仅用于指定候选对话。
 * @returns 控制请求确认或错误已经显示。
 */
async function control(task: TaskView, action: TaskAction, choice?: TargetChoice): Promise<void> {
  if (pending.value.has(task.taskId)) return
  pending.value.add(task.taskId)
  if (action === TaskAction.Stop) stopping.value.add(task.taskId)
  actionError.value = ''
  try {
    const updated = await controlTask(task, action, lifetime.signal, choice)
    if (!lifetime.signal.aborted) emit('merge', { messages: [], tasks: [updated] })
  } catch (failure) {
    if (lifetime.signal.aborted) return
    actionError.value = failure instanceof Error ? failure.message : '操作未确认'
    await props.refresh()
  } finally {
    if (!lifetime.signal.aborted) {
      pending.value.delete(task.taskId)
      stopping.value.delete(task.taskId)
    }
  }
}

onScopeDispose(() => lifetime.abort())
</script>

<template>
  <main class="bot-main" aria-label="Bot 对话">
    <section class="bot-history">
      <header class="bot-history-toolbar flex-wrap gap-y-2 py-2">
        <h1 class="mr-auto min-w-0 truncate text-sm font-medium">{{ name }}</h1>
        <MainBotAdoption v-if="visible" @accepted="emit('merge', $event)" />
        <DailyPreferences @changed="refreshDaily" />
        <MainBotPreferences
          v-if="preferences"
          :value="preferences"
          @saved="emit('configure', $event)"
        />
        <MainBotModelMenu
          v-model="modelChoice"
          @resolved="resolvedChoice = $event"
          :preload="visible"
          :disabled="sending"
          @settings="emit('settings')"
        />
      </header>

      <MessageScroller class="h-auto flex-1">
        <MessageScrollerViewport class="bot-message-scroll" aria-label="消息正文">
          <MessageScrollerContent class="bot-reading-column bot-history-transcript gap-6">
            <div v-if="error" class="bot-notice" role="alert">
              <span>{{ error }}</span>
              <Button size="sm" variant="outline" @click="props.refresh">重试</Button>
            </div>
            <div v-else-if="!turns.length" class="flex flex-col items-center gap-3 text-center">
              <p class="text-sm text-muted-foreground">
                {{
                  canCreateBot ? '新建 Bot 后即可派发任务。' : '发送消息，或在消息里指名派发任务。'
                }}
              </p>
              <Button v-if="canCreateBot" size="sm" variant="outline" @click="emit('create')">
                新建 Bot
              </Button>
            </div>
            <Button
              v-if="before !== '0'"
              class="self-center"
              variant="outline"
              size="sm"
              :disabled="paging"
              @click="emit('older')"
            >
              {{ paging ? '正在加载…' : '更早的消息' }}
            </Button>
            <p v-if="turns[0]?.at" class="text-center text-[11px] leading-[18px] text-dim">
              {{ formatActivity(turns[0].at, true) }}
            </p>
            <template v-for="turn in turns" :key="turn.id">
              <MessageScrollerItem v-if="turn.text" as-child :message-id="turn.id + ':user'">
                <Message
                  as="article"
                  align="end"
                  class="bot-history-message bot-history-user"
                  aria-label="你"
                >
                  <MessageContent class="bot-message-content gap-0">
                    <BotUserMessageBubble :body="turn.text" />
                    <Button
                      v-if="turn.task && !turn.task.adopted"
                      variant="ghost"
                      size="sm"
                      class="self-end text-xs text-muted-foreground"
                      @click="
                        dailyAction(
                          follows.includes(turn.id) ? DailyAction.Mute : DailyAction.Follow,
                          turn.id
                        )
                      "
                      >{{ follows.includes(turn.id) ? '取消关注' : '继续关注' }}</Button
                    >
                  </MessageContent>
                </Message>
              </MessageScrollerItem>
              <MessageScrollerItem
                v-if="
                  hasOutput(turn) ||
                  emptyTurnStatus[turn.phase] ||
                  (turn.task && isLive(turn.phase) && !thinkingTurns.has(turn.id))
                "
                as-child
                :message-id="turn.id + ':assistant'"
              >
                <Message as="article" class="bot-history-message" :aria-label="name">
                  <MessageAvatar class="bot-history-avatar self-start bg-transparent">
                    <ProfileSmile :size="40" still />
                  </MessageAvatar>
                  <MessageContent class="bot-message-content gap-0">
                    <h3 class="mb-2 text-base leading-[26px] font-medium text-foreground">
                      {{ turn.replies[0]?.speaker || name }}
                    </h3>
                    <template v-for="message in turn.replies" :key="message.messageId">
                      <DailyBubble
                        v-if="message.proactive"
                        :id="message.messageId"
                        :text="message.text"
                        :at="message.at"
                        :note="message.proactive"
                        :visible="visible && observeDaily(message.sequence)"
                        @act="dailyAction"
                        @reply="
                          selectedDaily = message.messageId;
                          referenced = undefined;
                          recipient = undefined
                        "
                      />
                      <ChatReplyBody v-else :text="message.text" />
                    </template>
                    <div
                      v-if="turn.task && isLive(turn.phase)"
                      class="mt-1 flex flex-wrap items-center gap-1"
                    >
                      <span
                        v-if="
                          turn.phase === MainBotPhase.Paused || turn.phase === MainBotPhase.Pausing
                        "
                        class="text-xs text-muted-foreground"
                        role="status"
                        >{{
                          turn.phase === MainBotPhase.Paused ? '已暂停' : '等待当前步骤结束后暂停'
                        }}</span
                      >
                      <Button
                        v-for="choice in turn.task.choices"
                        :key="choice.target.ownerId"
                        type="button"
                        size="sm"
                        variant="outline"
                        class="max-w-full"
                        :disabled="pending.has(turn.task.taskId)"
                        @click="control(turn.task, TaskAction.SelectTarget, choice)"
                        ><span class="truncate">{{ choice.label }}</span></Button
                      >
                      <BotReplyProgress
                        can-stop
                        :stopping="
                          stopping.has(turn.task.taskId) || turn.phase === MainBotPhase.Stopping
                        "
                        :waiting="turn.task.needsInput || turn.phase === MainBotPhase.Paused"
                        stop-label="停止任务"
                        @stop="control(turn.task, TaskAction.Stop)"
                      />
                      <Button
                        v-if="!turn.task.adopted && turn.phase !== MainBotPhase.Stopping"
                        variant="ghost"
                        size="sm"
                        @click="amend(turn.task)"
                        >补充要求</Button
                      >
                      <Button
                        v-if="
                          turn.phase === MainBotPhase.Paused || turn.phase === MainBotPhase.Pausing
                        "
                        variant="ghost"
                        size="sm"
                        @click="control(turn.task, TaskAction.Resume)"
                        >继续任务</Button
                      >
                      <Button
                        v-else-if="
                          !turn.task.adopted &&
                          turn.phase !== MainBotPhase.Waiting &&
                          turn.phase !== MainBotPhase.Stopping
                        "
                        variant="ghost"
                        size="sm"
                        @click="control(turn.task, TaskAction.Pause)"
                        >暂停任务</Button
                      >
                    </div>
                    <Button
                      v-if="
                        turn.task &&
                        !turn.task.adopted &&
                        (turn.phase === MainBotPhase.Failed ||
                          turn.phase === MainBotPhase.Cancelled)
                      "
                      variant="outline"
                      size="sm"
                      class="mt-2 self-start"
                      @click="control(turn.task, TaskAction.Retry)"
                      >重试任务</Button
                    >
                    <p
                      v-if="!hasOutput(turn) && emptyTurnStatus[turn.phase]"
                      role="status"
                      class="text-sm text-muted-foreground"
                    >
                      {{ emptyTurnStatus[turn.phase] }}
                    </p>
                    <MainBotTask
                      v-for="step in turn.steps"
                      :key="step.id"
                      :step="step"
                      :show-instruction="step.text.trim() !== turn.text.trim()"
                      @locate="emit('locate', $event)"
                    />
                  </MessageContent>
                </Message>
              </MessageScrollerItem>
            </template>
          </MessageScrollerContent>
        </MessageScrollerViewport>
        <MessageScrollerButton />
      </MessageScroller>

      <p v-if="actionError" role="alert" class="bot-reading-column text-xs text-danger">
        {{ actionError }}
      </p>
      <div v-if="visible && thinkingTurns.size" class="bot-reading-column">
        <div v-for="[id, task] in thinkingTurns" :key="id" class="flex min-h-7 items-center gap-1">
          <BotThinkingIndicator class="mr-auto" :stopping="task && stopping.has(task.taskId)">
            <template #avatar>
              <ProfileSmile :size="16" />
            </template>
          </BotThinkingIndicator>
          <template v-if="task">
            <span
              v-if="thinkingTurns.size > 1"
              class="max-w-1/3 truncate text-xs text-muted-foreground"
              >{{ task.title }}</span
            >
            <Button
              v-if="!task.adopted"
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="补充要求"
              title="补充要求"
              :disabled="pending.has(task.taskId)"
              @click="amend(task)"
            >
              <MessageSquarePlus :size="16" />
            </Button>
            <Button
              v-if="!task.adopted && task.phase !== MainBotPhase.Waiting"
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="暂停任务"
              title="暂停任务"
              :disabled="pending.has(task.taskId)"
              @click="control(task, TaskAction.Pause)"
            >
              <Pause :size="16" />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="停止任务"
              title="停止任务"
              class="text-danger hover:bg-danger/15 hover:text-danger"
              :disabled="pending.has(task.taskId)"
              @click="control(task, TaskAction.Stop)"
            >
              <BotIcon name="action-stop" :size="16" />
            </Button>
          </template>
        </div>
      </div>
      <form
        class="bot-reading-column bot-chat-composer"
        aria-label="Bot 输入"
        @submit.prevent="send"
      >
        <p v-if="dailyNotice" role="status" class="px-2 text-xs text-muted-foreground">
          {{ dailyNotice }}
        </p>
        <Button
          v-if="dailyReference"
          variant="outline"
          size="sm"
          type="button"
          class="max-w-full"
          aria-label="移除主动消息引用"
          @click="
            dismissedDaily = dailyReference.messageId;
            selectedDaily = ''
          "
          ><span class="truncate">回复 · {{ dailyReference.text }}</span> ×</Button
        >
        <div v-if="attached || referenced" class="flex flex-wrap gap-1">
          <Button
            v-if="referenced"
            type="button"
            size="sm"
            variant="outline"
            class="max-w-full"
            @click="referenced = undefined"
            ><span class="truncate">补充 · {{ referenced.title }}</span> ×</Button
          >
          <Button
            v-if="attached"
            type="button"
            size="sm"
            variant="outline"
            class="max-w-full"
            @click="attached = undefined"
            ><span class="truncate">{{ attached.name }}</span> ×</Button
          >
        </div>
        <input
          ref="picker"
          type="file"
          class="hidden"
          aria-label="选择文本资料或图片"
          accept="text/*,.md,.json,.csv,image/png,image/jpeg,image/gif"
          @change="attach"
        />
        <MainBotInput
          v-model="draft"
          v-model:recipient="recipient"
          v-model:skill="selectedSkill"
          v-model:mcp="selectedMcp"
          :catalog="catalog"
          :active="visible"
          :disabled="sending"
          :amending="!!referenced"
          @send="send"
          @browse="picker?.click()"
        >
          <template #default="{ toggle, open }">
            <BotComposerFooter :can-send="(!!draft.trim() || !!attached) && !sending && !uploading">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                :disabled="sending || uploading"
                aria-label="添加文档"
                title="添加文档"
                @click="picker?.click()"
                ><Paperclip :size="16" />{{ uploading ? '准备中…' : '' }}</Button
              >
              <Button
                v-if="!referenced"
                type="button"
                variant="ghost"
                size="sm"
                :disabled="sending"
                aria-label="@ 选择对话"
                title="选择对话或文件"
                :aria-expanded="open"
                @mousedown.prevent
                @click="toggle"
                ><AtSign :size="16"
              /></Button>
              <Button
                v-if="turns.at(-1)?.reply?.includes('连接暂不可用')"
                type="button"
                size="sm"
                variant="ghost"
                @click="emit('settings')"
                >打开 AI 设置</Button
              >
            </BotComposerFooter>
          </template>
        </MainBotInput>
        <p class="flex justify-between gap-2 text-[11px] leading-[18px] text-dim">
          <span>Enter 发送 · Shift+Enter 换行</span>
          <span class="hidden sm:inline">草稿仅属于当前会话</span>
        </p>
      </form>
    </section>
  </main>
</template>
