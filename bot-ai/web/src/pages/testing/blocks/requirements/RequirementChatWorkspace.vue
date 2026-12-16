<script setup lang="ts">
/** AI 测试「需求转测试」工作区。协调会话、可见性轮询、测试点选择与既有编辑入口。 */
import { computed, nextTick, onScopeDispose, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { InputGroupAddon } from '@/components/ui/input-group'
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerViewport,
  provideMessageScroller
} from '@/components/ui/message-scroller'
import ConversationActionsMenu from '@/components/business/conversation/ConversationActionsMenu.vue'
import ConversationComposer from '@/components/business/conversation/ConversationComposer.vue'
import CliCommandMenu from '@/components/business/conversation/CliCommandMenu.vue'
import { attachmentAction } from '@/components/business/conversation/conversation-actions'
import ConversationFileCard from '@/components/business/conversation/ConversationFileCard.vue'
import ConversationFileIcon from '@/components/business/conversation/ConversationFileIcon.vue'
import WorkspaceFilePicker from '@/components/business/conversation/WorkspaceFilePicker.vue'
import {
  verifyWorkspaceFiles,
  WorkspaceFileOwner,
  type WorkspaceFileScope
} from '@/services/workspace-files'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
import { encodeAttachment } from '@/services/agent-attachments'
import { LocalRequestError } from '@/services/local-request'
import { testing } from '@/services/testing'
import {
  requirementChat,
  RequirementPointState,
  RequirementProgress,
  RequirementResult,
  type RequirementModelSelection,
  type RequirementPoint,
  type RequirementSession,
  type RequirementSummary
} from '@/services/requirement-chat'
import type { TestAsset, TestDevelopmentTask, TestProject } from '@/services/testing-types'
import RequirementChatHeader from './RequirementChatHeader.vue'
import RequirementIcon from './RequirementIcon.vue'
import RequirementMessages from './RequirementMessages.vue'
import RequirementPointPanel from './RequirementPointPanel.vue'
import RequirementRevisionDialog from './RequirementRevisionDialog.vue'
import RequirementSourceDialog from './RequirementSourceDialog.vue'
import './requirement-chat.css'

/** 需求会话普通局部浮层。 */
enum DialogKind {
  /** 会话历史。 */ History = 'history',
  /** 本轮分析章节。 */ Chapters = 'chapters',
  /** 关联同项目开发任务。 */ Link = 'link'
}

/** 项目入口负责 URL、任务列表与共享资产入口。 */
const props = defineProps<{
  /** 当前分析归属的测试项目。 */ project: TestProject
  /** 路由保存的会话 ID。 */ sessionId: string
  /** 页面处于当前工作台时才轮询。 */ active: boolean
  /** 可关联的同项目开发任务。 */ tasks: TestDevelopmentTask[]
}>()
/** 跨页动作继续由 AI 测试入口协调。 */
const emit = defineEmits<{
  /** 保存可恢复的会话路由。 */ session: [id: string]
  /** 打开用例或继续补齐，再返回当前会话。 */ asset: [
    asset: TestAsset,
    sessionId: string,
    complete: boolean
  ]
  /** 打开现有开发任务。 */ task: [id: string]
  /** 刷新原资产索引。 */ refresh: []
}>()

/** 当前已读回的持久会话。 */
const current = shallowRef<RequirementSession>()
/** 项目历史列表。 */
const history = shallowRef<RequirementSummary[]>([])
/** 首次或选择会话后的读取状态。 */
const loading = ref(false)
/** 当前单次写入或打开资产操作。 */
const busy = ref(false)
/** 需要处理的失败反馈。 */
const error = ref('')
/** 普通浮层。 */
const dialog = ref<DialogKind>()
/** 章节浮层的来源消息，空表示所有章节。 */
const chapterMessage = ref('')
/** 当前会话拟创建的任务名称。 */
const taskName = ref('')
/** 必须显式选择该项目已登记环境。 */
const taskEnv = ref('')
/** 同一事务创建并关联，失败保留输入。
 * @returns 关联完成后刷新任务列表，错误由会话统一展示。
 */
