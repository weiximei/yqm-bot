<script setup lang="ts">
/** Bot 私有对话区，协调 Go 的历史、发送和流式展示。隐藏时保留在途工作，卸载才释放连接。 */
import { InsightSession } from '@/services/insights'
import ProjectInbox from '@/components/business/memory/ProjectInbox.vue'
import { useTurnCounts } from '@/components/business/memory/useInsights'
import TurnMemory from '@/components/business/memory/TurnMemory.vue'
import McpRecords from '@/components/business/conversation/McpRecords.vue'
import type { McpSelection } from '@/services/mcp-center'
import McpPicker from '@/components/business/conversation/McpPicker.vue'
import GroupSkillPicker from './GroupSkillPicker.vue'
import SkillPicker from '@/components/business/conversation/SkillPicker.vue'
import type { SkillSelection } from '@/services/skill-center'
import NativeInstructions from '@/components/business/conversation/NativeInstructions.vue'
import { followFeedback } from '@/services/native-feedback'
import { ArrowLeft } from '@lucide/vue'
import {
  computed,
  inject,
  nextTick,
  onBeforeUnmount,
  onMounted,
  onScopeDispose,
  ref,
  shallowRef,
  useTemplateRef,
  watch
} from 'vue'
import { Button } from '@/components/ui/button'
import { Message, MessageAvatar, MessageContent } from '@/components/ui/message'
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerViewport,
  provideMessageScroller,
  type MessageScrollerReadingPosition
} from '@/components/ui/message-scroller'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import {
  acceptBotResult,
  createBotConversation,
  listBotConversations,
  listBotHistoryMessages,
  prepareBotFollowup,
  selectBotConversation
} from '@/services/bots'
import type { HistoryLocation } from '@/services/conversation-history'
import {
  readConversationSettings,
  saveConversationSettings,
  type ConversationSettings,
  type ConversationSettingsView
} from '@/services/conversation-settings'
import NativeConversationControls from '@/components/business/conversation/NativeConversationControls.vue'
import { useCLICommandsStore } from '@/stores/cli-commands'
import {
  applyNativeEvent,
  NativeChannel,
  NativeEventKind,
  NativeQuestionPurpose,
  isNativeAuthorization,
  type NativeCardState
} from '@/services/native-conversation'
import {
  ChatAudience,
  ChatEventKind,
  LiveTurnScope,
  readLiveTurns,
  reconnectTurn,
  sendChat,
  stopChatReply,
  stopGroupTurn,
  type ChatInput,
  type ChatEvent,
  type ChatReply
} from '@/services/chat'
import { GroupPhase, GroupStepState, type GroupDispatch } from '@/services/group-dispatch'
import { isImageFile, type BotImage } from '@/services/bot-images'
import {
  BotActivityState,
  BotHistoryRole,
  BotKind,
  BotResultState,
  BotTurnState,
  type BotAvatarKind,
  type BotEntry,
  type BotHistoryConversation,
  type BotHistoryMessage,
  type BotModelChoice,
  type BotMemberActivity,
  type BotMessageSource,
  type BotMessageQuote,
  type BotHistoryPage
} from '../../types'
import BotAvatar from '../shared/BotAvatar.vue'
import BotIcon from '../shared/BotIcon.vue'
import BotModelMenu from '../header/BotModelMenu.vue'
import BotGroupMembers from '../header/BotGroupMembers.vue'
import BotConversationSettings from '../overlays/BotConversationSettings.vue'
import { aiProviderLabels, botProviderIcon, formatActivity } from '../../data'
import ConversationTestingPanel from '@/components/business/testing/ConversationTestingPanel.vue'
import ConversationRunCard from '@/components/business/testing/ConversationRunCard.vue'
import { useConversationRuns } from '@/components/business/testing/useConversationRuns'
import {
  TestSource,
  type TestDevelopmentTask,
  type TestRequirement
} from '@/services/testing-types'
import {
  verifyWorkspaceFiles,
  workspaceAttachment,
  WorkspaceFileOwner,
  type WorkspaceFileScope
} from '@/services/workspace-files'
import BotComposer from './BotComposer.vue'
import CreateWorktreeDialog from '@/components/business/workspace/CreateWorktreeDialog.vue'
import { ReviewRecipientKind, type ReviewReceipt } from '@/services/worktree-comments'
import { worktreeReceiptNavigation } from '@/components/business/workspace/reviewReceiptNavigation'
import WorktreeCommentHistory from '@/components/business/workspace/WorktreeCommentHistory.vue'
import TaskWorktreeCard from '@/components/business/workspace/TaskWorktreeCard.vue'
import { listWorkspaces, type Workspace } from '@/services/workbench-settings'
import {
  readWorkspaceConflict,
  TaskLaunch,
  worktreeSourceFor,
  type WorkspaceConflict
} from '@/services/task-worktrees'
import ReplyExecutionTimeline from '@/components/business/conversation/ReplyExecutionTimeline.vue'
import CliExecutionPlan from '@/components/business/conversation/CliExecutionPlan.vue'
import CliSessionNotices from '@/components/business/conversation/CliSessionNotices.vue'
import BotGroupDispatch from './BotGroupDispatch.vue'
import BotGroupRelay from './BotGroupRelay.vue'
import BotMessageImages from './BotMessageImages.vue'
import BotMessageSourceBar from './BotMessageSource.vue'
import BotUserMessageBubble from './BotUserMessageBubble.vue'
import BotReplyProgress from './BotReplyProgress.vue'
import BotThinkingIndicator from './BotThinkingIndicator.vue'
import BotRecoveryCard from './BotRecoveryCard.vue'
import BotResultCard from './BotResultCard.vue'
import BotPermissionCard from './BotPermissionCard.vue'
import ConnectionPermissionMenu from '@/components/business/conversation/ConnectionPermissionMenu.vue'
import type { BoundPermission, PermissionChoice, PermissionTarget } from '@/services/ai-permissions'
import { botWindowKey, useBotWindow, type BotWindowDraft } from '../../composables/useBotWindow'
import { ImageDraftState, useBotImageDrafts } from '../../composables/useBotImageDrafts'

/** 页面按稳定 ID 为选中或仍有工作的 Bot 保留实例。 */
const props = defineProps<{
  /** 当前会话归属，独立助手回复随此配置更新头像。 */ bot: BotEntry
  /** 群聊当前成员和头像配置；接收者归属由 Go 校验。 */ members: readonly BotEntry[]
  /** 首页正在切换或更新 Bot，不把草稿写入前一个 Bot。 */ switching: boolean
  /** 只在前台展示操控区、跟随滚动并更新焦点。 */ visible: boolean
  /** Go 已保存的历史定位，首页同时协调 Bot 选择。 */ historyLocation?: HistoryLocation
  /** 共享浮层打开时收起当前设置。 */ overlayOpen: boolean
}>()
/** 已受理新消息时通知首页更新 Bot 列表状态。 */
const emit = defineEmits<{
  /** 打开关联开发任务。 */ testingTask: [value: TestDevelopmentTask]
  /** 打开测试项目接入。 */ testingProjects: []
  /** 打开全局测试设置。 */ testingSettings: []
  /** Go 已受理或读取到结算结果，无载荷。 */ changed: []
  /** 请页面打开当前助手的配置。 */ configure: [botId: string]
  /** 请应用打开公共 AI 设置。 */ openSettings: []
}>()
/** 与 Bot 首页共用的草稿、访问记录和后台活动。 */
const windowState = inject(botWindowKey) ?? useBotWindow()
/** 当前 Bot 的可切换历史会话。 */
const conversations = shallowRef<BotHistoryConversation[]>([])
/** 当前打开的会话 ID，空串代表尚无已保存会话。 */
const thread = ref('')
/** Go 登记的项目和独立工作区，供复用、审查和创建。 */ const taskWorkspaces = ref<Workspace[]>([])
/** 输入框附加的独立工作区创建弹窗。 */ const taskFormOpen = ref(false)
/** 当前表单用于选择已有任务时为真。 */ const existingTaskForm = ref(false)
/** 占用拒绝的本次发送，确认前不改动草稿或消息。 */
const taskIsolation = shallowRef<{
  /** Go 返回的实际目录和可选登记身份。 */ conflict: WorkspaceConflict
  /** 本次请求的冻结快照。 */ input: ChatInput
  /** 排队消息的独立附件及引用快照。 */ queued?: PendingGroupTurn
}>()
/** 占用确认后只从对应已登记项目创建。 */
const isolationProject = computed(() =>
  taskIsolation.value ? worktreeSourceFor(taskWorkspaces.value, taskIsolation.value.conflict) : ''
)
watch(taskFormOpen, (open) => {
  if (!open) taskIsolation.value = undefined
})
/** 创建完成后发送失败时仍保留新任务的身份和草稿。 */ const pendingWorktree = ref<Workspace>()
/** 首个对话已核对归属后开始预读权限，后续分页不重复探测。 */
const permissionReady = ref(false)
/** 当前窗口保留的会话模型覆盖项，不写入共享设置。 */
const modelChoice = shallowRef<BotModelChoice>()
/** 当前对话实际使用的连接，群聊以成员各自的配置为准。 */
const permissionTargets = computed<PermissionTarget[]>(() => {
  if (props.bot.kind === BotKind.Group) {
    return props.members.map(({ id, name, provider, connectionId }) => ({
      id,
      name,
      provider,
      connectionId
    }))
  }
  const { id, name, provider, connectionId } = props.bot
  const override = modelChoice.value
  return [
    {
      id,
      name,
      provider: override?.provider ?? provider,
      connectionId: override ? override.connectionId : connectionId,
      model: override?.preferences.model
    }
  ]
})
/** 协商的选项只用于对应会话和连接，切换同名配置时不复用旧的选择。 */
const permissionSelections = computed(() => {
  const stored = windowState.permissions.get(props.bot.id + ':' + thread.value)
  return Object.fromEntries(
    permissionTargets.value.flatMap((target) => {
      const selection = stored?.[target.id]
      return selection &&
        selection.provider === target.provider &&
        selection.connectionId === target.connectionId &&
        selection.model === target.model
        ? [[target.id, selection] as const]
        : []
    })
  )
})

/** 保存这次选择的权限值，切回工具默认时清除覆盖。
 * @param target 正在设置的 Bot 或群聊成员连接。
 * @param selection 已探测的值，省略表示采用工具自己的规则。
 */
function selectPermission(target: PermissionTarget, selection?: PermissionChoice): void {
  const address = props.bot.id + ':' + thread.value
  const next = { ...windowState.permissions.get(address) }
  if (selection) next[target.id] = { ...target, ...selection }
  else delete next[target.id]
  if (Object.keys(next).length) windowState.permissions.set(address, next)
  else windowState.permissions.delete(address)
}

/** 在请求中携带本轮成员的连接与权限选项，省略展示标签。
 * @returns 各位成员的原生权限值，未选择时为空。
 */
function permissionsForTurn(): Record<string, BoundPermission> | undefined {
  const selections = Object.entries(permissionSelections.value)
  if (!selections.length) return undefined
  return Object.fromEntries(
    selections.map(([id, { provider, connectionId, optionId, value }]) => [
      id,
      { provider, connectionId, optionId, value }
    ])
  )
}
watch(
  modelChoice,
  (choice) => {
    const address = props.bot.id + ':' + thread.value
    if (choice) windowState.models.set(address, choice)
    else windowState.models.delete(address)
  },
  { flush: 'sync' }
)
/** 当前是否显示这个会话的设置侧栏。 */
const settingsOpen = ref(false)
/** 当前 Bot 的需求与测试侧栏可见性。 */
const testingOpen = ref(false)
/** 侧栏正在读取或保存时分别展示加载反馈。 */
const settingsLoading = ref(false)
/** 保存期间避免发送、新建或切换到其他会话。 */
const settingsSaving = ref(false)
/** 初次读取到的设置作为本次编辑版本。 */
const settingsView = shallowRef<ConversationSettingsView>()
/** 会话设置读写出错时保留当前表单和提示。 */
const settingsError = ref('')
/** 关闭或切换侧栏后取消仍在等待的读取。 */
let settingsRead: AbortController | undefined
/** 关闭后将键盘焦点还给打开侧栏的按钮。 */
const settingsAnchor = useTemplateRef('settingsAnchor')
/** 每次只保留一页正文；其他页可以用游标重新读取。 */
const page = shallowRef<BotHistoryPage>({ messages: [], before: 0 })
/** 当前对话的独立任务身份，翻阅旧页时仍以会话保存值为准。 */ const currentTask = computed(
  () => page.value.worktreeId || undefined
)
/** 单聊每个任务、群聊每个任务和回复成员在当前页各保留最新一张审查卡。 */
const worktreeCards = computed(() => {
  const cards = new Map<string, string>()
  for (const message of page.value.messages) {
    if (message.role === BotHistoryRole.Assistant && message.worktreeId)
      cards.set(worktreeCardKey(message), message.id)
  }
  return cards
})
/** 区分群里同一任务的不同原回复成员。
 * @param message 与独立任务相关的回复。
 * @returns 独立任务与可选群成员的稳定去重键。
 */
function worktreeCardKey(message: BotHistoryMessage): string {
  return (
    (message.worktreeId ?? '') +
    ':' +
    (props.bot.kind === BotKind.Group ? (message.speakerId ?? message.id) : '')
  )
}

/** 工作台显示的本轮目录，后端以已保存历史为准。 */ const currentTaskName = computed(
  () => pendingWorktree.value?.name || taskWorkspace(currentTask.value)?.name
)
/** 游标堆栈，0 表示最新一页。 */
const cursors = ref([0])
/** 只在前台的最新页跟随实时回复。历史页和来源跳转由 Bot 的游标控制。 */
const { context: messageScrolling } = provideMessageScroller({
  get autoScroll() {
    return props.visible && cursors.value.at(-1) === 0
  }
})
/** 等待新一页 DOM 提交后应用的视口位置。 */
let pendingReadingPosition: MessageScrollerReadingPosition | undefined
/** 隐藏前的阅读位置，后台更新期间避免从零尺寸的视口取坐标。 */
let hiddenReadingPosition: MessageScrollerReadingPosition | undefined
/** 加载期间暂时禁止再次切换；失败后保留最后成功的历史。 */
const pending = ref(false)
/** 新建请求和随后的读取期间暂时锁定会话切换与发送。 */
const creating = ref(false)
/** 新建失败提示独立于历史读取，已有会话可继续使用。 */
const createError = ref('')
/** 正在从原回复读取后续草稿，此时按钮禁止重复请求。 */
const preparingFollowup = ref(false)
/** 保留现有草稿或无法读取恢复信息时的本地提示。 */
const followupNotice = ref('')
/** 未确认的新建动作 ID，重试时用原 ID 读回可能已写入的空会话。 */
let createRequestId = ''
/** 可见的失败原因，无错误为空串。 */
const error = ref('')
/** 对话区卸载时取消目录和消息请求。切换 Bot 时继续使用原连接。 */
const lifetime = new AbortController()

