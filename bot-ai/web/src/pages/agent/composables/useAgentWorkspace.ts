import type { McpSelection } from '@/services/mcp-center'
import type { SkillSelection } from '@/services/skill-center'
import { followFeedback } from '@/services/native-feedback'
import { watch, computed, onScopeDispose, ref, shallowReactive, shallowRef } from 'vue'
import {
  archiveAgentSession,
  createAgentSession,
  readAgentConnections,
  readAgentSession,
  readAgentSessions,
  readAgentTurnPage,
  saveAgentDraft,
  stopAgentTurn,
  type AgentConnection,
  type AgentSession,
  type AgentTurnPage
} from '@/services/agent'
import type { AgentUpload } from '@/services/agent-attachments'
import { aiConnectionKey, AiExecutionAccess, readAIRuntimeChoices } from '@/services/ai-runtime'
import type { PermissionSelection } from '@/services/ai-permissions'
import { reconcileCLICommands, useCLICommandsStore } from '@/stores/cli-commands'
import {
  ChatEventKind,
  LiveTurnScope,
  readLiveTurns,
  reconnectTurn,
  sendAgentTurn,
  type ChatEvent
} from '@/services/chat'
import {
  applyNativeEvent,
  NativeEventKind,
  type NativeCommand,
  type NativeCommandConnection
} from '@/services/native-conversation'
import { readWorkspaceConflict, type WorkspaceConflict } from '@/services/task-worktrees'
import { listWorkspaces, type AIPreferences, type Workspace } from '@/services/workbench-settings'

import type { AgentLiveTurn } from '../types'

/** 同一执行意图的稳定身份，用于网络丢回执后的核对。 */
interface AgentSubmission {
  /** 当前明确选择的技能版本，旧请求省略。 */ skillSelection?: SkillSelection
  /** 本轮工具范围。 */ mcpSelection?: McpSelection

  /** 轮次请求 UUID。 */ id: string
  /** 发送给 Go 的完整正文。 */ text: string
  /** 输入框中发送前的文本。 */ draft: string
  /** 可选的本轮模型偏好。 */ preferences?: AIPreferences
  /** 可选的本轮原生权限值，变化时形成新的执行意图。 */ permission?: PermissionSelection
  /** 本轮原件快照，用于核对同样的重试。 */ uploads: AgentUpload[]
}

/** 一个已打开聊天当前只缓存一页轮次，其它页仅保留返程游标。 */
interface AgentOpenPage extends AgentTurnPage {
  /** 当前页请求的排他游标，空串表示最新一页。 */ before: string
  /** 按访问顺序保存较新的页游标。 */ newer: string[]
}

/** 会话的一次在途读取，关闭可取消，后台刷新可等待其翻页结果。 */
interface AgentPageRead {
  /** 只用于这一次正文请求。 */ controller: AbortController
  /** 读完且完成页面更新时结算。 */ result: Promise<boolean>
}

/** 协调项目、各自的页签、草稿与 Go 对话。组件作用域释放后取消 HTTP 订阅。
 * @example
 * const agent = useAgentWorkspace()
 * await agent.load()
 * await agent.openSession(sessionId)
 */
