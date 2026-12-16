<script setup lang="ts">
/** Agent 工作台入口。编排项目、会话标签、正文和公共浮层，跨区块动作按会话身份执行。 */
import type { McpSelection } from '@/services/mcp-center'
import McpPicker from '@/components/business/conversation/McpPicker.vue'
import SkillPicker from '@/components/business/conversation/SkillPicker.vue'
import type { SkillSelection } from '@/services/skill-center'
import {
  computed,
  defineAsyncComponent,
  inject,
  nextTick,
  onMounted,
  onScopeDispose,
  ref,
  useTemplateRef,
  watch
} from 'vue'
import { Ellipsis, FolderOpen, FolderPlus, Settings } from '@lucide/vue'
import { useMediaQuery } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import {
  AgentSessionKind,
  deleteAgentSession,
  readActiveAgentTerminals,
  readAgentSession,
  resumeAgentTerminal,
  type AgentConnection,
  type AgentSession
} from '@/services/agent'
import type { ModelChoice } from '@/components/business/conversation/model-choice'
import type { PermissionChoice } from '@/services/ai-permissions'
import {
  agentAttachmentUrl,
  encodeAttachment,
  readAttachmentFile
} from '@/services/agent-attachments'
import { NativeTerminalAction, NativeTerminalState, terminal } from '@/services/ai-native-terminal'
import { LocalRequestError } from '@/services/local-request'
import type { HistoryEntry } from '@/services/conversation-history'
import type { AIPreferences, Workspace } from '@/services/workbench-settings'
import { aiProviderLabels } from '@/pages/bot/data'
import { AiProvider, BotTurnState } from '@/pages/bot/types'
import HistoryPageControls from '@/components/business/conversation/HistoryPageControls.vue'
import ConversationTestingPanel from '@/components/business/testing/ConversationTestingPanel.vue'
import {
  TestSource,
  type TestDevelopmentTask,
  type TestRequirement
} from '@/services/testing-types'
import AgentIcon from './blocks/shared/AgentIcon.vue'
import AgentProjectList from './blocks/navigation/AgentProjectList.vue'
import {
  ReviewRecipientKind,
  type ReviewReceipt,
  type ReviewRecipient
} from '@/services/worktree-comments'
import { worktreeReceiptNavigation } from '@/components/business/workspace/reviewReceiptNavigation'
import WorktreeCommentHistory from '@/components/business/workspace/WorktreeCommentHistory.vue'
import WorktreeReviewDialog from '@/components/business/workspace/WorktreeReviewDialog.vue'
import CreateWorktreeDialog from '@/components/business/workspace/CreateWorktreeDialog.vue'
import TaskWorktreeCard from '@/components/business/workspace/TaskWorktreeCard.vue'
import {
  readWorkspaceConflict,
  removeTaskWorkspace,
  TaskLaunch,
  worktreeSourceFor,
  type WorkspaceConflict
} from '@/services/task-worktrees'
import AgentTabBar, { type AgentTerminalTab } from './blocks/navigation/AgentTabBar.vue'
import AgentProjectHeader from './blocks/project/AgentProjectHeader.vue'
import AgentProjectDialog from './blocks/project/AgentProjectDialog.vue'
import AgentHistoryDrawer from './blocks/history/AgentHistoryDrawer.vue'
import { verifyWorkspaceFiles, WorkspaceFileOwner } from '@/services/workspace-files'
import AgentComposer from './blocks/conversation/AgentComposer.vue'
import AgentConversation from './blocks/conversation/AgentConversation.vue'
import AgentArtifactPanel from './blocks/conversation/AgentArtifactPanel.vue'
import { AgentProjectAction, AgentTabKind } from './types'
import { useAgentWorkspace } from './composables/useAgentWorkspace'
import { useTerminalSelection } from './composables/useTerminalSelection'

/** xterm 只在用户第一次打开原生标签时加载。 */
const TerminalPanel = defineAsyncComponent(() => import('./blocks/terminal/AgentTerminalPanel.vue'))
/** 由外壳控制页面可见性及跨工作台定位。 */
const props = defineProps<{
  /** 当前工作台是否可见，隐藏时保留运行与草稿。 */ active: boolean
  /** 已由 Go 持久化的交接会话。 */ handoff?: AgentSession
  /** 宿主定位已保存的 Bot 会话。 */ locateBot: (entry: HistoryEntry) => Promise<void>
}>()
/** 通过共享浮动入口控制历史。 */
const historyOpen = defineModel<boolean>('historyOpen', { default: false })
/** 宿主处理全局设置和交接回执。 */
const emit = defineEmits<{
  /** 打开关联开发任务。 */ testingTask: [value: TestDevelopmentTask]
  /** 打开测试项目接入。 */ testingProjects: []
  /** 打开全局测试设置。 */ testingSettings: []
  /** 公共工作空间设置。 */ workspace: []
  /** 公共 AI 设置。 */ settings: []
  /** 外壳交接请求已被接收。 */ handoffOpened: [id: string]
  /** 当前工作台所选会话的真实 Agent 连接键，空值表示尚无选择。 */ selectedConnection: [key: string]
}>()
/** 页面生命周期用于本机文件与终端管理请求。 */ const life = new AbortController()
onScopeDispose(() => life.abort())
/** Go 项目、聊天和轮次协调状态。 */
const {
  sessions,
  workspaces,
  connections,
  workspaceId,
  currentId,
  connectionKey,
  current,
  openTabs,
  draft,
  turns,
  commands,
  earlier,
  newer,
  loadEarlier,
  loadNewer,
  running,
  visibleLive,
  loading,
  loadingTurns,
  busy,
  error,
  notice,
  load,
  refreshSession,
  refreshTurns,
  readReviewTurns,
  upsert,
  addProject,
  openSession,
  selectProject,
  closeTab,
  create,
  save,
  send,
  reconnectActive,
  stop,
  archive
} = useAgentWorkspace()
/** 窄屏使用覆盖式项目侧栏。 */ const narrow = useMediaQuery('(max-width: 640px)')
/** 当前输入独有的技能引用，确认受理后清除。 */
const selectedSkill = ref<SkillSelection>()
/** 随当前请求冻结的工具范围。 */
const selectedMcp = ref<McpSelection>()
/** 将当前接收者的工具目录交给同一会话的斜杠菜单。 */
const mcpPicker = useTemplateRef('mcpPicker')
/** 宽屏手动折叠。 */ const wideSidebar = ref(true)
/** 窄屏首次展开状态。 */ const narrowSidebar = ref(false)
/** 当前视口显示哪一种侧栏。 */
const sidebar = computed(() => (narrow.value ? narrowSidebar.value : wideSidebar.value))
/** 新建标签的浮层。 */ const adding = ref(false)
/** 正在配置独立任务的来源项目。 */ const worktreeProject = ref('')
/** 新建独立任务弹窗。 */ const creatingWorktree = ref(false)
/** 一次启动被拒绝时保存的输入及本次确认后要继续的操作。 */
const isolation = ref<{
  /** 服务核验的实际占用目录。 */ conflict: WorkspaceConflict
  /** 确认后新建聊天或终端。 */ launch: TaskLaunch
  /** 任务名从用户本次输入或原任务名取得。 */ name: string
  /** 原动作在新目录登记后继续。 */ run: () => Promise<void>
}>()
watch(creatingWorktree, (open) => {
  if (!open) isolation.value = undefined
})
/** 本次项目对话框动作。 */ const projectAction = ref<AgentProjectAction>()
/** 已打开终端及其原生身份。 */ const terminals = ref<AgentTerminalTab[]>([])
/** 当前浏览器或 MyGo 窗口上次选中的终端。 */
const terminalSelection = useTerminalSelection()
/** 从 Go 恢复初始标签后才写入窗口偏好。 */
const terminalsRestored = ref(false)
/** 当前选中的原生终端，空值展示聊天。 */ const terminalId = ref('')
/** 当前正在由 Go 恢复的归档，空值表示可发起恢复。 */ const resumingTerminal = ref('')
/** 按项目记住最后选择的终端。 */ const lastTerminal = new Map<string, string>()
/** 当前需要确认结束的原生标签。 */ const ending = ref<AgentTerminalTab>()
/** 当前需要确认归档或删除的会话。 */ const confirmSession = ref<{ id: string; remove: boolean }>()
/** 当前需要确认清理的独立任务。 */ const removingWorktree = ref<Workspace>()
/** 结束终端或删除记录的操作状态，未确认时保留原内容。 */ const confirming = ref(false)
/** 显式确认失败的公开提示。 */ const confirmationError = ref('')
/** 当前对话区域原生坐标缓存。 */ const positions = new Map<string, number>()
/** 当前对话列表滚动容器。 */ const body = useTemplateRef('body')
/** 草稿和操作完成时可将焦点恢复到编辑。 */ const composer = useTemplateRef('composer')
/** 附件以项目会话键隔离，不自动读取未选文件。 */ const attachments = ref<Record<string, File[]>>(
  {}
)
/** 每个草稿的在途原件读取，防止重复请求。 */
const attachmentLoads = new Map<string, Promise<void>>()
/** 用户为每个会话选择的本地模型覆盖。 */ const choices = ref<
  Record<string, AIPreferences | undefined>