function createTask(): Promise<void> {
  return perform(async () => {
    const value = await ensureSession()
    const updated = await requirementChat.createTask(
      props.project.id,
      value.id,
      taskName.value,
      taskEnv.value,
      lifetime.signal
    )
    if (lifetime.signal.aborted) return
    install(updated)
    dialog.value = undefined
    taskName.value = ''
    taskEnv.value = ''
    emit('refresh')
  })
}
/** 当前选中的任务。 */
const targetTask = ref('')
/** 原件查看位置。 */
const sourceView = ref<{ id: string; line: number }>()
/** 打开需求原文时实际获得焦点的入口控件。 */
let sourceTrigger: HTMLElement | undefined
/** 用例差异或草稿预览。 */
const result = ref<{ pointId: string; original?: TestAsset; draft?: TestAsset; error: string }>()
/** 当前指定回复的业务规则。 */
const replyTo = ref('')
/** 输入正文。 */
const composerText = ref('')
/** 浏览器明确选中的文件。 */
const localFiles = shallowRef<File[]>([])
/** 当前会话的模型选择，未覆盖时跟随公共工作台默认。 */
const selectedModel = shallowRef<RequirementModelSelection>({ connection: '' })
/** 允许重试同一份文件和文字；编辑后清空。 */
let submissionID = ''
/** 手动收展优先于会话默认行为，切换会话时清除。 */
const panelOverride = ref<boolean>()
/** 窄屏独立覆盖面板是否展开。 */
const narrowOpen = ref(false)
/** 窄屏关闭测试点后恢复焦点的入口。 */
let narrowTrigger: HTMLElement | undefined
/** 从窄屏测试点准备进入对话的问题，面板释放焦点后才跳转。 */
let narrowAnswer: RequirementPoint | undefined
/** 一份明确选择只能在当前会话中使用。 */
const chosen = ref(new Set<string>())
/** 保留本次挂载期间各会话的勾选状态。 */
const chosenBySession = new Map<string, Set<string>>()
/** 当前会话内选择稍后回答的测试点。 */
const deferred = ref(new Set<string>())
/** 不阻塞输入的文件选择器。 */
const inputFiles = useTemplateRef<HTMLInputElement>('files')
/** 项目内文件选择和浏览器选择共用的界面入口。 */
const workspacePicker = useTemplateRef('workspacePicker')
/** 需求对话的加号入口，用于关闭附件面板后复位。 */
const workspaceActions = useTemplateRef('workspaceActions')
/** 当前需求对话支持工作台附件命令。 */
const actions = [
  attachmentAction((range) =>
    workspacePicker.value?.openSearch(
      '',
      range,
      range ? undefined : () => workspaceActions.value?.focus()
    )
  )
]
/** Go 通过测试项目识别当前关联工作区。 */
const fileScope = computed<WorkspaceFileScope>(() => ({
  owner: WorkspaceFileOwner.Requirement,
  id: props.project.id
}))
/** 会话或关联变化时立即放弃旧文件搜索。 */
const fileContext = computed(() => JSON.stringify([props.sessionId, props.project.workspaceId]))
/** 回复时聚焦输入控件。 */
const messageInput = useTemplateRef('messageInput')
/** 宽屏面板从内部关闭时，回到会话头部可继续操作。 */
const header = useTemplateRef('header')
/** 按 Bot 共用的滚动规则，仅在阅读末尾时跟随后续分析。 */
const { context: messageScrolling } = provideMessageScroller({ autoScroll: true })
/** 页面离开时取消客户端请求，本机后台仍持续处理。 */
const lifetime = new AbortController()
/** 丢弃写入前开始的旧轮询结果。 */
let ticket = 0

/** 选中的回复对象可能已由另一工作台确认。 */
const replyPoint = computed(() =>
  current.value?.points.find(
    (item) => item.id === replyTo.value && item.state !== RequirementPointState.Confirmed
  )
)
/** 首次提交后从居中输入进入会话布局。 */
const started = computed(() => !!current.value?.messages.length)
/** 尚未提交且已经读取完成时显示欢迎提示。 */
const welcome = computed(() => !loading.value && !started.value)
/** 空会话默认收起测试点，已提交会话默认打开。 */
const panelOpen = computed(() => panelOverride.value ?? started.value)
/** 空白会话复用入口名称，已提交的会话显示自己的标题。 */
const title = computed(() =>
  current.value?.title && current.value.title !== '新会话' ? current.value.title : '需求转测试'
)
/** 当前资料和关联源行号。 */
const original = computed(() =>
  current.value?.sources.find((item) => item.id === sourceView.value?.id)
)
/** 指定文件的章节。 */
const originalSections = computed(
  () => current.value?.sections.filter((item) => item.sourceId === original.value?.id) ?? []
)
/** 进度浮层的本轮章节。 */
const chapters = computed(() => {
  const message = current.value?.messages.find((item) => item.id === chapterMessage.value)
  return (
    current.value?.sections.filter(
      (item) => !message || message.sourceIds.includes(item.sourceId)
    ) ?? []
  )
})
/** Go 返回的实际已分析分段数量。 */
const analyzed = computed(
  () => chapters.value.filter((item) => item.progress === RequirementProgress.Ready).length
)
/** 当前已关联开发任务。 */
const linked = computed(() => props.tasks.find((task) => task.id === current.value?.taskId))
/** 编辑器和差异浮层使用最新规则状态。 */
const resultPoint = computed(() =>
  current.value?.points.find((point) => point.id === result.value?.pointId)
)
/** 右栏原文引用使用真实章节标题。 */
const sourceLabels = computed(
  () => new Map(current.value?.sections.map((item) => [item.id, item.title]) ?? [])
)