/** 用会话保存的任务身份查找共同的项目登记。
 * @param id 当前消息的独立工作区身份。
 * @returns 目录仍登记时返回相应记录。
 */
function taskWorkspace(id?: string): Workspace | undefined {
  return taskWorkspaces.value.find((item) => item.id === id && item.worktree)
}

/** 检查已登记项目后打开独立执行表单，输入仍由会话持有。
 * @param existing 为真时选择已有任务，默认创建。
 * @returns 项目读取与弹窗打开结束。
 */
async function openTaskWorktree(existing = false): Promise<void> {
  if (!draft.value.trim() && !attachments.value.length) {
    sendError.value = '请先填写要在独立工作区执行的任务'
    return
  }
  try {
    const list = await listWorkspaces(lifetime.signal)
    if (lifetime.signal.aborted) return
    taskWorkspaces.value = list
    taskIsolation.value = undefined
    existingTaskForm.value = existing
    taskFormOpen.value = true
  } catch (failure) {
    if (!lifetime.signal.aborted)
      sendError.value = failure instanceof Error ? failure.message : '无法读取本机项目'
  }
}

/** 将新建工作区绑定到本次发送。发送失败时可保留任务 ID 重试。
 * @param item Go 已登记的任务工作区。
 * @returns 草稿交由当前会话发送完成。
 */
async function sendInTaskWorktree(item: Workspace): Promise<void> {
  taskWorkspaces.value = [...taskWorkspaces.value.filter((entry) => entry.id !== item.id), item]
  const requested = taskIsolation.value
  if (requested && !requested.queued && attachments.value.some(workspaceAttachment)) {
    taskIsolation.value = undefined
    pendingWorktree.value = item
    await submitChat()
    return
  }
  if (requested) {
    taskIsolation.value = undefined
    const input = { ...requested.input, worktreeId: item.id, id: crypto.randomUUID() }
    if (requested.queued) {
      await sendGroupTurn({ ...requested.queued, input }, requested.queued.input.id)
    } else {
      pendingWorktree.value = item
      unconfirmed = input
      await runChat(input)
    }
    return
  }
  pendingWorktree.value = item
  await submitChat()
}

/** 载入来源项目并让用户决定是否通过新工作区继续本次消息。
 * @param conflict Go 返回的占用目录。
 * @param input 未开始执行的原请求。
 * @param queued 已确认排队时保存的输入与附件。
 * @returns 来源登记读取及确认表单显示结束。
 */
async function askTaskIsolation(
  conflict: WorkspaceConflict,
  input: ChatInput,
  queued?: PendingGroupTurn
): Promise<void> {
  if (!props.visible || taskFormOpen.value || thread.value !== input.conversationId) return
  try {
    const projects = await listWorkspaces(lifetime.signal)
    if (lifetime.signal.aborted || thread.value !== input.conversationId || taskFormOpen.value)
      return
    taskWorkspaces.value = projects
    existingTaskForm.value = false
    taskIsolation.value = { conflict, input, queued }
    taskFormOpen.value = true
  } catch (failure) {
    if (!lifetime.signal.aborted)
      sendError.value = failure instanceof Error ? failure.message : '无法读取本机项目'
  }
}

watch(currentTask, async (id, _old, onCleanup) => {
  if (!id || taskWorkspace(id)) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const items = await listWorkspaces(controller.signal)
    if (!controller.signal.aborted) taskWorkspaces.value = items
  } catch (failure) {
    if (!controller.signal.aborted)
      sendError.value = failure instanceof Error ? failure.message : '无法读取任务工作区'
  }
})
/** 短暂高亮的原消息 ID，空串表示没有定位提示。 */
const highlightedMessage = ref('')
/** 正在按来源序号读历史页，阻止并发切换。 */
const locatingSource = ref(false)
/** 原消息已不可用或读取失败，保留原来的回复页。 */
const sourceNotice = ref('')
/** 定位后的高亮计时器，切换会话或卸载时释放。 */
let highlightTimeout: ReturnType<typeof setTimeout> | undefined
/** 在新会话就绪后将焦点交给输入区。 */
const composer = useTemplateRef('composer')
/** 保存最近失败的查询，重试同一次会话或分页动作。 */
let failedRead: (() => Promise<void>) | undefined
/** 尚未提交的正文。 */
const draft = ref('')
/** 同会话内显式引用，只有保存新消息后才消费。 */
const draftQuote = shallowRef<BotMessageQuote>()
/** 引用 Bot 时暂存的群成员建议，不包含在发送的接收者里。 */
const suggestedMemberId = ref('')
/** 只显示仍在群内且尚未显式选中的建议成员。 */
const suggestedMember = computed(() =>
  audience.value || memberIds.value.includes(suggestedMemberId.value)
    ? undefined
    : props.members.find((member) => member.id === suggestedMemberId.value)
)
/** 用户明确选择的 UTF-8 文本文件，发送失败时保留。 */
const attachments = shallowRef<File[]>([])
/** 用户是否要求本轮生成待确认结果。 */
const resultRequested = ref(false)
/** 读取附件时禁止同时换会话、编辑草稿或重复发送。 */
const preparingInput = ref(false)
/** 正在等待 Go 确认接受的回复 ID，空串表示无请求。 */
const acceptingResult = ref('')
/** 当前草稿指定的成员 ID，按选择顺序保存。 */
const memberIds = ref<string[]>([])
/** 当前草稿是否选择由 Go 确认全员，未选择时为 undefined。 */
const audience = ref<ChatAudience>()
/** 当前窗口仍有等待确认或执行中的请求。 */
const sending = computed(() => chatChannels.value.size > 0)
/** 群消息在服务确认前的窗口快照，排队和重试沿用同一发送身份。 */
interface PendingGroupTurn {
  /** 用户确认的发送内容及幂等身份。 */ input: ChatInput
  /** 用户选择的公开引用摘要。 */ quote?: BotMessageQuote
  /** 等待受理期间保留这些已上传原图。 */ files: File[]
  /** 受理后可直接展示的图片摘要。 */ images: BotImage[]
  /** 浏览器接纳此次发送的时间，Unix 毫秒。 */ submittedAt: number
  /** 首次发送未确认时等待用户手动重试。 */ needsRetry?: boolean
}
/** 一个群对话最多在本窗口暂存六条后续消息。 */
const pendingGroupLimit = 6
/** 尚未提交到 Go 的本窗口群消息队列。 */
const pendingGroupTurns = shallowRef<PendingGroupTurn[]>([])
/** 重分配复用对话里的原消息，队列只显示对应的操作状态。 */
const queuedReassignments = computed(() =>
  pendingGroupTurns.value.filter(({ input }) => input.groupSourceId)
)
/** 当前请求持有的群消息快照，结算后释放预传图片。 */
const sendingGroupTurns = shallowRef<ReadonlyMap<string, PendingGroupTurn>>(new Map())
/** 图片生命周期覆盖当前草稿、已经排队和正在确认提交的草稿。 */
const keptImageFiles = computed(() => [
  ...new Set([
    ...attachments.value,
    ...pendingGroupTurns.value.flatMap((item) => item.files),
    ...[...sendingGroupTurns.value.values()].flatMap((item) => item.files)
  ])
])
/** 由当前会话管理图片预上传，干净离开时释放暂存。 */
const imageDrafts = useBotImageDrafts(props.bot.id, keptImageFiles)
/** 用户选择重新分配的原消息，正文只由 Go 读回。 */
const groupSource = shallowRef<BotMessageQuote>()
/** 匹配不明确时要求明确选择成员。 */
const requiresGroupMember = ref(false)
/** 已请求停止整轮，原流负责终态确认。 */
const stoppingGroup = ref(false)
/** 按请求管理各轮停止控制的生命周期。 */
const chatChannels = shallowRef<ReadonlyMap<string, AbortController>>(new Map())
/** 已提交且尚无可展示回复的轮次，按请求身份保留选定的群成员。 */
const awaitingOutput = shallowRef<ReadonlyMap<string, ChatInput>>(new Map())
/** 已请求停止的回复，在原流确认终态前显示正在停止。 */
const stopping = shallowRef<ReadonlySet<string>>(new Set())
/** 控制请求的失败只属于当时的回复，流确认终态后不再显示。 */
const stopFailure = shallowRef<{
  /** 本次尝试停止的回复 ID。 */ id: string
  /** 控制接口或网络返回的提示。 */ message: string
}>()
/** 本次发送的可见失败反馈。 */
const sendError = ref('')
/** 记录未确认是否提交的请求，显式重试同一份输入时沿用其 UUID。 */
let unconfirmed: ChatInput | undefined
/** 尚未重新从 SQLite 读回的单个已受理轮次。 */
interface LiveTurn {
  /** 当前轮次的受理说明，正文出现后收起。 */ acknowledgement?: string
  /** 本次发送的稳定身份。 */ id: string
  /** 重新分配复用的原消息身份。 */ sourceId?: string
  /** 此轮重新处理的首次回复身份，普通接力省略。 */ retryOf?: string
  /** 历史定位用的原消息序号。 */ sourceSequence?: number
  /** Go 确认的会话，用于绑定等待消息。 */ conversationId: string
  /** SQLite 中首条新记录的正序位置。 */ firstSequence?: number
  /** 已确认保存的用户正文。 */ input: string
  /** 本轮成功保存的原消息附图。 */ images: BotImage[]
  /** 原流受理前已由 Go 核验的主动引用，普通消息没有。 */ quote?: BotMessageQuote
  /** 浏览器收到受理回执的 Unix 毫秒。 */ startedAt: number
  /** Go 确认的成员位置及独立正文。 */ replies: LiveReply[]
  /** 自动群聊的可见负责人记录。 */ dispatch?: GroupDispatch
  /** 首次显示分工、回复详情或终态后保持为 true，用于呈现消息区。 */ hasOutput: boolean
}
/** 以请求身份分开维护各条流，成员与原消息始终属于各自轮次。 */
const streams = shallowRef<ReadonlyMap<string, LiveTurn>>(new Map())
/** 多条连接同时确认时将历史刷新保持为单通道，避免较旧响应覆盖终态。 */
let settlingHistory = Promise.resolve()
/** 当前页面正在显示的独立回复。 */
interface LiveReply extends ChatReply {
  /** 迄今收到的正文。 */ text: string
  /** 当前回复阶段或已落库的终态。 */ state: BotTurnState
  /** 已接收的原生交互状态。 */ native?: NativeCardState
  /** 开始生成时的 Unix 毫秒。 */ startedAt?: number
  /** 浏览器收到终态前的临时耗时，随后读回 Go 保存的耗时。 */ elapsedMs?: number
}
/** 将在途回复切到已收到的终态，为历史到达前的界面记录暂时耗时。
 * @param reply 本次实际收到的成员回复。
 * @param state Go 确认的状态。
 * @returns 保留现有正文和动作的终态快照。
 */
function settleLiveReply(reply: LiveReply, state: BotTurnState): LiveReply {
  return {
    ...reply,
    state,
    elapsedMs: reply.startedAt === undefined ? undefined : Math.max(0, Date.now() - reply.startedAt)
  }
}
/** 当前历史页的时间基准，导入时无时间的记录省略日期行。 */
const transcriptTime = computed(
  () =>
    page.value.messages.find((message) => message.sentAt)?.sentAt ??
    liveTurns.value[0]?.startedAt ??
    localGroupTurns.value[0]?.local.submittedAt
)
/** 当前对话尚未归档的流，用 SQLite 公布的消息顺序排列。 */
const liveTurns = computed(() =>
  [...streams.value.values()].filter(
    (turn) => !thread.value || turn.conversationId === thread.value
  )
)
/** 首轮受理后即可定位该会话，历史读回前使用流返回的 ID。 */
const currentThread = computed(() => thread.value || liveTurns.value[0]?.conversationId || '')
/** 单聊每页一次核验。流式回合落库后再更新，群聊和独立工作树不查询。 */
const memoryCounts = useTurnCounts(
  InsightSession.BotSession,
  () =>
    props.visible && props.bot.kind !== BotKind.Group && !sending.value ? currentThread.value : '',
  () =>
    page.value.messages
      .filter((v) => v.role === BotHistoryRole.User && !v.worktreeId)
      .map((v) => v.id.replace(/:user$/, ''))
)
/** 每个提交轮次最多显示一行，指定成员用其头像，其余群消息使用群头像组合。 */
const thinkingTurns = computed(() =>
  [...awaitingOutput.value].flatMap(([id, input]) => {
    const turn = streams.value.get(id)
    const conversationId = turn?.conversationId || input.conversationId
    if (conversationId && currentThread.value && conversationId !== currentThread.value) return []
    const replies = turn?.replies ?? []
    const speaker = replies.length === 1 ? replies[0]?.speaker : undefined
    const memberId = speaker?.id || (input.memberIds?.length === 1 ? input.memberIds[0] : undefined)
    const kind = speakerAvatar(memberId, speaker?.avatar ?? '')
    return [
      {
        id,
        kind,
        group:
          props.bot.kind === BotKind.Group && !kind
            ? props.members.map((member) => member.avatar)
            : [],
        acknowledgement: turn?.acknowledgement,
        // 单聊缺少真实回执时保留头像与思考动画，群聊另外区分负责人和消息发送状态。
        statusText:
          props.bot.kind !== BotKind.Group
            ? undefined
            : turn
              ? '已收到，正在准备回复…'
              : input.audience === ChatAudience.Auto
                ? '正在等待群负责人回复…'
                : '正在发送…',
        stopping: !!turn?.dispatch && stoppingGroup.value
      }
    ]
  })
)
/** 当前输入独有的技能引用，确认受理后清除。 */
const selectedSkill = ref<SkillSelection>()
/** 随当前请求冻结的工具范围。 */
const selectedMcp = ref<McpSelection>()
/** 将当前接收者的工具目录交给同一会话的斜杠菜单。 */
const mcpPicker = useTemplateRef('mcpPicker')
/** 群聊实际受众，自动分工不分发显式技能。 */
const skillRecipients = computed(() =>
  props.members.filter((m) => audience.value === ChatAudience.All || memberIds.value.includes(m.id))
)
watch(
  () => skillRecipients.value.map((x) => x.id).join(','),
  () => {
    selectedSkill.value = undefined
  }
)
/** 当前可见 Bot 对话按原用户消息索引的测试提案与读取状态。 */
const {
  runs: testingRuns,
  stale: staleTestingRuns,
  updated: testingUpdated
} = useConversationRuns(
  TestSource.Bot,
  () => currentThread.value,
  () => props.visible
)
/** Bot 文件检索使用历史会话身份，显式切换任务时携带最新任务登记。 */
const chatFileScope = computed<WorkspaceFileScope>(() => ({
  owner: WorkspaceFileOwner.Bot,
  id: props.bot.id,
  conversationId: currentThread.value,
  worktreeId: pendingWorktree.value?.id
}))
/** 新轮次确认的 CLI 命令也供工作台其他会话使用。 */
const sharedCLICommands = useCLICommandsStore()
/** 群聊仅在唯一成员被选中时展示该成员的命令。 */
const commandTarget = computed(() => {
  const responder =
    props.bot.kind === BotKind.Group
      ? audience.value !== ChatAudience.All && memberIds.value.length === 1
        ? memberIds.value[0]
        : undefined
      : props.bot.id
  return permissionTargets.value.find((target) => target.id === responder)
})
/** 当前回复者及所选连接的命令，未收到快照时由输入框使用品牌目录。 */
const visibleCommands = computed(() =>
  commandTarget.value
    ? windowState.commandSnapshots.get(cliCommandKey(currentThread.value, commandTarget.value))
    : undefined
)