>({})
/** 本窗口按会话保存的审批选择，切换标签时不会互相覆盖。 */
const permissions = ref<Record<string, PermissionChoice | undefined>>({})
/** 输入区准备用户选中文件期间阻止再次提交。 */ const preparing = ref<string[]>([])
/** 当前明确打开的文本产物路径。 */ const artifactPath = ref('')
/** 当前选择项目。 */ const project = computed(() =>
  workspaces.value.find((item) => item.id === workspaceId.value)
)
/** 项目内保持已打开的终端实例。 */ const projectTerminals = computed(() =>
  terminals.value.filter((item) => item.workspaceId === workspaceId.value)
)
/** 当前用来新建聊天的连接候选。 */
const options = computed(() =>
  connections.value.filter((item) => item.available && (!project.value || item.localWorkspace))
)
/** 实际可选的默认或用户选择选项。 */
const selectedConnection = computed(
  () =>
    options.value.find((item) => (item.id || item.provider) === connectionKey.value) ??
    options.value[0]
)
/** 当前会话的真实连接。 */
const connection = computed(() =>
  connections.value.find(
    (item) =>
      current.value &&
      (current.value.connectionId
        ? current.value.connectionId === item.id
        : !item.id && current.value.provider === item.provider)
  )
)
/** 消息中的工具和标签使用同一品牌。 */
const connectionLabel = computed(
  () =>
    connection.value?.name || (current.value ? aiProviderLabels[current.value.provider] : 'Agent')
)
/** 仅注册项目、已有会话与终端之一时才展示完整项目动作。 */
const initial = computed(
  () => !workspaces.value.length && !current.value && !terminals.value.length
)
/** 原生终端记录复用正文组件，继续发消息由仍打开的终端负责。 */
const terminalHistory = computed(() => current.value?.kind === AgentSessionKind.Terminal)
/** 可见正文与输入采用两种布局，空对话居中，回复从项目上下文下开始。 */
const chatting = computed(() => !!turns.value.length || !!visibleLive.value || loadingTurns.value)
/** 当前项目的工作区启动文字。 */
const prompts = [
  { label: '了解项目', icon: 'book', text: '请梳理这个项目的目录、主要模块和运行方式。' },
  { label: '定位问题', icon: 'find', text: '请帮我定位下列问题，并说明原因和验证步骤：' },
  { label: '编写功能', icon: 'code', text: '请在当前项目实现以下功能：' }
] as const

/** 更新当前视口的项目侧栏状态。
 * @param visible 是否展示。
 */
/** 需求与测试侧栏开关，切换标签时按实际会话重置。 */
const testingOpen = ref(false)
/** 终端当前归档身份，尚无归档时暂用持久进程会话 ID。 */
const testingTerminalId = computed(() => {
  const item = terminals.value.find((tab) => tab.id === terminalId.value)
  return item?.archiveId || item?.id || ''
})
/** 审查入口按当前真实聊天或终端来源绑定，归档可以恢复原 PTY。 */
const reviewRecipient = computed<ReviewRecipient | undefined>(() => {
  const tab = terminals.value.find((item) => item.id === terminalId.value)
  if (tab)
    return {
      kind: ReviewRecipientKind.Terminal,
      id: tab.id,
      connection: tab.connection.id || tab.connection.provider,
      archiveId: tab.archiveId ?? tab.id
    }
  const session = current.value
  if (!session) return undefined
  if (session.kind === AgentSessionKind.Terminal)
    return {
      kind: ReviewRecipientKind.Terminal,
      connection: session.connectionId || session.provider,
      archiveId: session.id
    }
  if (session.kind === AgentSessionKind.Chat)
    return { kind: ReviewRecipientKind.Agent, id: session.id }
  return undefined
})

/** 跨工作台的受理回执使用外壳导航。 */ const reviewNavigation = inject(worktreeReceiptNavigation)

/** 跳回受理的新 Agent 轮次，继续沿用标准事件和草稿。
 * @param result 由 Go 写入原会话后返回的回执。
 * @returns 会话已打开，流已结算或切走。
 */
async function openReviewReceipt(result: ReviewReceipt): Promise<void> {
  try {
    if (result.recipient.kind === ReviewRecipientKind.Bot) {
      await reviewNavigation?.open(result)
      return
    }
    const id = result.recipient.id
    if (result.recipient.kind !== ReviewRecipientKind.Agent || !id) return
    const session = await readAgentSession(id, life.signal)
    if (life.signal.aborted) return
    if (session.archived) {
      error.value = '原 Agent 会话已归档，可从历史恢复后查看批注轮次。'
      return
    }
    upsert(session)
    await showSession(id)
    await readReviewTurns(id, result.before)
    if (life.signal.aborted || currentId.value !== id) return
    const connecting = reconnectActive()
    await nextTick()
    const row = document.getElementById('agent-testing-source-' + result.batchId)
    row?.focus({ preventScroll: true })
    row?.scrollIntoView({ block: 'nearest' })
    await connecting
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法定位原会话'
  }
}