onScopeDispose(() => lifetime.abort())
watch(
  [composerText, localFiles, replyTo, selectedModel],
  () => {
    submissionID = ''
  },
  { flush: 'sync' }
)

/**
 * 安装读回的持久快照，忽略前一次切换或写入前的旧响应。
 * @param next 本机服务的实际会话。
 */
function install(next: RequirementSession): void {
  if (current.value?.id === next.id && current.value.revision > next.revision) return
  if (current.value?.id !== next.id) {
    chosen.value = new Set(chosenBySession.get(next.id))
    deferred.value = new Set()
  }
  const previous = current.value
  current.value = next
  if (
    previous?.id === next.id &&
    previous.points.some((point, index) => point.result !== next.points[index]?.result)
  )
    emit('refresh')
}

/**
 * 读取指定路由的会话或最近一次会话，局部错误保留输入。
 * @param id 当前路由 ID，空进入最近历史。
 * @param signal 当前读取生命周期。
 * @returns 完成此次读取或登记错误。
 */
async function read(id: string, signal: AbortSignal): Promise<void> {
  const requestTicket = ++ticket
  try {
    if (!id) {
      history.value = await requirementChat.list(props.project.id, signal)
      if (signal.aborted || requestTicket !== ticket) return
      const head = history.value[0]
      if (head) emit('session', head.id)
      return
    }
    const next = await requirementChat.get(props.project.id, id, signal)
    if (!signal.aborted && requestTicket === ticket) install(next)
  } catch (reason) {
    if (!signal.aborted && requestTicket === ticket && (!current.value || error.value === ''))
      error.value = reason instanceof Error ? reason.message : '无法读取需求会话。'
  }
}

watch(
  [() => props.active, () => props.sessionId],
  ([active, id], _before, cleanup) => {
    if (!active) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    const changed = current.value?.id !== id
    if (changed) {
      current.value = undefined
      panelOverride.value = undefined
      replyTo.value = ''
      composerText.value = ''
      localFiles.value = []
      selectedModel.value = { connection: '' }
      error.value = ''
      loading.value = true
    }
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
    /**
     * 只在可见会话连续读取，单次结束再调度后续读取。
     * @param first 当前路由是否首次执行。
     * @returns 当前读取结算。
     */
    async function cycle(first: boolean): Promise<void> {
      if (!busy.value || first) await read(id, controller.signal)
      if (controller.signal.aborted) return
      if (first) {
        loading.value = false
        if (changed && current.value) {
          const { connection, preferences } = current.value
          selectedModel.value = { connection, preferences }
        }
        if (changed) await scrollLatest()
      }
      if (id) timer = setTimeout(() => cycle(false), 1600)
    }
    return cycle(true)
  },
  { immediate: true }
)

/**
 * 新开会话或资料提交后将最新消息带入视野。
 * @returns 布局更新后完成定位。
 */
async function scrollLatest(): Promise<void> {
  await nextTick()
  messageScrolling.scrollToEnd()
}

/**
 * 统一处理页面内串行写入与版本冲突，保留失败输入。
 * @param action 会调用真实服务或打开已有资产的操作。
 * @returns 本次动作结算。
 */
async function perform(action: () => Promise<void>): Promise<void> {
  if (busy.value || lifetime.signal.aborted) return
  busy.value = true
  ticket++
  error.value = ''
  try {
    await action()
  } catch (reason) {
    if (!lifetime.signal.aborted) {
      error.value = reason instanceof Error ? reason.message : '需求会话操作未完成。'
      if (reason instanceof LocalRequestError && reason.status === 409 && current.value)
        await read(current.value.id, lifetime.signal)
    }
  } finally {
    if (!lifetime.signal.aborted) busy.value = false
  }
}

/**
 * 用户发起新会话。
 * @returns 独立空会话已保存后更新项目路由。
 */