/** 将命令目录限定到本次对话、回复者、连接和选中模型。
 * @param conversation 已确认的 Bot 会话。
 * @param target 发送时的回复者连接快照。
 * @returns 当前窗口中的稳定目录键。
 */
function cliCommandKey(conversation: string, target: PermissionTarget): string {
  return JSON.stringify([
    conversation,
    target.id,
    target.provider,
    target.connectionId,
    target.model
  ])
}
/** 正在运行的负责人轮次，同一群的自动调度轮次依次受理。 */
const liveGroup = computed(() =>
  liveTurns.value.find((turn) => turn.dispatch && chatChannels.value.has(turn.id))
)
/** 发送中与排队的本地气泡。Go 受理或历史读回后复用同一消息 ID。 */
const localGroupTurns = computed(() => {
  const saved = new Set(page.value.messages.map((message) => message.id))
  return [
    ...[...sendingGroupTurns.value.values()].map((local) => ({ local, queued: false })),
    ...pendingGroupTurns.value.map((local) => ({ local, queued: true }))
  ]
    .filter(
      ({ local: { input } }) =>
        !input.groupSourceId &&
        (!input.conversationId || input.conversationId === currentThread.value) &&
        !streams.value.has(input.id) &&
        !saved.has(input.id + ':user')
    )
    .sort((left, right) => left.local.submittedAt - right.local.submittedAt)
})
/** 历史、实时回复与尚未受理的群消息共用一条消息列表。 */
const transcript = computed(() => {
  const owned = new Set(
    liveTurns.value.flatMap((turn) => [
      ...turn.replies.map((reply) => reply.id),
      ...(turn.sourceId ? [] : [turn.id + ':user'])
    ])
  )
  return [
    ...page.value.messages
      .filter((message) => !owned.has(message.id))
      .map((message) => ({
        key: message.id,
        sequence: message.sequence,
        message,
        live: undefined,
        local: undefined,
        queued: false
      })),
    ...liveTurns.value.map((live) => ({
      key: live.id,
      sequence: live.firstSequence ?? Number.MAX_SAFE_INTEGER,
      message: undefined,
      live,
      local: undefined,
      queued: false
    })),
    ...localGroupTurns.value.map(({ local, queued }) => ({
      key: local.input.id,
      sequence: Number.MAX_SAFE_INTEGER,
      message: undefined,
      live: undefined,
      local,
      queued
    }))
  ].sort((left, right) => left.sequence - right.sequence)
})

/** 由本轮原始消息构造引用，未收到旧服务的序号时仍可在当前页定位。
 * @param turn Go 已受理的当前任务。
 * @returns 此轮所有回复共用的来源。
 */
function sourceFor(turn: LiveTurn): BotMessageSource {
  return {
    id: turn.sourceId ?? turn.id + ':user',
    summary: Array.from(turn.input).slice(0, 240).join(''),
    sequence: turn.sourceSequence ?? turn.firstSequence ?? 0
  }
}
/** 当前请求是否正在等待用户处理工具或网页授权。 */
const waitingPermission = computed(() =>
  liveTurns.value.some((turn) =>
    turn.replies.some((reply) => isNativeAuthorization(reply.native?.question?.purpose))
  )
)
/** 当前页最后一份结果是否等待用户确认。 */
const resultReady = computed(
  () => !sending.value && page.value.messages.at(-1)?.result === BotResultState.Ready
)
/** 只在对应回复仍可停止时提示控制失败。 */
const stopError = computed(() => {
  const failure = stopFailure.value
  if (
    failure &&
    liveTurns.value.some((turn) =>
      turn.replies.some((reply) => reply.id === failure.id && reply.state === BotTurnState.Running)
    )
  )
    return failure.message
  return ''
})
/** 已归档的异常回复状态。完整的回复沿用正常气泡。 */
const stateLabels: Record<BotTurnState, string> = {
  [BotTurnState.Queued]: '等待回复…',
  [BotTurnState.WaitingReply]: '等待回复',
  [BotTurnState.Running]: '回复尚未确认完成',
  [BotTurnState.Completed]: '',
  [BotTurnState.Failed]: '回复失败',
  [BotTurnState.Interrupted]: '回复已中断'
}

/** 统一处理单次 Go 读取，失败时保留可用数据并展示错误。
 * @param load 当前目录或分页的读取操作。
 * @returns 请求与页面状态处理结束。
 */
async function read(load: () => Promise<void>): Promise<void> {
  if (pending.value || creating.value || lifetime.signal.aborted) return
  pending.value = true
  error.value = ''
  try {
    await load()
    failedRead = undefined
  } catch (failure) {
    if (!lifetime.signal.aborted) {
      failedRead = load
      error.value = failure instanceof Error ? failure.message : '无法加载历史对话'
    }
  } finally {
    if (!lifetime.signal.aborted) pending.value = false
  }
}

/** 清理已转交给发送流程的草稿正文及 @ 选择。 */
function clearDraft(): void {
  selectedMcp.value = undefined
  selectedSkill.value = undefined
  pendingWorktree.value = undefined
  draft.value = ''
  clearDraftQuote()
  clearGroupSource()
  attachments.value = []
  resultRequested.value = false
  memberIds.value = []
  audience.value = undefined
  unconfirmed = undefined
}

/** 取消重新分配，恢复常规正文输入。 */
function clearGroupSource(): void {
  groupSource.value = undefined
  requiresGroupMember.value = false
}

/** 取消主动引用及其成员建议，保留草稿正文、附件和确认过的成员。 */
function clearDraftQuote(): void {
  draftQuote.value = undefined
  suggestedMemberId.value = ''
}

/** 将用户确认的建议成员转成普通显式提及。 */
function confirmSuggestedMember(): void {
  if (suggestedMember.value) memberIds.value = [...memberIds.value, suggestedMember.value.id]
  suggestedMemberId.value = ''
}

/** 将当前已保存消息加入草稿，并回到正文输入。
 * @param message 同会话中可引用的用户或助手消息。
 */
function quoteMessage(message: BotHistoryMessage): void {
  if (!thread.value || pending.value || sending.value || preparingInput.value || !message.body)
    return
  draftQuote.value = {
    id: message.id,
    sequence: message.sequence,
    author: speakerName(message),
    summary: Array.from(message.body).slice(0, 240).join('')
  }
  suggestedMemberId.value = props.bot.kind === BotKind.Group ? (message.speakerId ?? '') : ''
  composer.value?.focusInput()
}

/** 在同一 Bot 内切换草稿，当前会话在目标正文读取成功后才更新。
 * @param id 新的当前会话身份。
 */
function switchThread(id: string): void {
  if (id === thread.value) return
  closeSettings(false)
  clearGroupSource()
  clearSourceHighlight()
  sourceNotice.value = ''
  const previous = thread.value
  thread.value = id
  const prefix = props.bot.id + ':'
  modelChoice.value =
    windowState.models.get(prefix + id) ?? (!previous ? modelChoice.value : undefined)
  if (!previous) windowState.models.delete(prefix)
  if (!previous && windowState.permissions.has(prefix)) {
    const choices = windowState.permissions.get(prefix)
    if (choices && !windowState.permissions.has(prefix + id))
      windowState.permissions.set(prefix + id, choices)
    windowState.permissions.delete(prefix)
  }
  followupNotice.value = ''
  createError.value = ''
  const saved = windowState.takeDraft(props.bot.id, id)
  // 尚无已保存会话时，把输入带入第一条会话，避免留下无法切回的空地址草稿。
  if (!previous) {
    if (saved) restoreDraft(saved)
    else if (unconfirmed) unconfirmed = { ...unconfirmed, conversationId: id }
    return
  }
  stashDraft(previous)
  restoreDraft(saved)
}

/** 把输入区暂存到本窗口，切换到别的 Bot 后可再读回。
 * @param id 原会话身份。
 */
function stashDraft(id: string): void {
  windowState.saveDraft(props.bot.id, id, {
    text: draft.value,
    quote: draftQuote.value,
    suggestedMemberId: suggestedMemberId.value || undefined,
    attachments: attachments.value,
    resultRequested: resultRequested.value,
    memberIds: memberIds.value,
    audience: audience.value,
    unconfirmed,
    sendError: sendError.value || undefined
  })
}

/** 读取对应会话的窗口草稿，并丢弃已移出的群成员选择。
 * @param saved 上次切出时暂存的草稿，缺省时清空当前输入。
 */
function restoreDraft(saved?: BotWindowDraft): void {
  draft.value = saved?.text ?? ''
  draftQuote.value = saved?.quote
  suggestedMemberId.value = saved?.suggestedMemberId ?? ''
  attachments.value = saved?.attachments ?? []
  resultRequested.value = saved?.resultRequested ?? false
  memberIds.value =
    saved?.memberIds.filter((id) => props.members.some((member) => member.id === id)) ?? []
  audience.value = saved?.audience
  unconfirmed = saved?.unconfirmed
  sendError.value = saved?.sendError ?? ''
}

/** 按 SQLite 读回的用户消息核对丢失受理回执的请求。
 * @param result 当前将展示的消息页。
 */
function reconcileDraft(result: BotHistoryPage): void {
  const submitted = unconfirmed
  if (!submitted || !result.messages.some((message) => message.id === submitted.id + ':user'))
    return
  const sameTargets =
    (submitted.memberIds?.length ?? 0) === memberIds.value.length &&
    (submitted.memberIds?.every((id, index) => id === memberIds.value[index]) ?? true)
  if (
    (draft.value === submitted.text ||
      (!!submitted.imageIds?.length &&
        !draft.value.trim() &&
        submitted.text === '请查看本轮图片。')) &&
    draftQuote.value?.id === submitted.quotedMessageId &&
    audience.value === submitted.audience &&
    sameTargets
  )
    clearDraft()
  else unconfirmed = undefined
}

/** 读取当前页的可靠位置。停在后台时优先读取待应用位置或隐藏前的快照。
 * @returns 已知的阅读位置，首次载入且尚无视口时为空。
 */
function readReadingPosition(): MessageScrollerReadingPosition | undefined {
  return (
    pendingReadingPosition ??
    (props.visible ? messageScrolling.readPosition() : hiddenReadingPosition)
  )
}

/** 在切换会话或卸载工作台时记住当前页和阅读位置。 */
function rememberReadingPosition(): void {
  if (!thread.value) return
  const viewport = readReadingPosition()
  if (!viewport) return
  windowState.saveReadingPosition(props.bot.id, thread.value, {
    cursors: [...cursors.value],
    viewport: { ...viewport, atEnd: cursors.value.at(-1) === 0 && viewport.atEnd }
  })
}

/** 展示已确认归属的消息页和相应草稿。
 * @param id 目标会话身份，空串表示没有已保存会话。
 * @param trail 当前分页游标栈。
 * @param result Go 返回的正文或没有历史时的空页。
 * @param position 切回会话时需要恢复的阅读位置。
 */
function showPage(
  id: string,
  trail: number[],
  result: BotHistoryPage,
  position?: MessageScrollerReadingPosition
): void {
  const sameThread = id === thread.value
  if (!sameThread) rememberReadingPosition()
  const cursor = trail.at(-1) ?? 0
  const current = sameThread && cursors.value.at(-1) === cursor ? readReadingPosition() : undefined
  pendingReadingPosition = position ?? current ?? { top: 0, atEnd: cursor === 0 }
  // 首条消息可能由 Go 直接创建会话，先用返回的正文核对原空地址下的草稿。
  if (!thread.value) reconcileDraft(result)
  switchThread(id)
  permissionReady.value = true
  reconcileDraft(result)
  cursors.value = trail
  page.value = result
}

/** 取得会话将要打开的正文。切回会话时读取此前的 Go 游标。
 * @param id 会话身份，空串表示没有已保存会话。
 * @returns 本次分页及可恢复的位置；旧页为空时读取最新一页。
 * @throws 读取失败时向调用方传递，不修改当前视图。
 */