export function useAgentWorkspace() {
  /** 各项服务调用的页面生命周期。 */
  const life = new AbortController()
  onScopeDispose(() => life.abort())
  /** 已保存会话，包含历史归档。 */ const sessions = shallowRef<AgentSession[]>([])
  /** 已登记的本机项目。 */ const workspaces = shallowRef<Workspace[]>([])
  /** Go 报告的连接。 */ const connections = shallowRef<AgentConnection[]>([])
  /** 当前项目，空值代表临时目录。 */ const workspaceId = ref('')
  /** 当前聊天页签，空值展示启动内容。 */ const currentId = ref('')
  /** 当前可用的默认连接键。 */ const connectionKey = ref('')
  /** 每个项目已打开且未关闭的页签，包括已切换到后台的项目。 */ const tabs = ref<string[]>([])
  /** 各项目最后活动的聊天。 */ const selected = new Map<string, string>()
  /** 各页签输入值，未编辑前从服务草稿读取。 */ const drafts = ref<Record<string, string>>({})
  /** 每个打开的会话只缓存一页正文。 */
  const histories = shallowReactive<Record<string, AgentOpenPage>>({})
  /** 各会话最新公布的命令快照，关闭页面后重新从 CLI 获得。 */
  const commands = shallowReactive<Record<string, readonly NativeCommand[]>>({})
  /** 新轮次确认的 CLI 命令也供工作台其他会话使用。 */
  const sharedCLICommands = useCLICommandsStore()
  /** 当前页面持有的运行流，平台容量仍由 Go 决定。 */ const running = ref<
    Record<string, AgentLiveTurn>
  >({})
  /** 按会话保留未确认的执行意图。 */ const submissions = new Map<string, AgentSubmission>()
  /** 每个会话在途的读取代次，避免慢响应覆盖终态。 */ const reads = new Map<string, AgentPageRead>()
  /** 已选择项目中的可用聊天。 */ const current = computed(() =>
    sessions.value.find((item) => item.id === currentId.value)
  )
  /** 当前项目的未归档页签。 */ const openTabs = computed(() =>
    tabs.value.flatMap((id) => {
      const item = sessions.value.find((session) => session.id === id)
      return item && !item.archived && item.workspaceId === workspaceId.value ? [item] : []
    })
  )
  /** 当前会话的正文，未读时为空。 */ const turns = computed(
    () => histories[currentId.value]?.items ?? []
  )
  /** 当前正文还有更早一页。 */
  const earlier = computed(() => !!histories[currentId.value]?.nextBefore)
  /** 当前正文位于较早一页，可返回较新的内容。 */
  const newer = computed(() => !!histories[currentId.value]?.newer.length)
  /** 正在读取正文的会话地址，用于阻止重复请求。 */
  const paging = ref<string[]>([])
  /** 当前选中的聊天正在读取正文。 */
  const loadingTurns = computed(() => paging.value.includes(currentId.value))

  /** 打开更早一页，只保留当前页游标供返回。
   * @returns 请求成功并更新可见页时为 true。
   */
  function loadEarlier(): Promise<boolean> {
    const id = currentId.value
    const page = histories[id]
    return page?.nextBefore && !reads.has(id)
      ? loadTurns(id, page.nextBefore, [...page.newer, page.before])
      : Promise.resolve(false)
  }

  /** 返回紧邻的较新一页。
   * @returns 请求成功并更新可见页时为 true。
   */
  function loadNewer(): Promise<boolean> {
    const id = currentId.value
    const page = histories[id]
    const before = page?.newer.at(-1)
    return page && before !== undefined && !reads.has(id)
      ? loadTurns(id, before, page.newer.slice(0, -1))
      : Promise.resolve(false)
  }

  /** 当前页面持有的原生运行流。 */ const visibleLive = computed(
    () => running.value[currentId.value]
  )
  // 切换会话或正式结果抢先时同步释放短订阅，后续正文完全由原生流驱动。
  watch(
    () => visibleLive.value?.feedback,
    (pending, _, cleanup) => {
      const item = visibleLive.value
      if (!pending || !item || item.reply || item.stopping || item.state || item.native?.question)
        return
      cleanup(
        followFeedback(pending, 'agent:' + currentId.value, item.id, (text) => {
          if (
            item === visibleLive.value &&
            !item.reply &&
            !item.stopping &&
            !item.native?.question &&
            !item.state
          )
            item.acknowledgement = text
        })
      )
    }
  )
  /** 首次加载或共享目录刷新。 */ const loading = ref(false)
  /** 修改会话的短请求状态。 */ const busy = ref(false)
  /** 当前可见错误。 */ const error = ref('')
  /** 草稿保存确认。 */ const notice = ref('')
  /** 创建响应丢失时沿用的稳定意图。 */
  let pendingCreate: { id: string; key: string; project: string } | undefined
  /** 当前页签可编辑草稿。 */
  const draft = computed({
    /** @returns 当前会话内存草稿。 */
    get: () => drafts.value[currentId.value] ?? '',
    /** @param text 用户输入，当前会话存在时保留。 */
    set: (text: string) => {
      if (currentId.value) drafts.value[currentId.value] = text
    }
  })

  /** 更新单个会话摘要，已编辑草稿由页面单独持有。
   * @param item Go 返回的会话。
   */
  function upsert(item: AgentSession): void {
    sessions.value = [item, ...sessions.value.filter((session) => session.id !== item.id)]
  }

  /** 为当前项目保存新的注册表项。
   * @param project 已确认的工作空间。
   */
  function addProject(project: Workspace): void {
    workspaces.value = [...workspaces.value.filter((item) => item.id !== project.id), project]
  }

  /** 读取同源项目、会话以及默认连接。
   * @returns 当前目录已加载或显示错误。
   */
  async function load(): Promise<void> {
    if (loading.value) return
    loading.value = true
    error.value = ''
    try {
      const [items, projects, providers, choices] = await Promise.all([
        readAgentSessions(life.signal),
        listWorkspaces(life.signal),
        readAgentConnections(life.signal),
        readAIRuntimeChoices(life.signal, AiExecutionAccess.Configured)
      ])
      if (life.signal.aborted) return
      const firstLoad = !connections.value.length
      sessions.value = items
      workspaces.value = projects
      connections.value = providers
      const available = providers.filter((item) => item.available)
      if (!available.some((item) => (item.id || item.provider) === connectionKey.value))
        connectionKey.value = choices[0] ? aiConnectionKey(choices[0]) : ''
      if (firstLoad && !currentId.value) {
        const first = items.find((item) => !item.archived)
        if (first) await openSession(first.id)
        else workspaceId.value = projects[0]?.id ?? ''
      }
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法读取 Agent 工作台'
    } finally {
      loading.value = false
    }
  }

  /** 按真实归属刷新一个会话，不覆盖其他项目或本窗口编辑。
   * @param id 刚结算或确认的会话 UUID。
   * @returns Go 摘要读取结束。
   */
  async function refreshSession(id: string): Promise<void> {
    try {
      const item = await readAgentSession(id, life.signal)
      if (!life.signal.aborted) upsert(item)
    } catch (failure) {
      if (!life.signal.aborted && currentId.value === id && !error.value)
        error.value = failure instanceof Error ? failure.message : '无法刷新会话状态'
    }
  }

  /** 更新指定会话的一页正文，终态请求替代同一会话的旧请求。
   * @param id 会话 UUID。
   * @param before 当前请求的排他游标，空串为最新正文。
   * @param trail 成功后保留的较新页游标。
   * @returns 成功更新当前页时为 true，失败或取消时保留原页。
   */
  function loadTurns(id: string, before: string, trail: string[]): Promise<boolean> {
    const previous = reads.get(id)
    previous?.controller.abort()
    const controller = new AbortController()
    if (!previous) paging.value.push(id)
    const result = readTurns(id, before, trail, controller)
    reads.set(id, { controller, result })
    return result
  }

  /** 读取正文并仅在本次请求仍有效时提交内容、游标及已确认的草稿状态。
   * @param id 会话 UUID。
   * @param before 当前请求的排他游标，空串为最新正文。
   * @param trail 成功后保留的较新页游标。
   * @param controller 当前请求的取消控制器。
   * @returns 成功更新当前页时为 true，失败或取消时保留原页。
   */
  async function readTurns(
    id: string,
    before: string,
    trail: string[],
    controller: AbortController
  ): Promise<boolean> {
    try {
      const page = await readAgentTurnPage(
        id,
        AbortSignal.any([life.signal, controller.signal]),
        before
      )
      if (controller.signal.aborted || life.signal.aborted || !tabs.value.includes(id)) return false
      histories[id] = { ...page, before, newer: trail }
      const uncertain = submissions.get(id)
      if (uncertain && page.items.some((turn) => turn.id === uncertain.id)) {
        if (drafts.value[id] === uncertain.draft) drafts.value[id] = ''
        submissions.delete(id)
      }
      return true
    } catch (failure) {
      if (!life.signal.aborted && !controller.signal.aborted && currentId.value === id)
        error.value = failure instanceof Error ? failure.message : '无法读取 Agent 对话'
      return false
    } finally {
      if (reads.get(id)?.controller === controller) {
        reads.delete(id)
        paging.value = paging.value.filter((value) => value !== id)
      }
    }
  }

  /** 保持阅读位置刷新已打开的页签。
   * @param id 会话 UUID。
   * @returns 正文读取完成，未打开的会话保持无正文缓存。
   */
  async function refreshTurns(id: string): Promise<void> {
    const pending = reads.get(id)
    if (pending) await pending.result
    if (life.signal.aborted || !tabs.value.includes(id) || reads.has(id)) return
    const page = histories[id]
    await loadTurns(id, page?.before ?? '', page?.newer ?? [])
  }

  /** 进入实际包含批注回执的 Agent 会话页。
   * @param id 已打开的会话 UUID。
   * @param before 原轮次之后的排他游标，空串时读取最新页。
   * @returns 历史页读取结束。
   */
  async function readReviewTurns(id: string, before = ''): Promise<void> {
    const pending = reads.get(id)
    if (pending) await pending.result
    if (!life.signal.aborted && tabs.value.includes(id))
      await loadTurns(id, before, before ? [''] : [])
  }

  /** 打开真实会话并加入原项目标签组。
   * @param id 已保存会话的 UUID。
   * @returns 对话读取结束。
   */
  async function openSession(id: string): Promise<void> {
    const item = sessions.value.find((value) => value.id === id && !value.archived)
    if (!item) return
    if (!tabs.value.includes(id)) tabs.value.push(id)
    workspaceId.value = item.workspaceId
    currentId.value = id
    selected.set(item.workspaceId, id)
    if (!(id in drafts.value)) drafts.value[id] = item.draft
    notice.value = ''
    error.value = ''
    await refreshTurns(id)
  }

  /** 切到项目，恢复该项目上次打开的聊天；空项目显示新对话入口。
   * @param id 工作空间 UUID，空串表示临时目录。
   * @returns 如有活动标签，其正文已刷新。
   */
  async function selectProject(id: string): Promise<void> {
    if (workspaceId.value === id && currentId.value) return
    workspaceId.value = id
    const previouslySelected = selected.get(id)
    if (previouslySelected && openTabs.value.some((item) => item.id === previouslySelected)) {
      await openSession(previouslySelected)
    } else {
      currentId.value = ''
      error.value = ''
      notice.value = ''
    }
  }

  /** 关闭可见聊天页签，保留数据库记录、未保存草稿及运行中的任务。
   * @param id 要关闭的页签。
   * @returns 相邻标签读取完成。
   */
  async function closeTab(id: string): Promise<void> {
    const index = openTabs.value.findIndex((item) => item.id === id)
    tabs.value = tabs.value.filter((tab) => tab !== id)
    reads.get(id)?.controller.abort()
    delete histories[id]
    delete commands[id]
    if (currentId.value !== id) return
    const next = openTabs.value[index] ?? openTabs.value[index - 1]
    if (next) await openSession(next.id)
    else {
      selected.delete(workspaceId.value)
      currentId.value = ''
      notice.value = ''
      error.value = ''
    }
  }

  /** 保存并打开一个新的聊天页签。
   * @param connection 用户选择的可用连接。
   * @returns 新会话已保存时返回该会话。
   */
  async function create(connection: AgentConnection): Promise<AgentSession | undefined> {
    if (busy.value || !connection.available) return
    const project = connection.localWorkspace ? workspaceId.value : ''
    const key = connection.id || connection.provider
    if (project !== workspaceId.value) {
      error.value = '此连接仅支持临时对话，请先切换到临时对话。'
      return
    }
    if (pendingCreate?.key !== key || pendingCreate.project !== project)
      pendingCreate = { id: crypto.randomUUID(), key, project }
    busy.value = true
    error.value = ''
    try {
      const item = await createAgentSession(
        pendingCreate.id,
        project,
        connection.provider,
        connection.id,
        life.signal
      )
      if (life.signal.aborted) return
      upsert(item)
      pendingCreate = undefined
      await openSession(item.id)
      return item
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法新建 Agent 会话'
    } finally {
      busy.value = false
    }
  }

  /** 保存当前编辑快照，保留等待回执时输入的新文字。
   * @returns 草稿保存完成。
   */
  async function save(): Promise<void> {
    const item = current.value
    if (!item || busy.value) return
    busy.value = true
    error.value = ''
    try {
      const saved = await saveAgentDraft(item, draft.value, life.signal)
      if (life.signal.aborted) return
      upsert(saved)
      if (currentId.value === saved.id) notice.value = '草稿已保存'
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '草稿保存失败'
    } finally {
      busy.value = false
    }
  }

  /** 用当前会话身份发起一轮；收到 Go 受理回执后清空对应输入。
   * @param target 目标聊天。
   * @param text 经附件转换后的完整正文。
   * @param original 提交当时的输入框正文。
   * @param preferences 可选的本轮模型与等级。
   * @param permission 可选的本轮原生权限值。
   * @param uploads 用户选中文件的已编码原件。
   * @param mcpSelection 本轮工具预览和选择。
   * @param skillSelection 本轮技能，随请求身份固定。
   * @param accepted 确认受理后清除本次所带附件。
   * @returns 占用拒绝时返回确认所需的目录，其他情况在流和结算查询后结束。
   */
  async function send(
    target: AgentSession,
    text: string,
    original: string,
    preferences: AIPreferences | undefined,
    permission: PermissionSelection | undefined,
    uploads: AgentUpload[],
    skillSelection: SkillSelection | undefined,
    mcpSelection: McpSelection | undefined,
    accepted?: () => void
  ): Promise<WorkspaceConflict | undefined> {
    if (running.value[target.id] || target.archived || (!text.trim() && !uploads.length)) return
    const prior = submissions.get(target.id)
    const id =
      prior?.text === text &&
      JSON.stringify(prior.mcpSelection) === JSON.stringify(mcpSelection) &&
      JSON.stringify(prior.skillSelection) === JSON.stringify(skillSelection) &&
      prior.preferences?.model === preferences?.model &&
      prior.preferences?.effort === preferences?.effort &&
      prior.permission?.optionId === permission?.optionId &&
      prior.permission?.value === permission?.value &&
      prior.uploads.length === uploads.length &&
      prior.uploads.every(
        (file, index) => file.data === uploads[index]?.data && file.name === uploads[index]?.name
      )
        ? prior.id
        : crypto.randomUUID()
    submissions.set(target.id, {
      id,
      text,
      draft: original,
      preferences,
      permission,
      uploads,
      skillSelection,
      mcpSelection
    })
    error.value = ''
    notice.value = ''
    running.value[target.id] = {
      id,
      request: text,
      reply: '',
      accepted: false,
      promptStarted: false,
      startedAt: Date.now(),
      stopping: false
    }
    try {
      if (histories[target.id]?.before) await loadTurns(target.id, '', [])
      await sendAgentTurn(
        target.id,
        {
          id,
          text,
          preferences,
          permission,
          attachments: uploads,
          skillSelection,
          mcpSelection,
          clearDraftRevision:
            target.draftAttachments.length || (original === target.draft && original)
              ? target.revision
              : undefined
        },
        life.signal,
        (event) => {
          applyLiveEvent(target.id, id, event, target)
          if (
            !life.signal.aborted &&
            running.value[target.id]?.id === id &&
            event.kind === ChatEventKind.Started
          ) {
            submissions.delete(target.id)
            if (drafts.value[target.id] === original) drafts.value[target.id] = ''
            accepted?.()
          }
        }
      )
    } catch (failure) {
      if (!life.signal.aborted && currentId.value === target.id) {
        const conflict = readWorkspaceConflict(failure)
        if (conflict) return conflict
        error.value = failure instanceof Error ? failure.message : '本轮执行未确认'
      }
    } finally {
      if (!life.signal.aborted) {
        await Promise.all([refreshTurns(target.id), refreshSession(target.id)])
        delete running.value[target.id]
      }
    }
  }

  /** 把新轮次及重新接入的事件更新到同一控制状态。
   * @param owner Agent 会话 UUID。
   * @param id 当前正在读取的轮次 UUID。
   * @param event Go 校验后的当前事件。
   * @param connection 新轮次发送时的连接，重新接入已有轮次时省略。
   */
  function applyLiveEvent(
    owner: string,
    id: string,
    event: ChatEvent,
    connection?: NativeCommandConnection
  ): void {
    const item = running.value[owner]
    if (life.signal.aborted || item?.id !== id) return
    if (
      event.kind === ChatEventKind.Finished ||
      (event.kind === ChatEventKind.Delta && event.text.trim()) ||
      (event.kind === ChatEventKind.Native && event.native.kind === NativeEventKind.Question)
    ) {
      item.feedback = undefined
      item.acknowledgement = undefined
    }
    if (event.kind === ChatEventKind.Started) {
      item.accepted = true
      item.request = event.userText
      item.acknowledgement = event.acknowledgement
      item.feedback = event.feedback
      const saved = sessions.value.find((session) => session.id === owner)
      if (saved && event.conversationId === saved.id && event.conversationTitle)
        upsert({ ...saved, title: event.conversationTitle, updatedAt: item.startedAt })
    } else if (event.kind === ChatEventKind.Delta) item.reply += event.text
    else if (event.kind === ChatEventKind.Finished) item.state = event.state
    else if (event.kind === ChatEventKind.Native && event.replyId === id) {
      if (event.native.kind === NativeEventKind.Issue) {
        if (currentId.value === owner) error.value = event.native.text
      } else if (event.native.kind === NativeEventKind.Commands) {
        const incoming = connection
          ? sharedCLICommands.confirmSessionCommands(connection, event.native.commands)
          : event.native.commands
        const previous = commands[owner]
        const next = reconcileCLICommands(previous, incoming)
        if (next !== previous) commands[owner] = next
      } else if (event.native.kind === NativeEventKind.PromptStarted) item.promptStarted = true
      else item.native = applyNativeEvent(item.native, event.native)
    }
  }

  /** 重开工作台时订阅已受理轮次。解除视图连接后 Go 可继续独立执行。
   * @returns 进行中的轮次结束或界面卸载后返回。
   */
  async function reconnectActive(): Promise<void> {
    try {
      const active = await readLiveTurns(LiveTurnScope.Agent, life.signal)
      if (life.signal.aborted) return
      await Promise.all(
        active.map(async ({ owner, id }) => {
          if (running.value[owner]) return
          running.value[owner] = {
            id,
            request: '',
            reply: '',
            accepted: false,
            promptStarted: false,
            startedAt: Date.now(),
            stopping: false
          }
          try {
            await reconnectTurn(LiveTurnScope.Agent, owner, id, life.signal, (event) =>
              applyLiveEvent(owner, id, event)
            )
          } catch (failure) {
            if (
              !life.signal.aborted &&
              currentId.value === owner &&
              !(failure instanceof Error && failure.message.includes('轮次已结算'))
            )
              error.value = failure instanceof Error ? failure.message : '无法接回 Agent 轮次'
          } finally {
            if (!life.signal.aborted && running.value[owner]?.id === id) {
              await Promise.all([refreshTurns(owner), refreshSession(owner)])
              delete running.value[owner]
            }
          }
        })
      )
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法发现 Agent 轮次'
    }
  }

  /** 只停止当前选中会话的已受理轮次。
   * @returns Go 的停止请求处理完成。
   */
  async function stop(): Promise<void> {
    const owner = currentId.value
    const item = running.value[owner]
    if (!item?.accepted || item.stopping) return
    item.stopping = true
    item.feedback = undefined
    item.acknowledgement = undefined
    try {
      await stopAgentTurn(item.id, life.signal)
    } catch (failure) {
      if (!life.signal.aborted) {
        item.stopping = false
        if (owner === currentId.value)
          error.value = failure instanceof Error ? failure.message : '停止未确认'
      }
    }
  }

  /** 归档或恢复，Go 受理后才移动标签。
   * @param id 当前会话 UUID。
   * @param archived 用户选定的归档状态。
   * @returns 服务确认后返回 true。
   */
  async function archive(id: string, archived: boolean): Promise<boolean> {
    if (busy.value || running.value[id]) return false
    busy.value = true
    error.value = ''
    try {
      const item = await archiveAgentSession(id, archived, life.signal)
      if (life.signal.aborted) return false
      if (archived) await closeTab(id)
      upsert(item)
      return true
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法更新归档状态'
      return false
    } finally {
      busy.value = false
    }
  }

  return {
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
  }
}