function newSession(): Promise<void> {
  return perform(async () => {
    const next = await requirementChat.create(props.project.id, lifetime.signal)
    if (lifetime.signal.aborted) return
    replyTo.value = ''
    composerText.value = ''
    localFiles.value = []
    selectedModel.value = { connection: '' }
    panelOverride.value = undefined
    install(next)
    emit('session', next.id)
  })
}

/**
 * 空白会话首次提交时分配持久身份。
 * @returns 当前或刚登记的会话。服务失败时拒绝。
 */
async function ensureSession(): Promise<RequirementSession> {
  if (current.value) return current.value
  const next = await requirementChat.create(props.project.id, lifetime.signal)
  lifetime.signal.throwIfAborted()
  install(next)
  emit('session', next.id)
  return next
}

/** 接收浏览器或项目文件选择，应用需求对话的附件上限。
 * @param incoming 用户选中新文件。
 * @param replace 重新选择时替换的旧文件。
 * @returns 选择是否已经追加到当前草稿。
 */
function addFiles(incoming: readonly File[], replace?: File): boolean {
  if (busy.value || loading.value || replyPoint.value || !incoming.length) return false
  const files = [...localFiles.value.filter((file) => file !== replace), ...incoming]
  if (files.length > 32 || files.reduce((sum, file) => sum + file.size, 0) > 10 * 1024 * 1024) {
    error.value = '一次最多选择 32 份资料，合计不超过 10 MiB。'
    return false
  }
  localFiles.value = files
  error.value = ''
  return true
}

/** 系统多选确认后处理正文触发片段并还原焦点。
 * @param event 浏览器文件变更。
 * @returns 附件与焦点处理完毕。
 */
async function chooseFiles(event: Event): Promise<void> {
  if (!(event.target instanceof HTMLInputElement)) return
  const accepted = addFiles(Array.from(event.target.files ?? []))
  event.target.value = ''
  if (accepted) await workspacePicker.value?.finishBrowse()
  else await workspacePicker.value?.cancelBrowse()
}

/**
 * 提交已明确选择的资料或针对单一测试点的答案。
 * @returns 受理后清空输入。失败时保留原话和文件。
 */
function submit(): Promise<void> {
  if (
    loading.value ||
    workspacePicker.value?.open ||
    (!composerText.value.trim() && !localFiles.value.length)
  )
    return Promise.resolve()
  return perform(async () => {
    const signal = lifetime.signal
    const files = localFiles.value
    await verifyWorkspaceFiles(fileScope.value, files, signal)
    signal.throwIfAborted()
    const session = await ensureSession()
    const attachments = []
    for (const file of files) {
      try {
        attachments.push(await encodeAttachment(file, signal))
      } catch {
        signal.throwIfAborted()
        // 单个文件读取失败时由 Go 回显文件状态，其余资料仍可分析。
        attachments.push({ name: file.name, data: '' })
      }
    }
    submissionID ||= crypto.randomUUID()
    const next = await requirementChat.submit(
      props.project.id,
      session.id,
      {
        id: submissionID,
        text: composerText.value,
        replyTo: replyPoint.value?.id ?? '',
        ...selectedModel.value,
        attachments
      },
      signal
    )
    if (signal.aborted) return
    install(next)
    replyTo.value = ''
    composerText.value = ''
    localFiles.value = []
    await scrollLatest()
  })
}

/**
 * 保存本会话暂缓回答的选择。
 * @param id 要收起的具体问题。
 */
function deferQuestion(id: string): void {
  deferred.value = new Set([...deferred.value, id])
}

/**
 * 跳回原问题并聚焦带引用的输入区。
 * @param point 要回答的测试点。
 * @returns 视口及焦点已更新。
 */
async function answer(point: RequirementPoint): Promise<void> {
  if (narrowOpen.value) {
    narrowAnswer = point
    narrowOpen.value = false
    return
  }
  deferred.value.delete(point.id)
  replyTo.value = point.id
  await nextTick()
  document.getElementById(`requirement-question-${point.id}`)?.scrollIntoView({ block: 'nearest' })
  messageInput.value?.focus({ preventScroll: true })
}

/** 依照当前宽屏面板状态收展，保留本会话的手动选择。 */
function toggleDockedPoints(): void {
  if (panelOpen.value) closeDockedPoints()
  else panelOverride.value = true
}

/** 收起宽屏面板并把键盘焦点交还常驻入口。 */
function closeDockedPoints(): void {
  panelOverride.value = started.value ? false : undefined
  header.value?.focusPoints()
}

/**
 * 打开窄屏测试点并保存入口焦点。
 */
function openNarrowPanel(): void {
  narrowTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
  narrowOpen.value = true
}