/** 按 Go 的实际登记打开同一个 PTY，退出后只允许恢复原归档。
 * @param target 用户在预览中确认的来源。
 * @returns 已打开或恢复的 PTY；验明身份失败时抛出错误。
 * @throws 归档或连接已不可用，或工作区被占用。
 */
async function openReviewTerminal(target: ReviewRecipient): Promise<void> {
  const workspace = project.value
  if (target.kind !== ReviewRecipientKind.Terminal || !workspace)
    throw new Error('原终端工作区已不可用')
  let native = (await readActiveAgentTerminals(life.signal)).find(
    (item) =>
      item.workspaceId === workspace.id &&
      item.connection === target.connection &&
      (item.id === target.id || (!!target.archiveId && item.archiveId === target.archiveId))
  )
  if (!native && target.archiveId) {
    const id = await resumeAgentTerminal(target.archiveId, life.signal)
    native = (await readActiveAgentTerminals(life.signal)).find(
      (item) =>
        item.id === id &&
        item.archiveId === target.archiveId &&
        item.workspaceId === workspace.id &&
        item.connection === target.connection
    )
  }
  if (!native || life.signal.aborted || project.value?.id !== workspace.id)
    throw new Error('无法接回原终端')
  const entry = native
  if (!terminals.value.some((item) => item.id === entry.id)) {
    const connection = connections.value.find(
      (item) => (item.id || item.provider) === entry.connection
    )
    terminals.value = terminals.value.filter(
      (item) => !entry.archiveId || (item.archiveId ?? item.id) !== entry.archiveId
    )
    terminals.value.push({
      id: entry.id,
      archiveId: entry.archiveId,
      attachOnly: true,
      workspaceId: workspace.id,
      root: workspace.root,
      connection: connection ?? { id: entry.connection, provider: entry.provider, name: '' }
    })
  }
  showTerminal(entry.id)
}

/** 具备结构化历史适配器的固定原生连接支持自动收集。 */
const testingTerminalStructured = computed(() => {
  const item = terminals.value.find((tab) => tab.id === terminalId.value)
  return item
    ? [AiProvider.Codex, AiProvider.Claude, AiProvider.Google].includes(item.connection.provider)
    : false
})
watch([currentId, terminalId, () => props.active], () => {
  testingOpen.value = false
})

/** 定位当前 Agent 可见的已提交输入。
 * @param source 已捕获的需求来源。
 */
function locateTestingSource(source: TestRequirement): void {
  const node = document.getElementById('agent-testing-source-' + source.id)
  if (!node) {
    error.value = '当前页未载入原消息，请在历史中查找。'
    return
  }
  node.scrollIntoView({ block: 'nearest' })
  node.focus({ preventScroll: true })
}

/** 更新宽屏或窄屏的左侧导航。
 * @param visible 是否展开项目导航。
 */
function setSidebar(visible: boolean): void {
  if (narrow.value) narrowSidebar.value = visible
  else wideSidebar.value = visible
}

/** 打开项目，恢复同一个项目的活跃聊天或终端。
 * @param id 本机登记项目 UUID 或空会话。
 * @param showTerminal 是否按最近页签恢复终端。
 * @returns 项目已选定。
 */
async function showProject(id: string, showTerminal = true): Promise<void> {
  terminalId.value = showTerminal ? (lastTerminal.get(id) ?? '') : ''
  await selectProject(id)
}

/** 界面选择已保存的聊天。
 * @param id 已保存的会话 UUID。
 * @returns 历史读取完成。
 */
async function showSession(id: string): Promise<void> {
  terminalId.value = ''
  narrowSidebar.value = false
  await openSession(id)
  if (currentId.value === id && current.value) await hydrateFiles(current.value)
  lastTerminal.delete(workspaceId.value)
}

/** 把历史详情切换到原终端或同一归档的新进程。
 * @returns Go 确认后连接原生进程，失败时保留历史和提示。
 */
async function continueTerminal(): Promise<void> {
  const archive = current.value
  if (archive?.kind !== AgentSessionKind.Terminal || resumingTerminal.value) return
  const selected = connection.value
  const root = project.value?.root ?? ''
  resumingTerminal.value = archive.id
  error.value = ''
  try {
    const id = await resumeAgentTerminal(archive.id, life.signal)
    if (life.signal.aborted) return
    if (!terminals.value.some((item) => item.id === id)) {
      terminals.value = terminals.value.filter((item) => (item.archiveId ?? item.id) !== archive.id)
      terminals.value.push({
        id,
        archiveId: archive.id,
        workspaceId: archive.workspaceId,
        root,
        connection: selected ?? {
          id: archive.connectionId ?? '',
          provider: archive.provider,
          name: ''
        }
      })
    }
    if (currentId.value === archive.id && !terminalId.value) showTerminal(id)
  } catch (failure) {
    if (!life.signal.aborted && currentId.value === archive.id) {
      const conflict = readWorkspaceConflict(failure)
      if (conflict && selected) {
        askIsolation(conflict, TaskLaunch.Terminal, archive.title, () =>
          addTab(selected, AgentTabKind.Terminal)
        )
        return
      }
      error.value = failure instanceof Error ? failure.message : '无法恢复原生终端'
    }
  } finally {
    if (!life.signal.aborted) resumingTerminal.value = ''
  }
}

/** 打开已保存的交接草稿或菜单栏选中的现有会话。终端优先接回原有进程。
 * @param item Go 核验的目标会话。
 * @returns 已载入原会话，或已尝试附着原运行中的终端。
 */
async function showHandoff(item: AgentSession): Promise<void> {
  upsert(item)
  adding.value = false
  await showSession(item.id)
  if (
    !life.signal.aborted &&
    currentId.value === item.id &&
    item.kind === AgentSessionKind.Terminal
  )
    await reconnectTerminals(item.id)
}

/** 选择本项目中已经打开的原生终端。
 * @param id 原生标签地址。
 */
function showTerminal(id: string): void {
  terminalId.value = id
  lastTerminal.set(workspaceId.value, id)
  narrowSidebar.value = false
}

/** 新建聊天或原生终端，终端始终关联明确登记的当前项目。
 * @param selected 当前可用的连接。
 * @param kind 标签呈现方式。
 * @returns 创建聊天的持久化已结束。
 */
async function addTab(selected: AgentConnection, kind: AgentTabKind): Promise<void> {
  if (kind === AgentTabKind.Terminal) {
    if (!selected.terminalAvailable) return
    const id = crypto.randomUUID()
    terminals.value.push({
      id,
      connection: selected,
      workspaceId: workspaceId.value,
      root: project.value?.root ?? ''
    })
    showTerminal(id)
  } else {
    const item = await create(selected)
    if (!item) return
    terminalId.value = ''
    lastTerminal.delete(item.workspaceId)
    await nextTick()
    composer.value?.focus()
  }
  adding.value = false
}