async function readConversationPage(id: string): Promise<{
  trail: number[]
  page: BotHistoryPage
  position?: MessageScrollerReadingPosition
}> {
  if (!id) return { trail: [0], page: { messages: [], before: 0 } }
  const saved = id === thread.value ? undefined : windowState.readReadingPosition(props.bot.id, id)
  const cursor = saved?.cursors.at(-1) ?? 0
  const result = await listBotHistoryMessages(props.bot.id, id, cursor, lifetime.signal)
  if (saved && (cursor === 0 || result.messages.length)) {
    return { trail: saved.cursors, page: result, position: saved.viewport }
  }
  if (!cursor) return { trail: [0], page: result }
  return { trail: [0], page: await listBotHistoryMessages(props.bot.id, id, 0, lifetime.signal) }
}

/** 取得会话目录并打开其中的一页，只有两次请求都成功才更新视图。
 * @param preferred 已确认的目标会话 ID，空串使用服务默认。
 * @returns 读取及视图更新结束。
 * @throws 目录或消息加载失败，调用方保留当前会话。
 */
async function readHistory(preferred: string): Promise<void> {
  const items = await listBotConversations(props.bot.id, lifetime.signal)
  const id =
    items.find((item) => item.id === preferred)?.id ??
    items.find((item) => item.active)?.id ??
    items[0]?.id ??
    ''
  const result = await readConversationPage(id)
  if (lifetime.signal.aborted) return
  conversations.value = items
  showPage(id, result.trail, result.page, result.position)
}

/** 重试最近失败的查询并保留此前读到的正文。
 * @returns 读取处理结束。
 */
async function retry(): Promise<void> {
  if (failedRead) await read(failedRead)
}

/** 读取默认历史会话与最新消息；失败可重新进入此入口。
 * @param preferred 指定仍打开的会话 ID，空串使用服务默认。
 * @returns 请求与页面状态处理结束。
 */
async function loadHistory(preferred = ''): Promise<void> {
  await read(() => readHistory(preferred))
}

/** 外壳在原接收者属于其他工作台时负责导航。 */ const reviewNavigation =
  inject(worktreeReceiptNavigation)

/** 打开已受理的批注原会话，并定位对应新消息。
 * @param result Go 已持久化的批次回执。
 * @returns 已定位新轮次，进行中的回复通过普通流结算。
 */
async function openReviewReceipt(result: ReviewReceipt): Promise<void> {
  const { recipient, batchId } = result
  const id = recipient.conversationId
  if (recipient.kind !== ReviewRecipientKind.Bot || recipient.id !== props.bot.id) {
    try {
      await reviewNavigation?.open(result)
    } catch (failure) {
      if (!lifetime.signal.aborted)
        sourceNotice.value = failure instanceof Error ? failure.message : '无法定位原会话'
    }
    return
  }
  if (!id) return
  const messageId = batchId + ':user'
  await loadPage(id, [0])
  if (lifetime.signal.aborted || thread.value !== id) return
  const message = page.value.messages.find((item) => item.id === messageId)
  const sequence = message?.sequence ?? result.sequence
  if (sequence) await locateSource({ id: messageId, sequence, summary: '' })
  try {
    const running = await readLiveTurns(LiveTurnScope.Bot, lifetime.signal)
    if (
      !lifetime.signal.aborted &&
      running.some((item) => item.owner === props.bot.id && item.id === batchId) &&
      !chatChannels.value.has(batchId)
    )
      await runChat({ id: batchId, conversationId: id, text: '' }, undefined, true)
  } catch (failure) {
    if (!lifetime.signal.aborted)
      sendError.value = failure instanceof Error ? failure.message : '无法接回 Bot 批注轮次'
  }
}

/** 读取一个会话的一页正文，只有服务成功时才切换当前会话和游标。
 * @param id 当前 Bot 的会话身份。
 * @param trail 包含目标页游标的访问顺序。
 * @returns 请求与页面状态处理结束。
 */
async function loadPage(id: string, trail: number[]): Promise<void> {
  await read(async () => {
    const result = await listBotHistoryMessages(
      props.bot.id,
      id,
      trail.at(-1) ?? 0,
      lifetime.signal
    )
    if (lifetime.signal.aborted) return
    showPage(id, trail, result)
  })
}

/** 清除来源定位的短暂高亮和计时器。 */
function clearSourceHighlight(): void {
  clearTimeout(highlightTimeout)
  highlightTimeout = undefined
  highlightedMessage.value = ''
}

/** 按稳定 ID 查找当前 DOM；旧消息不在本页时只请求包含该序号的一页。
 * @param source 回复绑定的同会话来源，无法确认时提示并保留当前页。
 * @returns 恢复原消息焦点或显示不可用提示后结束。
 */
async function locateSource(source: BotMessageSource): Promise<void> {
  if (pending.value || creating.value || locatingSource.value) return
  sourceNotice.value = ''
  let target = messageScrolling.getMessageElement(source.id)
  if (!target && source.id && source.sequence > 0 && thread.value && !sending.value) {
    const id = thread.value
    const before = source.sequence + 1
    locatingSource.value = true
    pending.value = true
    try {
      const result = await listBotHistoryMessages(props.bot.id, id, before, lifetime.signal)
      if (lifetime.signal.aborted || id !== thread.value) return
      if (result.messages.some((message) => message.id === source.id)) {
        showPage(id, [...cursors.value, before], result)
        await nextTick()
        target = messageScrolling.getMessageElement(source.id)
      }
    } catch {
      if (!lifetime.signal.aborted) sourceNotice.value = '暂时无法读取原消息，可再次点击重试。'
      return
    } finally {
      if (!lifetime.signal.aborted) {
        pending.value = false
        locatingSource.value = false
      }
    }
  }
  if (lifetime.signal.aborted || !props.visible) return
  if (!target) {
    sourceNotice.value =
      source.sequence > 0 && sending.value
        ? '正在接收回复，请在本轮结束后定位这条历史消息。'
        : '原消息已不可用，当前回复仍保留。'
    return
  }
  clearSourceHighlight()
  highlightedMessage.value = source.id
  target.focus({ preventScroll: true })
  messageScrolling.scrollToMessage(source.id, { align: 'nearest' })
  highlightTimeout = setTimeout(clearSourceHighlight, 1200)
}

/** 读取选定会话，再等 Go 确认默认会话已保存后切换。
 * @param value shadcn-vue 发出的选项身份。
 * @returns 读取结束或无有效选项时立即结束。
 */
async function selectConversation(value: unknown): Promise<void> {
  if (
    typeof value === 'string' &&
    value !== thread.value &&
    !sending.value &&
    !pendingGroupTurns.value.length &&
    !groupSource.value &&
    !creating.value &&
    !settingsSaving.value
  ) {
    await read(async () => {
      const result = await readConversationPage(value)
      await selectBotConversation(props.bot.id, value, lifetime.signal)
      if (lifetime.signal.aborted) return
      conversations.value = conversations.value.map((item) => ({
        ...item,
        active: item.id === value
      }))
      showPage(value, result.trail, result.page, result.position)
      windowState.visit(value)
      sendError.value = ''
    })
  }
}

/** 测试关联使用已持久化会话；空窗口先走现有会话创建流程。 */
async function toggleTesting(): Promise<void> {
  if (testingOpen.value) {
    testingOpen.value = false
    return
  }
  if (!currentThread.value) await startConversation()
  if (!currentThread.value || !props.visible || lifetime.signal.aborted) return
  closeSettings()
  testingOpen.value = true
}

/** 就地定位当前 Bot 的可见来源消息。
 * @param origin 已捕获的需求来源。
 */
function testingSource(origin: TestRequirement): Promise<void> {
  return locateSource({ id: origin.id, summary: origin.source, sequence: 0 })
}

/** 请求 Go 新建空会话并切入。当前有未提交的草稿或群成员选择时保留当前会话。
 * @returns 请求与切换结束，失败时保留当前会话并提示。
 */
async function startConversation(): Promise<void> {
  if (
    props.switching ||
    pending.value ||
    creating.value ||
    sending.value ||
    pendingGroupTurns.value.length ||
    groupSource.value ||
    settingsSaving.value ||
    error.value
  )
    return
  if (
    draft.value.trim() ||
    draftQuote.value ||
    attachments.value.length ||
    memberIds.value.length ||
    audience.value ||
    resultRequested.value
  ) {
    createError.value = '请先保存消息或清空当前草稿。'
    return
  }
  creating.value = true
  createError.value = ''
  createRequestId ||= crypto.randomUUID()
  let opened = false
  try {
    const item = await createBotConversation(props.bot.id, createRequestId, lifetime.signal)
    if (lifetime.signal.aborted) return
    await readHistory(item.id)
    if (!lifetime.signal.aborted) windowState.visit(item.id)
    createRequestId = ''
    sendError.value = ''
    opened = true
  } catch (failure) {
    if (!lifetime.signal.aborted)
      createError.value = failure instanceof Error ? failure.message : '无法新建对话'
  } finally {
    if (!lifetime.signal.aborted) creating.value = false
  }
  if (opened && !lifetime.signal.aborted) {
    await nextTick()
    composer.value?.focusInput()
  }
}

/** 收起会话侧栏并取消过期读取。
 * @param restoreFocus 是否还原打开按钮的焦点，切换会话时传 false。
 */
function closeSettings(restoreFocus = true): void {
  if (!settingsOpen.value) return
  settingsOpen.value = false
  settingsRead?.abort()
  settingsRead = undefined
  settingsLoading.value = false
  settingsView.value = undefined
  settingsError.value = ''
  if (restoreFocus) settingsAnchor.value?.querySelector('button')?.focus()
}

/** 读取当前会话的设置，关闭侧栏或切换后忽略旧响应。
 * @returns 查询与显示更新结束。
 */
async function loadSettings(): Promise<void> {
  settingsRead?.abort()
  const controller = new AbortController()
  settingsRead = controller
  settingsLoading.value = true
  settingsError.value = ''
  try {
    const view = await readConversationSettings(props.bot.id, thread.value, controller.signal)
    if (!controller.signal.aborted) settingsView.value = view
  } catch (failure) {
    if (!controller.signal.aborted)
      settingsError.value = failure instanceof Error ? failure.message : '无法读取对话设置'
  } finally {
    if (settingsRead === controller) {
      settingsRead = undefined
      settingsLoading.value = false
    }
  }
}

/** 切换当前会话的设置侧栏并首次读取数据。
 * @returns 切换与必要的查询结束。
 */
async function toggleSettings(): Promise<void> {
  if (settingsSaving.value) return
  if (settingsOpen.value) closeSettings()
  else {
    testingOpen.value = false
    settingsOpen.value = true
    await loadSettings()
  }
}

/** 提交编辑快照；Go 确认后关闭。如建立首个会话，保留 composer 草稿并定位到该会话。
 * @param settings 侧栏提交的完整设置副本。
 * @returns 保存处理结束，失败时保留编辑内容。
 */
async function persistSettings(settings: ConversationSettings): Promise<void> {
  const current = settingsView.value
  if (
    !current ||
    current.conversationId !== thread.value ||
    settingsSaving.value ||
    sending.value ||
    creating.value ||
    pending.value ||
    props.switching
  )
    return
  settingsSaving.value = true
  settingsError.value = ''
  try {
    const result = await saveConversationSettings(props.bot.id, current, settings, lifetime.signal)
    if (lifetime.signal.aborted) return
    settingsSaving.value = false
    await nextTick()
    if (lifetime.signal.aborted) return
    closeSettings()
    if (result.conversationId !== thread.value) {
      await loadHistory(result.conversationId)
      if (thread.value === result.conversationId) windowState.visit(result.conversationId)
    }
  } catch (failure) {
    if (!lifetime.signal.aborted)
      settingsError.value = failure instanceof Error ? failure.message : '无法保存对话设置'
  } finally {
    if (!lifetime.signal.aborted) settingsSaving.value = false
  }
}

/** 收起设置并复用 Bot 首页的助手配置弹窗。 */
function configureAssistant(): void {
  closeSettings(false)
  emit('configure', props.bot.id)
}

/** 请求停止一条活动回复，保留原流以读取最终正文和状态。
 * @param reply 当前回复位置，已结算或正在停止时忽略。
 * @returns 本次控制请求结束，回复结算由原流驱动。
 */
async function stopReply(reply: LiveReply): Promise<void> {
  const turn = liveTurns.value.find((candidate) =>
    candidate.replies.some((item) => item.id === reply.id)
  )
  const channel = turn && chatChannels.value.get(turn.id)
  if (!channel || reply.state !== BotTurnState.Running || stopping.value.has(reply.id)) return
  stopping.value = new Set(stopping.value).add(reply.id)
  stopFailure.value = undefined
  try {
    await stopChatReply(props.bot.id, reply.id, channel.signal)
  } catch (failure) {
    if (channel.signal.aborted) return
    const requested = new Set(stopping.value)
    requested.delete(reply.id)
    stopping.value = requested
    stopFailure.value = {
      id: reply.id,
      message: failure instanceof Error ? failure.message : '停止请求未确认'
    }
  }
}

/** 非冲突的指定成员可立即执行。独立的首条自动调度可与显式成员执行重叠。
 * @param targets 当前草稿已确认的接收者。
 * @param audience 当前草稿受众，自动轮次最多同时受理一条。
 * @returns 当前窗口允许立即发给独立成员。
 */
function canSendInParallel(targets?: readonly string[], audience?: ChatAudience): boolean {
  if (
    chatChannels.value.size >= 4 ||
    pendingGroupTurns.value.length ||
    liveTurns.value.length !== chatChannels.value.size
  )
    return false
  if (audience === ChatAudience.Auto) return !liveGroup.value
  const target = targets?.[0]
  return (
    !!target &&
    targets?.length === 1 &&
    liveTurns.value.every((turn) =>
      turn.replies.every(
        (reply) =>
          reply.speaker.id !== target ||
          (reply.state !== BotTurnState.Running && reply.state !== BotTurnState.Queued)
      )
    )
  )
}

/** 群消息由本地快照或 Go 回复接管后，输入区可以编辑下一条。 */
const canEditWhileSending = computed(
  () =>
    props.bot.kind === BotKind.Group &&
    [...chatChannels.value.keys()].every(
      (id) => sendingGroupTurns.value.has(id) || streams.value.has(id)
    )
)