/**
 * 关闭窄屏测试点后返回原入口或进入正在回答的问题。
 * @param event 浮层释放焦点时的事件。
 * @returns 焦点已更新。
 */
async function restoreNarrowFocus(event: Event): Promise<void> {
  event.preventDefault()
  const point = narrowAnswer
  const trigger = narrowTrigger
  narrowAnswer = undefined
  narrowTrigger = undefined
  if (point) await answer(point)
  else if (trigger?.isConnected) trigger.focus({ preventScroll: true })
}

/**
 * 打开原文定位。
 * @param id 原件身份。
 * @param line 引用的行号，缺省定位首段。
 */
function source(id: string, line = 0): void {
  if (!id) return
  sourceTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
  sourceView.value = { id, line }
}

/**
 * 关闭原文后恢复到具体引用按钮。
 * @param event 浮层释放焦点时的事件。
 */
function restoreSourceFocus(event: Event): void {
  event.preventDefault()
  if (sourceTrigger?.isConnected) sourceTrigger.focus({ preventScroll: true })
  sourceTrigger = undefined
}

/**
 * 回到当前会话中持久化的确认回复。
 * @param id 保存原话的消息 ID。
 */
function showConfirmation(id: string): void {
  const message = document.getElementById(`requirement-message-${id}`)
  message?.scrollIntoView({ block: 'center' })
  message?.focus({ preventScroll: true })
}

/**
 * 按具体规则找到对应的原件。
 * @param point 原文可追溯的测试点。
 */
function pointSource(point: RequirementPoint): void {
  const part = current.value?.sections.find((item) => item.id === point.sectionId)
  if (part) source(part.sourceId, point.line)
}

/**
 * 展示上传消息对应的真实章节进度。
 * @param id 资料提交身份。
 */
function showChapters(id: string): void {
  chapterMessage.value = id
  dialog.value = DialogKind.Chapters
}

/**
 * 从项目历史重新打开会话。
 * @returns 完成历史查询。
 */
function showHistory(): Promise<void> {
  dialog.value = DialogKind.History
  return perform(async () => {
    history.value = await requirementChat.list(props.project.id, lifetime.signal)
  })
}

/**
 * 在当前会话内保存勾选。确认与生成是两类动作，切换时清除另一类选择。
 * @param point 用户正在操作的测试点。
 * @param enabled 是否已选。
 */
function toggle(point: RequirementPoint, enabled: boolean): void {
  const compatible =
    current.value?.points.filter((item) => item.state === point.state).map((item) => item.id) ?? []
  const next = new Set([...chosen.value].filter((id) => compatible.includes(id)))
  if (enabled) next.add(point.id)
  else next.delete(point.id)
  chosen.value = next
  if (current.value) chosenBySession.set(current.value.id, next)
}

/**
 * 清除已提交的选择，防止规则确认后直接带入下一类操作。
 * @param ids 已提交的测试点。
 */
function clearChosen(ids: string[]): void {
  chosen.value = new Set([...chosen.value].filter((id) => !ids.includes(id)))
  if (current.value) chosenBySession.set(current.value.id, chosen.value)
}

/**
 * 提交用户审核过的明确预期。
 * @param ids 人员确认的测试点集合。
 * @returns 保存完成后刷新规则状态。
 */
function confirm(ids: string[]): Promise<void> {
  return perform(async () => {
    const value = current.value
    if (!value) return
    install(
      await requirementChat.confirm(
        props.project.id,
        value.id,
        value.revision,
        ids,
        lifetime.signal
      )
    )
    clearChosen(ids)
  })
}

/**
 * 批量起草或重试一条生成失败的规则。
 * @param ids 用户明确选择的已确认规则。
 * @returns 工作项受理后更新状态。
 */
function generate(ids: string[]): Promise<void> {
  return perform(async () => {
    const value = current.value
    if (!value) return
    install(
      await requirementChat.generate(
        props.project.id,
        value.id,
        value.revision,
        ids,
        selectedModel.value,
        lifetime.signal
      )
    )
    clearChosen(ids)
    await scrollLatest()
  })
}

/**
 * 只重试当前失败章节或澄清回复。
 * @param id 失败项身份。
 * @returns 已重新排队后的会话。
 */
function retry(id: string): Promise<void> {
  return perform(async () => {
    if (current.value)
      install(
        await requirementChat.retry(
          props.project.id,
          current.value.id,
          id,
          selectedModel.value,
          lifetime.signal
        )
      )
  })
}

/**
 * 关联同项目开发任务，保存结果回显任务名。
 * @returns 关联成功后关闭选择窗口。
 */