/** 使用新 CLI 在当前项目创建独立聊天，原标签的消息和在编辑的草稿按原 ID 保留。
 * @param choice 菜单明确应用到新标签的连接与选项。
 * @returns Go 创建会话后为其设置后续轮次偏好，创建失败由工作台显示。
 */
async function switchModelConnection(choice: ModelChoice): Promise<void> {
  const selected = options.value.find(
    (item) => item.provider === choice.provider && item.id === (choice.connectionId ?? '')
  )
  if (!selected || busy.value || visibleLive.value) return
  const item = await create(selected)
  if (!item) return
  choices.value[item.id] = choice.preferences
  await nextTick()
  if (item.id === currentId.value && !terminalId.value) composer.value?.focus()
}

/** 从侧栏打开指定项目的新标签选择器。
 * @param id 明确选择的项目。
 * @returns 项目激活后显示选择器。
 */
async function projectTab(id: string): Promise<void> {
  await showProject(id, false)
  narrowSidebar.value = false
  adding.value = true
}

/** 打开来源项目的独立任务表单。
 * @param id 已登记的原项目。
 */
function openWorktreeForm(id: string): void {
  isolation.value = undefined
  worktreeProject.value = id
  creatingWorktree.value = true
}

/** 被拒绝的执行需要用户确认，取消后下次启动重新检查。
 * @param conflict Go 返回的实际目录。
 * @param launch 确认后的动作类型。
 * @param name 对话输入或当前任务名。
 * @param run 登记新工作区后续接的动作。
 */
function askIsolation(
  conflict: WorkspaceConflict,
  launch: TaskLaunch,
  name: string,
  run: () => Promise<void>
): void {
  if (creatingWorktree.value) return
  worktreeProject.value = worktreeSourceFor(workspaces.value, conflict)
  isolation.value = { conflict, launch, name, run }
  creatingWorktree.value = true
}

/** 丢弃未获受理的终端标签，保留原有进程并询问是否独立启动。
 * @param tab 未创建进程的标签。
 * @param conflict Go 返回的占用原因。
 */
function terminalOccupied(tab: AgentTerminalTab, conflict: WorkspaceConflict): void {
  const selected = connections.value.find(
    (item) => item.id === tab.connection.id && item.provider === tab.connection.provider
  )
  terminals.value = terminals.value.filter((item) => item.id !== tab.id)
  if (lastTerminal.get(tab.workspaceId) === tab.id) lastTerminal.delete(tab.workspaceId)
  if (terminalId.value === tab.id) terminalId.value = ''
  if (selected)
    askIsolation(conflict, TaskLaunch.Terminal, project.value?.name ?? '', () =>
      addTab(selected, AgentTabKind.Terminal)
    )
}

/** 在当前独立任务下打开验证终端。
 * @returns 所选连接的终端已登记或弹出连接选择。
 */
async function openWorktreeTerminal(): Promise<void> {
  const selected =
    options.value.find(
      (item) => (item.id || item.provider) === connectionKey.value && item.terminalAvailable
    ) ?? options.value.find((item) => item.terminalAvailable)
  if (selected) await addTab(selected, AgentTabKind.Terminal)
  else adding.value = true
}

/** 进入服务新登记的独立任务并启动相应操作。
 * @param item 已登记的任务工作区。
 * @param launch 聊天或终端的显式选择。
 * @returns 项目切换和相应会话初始化完成。
 */
async function enterWorktree(item: Workspace, launch: TaskLaunch): Promise<void> {
  const pending = isolation.value
  isolation.value = undefined
  await savedProject(item)
  narrowSidebar.value = false
  if (pending) await pending.run()
  else if (launch === TaskLaunch.Terminal) await openWorktreeTerminal()
  else if (selectedConnection.value) await addTab(selectedConnection.value, AgentTabKind.Chat)
  else adding.value = true
}

/** 启动区按当前已选择的连接新建聊天。
 * @returns 已保存并聚焦新聊天。
 */
async function start(): Promise<void> {
  if (selectedConnection.value) await addTab(selectedConnection.value, AgentTabKind.Chat)
}

/** 用户明确创建或登记项目后进入该项目。
 * @param item Go 已登记的新项目。
 * @returns 切换到新项目完成。
 */
async function savedProject(item: Workspace): Promise<void> {
  projectAction.value = undefined
  addProject(item)
  await showProject(item.id, false)
  narrowSidebar.value = false
}

/** 为当前任务打开显式确认，保留全部聊天记录。 */
function askRemoveWorktree(): void {
  if (!project.value?.worktree) return
  confirmationError.value = ''
  removingWorktree.value = project.value
}

/** 请求 Go 清理检出，完成后切回原项目。
 * @returns 清理结果或原项目中的可读失败原因。
 */
async function removeWorktree(): Promise<void> {
  const item = removingWorktree.value
  if (!item?.worktree || confirming.value) return
  confirming.value = true
  confirmationError.value = ''
  try {
    await removeTaskWorkspace(item.id, life.signal)
    if (life.signal.aborted) return
    removingWorktree.value = undefined
    await load()
    await showProject(item.worktree.projectId, false)
  } catch (failure) {
    if (!life.signal.aborted)
      confirmationError.value = failure instanceof Error ? failure.message : '无法清理独立工作区'
  } finally {
    confirming.value = false
  }
}

/** 先结束原进程再移除标签；找不到该 UUID 时表示原进程已释放。
 * @returns 本机确认或可见的失败提示。
 */
async function endTerminal(): Promise<void> {
  const tab = ending.value
  if (!tab || confirming.value) return
  confirming.value = true
  confirmationError.value = ''
  try {
    try {
      const key = tab.connection.id || tab.connection.provider
      const view = await terminal(key, tab.id, NativeTerminalAction.Stop, life.signal)
      if (view.state === NativeTerminalState.Running || view.state === NativeTerminalState.Starting)
        throw new Error('本机终端尚未确认退出，请稍后重试。')
      if (view.historyRevision > 0) {
        const archive = tab.archiveId ?? tab.id
        await refreshSession(archive)
        if (currentId.value === archive && !terminalId.value) await refreshTurns(archive)
      }
    } catch (failure) {
      if (!(failure instanceof LocalRequestError && failure.status === 404)) throw failure
    }
    if (life.signal.aborted) return
    terminals.value = terminals.value.filter((item) => item.id !== tab.id)
    if (lastTerminal.get(tab.workspaceId) === tab.id) lastTerminal.delete(tab.workspaceId)
    if (terminalId.value === tab.id) terminalId.value = ''
    ending.value = undefined
  } catch (failure) {
    if (!life.signal.aborted)
      confirmationError.value = failure instanceof Error ? failure.message : '未能结束原生终端'
  } finally {
    confirming.value = false
  }
}

/** 已确认终态后用新 UUID 开一个终端，同标签不会恢复成另外的进程。
 * @param tab 已退出的原生标签。
 * @returns 新终端标签已创建。
 */