/** 提交到当前会话，按 Go 的受理、文本和终态事件更新界面。
 * @returns 本轮流结束并重新读取持久化会话后返回。
 */
async function submitChat(): Promise<void> {
  const group = props.bot.kind === BotKind.Group
  if (group && !skillRecipients.value.length) selectedSkill.value = undefined
  const selectedAudience = group
    ? (audience.value ?? (memberIds.value.length ? undefined : ChatAudience.Auto))
    : undefined
  const targets = group && !selectedAudience ? [...memberIds.value] : undefined
  const imageFiles = attachments.value.filter(isImageFile)
  if (
    preparingInput.value ||
    !!acceptingResult.value ||
    imageFiles.some((file) => imageDrafts.entries.get(file)?.state !== ImageDraftState.Ready) ||
    (sending.value && !canEditWhileSending.value) ||
    creating.value ||
    settingsSaving.value ||
    props.switching ||
    pending.value ||
    error.value ||
    (requiresGroupMember.value && !targets?.length) ||
    (!groupSource.value && !draft.value.trim() && !attachments.value.length)
  )
    return
  if (group && pendingGroupTurns.value.length >= pendingGroupLimit) {
    sendError.value = '群消息等待队列已满，请稍后发送。'
    return
  }
  const conversationId = thread.value || liveTurns.value[0]?.conversationId || ''
  const groupSourceId = groupSource.value?.id
  const quotedMessageId = draftQuote.value?.id
  const images = imageFiles.flatMap((file) => imageDrafts.entries.get(file)?.image ?? [])
  const imageIds = images.length ? images.map((image) => image.id) : undefined
  const textFiles = attachments.value.filter((file) => !isImageFile(file))
  let text = groupSourceId ? '' : draft.value
  if (attachments.value.length) {
    preparingInput.value = true
    sendError.value = ''
    try {
      await verifyWorkspaceFiles(chatFileScope.value, attachments.value, lifetime.signal)
      if (lifetime.signal.aborted) return
      const decoder = new TextDecoder('utf-8', { fatal: true })
      const sections = []
      for (const file of textFiles) {
        let contents: string
        try {
          contents = decoder.decode(await file.arrayBuffer())
          if ([...contents].some((character) => character < ' ' && !'\t\n\r'.includes(character)))
            throw new Error()
        } catch {
          throw new Error(file.name + ' 不是可读取的 UTF-8 文本文件')
        }
        if (lifetime.signal.aborted) return
        sections.push(
          '附件「' + file.name.replace(/[\r\n]/g, ' ').slice(0, 180) + '」：\n' + contents
        )
      }
      if (sections.length) text = [text.trim() || '请查看本轮附件。', ...sections].join('\n\n')
      if (text.length > 20_000) throw new Error('正文与附件合计最多 20,000 字符')
    } catch (failure) {
      if (!lifetime.signal.aborted)
        sendError.value = failure instanceof Error ? failure.message : '无法读取附件'
      return
    } finally {
      if (!lifetime.signal.aborted) preparingInput.value = false
    }
    if ((thread.value || liveTurns.value[0]?.conversationId || '') !== conversationId) return
  }
  if (!text.trim() && images.length) text = '请查看本轮图片。'
  const mcpSelection = groupSourceId ? undefined : selectedMcp.value
  const skillSelection = groupSourceId ? undefined : selectedSkill.value
  const priorTargets = unconfirmed?.memberIds ?? []
  const selectedModel = !group ? modelChoice.value : undefined
  const runtime = selectedModel
    ? { provider: selectedModel.provider, connectionId: selectedModel.connectionId }
    : undefined
  const preferences = selectedModel?.preferences
  const permissions = permissionsForTurn()
  const input =
    unconfirmed?.text === text &&
    JSON.stringify(unconfirmed.mcpSelection) === JSON.stringify(mcpSelection) &&
    JSON.stringify(unconfirmed.skillSelection) === JSON.stringify(skillSelection) &&
    unconfirmed.quotedMessageId === quotedMessageId &&
    unconfirmed.groupSourceId === groupSourceId &&
    (unconfirmed.imageIds ?? []).join(',') === (imageIds ?? []).join(',') &&
    !!unconfirmed.resultRequested === resultRequested.value &&
    unconfirmed.conversationId === conversationId &&
    unconfirmed.worktreeId === pendingWorktree.value?.id &&
    unconfirmed.runtime?.provider === runtime?.provider &&
    unconfirmed.runtime?.connectionId === runtime?.connectionId &&
    unconfirmed.preferences?.model === preferences?.model &&
    unconfirmed.preferences?.effort === preferences?.effort &&
    JSON.stringify(unconfirmed.permissions) === JSON.stringify(permissions) &&
    unconfirmed.audience === selectedAudience &&
    priorTargets.length === (targets?.length ?? 0) &&
    priorTargets.every((id, index) => id === targets?.[index])
      ? unconfirmed
      : {
          id: crypto.randomUUID(),
          conversationId,
          worktreeId: pendingWorktree.value?.id,
          skillSelection,
          mcpSelection,
          text,
          quotedMessageId,
          imageIds,
          groupSourceId,
          resultRequested: resultRequested.value || undefined,
          runtime,
          preferences,
          permissions,
          memberIds: targets,
          audience: selectedAudience
        }
  if (group) {
    const submission: PendingGroupTurn = {
      input,
      quote: draftQuote.value,
      files: imageFiles,
      images,
      submittedAt: Date.now()
    }
    const queue =
      pendingGroupTurns.value.length > 0 ||
      (sending.value && !canSendInParallel(targets, selectedAudience))
    if (queue) pendingGroupTurns.value = [...pendingGroupTurns.value, submission]
    const request = queue ? undefined : sendGroupTurn(submission)
    clearDraft()
    await Promise.all([
      request ?? drainGroupTurns(),
      nextTick(() => {
        if (props.visible && !lifetime.signal.aborted) messageScrolling.scrollToEnd()
      })
    ])
  } else {
    unconfirmed = input
    await runChat(input)
  }
}

/** 让发送中的快照接管正文和图片后，再从窗口队列移走待发项。
 * @param submission 这次发送持有的原消息快照。
 * @param queuedId 已排队的消息身份，重新选工作区时可能不同于本次请求。
 * @returns Go 消息流结算并刷新历史后结束。
 */
async function sendGroupTurn(submission: PendingGroupTurn, queuedId?: string): Promise<void> {
  const { input } = submission
  sendingGroupTurns.value = new Map(sendingGroupTurns.value).set(input.id, submission)
  if (queuedId) removePendingGroupTurn(queuedId)
  await runChat(input, submission)
}

/** 前一轮读回后依次提交队列中的消息，未确认的发送等待手动重试。
 * @param retry 用户点击「继续发送」时为 true。
 * @returns 本次取出的群消息完成发送和历史刷新。
 */
async function drainGroupTurns(retry = false): Promise<void> {
  if (sending.value || preparingInput.value || error.value || lifetime.signal.aborted) return
  const next = pendingGroupTurns.value[0]
  if (
    !next ||
    (next.needsRetry && !retry) ||
    (next.input.conversationId && next.input.conversationId !== thread.value)
  )
    return
  await sendGroupTurn(
    { ...next, input: { ...next.input, conversationId: thread.value } },
    next.input.id
  )
}

/** 用户在本机还未发出该请求时可取消排队。
 * @param id 已确认输入的幂等身份。
 */
function removePendingGroupTurn(id: string): void {
  pendingGroupTurns.value = pendingGroupTurns.value.filter((item) => item.input.id !== id)
}

/** 向 Go 请求停止当前自动调度，等待原流结算。 */
async function stopCurrentGroup(): Promise<void> {
  const turn = liveGroup.value
  const channel = turn && chatChannels.value.get(turn.id)
  if (!turn?.dispatch || !channel || stoppingGroup.value) return
  stoppingGroup.value = true
  try {
    await stopGroupTurn(props.bot.id, turn.id, channel.signal)
  } catch (failure) {
    if (!channel.signal.aborted) {
      stoppingGroup.value = false
      sendError.value = failure instanceof Error ? failure.message : '整轮停止请求未确认'
    }
  }
}

/** 从归档需求准备同一条原消息的重新分配。
 * @param message 群负责人记录所附的已保存用户消息。
 */
function chooseGroupMember(message: BotHistoryMessage): void {
  assignGroupSource(
    {
      id: message.id,
      sequence: message.sequence,
      summary: Array.from(message.body).slice(0, 240).join('')
    },
    message.dispatch?.phase === GroupPhase.NeedsMember
  )
}

/** 从原消息或它的已归档接力回复启动重新分配，保留现有草稿。
 * @param source 可定位的原始用户消息。
 * @param requireMember 负责人尚无匹配结果时必须明确选择成员。
 */
function assignGroupSource(source: BotMessageSource | undefined, requireMember = false): void {
  if (!source?.id) return
  if (
    draft.value ||
    attachments.value.length ||
    draftQuote.value ||
    sending.value ||
    pending.value
  ) {
    followupNotice.value = '请先处理当前草稿，再重新分配。'
    return
  }
  memberIds.value = []
  audience.value = undefined
  groupSource.value = { ...source, author: '你' }
  requiresGroupMember.value = requireMember
  if (requireMember) composer.value?.openMemberPicker()
  else composer.value?.focusInput()
}

/** 确定该状态是否有独立的交付核对行。
 * @param dispatch 当前轮负责人状态。
 * @returns 当前有实际交付或需要重新安排的步骤时显示核对行。
 */
function showGroupConclusion(dispatch: GroupDispatch): boolean {
  return (
    dispatch.phase === GroupPhase.Reviewing ||
    dispatch.phase === GroupPhase.Complete ||
    ([GroupPhase.Unavailable, GroupPhase.Incomplete].includes(dispatch.phase) &&
      dispatch.steps.some(
        (step) => step.state === GroupStepState.Complete || step.state === GroupStepState.Failed
      ))
  )
}

/** 确认此回复的任务还可调整，同页有更新分配时遵循原任务的最新状态。
 * @param source 回复引用的原始用户消息。
 * @returns 是否能显示重新分配入口。
 */
function canAssignGroupSource(source?: BotMessageSource): boolean {
  if (!source?.id || sending.value || pending.value) return false
  return (
    page.value.messages.find((item) => item.id === source.id)?.dispatch?.phase !==
    GroupPhase.Complete
  )
}

/** 从已结算的群回复重新处理该步骤，当前草稿及已完成下游结果原样保留。
 * @param message 用户点击的单条历史回复。
 * @returns 对应请求处理并归档后结束。
 */
async function retryGroupReply(message: BotHistoryMessage): Promise<void> {
  if (
    !message.source?.id ||
    sending.value ||
    pending.value ||
    !thread.value ||
    settingsSaving.value
  )
    return
  const input: ChatInput = {
    id: crypto.randomUUID(),
    conversationId: thread.value,
    text: '',
    groupSourceId: message.source.id,
    groupRetryReplyId: message.id,
    permissions: permissionsForTurn()
  }
  unconfirmed = input
  await runChat(input)
}

/** 检查归档回复是否为负责人的最后一个依赖步骤。
 * @param message 当前归档消息。
 * @returns 是否在该回复后显示核对行。
 */
function isGroupConclusionAnchor(message: BotHistoryMessage): boolean {
  const dispatch = message.dispatch
  return (
    !!dispatch &&
    showGroupConclusion(dispatch) &&
    dispatch.steps
      .filter(
        (step) => step.state === GroupStepState.Complete || step.state === GroupStepState.Failed
      )
      .at(-1)?.replyId === message.id
  )
}

/** 保存用户对本轮结果的接受决定，只更新同一会话中的已保存消息。
 * @param message 当前待确认的助手回复。
 * @returns Go 确认后的界面更新，失败会保留操作入口。
 */
async function acceptResult(message: BotHistoryMessage): Promise<void> {
  if (!thread.value || acceptingResult.value || sending.value || pending.value) return
  const conversationId = thread.value
  acceptingResult.value = message.id
  followupNotice.value = ''
  try {
    await acceptBotResult(props.bot.id, conversationId, message.id, lifetime.signal)
    if (!lifetime.signal.aborted && thread.value === conversationId) {
      pendingReadingPosition = messageScrolling.readPosition()
      page.value = {
        ...page.value,
        messages: page.value.messages.map((item) =>
          item.id === message.id ? { ...item, result: BotResultState.Accepted } : item
        )
      }
      await nextTick()
    }
  } catch (failure) {
    if (!lifetime.signal.aborted && thread.value === conversationId)
      followupNotice.value = failure instanceof Error ? failure.message : '接受结果未确认'
  } finally {
    if (!lifetime.signal.aborted) acceptingResult.value = ''
  }
}

/** 继续处理指定结果，先准备可编辑的新任务而不立即执行。
 * @param message 当前仍待确认的助手回复。
 */
function continueResult(message: BotHistoryMessage): void {
  if (draft.value.trim() || attachments.value.length) {
    followupNotice.value = '请先发送或清空当前草稿。'
  } else {
    followupNotice.value = ''
    const summary = message.body.slice(0, 8_000)
    draft.value = '请继续处理这份结果。希望补充或修改的内容：\n\n上一份结果：\n' + summary
    resultRequested.value = true
  }
  composer.value?.focusInput()
}

/** 从已结算的单聊回复准备可编辑的后续草稿，等用户自己发送。
 * @param message SQLite 返回的目标回复。
 * @returns 草稿读取并聚焦后返回，有未提交草稿或请求失败时显示提示。
 */