function linkTask(): Promise<void> {
  return perform(async () => {
    const value = await ensureSession()
    install(
      await requirementChat.link(props.project.id, value.id, targetTask.value, lifetime.signal)
    )
    dialog.value = undefined
    emit('refresh')
  })
}

/**
 * 从用例结果直接打开现有资产或显示草稿差异。
 * @param point 当前结果所对应的测试点。
 * @returns 实际读取完成后展示编辑或差异。
 */
function openResult(point: RequirementPoint): Promise<void> {
  return perform(async () => {
    if (!point.assetId || !current.value) return
    const project = props.project.id
    if (
      !point.priorAssetId &&
      (point.result === RequirementResult.Existing || point.result === RequirementResult.Incomplete)
    ) {
      const asset = await testing.projectAsset(project, point.assetId, lifetime.signal)
      if (!lifetime.signal.aborted)
        emit('asset', asset, current.value.id, point.result === RequirementResult.Incomplete)
      return
    }
    result.value = { pointId: point.id, error: '' }
    try {
      const [draft, originalAsset] = await Promise.all([
        testing.projectAsset(project, point.assetId, lifetime.signal),
        point.priorAssetId
          ? testing.projectAsset(project, point.priorAssetId, lifetime.signal)
          : undefined
      ])
      if (!lifetime.signal.aborted)
        result.value = { pointId: point.id, draft, original: originalAsset, error: '' }
    } catch (reason) {
      if (!lifetime.signal.aborted && result.value)
        result.value.error = reason instanceof Error ? reason.message : '无法读取建议草稿。'
    }
  })
}

/**
 * 保存复核后的修改为原用例新版本。
 * @param draftRevision 实际展示的建议稿修订。
 * @returns 成功后回显最新用例关联。
 */
function applyRevision(draftRevision: number): Promise<void> {
  return perform(async () => {
    const point = resultPoint.value
    if (!current.value || !point?.ruleRevision) return
    try {
      install(
        await requirementChat.apply(
          props.project.id,
          current.value.id,
          point.id,
          point.ruleRevision,
          draftRevision,
          lifetime.signal
        )
      )
      result.value = undefined
      emit('refresh')
    } catch (reason) {
      if (!lifetime.signal.aborted && result.value)
        result.value.error = reason instanceof Error ? reason.message : '无法应用修改草稿。'
    }
  })
}

/**
 * 对话内打开编辑器，保留回到本会话的位置。
 * @param asset 已读取的实际资产。
 */
function editFromDialog(asset: TestAsset): void {
  if (current.value)
    emit(
      'asset',
      asset,
      current.value.id,
      resultPoint.value?.result === RequirementResult.Incomplete
    )
}
</script>