async function restartTerminal(tab: AgentTerminalTab): Promise<void> {
  const selected = connections.value.find(
    (item) => item.id === tab.connection.id && item.provider === tab.connection.provider
  )
  if (!selected?.terminalAvailable) return
  terminals.value = terminals.value.filter((item) => item.id !== tab.id)
  await addTab(selected, AgentTabKind.Terminal)
}

/** 从本机恢复首次进入的交接草稿文件。
 * @param session Go 持有文件清单的目标聊天。
 * @returns 附件加载结束。
 */
async function hydrateFiles(session: AgentSession): Promise<void> {
  if (attachments.value[session.id] || !session.draftAttachments.length) return
  const existing = attachmentLoads.get(session.id)
  if (existing) return existing
  const request = Promise.all(
    session.draftAttachments.map((file) =>
      readAttachmentFile(agentAttachmentUrl(session.id, file.id), file, life.signal)
    )
  )
    .then((files) => {
      if (!life.signal.aborted)
        attachments.value[session.id] = [...files, ...(attachments.value[session.id] ?? [])]
    })
    .catch((failure) => {
      if (!life.signal.aborted && currentId.value === session.id)
        error.value = failure instanceof Error ? failure.message : '无法恢复交接文件'
    })
    .finally(() => attachmentLoads.delete(session.id))
  attachmentLoads.set(session.id, request)
  return request
}

/** 浏览器解码用户选中的有界文本；只有明确发送后传给 Go。
 * @returns 正文开始发送或显示可见校验信息。
 */
async function submit(): Promise<void> {
  const target = current.value
  if (
    !target ||
    running.value[target.id] ||
    preparing.value.includes(target.id) ||
    loadingTurns.value
  )
    return
  const id = target.id
  const original = draft.value
  const selected = connection.value
  const preferences = choices.value[id]
  const chosenPermission = permissions.value[id]
  const permission = chosenPermission && {
    optionId: chosenPermission.optionId,
    value: chosenPermission.value
  }
  preparing.value.push(id)
  try {
    await hydrateFiles(target)
    if (target.draftAttachments.length && !attachments.value[id]) return
    const files = attachments.value[id] ?? []
    await verifyWorkspaceFiles({ owner: WorkspaceFileOwner.Agent, id }, files, life.signal)
    if (life.signal.aborted || currentId.value !== id) return
    const uploads = await Promise.all(files.map((file) => encodeAttachment(file, life.signal)))
    if (life.signal.aborted || currentId.value !== id) return
    const skillAtSubmit = selectedSkill.value
    const mcpAtSubmit = selectedMcp.value
    const conflict = await send(
      target,
      original.trim(),
      original,
      preferences,
      permission,
      uploads,
      skillAtSubmit,
      mcpAtSubmit,
      () => {
        if (currentId.value === id) {
          selectedSkill.value = undefined
          selectedMcp.value = undefined
        }
        attachments.value[id] = (attachments.value[id] ?? []).filter(
          (file) => !files.includes(file)
        )
      }
    )
    if (conflict && selected) {
      askIsolation(conflict, TaskLaunch.Chat, original.trim() || target.title, async () => {
        const next = await create(selected)
        if (!next) return
        draft.value = original
        attachments.value[next.id] = files
        choices.value[next.id] = preferences
        permissions.value[next.id] = chosenPermission
        // 独立检出可能没有原选中的文件，先让草稿卡片标明需要重新选择。
        try {
          await verifyWorkspaceFiles(
            { owner: WorkspaceFileOwner.Agent, id: next.id },
            files,
            life.signal
          )
        } catch (failure) {
          if (!life.signal.aborted && currentId.value === next.id)
            error.value = failure instanceof Error ? failure.message : '无法读取附件'
          return
        }
        if (life.signal.aborted || currentId.value !== next.id) return
        if (skillAtSubmit || mcpAtSubmit) {
          error.value = '切换工作区后请重新确认技能和工具'
          return
        }
        const occupied = await send(
          next,
          original.trim(),
          original,
          preferences,
          permission,
          uploads,
          undefined,
          undefined,
          () => {
            attachments.value[next.id] = (attachments.value[next.id] ?? []).filter(
              (file) => !files.includes(file)
            )
          }
        )
        if (occupied) error.value = '独立工作区已被占用，请再次尝试发送。'
      })
    }
  } catch (failure) {
    if (!life.signal.aborted && currentId.value === id)
      error.value = failure instanceof Error ? failure.message : '无法读取附件'
  } finally {
    preparing.value = preparing.value.filter((value) => value !== id)
  }
}

/** 快捷任务只填入草稿，用户确认后才真正发送。
 * @param text 由用户选择的提示文本。
 * @returns 已定位到输入区。
 */
async function preparePrompt(text: string): Promise<void> {
  if (!current.value) await start()
  if (!current.value) return
  draft.value = draft.value.trim() ? draft.value + '\n' + text : text
  await nextTick()
  composer.value?.focus()
}

/** 打开 Bot 历史或恢复已归档的 Agent 聊天。
 * @param row 历史行持有真实来源身份。
 * @returns 目标会话已定位。
 * @throws 用户确认未获得服务回执。
 */
async function locateHistory(row: {
  id: string
  agent?: AgentSession
  bot?: HistoryEntry
}): Promise<void> {
  if (row.bot) {
    await props.locateBot(row.bot)
    return
  }
  if (row.agent?.archived && !(await archive(row.id, false)))
    throw new Error(error.value || '无法恢复归档')
  await showSession(row.id)
}

/** 用户二次确认后归档或删除已保存记录。
 * @returns 操作成功才关闭确认窗口。
 */
async function applySessionAction(): Promise<void> {
  const action = confirmSession.value
  if (!action || confirming.value) return
  confirming.value = true
  confirmationError.value = ''
  try {
    if (action.remove) {
      await deleteAgentSession(action.id, life.signal)
      if (life.signal.aborted) return
      await closeTab(action.id)
      sessions.value = sessions.value.filter((item) => item.id !== action.id)
      delete attachments.value[action.id]
      delete choices.value[action.id]
      delete permissions.value[action.id]
    } else if (!(await archive(action.id, true))) {
      throw new Error(error.value || '无法归档对话')
    }
    confirmSession.value = undefined
  } catch (failure) {
    if (!life.signal.aborted)
      confirmationError.value = failure instanceof Error ? failure.message : '会话操作失败'
  } finally {
    confirming.value = false
  }
}

/** 关闭文件视图，由面板释放相应读取。 */
function closeArtifact(): void {
  artifactPath.value = ''
}

/** 保留终端历史目录，已打开的对应正文同步刷新等待或中断状态。
 * @param item 原生终端确认持久化的会话。
 * @returns 已同步当前可见的会话正文。
 */
async function syncTerminalHistory(item: AgentSession): Promise<void> {
  upsert(item)
  if (currentId.value === item.id && !terminalId.value) await refreshTurns(item.id)
}

/** 切换正文页后，从当前页的第一条记录开始阅读。
 * @param read 读取更早或较新的页。
 * @returns 当前页读取和滚动定位完成。
 */