async function prepareFollowup(message: BotHistoryMessage): Promise<void> {
  if (
    !message.canPrepareFollowup ||
    !thread.value ||
    sending.value ||
    creating.value ||
    settingsSaving.value ||
    pending.value ||
    preparingFollowup.value ||
    props.switching ||
    error.value
  )
    return
  if (draft.value.trim()) {
    followupNotice.value = '现有草稿已保留，请先处理草稿再准备后续任务。'
    composer.value?.focusInput()
    return
  }
  const conversationId = thread.value
  preparingFollowup.value = true
  followupNotice.value = ''
  try {
    const text = await prepareBotFollowup(props.bot.id, conversationId, message.id, lifetime.signal)
    if (
      lifetime.signal.aborted ||
      thread.value !== conversationId ||
      sending.value ||
      creating.value ||
      pending.value ||
      props.switching
    )
      return
    if (draft.value.trim()) followupNotice.value = '现有草稿已保留，请先处理草稿再准备后续任务。'
    else draft.value = text
    await nextTick()
    if (thread.value === conversationId) composer.value?.focusInput()
  } catch (failure) {
    if (!lifetime.signal.aborted && thread.value === conversationId)
      followupNotice.value = failure instanceof Error ? failure.message : '无法准备后续任务'
  } finally {
    if (!lifetime.signal.aborted) preparingFollowup.value = false
  }
}

/** 发送用户确认的正文，处理流式展示、停止与持久化结果。
 * @param input Go 请求使用的消息身份。
 * @param queued 群消息的本地提交快照，单聊或重新接入省略。
 * @param resume 通过只读 GET 接入原轮次，保留当前输入草稿。
 * @returns 本轮结束并重读持久化结果后返回。
 */
async function runChat(input: ChatInput, queued?: PendingGroupTurn, resume = false): Promise<void> {
  const conversationId = input.conversationId
  const commandTargets = permissionTargets.value
  const images =
    queued?.images ??
    attachments.value.flatMap((file) => {
      const image = imageDrafts.entries.get(file)?.image
      return image && input.imageIds?.includes(image.id) ? [image] : []
    })
  const channel = new AbortController()
  chatChannels.value = new Map(chatChannels.value).set(input.id, channel)
  awaitingOutput.value = new Map(awaitingOutput.value).set(input.id, input)
  sendError.value = ''
  /** 移除当前请求的等待行，其他并行请求仍独立显示。 */
  function clearThinking(): void {
    if (!awaitingOutput.value.has(input.id)) return
    const remaining = new Map(awaitingOutput.value)
    remaining.delete(input.id)
    awaitingOutput.value = remaining
  }
  /** 更新单条轮次。群分工可先出现，回执继续等待成员实际输出。
   * @param turn 当前请求的最新状态。
   * @param finished 是否收到整轮终态，省略时为尚未收到。
   */
  const update = (turn: LiveTurn, finished = false): void => {
    const dispatch = turn.dispatch
    const dispatchVisible = !!(
      dispatch &&
      (dispatch.phase !== GroupPhase.Routing || dispatch.steps.length || dispatch.reason)
    )
    const replyVisible = turn.replies.some(replyHasOutput)
    const hasOutput = turn.hasOutput || dispatchVisible || replyVisible || finished
    streams.value = new Map(streams.value).set(input.id, { ...turn, hasOutput })
    if (finished || replyVisible || (dispatchVisible && !turn.replies.length)) {
      endFeedback?.()
      clearThinking()
    }
  }
  /** 当前轮次只在可见且尚无真实输出时等待回执。 */
  let endFeedback: (() => void) | undefined
  let activeThread = conversationId
  const unwatchFeedback = watch([currentThread, () => props.visible], ([current, visible]) => {
    if (!visible || current !== activeThread) endFeedback?.()
  })
  let multiple = false
  let memberFailed = false
  let dispatched = false
  let accepted = false
  let settled = false
  let occupied: WorkspaceConflict | undefined
  try {
    if (!resume && cursors.value.length > 1) {
      await loadPage(conversationId, [0])
      if (error.value || lifetime.signal.aborted || (!queued && unconfirmed !== input)) return
    }
    /** 顺序显示新轮次或服务保留的原轮次事件。
     * @param event Go 返回的已校验流式事件。
     */
    function onEvent(event: ChatEvent): void {
      if (lifetime.signal.aborted) return
      const current = streams.value.get(input.id)
      if (event.kind === ChatEventKind.Started) {
        accepted = true
        dispatched = !!event.dispatch
        activeThread = event.conversationId
        windowState.visit(activeThread)
        const quote = queued
          ? queued.quote
          : draftQuote.value?.id === input.quotedMessageId
            ? draftQuote.value
            : undefined
        if (!resume && !queued && !input.groupRetryReplyId) clearDraft()
        if (input.groupRetryReplyId) unconfirmed = undefined
        createError.value = ''
        followupNotice.value = ''
        multiple = !!event.replies
        update({
          id: input.id,
          conversationId: event.conversationId,
          firstSequence: event.firstSequence,
          sourceId: event.sourceId,
          retryOf: event.retryOf,
          sourceSequence: event.sourceSequence,
          input: event.userText,
          acknowledgement: event.acknowledgement,
          images,
          quote,
          dispatch: event.dispatch,
          hasOutput: false,
          startedAt: queued?.submittedAt ?? Date.now(),
          replies: (
            event.replies ??
            (event.speaker ? [{ id: input.id + ':assistant', speaker: event.speaker }] : [])
          ).map((reply) => ({
            ...reply,
            text: '',
            state: event.replies ? BotTurnState.Queued : BotTurnState.Running,
            startedAt: event.replies ? undefined : Date.now()
          }))
        })
        if (!resume && props.visible && event.feedback && awaitingOutput.value.has(input.id)) {
          endFeedback = followFeedback(
            event.feedback,
            'bot:' + props.bot.id + ':' + event.conversationId,
            input.id,
            (text) => {
              const turn = streams.value.get(input.id)
              if (turn && awaitingOutput.value.has(input.id) && !lifetime.signal.aborted)
                update({ ...turn, acknowledgement: text })
            }
          )
        }
        emit('changed')
      } else if (event.kind === ChatEventKind.Dispatch) {
        if (current) update({ ...current, dispatch: event.dispatch })
      } else if (current) {
        const id =
          event.kind === ChatEventKind.Finished
            ? undefined
            : (event.replyId ?? current.replies[0]?.id)
        if (event.kind === ChatEventKind.ReplyFinished && event.state === BotTurnState.Failed)
          memberFailed = true
        const next: LiveTurn = {
          ...current,
          dispatch:
            event.kind === ChatEventKind.Finished
              ? (event.dispatch ?? current.dispatch)
              : current.dispatch,
          replies: current.replies.map((reply) => {
            if (event.kind === ChatEventKind.Finished) {
              if (reply.state === BotTurnState.Running || reply.state === BotTurnState.Queued)
                return settleLiveReply(reply, multiple ? BotTurnState.Interrupted : event.state)
              return reply
            }
            if (reply.id !== id) return reply
            if (event.kind === ChatEventKind.Delta)
              return { ...reply, text: reply.text + event.text }
            if (event.kind === ChatEventKind.Native) {
              if (event.native.kind === NativeEventKind.Issue) sendError.value = event.native.text
              if (event.native.kind === NativeEventKind.Commands) {
                const target = commandTargets.find(({ id }) => id === reply.speaker.id)
                if (!target) return reply
                const commands = resume
                  ? event.native.commands
                  : sharedCLICommands.confirmSessionCommands(target, event.native.commands)
                const key = cliCommandKey(current.conversationId, target)
                windowState.saveCommandSnapshot(key, commands)
                return reply
              }
              return { ...reply, native: applyNativeEvent(reply.native, event.native) }
            }
            if (event.kind === ChatEventKind.ReplyStarted)
              return { ...reply, state: BotTurnState.Running, startedAt: Date.now() }
            return settleLiveReply(reply, event.state)
          })
        }
        update(next, event.kind === ChatEventKind.Finished)
      }
    }
    const outcome = resume
      ? await reconnectTurn(LiveTurnScope.Bot, props.bot.id, input.id, lifetime.signal, onEvent)
      : await sendChat(props.bot.id, input, lifetime.signal, onEvent)
    settled = true
    if (input.groupRetryReplyId && outcome === BotTurnState.Failed)
      sendError.value = streams.value.get(input.id)?.dispatch?.reason || '本次重新处理未完成'
    else if (!dispatched && !sendError.value && (memberFailed || outcome === BotTurnState.Failed))
      sendError.value = multiple ? '有成员回复失败' : stateLabels[outcome]
  } catch (failure) {
    if (!lifetime.signal.aborted) {
      if (!accepted && !resume) occupied = readWorkspaceConflict(failure)
      sendError.value = failure instanceof Error ? failure.message : '消息发送失败'
    }
  } finally {
    endFeedback?.()
    unwatchFeedback()
    channel.abort()
    if (!lifetime.signal.aborted) {
      clearThinking()
      settlingHistory = settlingHistory.then(async () => {
        if (lifetime.signal.aborted) return
        await loadHistory(activeThread)
        if (lifetime.signal.aborted) return
        const completed = streams.value.get(input.id)
        if (completed?.dispatch) stoppingGroup.value = false
        const stopped = new Set(stopping.value)
        for (const reply of completed?.replies ?? []) {
          stopped.delete(reply.id)
          if (stopFailure.value?.id === reply.id) stopFailure.value = undefined
        }
        stopping.value = stopped
        const remaining = new Map(streams.value)
        remaining.delete(input.id)
        streams.value = remaining
        const controls = new Map(chatChannels.value)
        controls.delete(input.id)
        chatChannels.value = controls
        emit('changed')
        if (
          !accepted &&
          queued &&
          !page.value.messages.some((message) => message.id === input.id + ':user')
        ) {
          pendingGroupTurns.value = [{ ...queued, needsRetry: true }, ...pendingGroupTurns.value]
        }
        if (queued) {
          const submissions = new Map(sendingGroupTurns.value)
          submissions.delete(input.id)
          sendingGroupTurns.value = submissions
        }
      })
      await settlingHistory
      if (occupied) await askTaskIsolation(occupied, input, queued)
      if (settled) await drainGroupTurns()
    }
  }
}

/** 识别消息区真正可展示的回复内容。连接、命令目录和开始生成回执不会切换等待行。
 * @param reply 当前回复的正文、原生事件投影和执行状态。
 * @returns 有正文、可操作控件、执行细节或真实终态时为 true。
 */
function replyHasOutput(reply: LiveReply): boolean {
  const native = reply.native
  return (
    (reply.state !== BotTurnState.Running && reply.state !== BotTurnState.Queued) ||
    !!(
      reply.text.trim() ||
      native?.question ||
      native?.steering ||
      native?.plan?.length ||
      native?.notices?.length ||
      native?.executionRecords?.length ||
      native?.instructions?.length
    )
  )
}

/** 群聊区分成员停止按钮，单聊沿用原消息区的可访问名称。
 * @param reply 按钮所属的回复。
 * @returns 当前回复的停止按钮标签。
 */
function replyStopLabel(reply: LiveReply): string {
  return props.bot.kind === BotKind.Group ? '停止 ' + reply.speaker.name + ' 的回复' : '停止生成'
}

/** 为历史和正在生成的助手回复使用当前头像；群聊无法按 ID 匹配成员时保留原头像。
 * @param speakerId 实际回复者的稳定 ID，未保存 ID 的旧消息传入 undefined。
 * @param savedAvatar 回复开始时的头像快照，旧消息缺失时为空串。
 * @returns 使用的头像标识，旧群消息没有可用头像时返回 undefined。
 */
function speakerAvatar(
  speakerId: string | undefined,
  savedAvatar: BotAvatarKind | ''
): BotAvatarKind | undefined {
  if (props.bot.kind === BotKind.Assistant) return props.bot.avatar
  return (
    props.members.find((member) => member.id === speakerId)?.avatar ?? (savedAvatar || undefined)
  )
}

/** 为模型、群成员或工具消息呈现历史发言人。
 * @param message Go 返回的已保存正文。
 * @returns 优先使用保存的名称，缺失时显示适用的角色或 Bot 名称。
 */
function speakerName(message: BotHistoryMessage): string {
  if (message.speaker) return message.speaker
  switch (message.role) {
    case BotHistoryRole.User:
      return '你'
    case BotHistoryRole.Tool:
      return '工具'
    case BotHistoryRole.Assistant:
      return props.bot.name
  }
}