<template>
  <section
    class="requirement-workspace"
    aria-label="需求转测试"
    :data-panel-open="panelOpen || undefined"
  >
    <RequirementChatHeader
      ref="header"
      v-model="selectedModel"
      :project-name="project.name"
      :title="title"
      :started="started"
      :task-name="linked?.name ?? ''"
      :count="current?.points.length ?? 0"
      :panel-open="panelOpen"
      :narrow-open="narrowOpen"
      :active="active"
      :disabled="busy || loading"
      @task="linked ? emit('task', linked.id) : (dialog = DialogKind.Link)"
      @points="toggleDockedPoints"
      @narrow-points="openNarrowPanel"
      @history="showHistory"
      @create="newSession"
    />
    <div v-if="error" class="border-b px-5 py-2 text-xs text-danger" role="alert">{{ error }}</div>
    <div class="requirement-body">
      <div class="requirement-conversation" :data-welcome="welcome || undefined">
        <MessageScroller v-show="!welcome" class="h-auto flex-1">
          <MessageScrollerViewport aria-label="需求对话正文">
            <p v-if="loading" class="p-5 text-xs text-muted-foreground" role="status">
              正在读取需求会话…
            </p>
            <RequirementMessages
              v-else
              :session="current"
              :busy="busy"
              :deferred="deferred"
              @source="source"
              @chapters="showChapters"
              @answer="answer"
              @defer="deferQuestion"
              @confirm="(point) => confirm([point.id])"
              @retry="retry"
              @result="openResult"
              @confirmation="showConfirmation"
            />
          </MessageScrollerViewport>
          <MessageScrollerButton size="sm">查看最新消息</MessageScrollerButton>
        </MessageScroller>
        <form class="requirement-composer-wrap" @submit.prevent="submit">
          <div v-if="welcome" class="requirement-welcome">
            <span class="requirement-symbol size-11 rounded-xl">
              <RequirementIcon name="sparkles" class="size-5" />
            </span>
            <h3>想把哪份需求转成测试？</h3>
            <p>
              粘贴需求，或用「＋」添加 Markdown 和原型图。测试助手会整理测试点并标出待确认的规则。
            </p>
          </div>
          <input
            ref="files"
            type="file"
            multiple
            accept=".md,.markdown,.png,.jpeg,.jpg,.gif"
            class="sr-only"
            tabindex="-1"
            aria-label="需求附件"
            @change="chooseFiles"
            @cancel="workspacePicker?.cancelBrowse()"
          />
          <ConversationComposer>
            <div
              v-if="replyPoint"
              class="flex items-center justify-between gap-2 rounded-md bg-secondary px-2 py-1 text-xs"
            >
              <span class="truncate">回复 · {{ replyPoint.title }}</span>
              <Button type="button" size="xs" variant="ghost" @click="replyTo = ''"
                >取消回复</Button
              >
            </div>
            <div v-if="localFiles.length" class="flex flex-wrap gap-2">
              <ConversationFileCard
                v-for="(file, index) in localFiles"
                :key="index"
                :file="file"
                :disabled="busy || loading"
                @remove="localFiles = localFiles.filter((_, i) => i !== index)"
                @reselect="workspacePicker?.openSearch($event)"
              />
            </div>
            <WorkspaceFilePicker
              ref="workspacePicker"
              v-model="composerText"
              :scope="fileScope"
              :context="fileContext"
              :files="localFiles"
              :accept="(file, replace) => addFiles([file], replace)"
              :disabled="busy || loading || !!replyPoint || !active"
              v-slot="{ open, controls: fileControls, activeOption: fileOption }"
              @browse="inputFiles?.click()"
            >
              <CliCommandMenu
                v-model="composerText"
                :actions="actions"
                :active="active"
                :disabled="open || busy || loading || !!replyPoint"
                v-slot="{ controls, activeOption }"
              >
                <ConversationTextInput
                  ref="messageInput"
                  v-model="composerText"
                  aria-label="需求对话输入"
                  aria-autocomplete="list"
                  :aria-controls="fileControls ?? controls"
                  :aria-activedescendant="fileOption ?? activeOption"
                  :disabled="busy || loading"
                  :send-on-enter="false"
                  rows="1"
                  class="min-h-5 px-0 text-[13px] leading-5"
                  :placeholder="
                    replyPoint ? '补充本条规则的验收预期' : '粘贴需求、说明测试范围，或补充验收条件'
                  "
                  @send="submit"
                />
              </CliCommandMenu>
            </WorkspaceFilePicker>
            <InputGroupAddon align="block-end" class="flex-wrap gap-3 p-0">
              <ConversationActionsMenu
                ref="workspaceActions"
                :actions="actions"
                :disabled="busy || loading || !!replyPoint"
              />
              <Button
                type="submit"
                size="sm"
                class="ml-auto rounded-md disabled:bg-hover disabled:text-muted-foreground disabled:opacity-100"
                aria-keyshortcuts="Control+Enter Meta+Enter"
                title="Ctrl 或 ⌘ + Enter 发送"
                :disabled="
                  busy ||
                  loading ||
                  workspacePicker?.open ||
                  (!composerText.trim() && !localFiles.length)
                "
              >
                <ConversationFileIcon name="send" />发送
              </Button>
            </InputGroupAddon>
          </ConversationComposer>
          <p class="mt-2 text-xs text-muted-foreground">Enter 换行 · Ctrl / ⌘ + Enter 发送</p>
        </form>
      </div>
      <RequirementPointPanel
        v-show="panelOpen"
        id="requirement-docked-points"
        :key="current?.id"
        class="requirement-wide-panel"
        :points="current?.points ?? []"
        :selected="chosen"
        :busy="busy"
        :source-labels="sourceLabels"
        @close="closeDockedPoints"
        @toggle="toggle"
        @source="pointSource"
        @clarify="answer"
        @confirm="confirm"
        @generate="generate"
        @result="openResult"
      />
    </div>
    <Dialog v-model:open="narrowOpen">
      <DialogContent
        class="inset-0 !flex h-dvh max-w-none translate-x-0 translate-y-0 !flex-col gap-0 rounded-none p-0 sm:max-w-none"
        :show-close-button="false"
        @close-auto-focus="restoreNarrowFocus"
      >
        <DialogTitle class="sr-only">测试点</DialogTitle
        ><DialogDescription class="sr-only">核对规则或选择生成用例。</DialogDescription>
        <RequirementPointPanel
          :points="current?.points ?? []"
          :selected="chosen"
          :busy="busy"
          :source-labels="sourceLabels"
          @close="narrowOpen = false"
          @toggle="toggle"
          @source="pointSource"
          @clarify="answer"
          @confirm="confirm"
          @generate="generate"
          @result="openResult"
        />
      </DialogContent>
    </Dialog>
    <Dialog
      :open="!!dialog"
      @update:open="
        (value) => {
          if (!value) dialog = undefined
        }
      "
    >
      <DialogContent class="max-h-[84dvh] overflow-auto sm:max-w-[480px]">
        <template v-if="dialog === DialogKind.History">
          <DialogTitle>历史会话</DialogTitle
          ><DialogDescription>{{ project.name }} · 最近更新</DialogDescription>
          <p v-if="!history.length && !busy" class="text-xs text-muted-foreground">
            当前项目还没有会话。
          </p>
          <div
            v-for="item in history"
            :key="item.id"
            class="flex items-center justify-between gap-2 rounded-md border bg-card p-3"
          >
            <span class="min-w-0 truncate text-sm">{{ item.title }}</span>
            <Button
              size="xs"
              variant="outline"
              :disabled="busy"
              @click="
                dialog = undefined;
                emit('session', item.id)
              "
              >打开会话</Button
            >
          </div>
        </template>
        <template v-else-if="dialog === DialogKind.Chapters">
          <DialogTitle>分析章节</DialogTitle
          ><DialogDescription>已分析 {{ analyzed }} / {{ chapters.length }} 章</DialogDescription>
          <div
            v-for="part in chapters"
            :key="part.id"
            class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 rounded-md border bg-card p-3"
          >
            <div>
              <button
                type="button"
                class="requirement-link break-all text-left font-medium"
                @click="source(part.sourceId, part.line)"
              >
                {{ part.title }}
              </button>
              <p v-if="part.error" class="text-xs text-danger">{{ part.error }}</p>
            </div>
            <Button
              v-if="part.progress === RequirementProgress.Failed"
              size="xs"
              variant="outline"
              :disabled="busy"
              @click="retry(part.id)"
              >重试本章</Button
            >
            <span v-else class="text-xs text-muted-foreground">{{
              part.progress === RequirementProgress.Ready ? '已分析' : '待分析'
            }}</span>
          </div>
        </template>
        <template v-else>
          <DialogTitle>关联开发任务</DialogTitle
          ><DialogDescription
            >{{ project.name }} · 关联后 Bot 和 Agent 可引用同一条规则。</DialogDescription
          >
          <label v-if="tasks.length" class="testing-field"
            >同项目开发任务
            <select v-model="targetTask" class="testing-select">
              <option value="" disabled>请选择开发任务</option>
              <option v-for="task in tasks" :key="task.id" :value="task.id">{{ task.name }}</option>
            </select>
          </label>
          <p v-else class="text-xs text-muted-foreground">可以在此创建首个开发任务。</p>
          <Button
            size="sm"
            class="justify-self-end"
            :disabled="busy || !targetTask"
            @click="linkTask"
            >关联此任务</Button
          >
          <div class="grid gap-2 border-t pt-3">
            <label class="testing-field"
              >新任务名称<input
                v-model.trim="taskName"
                class="testing-select"
                maxlength="80"
                placeholder="例如，订单取消与库存恢复"
            /></label>
            <label class="testing-field"
              >验收环境<select v-model="taskEnv" class="testing-select">
                <option value="" disabled>选择已登记环境</option>
                <option v-for="env in project.environments" :key="env.id" :value="env.id">
                  {{ env.name }}
                </option>
              </select></label
            >
            <Button size="sm" :disabled="busy || !taskEnv || !taskName" @click="createTask"
              >创建并关联任务</Button
            >
          </div>
        </template>
        <p v-if="error" class="text-xs text-danger" role="alert">{{ error }}</p>
      </DialogContent>
    </Dialog>
    <RequirementSourceDialog
      :source="original"
      :sections="originalSections"
      :line="sourceView?.line ?? 0"
      :url="
        original && current ? requirementChat.sourceURL(project.id, current.id, original.id) : ''
      "
      @close="sourceView = undefined"
      @close-auto-focus="restoreSourceFocus"
    />
    <RequirementRevisionDialog
      :point="resultPoint"
      :original="result?.original"
      :draft="result?.draft"
      :error="result?.error ?? ''"
      :busy="busy"
      @close="result = undefined"
      @edit="editFromDialog"
      @apply="applyRevision"
    />
  </section>
</template>