async function moveTurns(read: () => Promise<boolean>): Promise<void> {
  const owner = currentId.value
  if (!(await read())) return
  await nextTick()
  if (currentId.value === owner && body.value) body.value.scrollTop = 0
}

/** 保存当前聊天滚动位置，回到原标签时恢复。 */
function rememberScroll(): void {
  if (body.value && currentId.value && !terminalId.value)
    positions.set(currentId.value, body.value.scrollTop)
}

/** 回到 Agent 时从 Go 发现原有终端，用本地偏好还原桌面选择。 */
async function initialize(): Promise<void> {
  await load()
  if (life.signal.aborted || error.value) return
  await Promise.all([reconnectTerminals(), reconnectActive()])
}

/** 将服务内活动的 PTY 映射到项目，只读接回原进程。
 * @param archiveId 指定菜单栏定位的会话 UUID，缺省时沿用桌面窗口上次选择。
 * @returns 活动终端目录已刷新，失败时在当前工作台展示原因。
 */
async function reconnectTerminals(archiveId = ''): Promise<void> {
  const initialSelection = currentId.value
  try {
    const active = await readActiveAgentTerminals(life.signal)
    if (life.signal.aborted) return
    for (const entry of active) {
      if (terminals.value.some((item) => item.id === entry.id)) continue
      const connection = connections.value.find(
        (item) => (item.id || item.provider) === entry.connection
      )
      const workspace = workspaces.value.find((item) => item.id === entry.workspaceId)
      terminals.value.push({
        id: entry.id,
        archiveId: entry.archiveId,
        attachOnly: true,
        connection: connection ?? { id: entry.connection, provider: entry.provider, name: '' },
        workspaceId: workspace?.id ?? '',
        root: workspace?.root ?? ''
      })
    }
    const preferred = terminalSelection.read()
    const selected = archiveId
      ? terminals.value.find(
          (tab) => tab.archiveId === archiveId && active.some((entry) => entry.id === tab.id)
        )
      : (terminals.value.find((tab) => tab.id === preferred) ?? terminals.value[0])
    const canRestore = !terminalId.value && !props.handoff && currentId.value === initialSelection
    if (selected && (archiveId ? currentId.value === archiveId : canRestore)) {
      await showProject(selected.workspaceId, false)
      if (!life.signal.aborted) showTerminal(selected.id)
    }
    terminalsRestored.value = !life.signal.aborted
  } catch (failure) {
    if (!life.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法接回原生终端'
  }
}

onMounted(initialize)
watch(
  [terminalId, terminalsRestored],
  ([selected, restored]) => {
    if (restored) terminalSelection.save(selected)
  },
  { flush: 'sync' }
)
watch(
  () => props.active,
  (active) => {
    if (active) return load()
  }
)
watch(
  () => props.handoff,
  async (item) => {
    if (!item) return
    await showHandoff(item)
    emit('handoffOpened', item.id)
  },
  { immediate: true }
)
watch(
  [() => reviewNavigation?.pending.value, () => props.active, loading],
  ([value, active, pending]) => {
    if (!value || !active || pending || value.recipient.kind !== ReviewRecipientKind.Agent) return
    reviewNavigation?.accept(value)
    return openReviewReceipt(value)
  },
  { immediate: true, flush: 'post' }
)
watch(
  [current, terminalId, terminals, () => props.active],
  ([session, terminal, items, active]) => {
    if (!active) return
    const terminalConnection = terminal
      ? items.find((item) => item.id === terminal)?.connection
      : undefined
    const key = terminalConnection
      ? terminalConnection.id || terminalConnection.provider
      : session?.connectionId || session?.provider || ''
    emit('selectedConnection', key)
  },
  { immediate: true }
)
watch(current, (session) => {
  if (session) return hydrateFiles(session)
})
watch([currentId, terminalId], async () => {
  closeArtifact()
  await nextTick()
  if (body.value) body.value.scrollTop = positions.get(currentId.value) ?? body.value.scrollHeight
})
watch(
  [
    turns,
    () => visibleLive.value?.reply,
    () => visibleLive.value?.native?.question,
    () => visibleLive.value?.native?.executionRecords
  ],
  async () => {
    const element = body.value
    if (!element || element.scrollHeight - element.clientHeight - element.scrollTop > 96) return
    await nextTick()
    if (body.value === element) element.scrollTop = element.scrollHeight
  }
)
watch([ending, confirmSession], () => {
  confirmationError.value = ''
})
</script>

<template>
  <div class="agent-page">
    <button
      v-if="narrow && sidebar"
      type="button"
      class="absolute inset-0 z-4 bg-background/65"
      aria-label="关闭项目导航"
      @click="setSidebar(false)"
    />
    <AgentProjectList
      v-show="sidebar"
      :projects="workspaces"
      :sessions="sessions"
      :active="terminalId || currentId"
      :workspace="workspaceId"
      :active-page="active"
      :runs="running"
      @project="showProject"
      @select="showSession"
      @create="projectTab"
      @worktree="openWorktreeForm"
      @configure="projectAction = $event"
      @settings="emit('workspace')"
      @collapse="setSidebar(false)"
      @expand="setSidebar(true)"
    />
    <main class="agent-workspace" aria-label="Agent 工作台">
      <AgentTabBar
        v-model:open="adding"
        :chats="openTabs"
        :terminals="projectTerminals"
        :connections="connections"
        :active="active"
        :selected="terminalId || currentId"
        :terminal-selected="!!terminalId"
        :collapsed="!sidebar"
        :project="!!project"
        :empty="initial"
        :busy="busy || loading"
        @chat="showSession"
        @terminal="showTerminal"
        @close-chat="closeTab"
        @close-terminal="ending = terminals.find((item) => item.id === $event)"
        @create="addTab"
        @settings="emit('settings')"
        @expand="setSidebar(true)"
      >
        <template #project-actions>
          <WorktreeReviewDialog
            v-if="project && (!project.worktree || !!terminalId || !(turns.length || visibleLive))"
            :source="project"
            :workspaces="workspaces"
            :recipient="reviewRecipient"
            :open-terminal="openReviewTerminal"
            @receipt="openReviewReceipt"
          />
          <DropdownMenu v-if="project?.worktree">
            <DropdownMenuTrigger as-child>
              <Button variant="ghost" size="icon-sm" aria-label="独立工作区操作">
                <Ellipsis />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem @select="askRemoveWorktree">清理独立工作区</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </template>
      </AgentTabBar>
      <div v-show="terminalId" class="agent-terminal-layout">
        <TerminalPanel
          v-for="tab in terminals"
          v-show="terminalId === tab.id && tab.workspaceId === workspaceId"
          :key="tab.id"
          :id="tab.id"
          :archive-id="tab.archiveId"
          :attach-only="tab.attachOnly"
          :connection="tab.connection.id || tab.connection.provider"
          :label="tab.connection.name || aiProviderLabels[tab.connection.provider]"
          :workspace="tab.workspaceId"
          :path="tab.root"
          :active="active && terminalId === tab.id && tab.workspaceId === workspaceId"
          @restart="restartTerminal(tab)"
          @history="syncTerminalHistory"
          @occupied="terminalOccupied(tab, $event)"
        >
          <template #testing-action
            ><Button
              size="sm"
              :variant="testingOpen ? 'default' : 'outline'"
              :aria-expanded="testingOpen"
              @click="testingOpen = !testingOpen"
              >需求与测试</Button
            ></template
          >
        </TerminalPanel>
        <ConversationTestingPanel
          v-if="active && testingOpen && testingTerminalId"
          :key="testingTerminalId"
          :kind="TestSource.Terminal"
          :session-id="testingTerminalId"
          :terminal-structured="testingTerminalStructured"
          @close="testingOpen = false"
          @task="emit('testingTask', $event)"
          @projects="emit('testingProjects')"
          @settings="emit('testingSettings')"
        />
      </div>
      <template v-if="!terminalId">
        <AgentProjectHeader
          :model-value="choices[currentId]"
          @update:model-value="
            (choice) => ((choices[currentId] = choice), (permissions[currentId] = undefined))
          "
          :name="project?.name || 'Agent 工作台'"
          :root="project?.root || ''"
          :session="current"
          :connection="connection"
          :connections="options"
          :preload="active && !loading"
          :creating="busy"
          :running="!!visibleLive"
          :has-project="!!project"
          :resuming-terminal="!!resumingTerminal"
          @create="adding = true"
          @settings="emit('settings')"
          @archive="confirmSession = { id: currentId, remove: false }"
          @resume-terminal="continueTerminal"
          @switch-connection="switchModelConnection"
        >
          <template #testing-action
            ><Button
              v-if="current && !terminalHistory"
              size="sm"
              :variant="testingOpen ? 'default' : 'outline'"
              :aria-expanded="testingOpen"
              @click="
                closeArtifact();
                testingOpen = !testingOpen
              "
              >需求与测试</Button
            ></template
          >
        </AgentProjectHeader>
        <div
          v-if="error"
          class="agent-reading flex items-center gap-2 text-xs text-danger"
          role="alert"
        >
          <p>{{ error }}</p>
          <Button v-if="!connections.length" variant="ghost" size="xs" @click="load">重试</Button>
        </div>
        <div class="agent-chat-layout">
          <div class="flex min-h-0 min-w-0 flex-1 flex-col">
            <div v-if="loading && !connections.length" class="agent-welcome" role="status">
              正在读取本机工作台…
            </div>
            <div v-else-if="!current" class="agent-welcome">
              <h1>{{ project ? '想在这个项目中完成什么？' : '从一个本地目录开始' }}</h1>
              <p>
                {{
                  project
                    ? 'Agent 会在 ' + project.name + ' 目录中处理你的任务。'
                    : '创建新项目，或打开电脑里已有的文件夹。'
                }}
              </p>
              <div v-if="!project" class="agent-start-actions">
                <Button @click="projectAction = AgentProjectAction.Create"
                  ><FolderPlus />新建项目</Button
                >
                <Button variant="outline" @click="projectAction = AgentProjectAction.Open"
                  ><FolderOpen />打开本地文件夹</Button
                >
              </div>
              <div
                v-if="options.length"
                class="flex flex-wrap items-center justify-center gap-2"
                :class="!project ? 'mt-1' : 'agent-start-actions'"
              >
                <SettingsSelect
                  label="CLI 连接"
                  :model-value="selectedConnection?.id || selectedConnection?.provider || ''"
                  :options="
                    options.map((item) => ({
                      value: item.id || item.provider,
                      label: item.name || aiProviderLabels[item.provider]
                    }))
                  "
                  @update:model-value="connectionKey = $event"
                />
                <Button
                  :variant="project ? 'default' : 'ghost'"
                  :disabled="busy || loading"
                  @click="start"
                  >新建对话</Button
                >
              </div>
              <Button
                v-else-if="project"
                class="agent-start-actions"
                variant="outline"
                @click="emit('settings')"
                ><Settings />配置 Agent CLI</Button
              >
            </div>
            <template v-else>
              <div
                v-if="chatting"
                ref="body"
                class="scrollbar-visible scrollbar-slim min-h-0 flex-1 overflow-auto"
                role="log"
                aria-label="Agent 对话正文"
                @scroll.passive="rememberScroll"
              >
                <div class="agent-reading py-6">
                  <HistoryPageControls
                    class="mb-4 justify-center"
                    :older="earlier"
                    :newer="newer"
                    :loading="loadingTurns"
                    @older="moveTurns(loadEarlier)"
                    @newer="moveTurns(loadNewer)"
                  />
                  <p
                    v-if="loadingTurns && !turns.length && !visibleLive"
                    role="status"
                    class="text-sm text-muted-foreground"
                  >
                    正在读取对话…
                  </p>
                  <AgentConversation
                    :session="current"
                    :active="props.active"
                    :label="connectionLabel"
                    :turns="turns"
                    :live="newer ? undefined : visibleLive"
                    :project="!!project"
                    @artifact="artifactPath = $event"
                  />
                  <TaskWorktreeCard
                    v-if="project?.worktree && (turns.length || visibleLive)"
                    class="mt-5"
                    :source="project"
                    :workspaces="workspaces"
                    :running="!!visibleLive"
                    :recipient="reviewRecipient"
                    agent
                    @receipt="openReviewReceipt"
                    @terminal="openWorktreeTerminal"
                  />
                  <WorktreeCommentHistory
                    v-if="!project && current.workspaceId"
                    :source-id="current.workspaceId"
                    @receipt="openReviewReceipt"
                  />
                </div>
              </div>
              <div
                v-if="!terminalHistory"
                class="agent-input"
                :class="{ 'agent-input-centered': !chatting }"
              >
                <div v-if="!chatting" class="agent-welcome-copy">
                  <h1>{{ project ? '想在这个项目中完成什么？' : '想完成什么任务？' }}</h1>
                  <p>
                    {{
                      project
                        ? 'Agent 会在 ' + project.name + ' 目录中处理你的任务。'
                        : '会话在本机临时目录中运行。'
                    }}
                  </p>
                </div>
                <McpPicker
                  ref="mcpPicker"
                  :skill="selectedSkill"
                  v-if="currentId"
                  v-model="selectedMcp"
                  :target="{ ownerId: currentId, agent: true }"
                  :disabled="!active || !!visibleLive"
                />
                <SkillPicker
                  v-if="currentId"
                  v-model="selectedSkill"
                  :target="{ ownerId: currentId, agent: true }"
                  :disabled="!!visibleLive"
                />
                <AgentComposer
                  :mcp-menu="mcpPicker?.menu"
                  :key="currentId"
                  ref="composer"
                  v-model="draft"
                  v-model:permission="permissions[currentId]"
                  :permission-target="{
                    id: currentId,
                    name: aiProviderLabels[current.provider],
                    provider: current.provider,
                    connectionId: current.connectionId,
                    model: choices[currentId]?.model
                  }"
                  :permission-label="aiProviderLabels[current.provider] + ' 权限模式'"
                  :active="active"
                  :files="attachments[currentId] ?? []"
                  :commands="commands[currentId]"
                  :workspace-id="current.workspaceId"
                  @update:files="attachments[currentId] = $event"
                  :running="
                    !!visibleLive || (turns.at(-1)?.state === BotTurnState.Running && !visibleLive)
                  "
                  :stopping="!!visibleLive?.stopping"
                  :can-stop="!!visibleLive?.accepted"
                  :waiting="!!visibleLive?.native?.question"
                  :busy="busy || preparing.includes(currentId) || loadingTurns"
                  :dirty="draft !== current.draft"
                  :follow-up="!!turns.length"
                  :worktree="project?.worktree ? project.name : undefined"
                  :notice="notice"
                  @send="submit"
                  @stop="stop"
                  @save="save"
                />
                <div
                  v-if="!chatting && project"
                  class="flex flex-wrap items-center justify-center gap-3"
                >
                  <Button
                    v-for="prompt in prompts"
                    :key="prompt.label"
                    variant="ghost"
                    class="gap-1 px-1 font-normal text-muted-foreground"
                    @click="preparePrompt(prompt.text)"
                  >
                    <AgentIcon :name="prompt.icon" />{{ prompt.label }}
                  </Button>
                </div>
              </div>
            </template>
          </div>
          <ConversationTestingPanel
            v-if="active && testingOpen && currentId && !artifactPath"
            :key="currentId"
            :kind="TestSource.Agent"
            :session-id="currentId"
            @close="testingOpen = false"
            @task="emit('testingTask', $event)"
            @projects="emit('testingProjects')"
            @settings="emit('testingSettings')"
            @source="locateTestingSource"
          />
          <AgentArtifactPanel
            v-if="artifactPath && current && project"
            :key="currentId + artifactPath"
            :session="currentId"
            :project="project.root"
            :path="artifactPath"
            @close="closeArtifact"
          />
        </div>
      </template>
    </main>
    <AgentHistoryDrawer
      v-model="historyOpen"
      :sessions="sessions"
      :projects="workspaces"
      :project="workspaceId"
      :locate="locateHistory"
      :archive="archive"
      :remove="(id) => (confirmSession = { id, remove: true })"
      @handoff="showHandoff"
    />
    <CreateWorktreeDialog
      v-model:open="creatingWorktree"
      :project-id="worktreeProject"
      :projects="workspaces"
      :initial-name="isolation?.name"
      :occupied-directory="isolation?.conflict.directory"
      :occupied-launch="isolation?.launch"
      @created="enterWorktree"
    />
    <AgentProjectDialog
      v-if="projectAction"
      :action="projectAction"
      @close="projectAction = undefined"
      @saved="savedProject"
    />
    <Dialog
      :open="!!removingWorktree"
      @update:open="!$event && !confirming && (removingWorktree = undefined)"
    >
      <DialogContent class="max-w-[420px] bg-surface" :show-close-button="!confirming">
        <DialogTitle>清理独立工作区？</DialogTitle>
        <DialogDescription>
          将移除「{{ removingWorktree?.name }}」的本地任务目录，保留任务分支和对话历史。
        </DialogDescription>
        <p v-if="confirmationError" class="text-xs text-danger" role="alert">
          {{ confirmationError }}
        </p>
        <footer class="flex justify-end gap-2">
          <Button variant="outline" :disabled="confirming" @click="removingWorktree = undefined">
            取消
          </Button>
          <Button variant="destructive" :disabled="confirming" @click="removeWorktree">
            {{ confirming ? '正在清理…' : '确认清理' }}
          </Button>
        </footer>
      </DialogContent>
    </Dialog>
    <Dialog
      :open="!!ending || !!confirmSession"
      @update:open="!$event && !confirming && ((ending = undefined), (confirmSession = undefined))"
    >
      <DialogContent class="max-w-[420px] bg-surface">
        <DialogTitle>{{
          ending ? '结束终端会话？' : confirmSession?.remove ? '删除对话记录？' : '归档对话？'
        }}</DialogTitle>
        <DialogDescription>{{
          ending
            ? '结束本机 CLI 进程并关闭此终端标签。'
            : confirmSession?.remove
              ? '会话将从项目和历史中移除。'
              : '归档后可在历史中恢复整个会话。'
        }}</DialogDescription>
        <p v-if="confirmationError" class="text-xs text-danger" role="alert">
          {{ confirmationError }}
        </p>
        <footer class="flex justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            :disabled="confirming"
            @click="
              ending = undefined;
              confirmSession = undefined
            "
            >取消</Button
          >
          <Button
            type="button"
            :variant="ending || confirmSession?.remove ? 'destructive' : 'default'"
            :disabled="confirming"
            @click="ending ? endTerminal() : applySessionAction()"
            >{{ ending ? '结束会话' : confirmSession?.remove ? '删除记录' : '归档对话' }}</Button
          >
        </footer>
      </DialogContent>
    </Dialog>
  </div>