// 离开时在布局隐藏前捕获位置，回来时在 DOM 重新可见后恢复。
watch(
  () => props.visible,
  (visible) => {
    if (!visible)
      hiddenReadingPosition =
        pendingReadingPosition ?? hiddenReadingPosition ?? messageScrolling.readPosition()
  },
  { flush: 'sync' }
)
watch(
  [page, () => props.visible],
  async ([, visible], [, wasVisible]) => {
    if (!visible) return
    if (!wasVisible) await nextTick()
    if (!props.visible || lifetime.signal.aborted) return
    const position = pendingReadingPosition ?? hiddenReadingPosition
    pendingReadingPosition = undefined
    hiddenReadingPosition = undefined
    if (position) messageScrolling.restorePosition(position)
  },
  { flush: 'post' }
)
watch(
  () =>
    pending.value ||
    sending.value ||
    creating.value ||
    settingsSaving.value ||
    preparingInput.value ||
    preparingFollowup.value ||
    !!acceptingResult.value ||
    !!pendingGroupTurns.value.length
      ? currentThread.value
      : undefined,
  (id) => windowState.retain(props.bot.id, id),
  { flush: 'sync', immediate: true }
)
watch([() => props.overlayOpen, () => props.visible], ([open, visible]) => {
  if ((open || !visible) && !settingsSaving.value) closeSettings(false)
})
watch(
  () => props.historyLocation,
  (target) => {
    if (target?.botId === props.bot.id && target.conversationId !== currentThread.value)
      return loadHistory(target.conversationId)
  }
)
/** 恢复历史及当前 Bot 在服务器上仍进行的轮次。 */
async function initializeHistory(): Promise<void> {
  modelChoice.value = windowState.models.get(props.bot.id + ':')
  restoreDraft(windowState.takeDraft(props.bot.id, ''))
  await loadHistory(
    props.historyLocation?.botId === props.bot.id ? props.historyLocation.conversationId : ''
  )
  try {
    const running = await readLiveTurns(LiveTurnScope.Bot, lifetime.signal)
    if (lifetime.signal.aborted) return
    await Promise.all(
      running
        .filter(({ owner, id }) => owner === props.bot.id && !chatChannels.value.has(id))
        .map(({ id }) =>
          runChat({ id, conversationId: currentThread.value, text: '' }, undefined, true)
        )
    )
  } catch (failure) {
    if (!lifetime.signal.aborted)
      sendError.value = failure instanceof Error ? failure.message : '无法接回 Bot 轮次'
  }
}
watch(
  [() => reviewNavigation?.pending.value, () => props.visible, pending],
  ([value, visible, reading]) => {
    if (
      !value ||
      !visible ||
      reading ||
      value.recipient.kind !== ReviewRecipientKind.Bot ||
      value.recipient.id !== props.bot.id
    )
      return
    reviewNavigation?.accept(value)
    return openReviewReceipt(value)
  },
  { immediate: true, flush: 'post' }
)
onMounted(initializeHistory)
watch(
  liveTurns,
  (turns) => {
    if (!turns.length) {
      windowState.updateActivity(props.bot.id)
      return
    }
    const members = new Map<string, BotMemberActivity>()
    for (const turn of turns)
      for (const reply of turn.replies) {
        const step = turn.dispatch?.steps.find((item) => item.replyId === reply.id)
        const task = (step?.task ?? turn.input).slice(0, 200)
        if (
          reply.state === BotTurnState.Queued &&
          !members.has(reply.speaker.id) &&
          (!turn.dispatch || step?.state === GroupStepState.Queued)
        )
          members.set(reply.speaker.id, {
            state: BotActivityState.Queued,
            task,
            queueCause: step?.queueCause
          })
        if (reply.state === BotTurnState.Running)
          members.set(reply.speaker.id, {
            state: reply.native?.question ? BotActivityState.Waiting : BotActivityState.Running,
            task,
            startedAt: reply.startedAt
          })
      }
    const group = turns.find((turn) => turn.dispatch)
    windowState.updateActivity(
      props.bot.id,
      members.size || group?.dispatch
        ? {
            owner: props.bot.id,
            task: (group ?? turns[0])?.input.slice(0, 200) ?? '',
            members,
            dispatchPhase: group?.dispatch?.phase
          }
        : undefined
    )
  },
  { flush: 'sync' }
)
watch(
  [currentThread, () => props.visible, () => props.overlayOpen],
  ([session, visible, overlay], [previous]) => {
    if (!visible || overlay || session !== previous) testingOpen.value = false
  }
)
onBeforeUnmount(rememberReadingPosition)
onScopeDispose(() => {
  windowState.updateActivity(props.bot.id)
  windowState.retain(props.bot.id)
  stashDraft(thread.value)
  lifetime.abort()
  settingsRead?.abort()
  for (const channel of chatChannels.value.values()) channel.abort()
  clearSourceHighlight()
})
</script>