</template>

<style scoped>
.agent-page {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
  min-width: 0;
  background: var(--background);
  font-family: 'Noto Sans SC', sans-serif;
}
.agent-workspace {
  display: flex;
  min-width: 0;
  min-height: 0;
  flex: 1;
  flex-direction: column;
}
.agent-terminal-layout,
.agent-chat-layout {
  display: flex;
  min-height: 0;
  flex: 1;
}
@media (min-width: 1280px) {
  :global(
    body:has(.worktree-review-drawer[data-state='open']) .agent-workspace > :not(.agent-titlebar)
  ) {
    margin-inline-end: var(--worktree-review-width);
  }
}
.agent-reading,
.agent-input {
  width: min(840px, calc(100% - 64px));
  margin-inline: auto;
}
.agent-input {
  display: grid;
  /* 输入框按容器宽度折行，长文本不能撑宽网格列。 */
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  flex-shrink: 0;
  padding-block: 8px 22px;
}
.agent-input-centered {
  width: min(760px, calc(100% - 64px));
  flex: 1;
  align-content: center;
  padding-block: 0 60px;
}
.agent-welcome,
.agent-welcome-copy {
  display: grid;
  align-content: center;
  justify-items: center;
  text-align: center;
  gap: 16px;
}
.agent-welcome {
  flex: 1;
  padding: 16px 16px 64px;
}
.agent-welcome-copy {
  padding-bottom: 26px;
}
.agent-welcome h1,
.agent-welcome-copy h1 {
  font-size: 28px;
  font-weight: 700;
  line-height: 40px;
}
.agent-welcome p,
.agent-welcome-copy p {
  color: var(--muted-foreground);
  font-size: 14px;
  line-height: 24px;
}
.agent-start-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 12px;
  margin-top: 20px;
}
@media (max-width: 760px) {
  .agent-reading,
  .agent-input,
  .agent-input-centered {
    width: calc(100% - 24px);
  }
}
@media (max-width: 640px) {
  .agent-workspace {
    padding-top: 44px;
  }
  .agent-input-centered {
    padding-bottom: 24px;
  }
}
</style>