<template>
  <div class="bot-history-layout">
    <section class="bot-history" aria-label="历史对话" :aria-busy="pending || creating">
      <header v-if="visible" class="bot-history-toolbar">
        <h2 class="sr-only">{{ bot.name }}</h2>
        <BotGroupMembers
          v-if="bot.kind === BotKind.Group"
          :members="members"
          :activity="windowState.activities.get(bot.id)"
          @check="emit('openSettings')"
        />
        <div class="flex min-w-0 items-center gap-2">
          <Button
            size="sm"
            :variant="testingOpen ? 'default' : 'outline'"
            :aria-expanded="testingOpen"
            :disabled="switching || creating || (pending && !currentThread)"
            @click="toggleTesting"
            >需求与测试</Button
          >
          <BotModelMenu
            v-if="bot.kind === BotKind.Assistant"
            v-model="modelChoice"
            :bot="bot"
            :preload="!overlayOpen"
            :disabled="
              switching || pending || sending || preparingInput || creating || !!acceptingResult
            "
          />
          <ConnectionPermissionMenu
            :conversation-id="thread"
            :active="permissionReady"
            :targets="permissionTargets"
            :selections="permissionSelections"
            label="权限模式"
            :disabled="switching || pending || sending || creating || settingsSaving"
            @select="selectPermission"
          />
          <Select
            v-if="conversations.length > 1"
            :model-value="thread"
            :disabled="
              switching ||
              pending ||
              sending ||
              creating ||
              settingsSaving ||
              !!pendingGroupTurns.length ||
              !!groupSource
            "
            @update:model-value="selectConversation"
          >
            <SelectTrigger class="w-auto" size="sm" aria-label="选择历史会话"
              ><SelectValue
            /></SelectTrigger>
            <SelectContent class="bot-portal">
              <SelectItem v-for="item in conversations" :key="item.id" :value="item.id"
                >对话 {{ item.ordinal + 1 }}</SelectItem
              >
            </SelectContent>
          </Select>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            title="新建对话"
            aria-label="新建对话"
            :aria-busy="creating"
            :disabled="
              switching ||
              pending ||
              sending ||
              creating ||
              settingsSaving ||
              !!pendingGroupTurns.length ||
              !!groupSource ||
              !!error
            "
            @click="startConversation"
          >
            <BotIcon name="new-chat" :size="16" />
          </Button>
          <span ref="settingsAnchor" class="inline-flex">
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              title="当前对话设置"
              aria-label="当前对话设置"
              :aria-expanded="settingsOpen"
              :aria-controls="settingsOpen ? 'bot-conversation-settings' : undefined"
              class="rounded-full border border-transparent aria-expanded:border-primary/60 aria-expanded:bg-accent aria-expanded:text-primary"
              :disabled="switching || pending || sending || creating || settingsSaving || !!error"
              @click="toggleSettings"
            >
              <BotIcon name="more" :size="16" />
            </Button>
          </span>
        </div>
      </header>
      <ProjectInbox
        v-if="visible && currentThread && bot.kind !== BotKind.Group"
        :key="currentThread"
        :session="currentThread"
        :kind="InsightSession.BotSession"
        :revision="page.messages.at(-1)?.id"
      />
      <MessageScroller class="h-auto flex-1">
        <MessageScrollerViewport
          class="bot-message-scroll"
          aria-label="消息正文"
          :preserve-scroll-on-prepend="false"
        >
          <MessageScrollerContent class="bot-reading-column bot-history-transcript gap-6">
            <div v-if="error" class="bot-notice" role="alert">
              <span>{{ error }}</span
              ><Button size="sm" variant="outline" @click="retry">重试</Button>
            </div>
            <div v-if="createError" class="bot-notice" role="alert">{{ createError }}</div>
            <p
              v-if="pending && !page.messages.length"
              class="text-center text-sm text-muted-foreground"
              role="status"
            >
              正在读取消息…
            </p>
            <p
              v-else-if="!transcript.length && !error"
              class="text-center text-sm text-muted-foreground"
            >
              {{ thread ? '此会话没有已保存消息' : bot.purpose || '开始一段新的对话' }}
            </p>
            <Button
              v-if="page.before"
              class="self-center"
              size="sm"
              variant="outline"
              :disabled="pending || sending || creating"
              @click="loadPage(thread, [...cursors, page.before])"
              >更早的消息</Button
            >
            <p v-if="transcriptTime" class="text-center text-[11px] leading-[18px] text-dim">
              {{ formatActivity(transcriptTime, true) }}
            </p>
            <template v-for="{ key, message, live, local, queued } in transcript" :key="key">
              <template v-if="message">
                <MessageScrollerItem
                  as-child
                  :message-id="message.id"
                  v-if="
                    message.role !== BotHistoryRole.Assistant ||
                    !message.dispatch ||
                    message.sentAt ||
                    message.body
                  "
                >
                  <Message
                    as="article"
                    class="group bot-history-message"
                    :align="message.role === BotHistoryRole.User ? 'end' : 'start'"
                    :class="{
                      'bot-history-user': message.role === BotHistoryRole.User,
                      'bot-history-user-with-run': testingRuns.has(message.id),
                      'bot-history-highlight': highlightedMessage === message.id
                    }"
                    :aria-label="speakerName(message)"
                    :data-speaker-id="message.speakerId"
                    tabindex="-1"
                  >
                    <Button
                      v-if="
                        message.role !== BotHistoryRole.Tool && message.body && !sending && !pending
                      "
                      type="button"
                      size="sm"
                      variant="ghost"
                      class="absolute right-0 z-10 h-7 text-xs text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 pointer-coarse:opacity-100"
                      :class="message.role === BotHistoryRole.User ? '-top-7' : 'top-0'"
                      @click="quoteMessage(message)"
                      ><ArrowLeft
                        :size="16"
                        :stroke-width="1.5"
                        aria-hidden="true"
                      />引用回复</Button
                    >
                    <MessageAvatar
                      v-if="
                        message.role === BotHistoryRole.Assistant &&
                        speakerAvatar(message.speakerId, message.speakerAvatar)
                      "
                      class="bot-history-avatar self-start bg-transparent"
                    >
                      <BotAvatar
                        :kind="speakerAvatar(message.speakerId, message.speakerAvatar)"
                        :size="40"
                      />
                    </MessageAvatar>
                    <MessageContent class="bot-message-content gap-0">
                      <TurnMemory
                        v-if="
                          visible &&
                          currentThread &&
                          bot.kind !== BotKind.Group &&
                          message.role === BotHistoryRole.User &&
                          !message.worktreeId
                        "
                        :kind="InsightSession.BotSession"
                        :session="currentThread"
                        :turn="message.id.replace(/:user$/, '')"
                        :count="memoryCounts[message.id.replace(/:user$/, '')] ?? 0"
                      />
                      <McpRecords
                        v-if="message.role === BotHistoryRole.User"
                        :turn="message.id.replace(/:user$/, '')"
                      />
                      <BotUserMessageBubble
                        v-if="message.role === BotHistoryRole.User"
                        :body="message.body"
                        :bot-id="bot.id"
                        :source="message.source"
                        :quote="message.quote"
                        :images="message.images"
                        :locating-disabled="pending || creating"
                        @locate="locateSource"
                      />
                      <template v-else>
                        <h3 class="mb-2 pe-24 text-base leading-[26px] font-medium text-foreground">
                          {{ speakerName(message) }}
                          <span
                            v-if="message.provider"
                            class="ml-1 inline-flex items-center gap-1 align-middle text-xs font-normal text-muted-foreground"
                          >
                            <BotIcon :name="botProviderIcon(message.provider)" :size="14" />
                            {{ aiProviderLabels[message.provider] }}
                          </span>
                          <span v-if="message.retryOf" class="ml-1 text-xs text-muted-foreground"
                            >重试</span
                          >
                        </h3>
                        <BotMessageSourceBar
                          v-if="message.source"
                          :source="message.source"
                          :disabled="pending || creating"
                          @locate="locateSource(message.source)"
                        />
                        <BotMessageSourceBar
                          v-if="message.quote"
                          :source="message.quote"
                          :author="message.quote.author"
                          :disabled="pending || creating"
                          @locate="locateSource(message.quote)"
                        />
                        <BotGroupRelay
                          v-if="message.role === BotHistoryRole.Assistant && message.dispatch"
                          :reply-id="message.id"
                          :dispatch="message.dispatch"
                          placement="source"
                          :can-retry="
                            !!message.sentAt && !!message.source?.id && !pending && !sending
                          "
                          @retry="retryGroupReply(message)"
                        />
                        <ReplyExecutionTimeline
                          v-if="message.role === BotHistoryRole.Assistant"
                          :text="message.body"
                          :records="message.executionRecords"
                          :elapsed-ms="message.elapsedMs"
                        />
                        <p v-else-if="message.body" class="bot-history-body">{{ message.body }}</p>
                        <BotMessageImages
                          v-if="message.images?.length"
                          :bot-id="bot.id"
                          :images="message.images"
                        />
                        <BotGroupRelay
                          v-if="message.role === BotHistoryRole.Assistant && message.dispatch"
                          :reply-id="message.id"
                          :dispatch="message.dispatch"
                          placement="result"
                          :can-assign="canAssignGroupSource(message.source)"
                          @assign="assignGroupSource(message.source)"
                        />
                      </template>
                      <template v-for="proposal in testingRuns.get(message.id)" :key="proposal?.id">
                        <ConversationRunCard
                          v-if="proposal"
                          :kind="TestSource.Bot"
                          :session-id="currentThread"
                          :proposal="proposal"
                          :stale="staleTestingRuns"
                          :updated="testingUpdated"
                        />
                      </template>
                      <NativeInstructions :items="message.nativeInputs" />
                      <template
                        v-if="
                          message.worktreeId &&
                          worktreeCards.get(worktreeCardKey(message)) === message.id
                        "
                      >
                        <TaskWorktreeCard
                          v-for="item in taskWorkspaces.filter(
                            (entry) => entry.id === message.worktreeId && entry.worktree
                          )"
                          :key="item.id"
                          class="mt-3"
                          :source="item"
                          :workspaces="taskWorkspaces"
                          :running="message.state === BotTurnState.Running"
                          :recipient="{
                            kind: ReviewRecipientKind.Bot,
                            id: bot.id,
                            conversationId: currentThread,
                            replyId: message.id
                          }"
                          @receipt="openReviewReceipt"
                        />
                        <WorktreeCommentHistory
                          v-if="!taskWorkspace(message.worktreeId)"
                          :source-id="message.worktreeId"
                          @receipt="openReviewReceipt"
                        />
                      </template>
                      <p
                        v-if="message.state && stateLabels[message.state]"
                        class="text-xs text-muted-foreground"
                      >
                        {{ stateLabels[message.state] }}
                      </p>
                      <BotRecoveryCard
                        v-if="
                          bot.kind === BotKind.Assistant &&
                          (message.state === BotTurnState.Failed ||
                            message.state === BotTurnState.Interrupted)
                        "
                        :can-prepare="!!message.canPrepareFollowup"
                        :busy="
                          switching ||
                          pending ||
                          creating ||
                          sending ||
                          settingsSaving ||
                          preparingFollowup ||
                          !!error
                        "
                        @prepare="prepareFollowup(message)"
                      />
                    </MessageContent>
                    <BotResultCard
                      v-if="message.result"
                      :state="message.result"
                      :body="message.body"
                      :busy="pending || sending || preparingInput || !!acceptingResult"
                      @accept="acceptResult(message)"
                      @continue="continueResult(message)"
                    />
                  </Message>
                </MessageScrollerItem>
                <BotGroupDispatch
                  v-if="
                    message.role === BotHistoryRole.User &&
                    message.dispatch &&
                    !liveTurns.some((turn) => turn.sourceId === message.id && !turn.retryOf)
                  "
                  :dispatch="message.dispatch"
                  :timestamp="message.sentAt"
                  :can-assign="!sending && !pending && !showGroupConclusion(message.dispatch)"
                  @assign="chooseGroupMember(message)"
                />
                <BotGroupDispatch
                  v-if="message.dispatch && isGroupConclusionAnchor(message)"
                  :dispatch="message.dispatch"
                  :timestamp="message.sentAt"
                  conclusion
                  :retry="!!message.retryOf"
                  :can-assign="canAssignGroupSource(message.source)"
                  @assign="assignGroupSource(message.source)"
                />
              </template>
              <template v-else-if="live || local">
                <MessageScrollerItem v-if="!live?.sourceId" as-child :message-id="key + ':user'">
                  <Message
                    as="article"
                    align="end"
                    class="bot-history-message bot-history-user"
                    :class="{ 'bot-history-highlight': highlightedMessage === key + ':user' }"
                    tabindex="-1"
                    aria-label="你"
                  >
                    <MessageContent class="bot-message-content gap-0">
                      <BotUserMessageBubble
                        :body="live?.input ?? local?.input.text ?? ''"
                        :bot-id="bot.id"
                        :quote="live?.quote ?? local?.quote"
                        :images="live?.images"
                        @locate="locateSource"
                      />
                      <div v-if="local?.files.length" class="mt-1 flex flex-wrap justify-end gap-2">
                        <img
                          v-for="(file, index) in local.files"
                          :key="local.images[index]?.id ?? index"
                          :src="imageDrafts.entries.get(file)?.preview"
                          :alt="file.name"
                          class="h-24 max-w-40 rounded-md border border-border object-cover"
                        />
                      </div>
                      <div v-if="local" class="flex min-h-6 items-center justify-end gap-2 text-xs">
                        <span
                          :class="
                            local.needsRetry && queued ? 'text-danger' : 'text-muted-foreground'
                          "
                        >
                          {{ queued ? (local.needsRetry ? '待重试' : '已排队') : '发送中…' }}
                        </span>
                        <Button
                          v-if="queued"
                          type="button"
                          size="sm"
                          variant="ghost"
                          class="h-6"
                          @click="removePendingGroupTurn(local.input.id)"
                          >{{ local.needsRetry ? '移除未确认消息' : '取消排队' }}</Button
                        >
                      </div>
                    </MessageContent>
                  </Message>
                </MessageScrollerItem>
              </template>
              <template v-if="live">
                <BotGroupDispatch
                  v-if="live.hasOutput && live.dispatch"
                  :dispatch="live.dispatch"
                  :timestamp="live.startedAt"
                  :retry="!!live.retryOf"
                />
                <MessageScrollerItem
                  v-for="reply in live.replies"
                  :key="reply.id"
                  as-child
                  :message-id="reply.id"
                >
                  <Message
                    as="article"
                    v-show="live.hasOutput && (!live.dispatch || reply.startedAt || !!reply.text)"
                    class="bot-history-message"
                    :aria-label="reply.speaker.name"
                    :data-speaker-id="reply.speaker.id"
                  >
                    <MessageAvatar class="bot-history-avatar self-start bg-transparent">
                      <BotAvatar
                        :kind="speakerAvatar(reply.speaker.id, reply.speaker.avatar)"
                        :size="40"
                      />
                    </MessageAvatar>
                    <MessageContent class="bot-message-content gap-0">
                      <h3 class="mb-2 text-base leading-[26px] font-medium text-foreground">
                        {{ reply.speaker.name }}
                        <span
                          v-if="reply.speaker.provider"
                          class="ml-1 inline-flex items-center gap-1 align-middle text-xs font-normal text-muted-foreground"
                        >
                          <BotIcon :name="botProviderIcon(reply.speaker.provider)" :size="14" />
                          {{ aiProviderLabels[reply.speaker.provider] }}
                        </span>
                      </h3>
                      <BotMessageSourceBar
                        :source="sourceFor(live)"
                        @locate="locateSource(sourceFor(live))"
                      />
                      <BotGroupRelay
                        v-if="live.dispatch"
                        :reply-id="reply.id"
                        :dispatch="live.dispatch"
                        placement="source"
                      />
                      <BotReplyProgress
                        v-if="reply.state === BotTurnState.Running"
                        :can-stop="chatChannels.has(live.id)"
                        :stop-label="replyStopLabel(reply)"
                        :stopping="stopping.has(reply.id)"
                        :waiting="!!reply.native?.question"
                        @stop="stopReply(reply)"
                      />
                      <p
                        v-else-if="stateLabels[reply.state]"
                        class="text-sm text-muted-foreground"
                        role="status"
                      >
                        {{ stateLabels[reply.state] }}
                      </p>
                      <CliExecutionPlan :entries="reply.native?.plan" />
                      <CliSessionNotices :notices="reply.native?.notices" />
                      <ReplyExecutionTimeline
                        :text="reply.text"
                        defer-visualizations
                        :records="reply.native?.executionRecords"
                        :running="reply.state === BotTurnState.Running"
                        :elapsed-ms="reply.elapsedMs"
                      />
                      <BotGroupRelay
                        v-if="live.dispatch"
                        :reply-id="reply.id"
                        :dispatch="live.dispatch"
                        placement="result"
                      />
                      <NativeConversationControls
                        v-if="
                          reply.native &&
                          reply.native.question?.purpose !== NativeQuestionPurpose.Permission &&
                          ((reply.state === BotTurnState.Running &&
                            (reply.native.question || reply.native.steering)) ||
                            reply.native.instructions?.length)
                        "
                        :state="reply.native"
                        :target="{ channel: NativeChannel.Bot, owner: bot.id, reply: reply.id }"
                        :running="reply.state === BotTurnState.Running"
                      />
                    </MessageContent>
                    <BotPermissionCard
                      v-if="
                        reply.state === BotTurnState.Running &&
                        reply.native?.question?.purpose === NativeQuestionPurpose.Permission
                      "
                      :question="reply.native.question"
                      :target="{ channel: NativeChannel.Bot, owner: bot.id, reply: reply.id }"
                      :task="live.input"
                    />
                  </Message>
                </MessageScrollerItem>
                <BotGroupDispatch
                  v-if="live.hasOutput && live.dispatch && showGroupConclusion(live.dispatch)"
                  :dispatch="live.dispatch"
                  conclusion
                  :retry="!!live.retryOf"
                />
              </template>
            </template>
            <Button
              v-if="cursors.length > 1"
              class="self-center"
              size="sm"
              variant="outline"
              :disabled="pending || sending || creating"
              @click="loadPage(thread, cursors.slice(0, -1))"
              >较新的消息</Button
            >
          </MessageScrollerContent>
        </MessageScrollerViewport>
        <MessageScrollerButton />
      </MessageScroller>
      <p v-if="sendError" class="bot-reading-column text-xs text-danger" role="alert">
        {{ sendError }}
      </p>
      <p v-if="stopError" class="bot-reading-column text-xs text-danger" role="alert">
        {{ stopError }}
      </p>
      <p v-if="sourceNotice" class="bot-reading-column text-xs text-muted-foreground" role="status">
        {{ sourceNotice }}
      </p>
      <p
        v-if="followupNotice"
        class="bot-reading-column text-xs text-muted-foreground"
        role="status"
      >
        {{ followupNotice }}
      </p>
      <section
        v-if="queuedReassignments.length"
        class="bot-reading-column grid max-h-40 gap-1 overflow-y-auto border-l border-border pl-2 text-xs"
        aria-label="待提交的重新分配"
      >
        <div
          v-for="item in queuedReassignments"
          :key="item.input.id"
          class="flex min-w-0 items-center gap-2"
        >
          <span class="shrink-0 text-warning">{{ item.needsRetry ? '待重试' : '已排队' }}</span>
          <span class="min-w-0 flex-1 truncate text-muted-foreground">重新分配原消息</span>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            class="h-7"
            @click="removePendingGroupTurn(item.input.id)"
            >取消排队</Button
          >
        </div>
      </section>
      <div v-if="pendingGroupTurns.length && !sending" class="bot-reading-column flex justify-end">
        <Button size="sm" variant="outline" type="button" class="h-7" @click="drainGroupTurns(true)"
          >继续发送</Button
        >
      </div>
      <div v-if="visible && thinkingTurns.length" class="bot-reading-column">
        <BotThinkingIndicator
          v-for="turn in thinkingTurns"
          :key="turn.id"
          :stopping="turn.stopping"
          :acknowledgement="turn.acknowledgement"
          :status-text="turn.statusText"
        >
          <template #avatar>
            <BotAvatar :kind="turn.kind" :group="turn.group" :size="16" />
          </template>
        </BotThinkingIndicator>
      </div>
      <McpPicker
        ref="mcpPicker"
        :skill="selectedSkill"
        v-if="
          visible &&
          !groupSource &&
          !modelChoice &&
          !pendingWorktree &&
          (bot.kind !== BotKind.Group || (!audience && skillRecipients.length))
        "
        v-model="selectedMcp"
        :target="{ ownerId: bot.id, conversationId: currentThread }"
        :manual="bot.kind === BotKind.Group"
        :members="bot.kind === BotKind.Group ? skillRecipients : undefined"
        :disabled="preparingInput || sending"
      />
      <GroupSkillPicker
        v-if="visible && !groupSource && bot.kind === BotKind.Group && skillRecipients.length > 1"
        v-model="selectedSkill"
        :owner="bot.id"
        :conversation="currentThread"
        :recipients="skillRecipients"
        :disabled="preparingInput || sending"
      />
      <SkillPicker
        v-else-if="
          visible && !groupSource && (bot.kind !== BotKind.Group || skillRecipients.length === 1)
        "
        v-model="selectedSkill"
        class="bot-reading-column"
        :target="{
          ownerId: bot.id,
          conversationId: currentThread,
          memberId: bot.kind === BotKind.Group ? skillRecipients[0]?.id : undefined
        }"
        :disabled="preparingInput || sending"
      />
      <BotComposer
        :mcp-menu="mcpPicker?.menu"
        v-if="visible"
        ref="composer"
        v-model="draft"
        v-model:member-ids="memberIds"
        v-model:audience="audience"
        v-model:attachments="attachments"
        v-model:result-requested="resultRequested"
        :members="bot.kind === BotKind.Group ? members : undefined"
        :disabled="switching || pending || creating || settingsSaving || !!error"
        :busy="(sending && !canEditWhileSending) || preparingInput || !!acceptingResult"
        :waiting-permission="waitingPermission"
        :result-ready="resultReady"
        :quote="draftQuote"
        :suggested-member="suggestedMember"
        :can-stop-group="
          !!liveGroup?.dispatch &&
          (liveGroup.dispatch.phase === GroupPhase.Routing ||
            liveGroup.dispatch.phase === GroupPhase.Assigned ||
            liveGroup.dispatch.phase === GroupPhase.Reviewing)
        "
        :stopping-group="stoppingGroup"
        :group-source="groupSource"
        :requires-member="requiresGroupMember"
        :image-drafts="imageDrafts.entries"
        :active="visible"
        :command-connection="commandTarget"
        :commands="visibleCommands"
        :skill-scope="{
          workspaceId: pendingWorktree?.id || currentTask,
          botId: commandTarget?.id,
          ownerId: bot.id,
          conversationId: currentThread
        }"
        :worktree="currentTaskName"
        :file-scope="chatFileScope"
        :file-context="currentTask + '/' + (settingsView?.version ?? '')"
        @worktree="openTaskWorktree"
        @existing-worktree="openTaskWorktree(true)"
        @retry-image="imageDrafts.retry"
        @send="submitChat"
        @teach="configureAssistant"
        @stop-group="stopCurrentGroup"
        @clear-group-source="clearGroupSource"
        @clear-quote="clearDraftQuote"
        @locate-quote="draftQuote && locateSource(draftQuote)"
        @confirm-suggested-member="confirmSuggestedMember"
        @dismiss-suggested-member="suggestedMemberId = ''"
      />
      <CreateWorktreeDialog
        v-model:open="taskFormOpen"
        :projects="taskWorkspaces"
        :project-id="
          taskIsolation
            ? isolationProject
            : existingTaskForm
              ? currentTask
              : taskWorkspace(currentTask)?.worktree?.projectId
        "
        :initial-name="taskIsolation?.input.text || draft"
        :existing="existingTaskForm"
        :occupied-directory="taskIsolation?.conflict.directory"
        :occupied-launch="taskIsolation ? TaskLaunch.Send : undefined"
        bot
        @created="sendInTaskWorktree"
      />
    </section>
    <ConversationTestingPanel
      v-if="visible && testingOpen && currentThread"
      class="bot-testing-drawer"
      :key="currentThread"
      :group-id="bot.kind === BotKind.Group ? bot.id : undefined"
      :members="members"
      :kind="TestSource.Bot"
      :session-id="currentThread"
      @close="testingOpen = false"
      @task="emit('testingTask', $event)"
      @projects="emit('testingProjects')"
      @settings="emit('testingSettings')"
      @source="testingSource"
    />
    <BotConversationSettings
      v-if="visible && settingsOpen"
      :bot="bot"
      :view="settingsView"
      :loading="settingsLoading"
      :saving="settingsSaving"
      :blocked="sending || pending || creating || switching"
      :error="settingsError"
      @close="closeSettings()"
      @retry="loadSettings"
      @save="persistSettings"
      @configure="configureAssistant"
      @connection="emit('openSettings')"
    />
  </div>
</template>

<style scoped>
/* 测试侧栏从 Bot 操作区下方开始，右侧已为悬浮栏保留空间。 */
@media (min-width: 761px) {
  .bot-testing-drawer {
    margin-block-start: 71px;
  }
}
.bot-history-layout {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
}
@media (min-width: 1280px) {
  :global(
    body:has(.worktree-review-drawer[data-state='open']) .bot-history > :not(.bot-history-toolbar)
  ) {
    margin-inline-end: var(--worktree-review-width);
  }
}
.bot-history-body {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.bot-history-user-with-run {
  width: min(32rem, 100%);
}
.bot-history-highlight {
  outline: 2px solid var(--ring);
  outline-offset: 2px;
}
</style>
