<script setup lang="ts">
import type { TestDevelopmentTask } from '@/services/testing-types'
/** Web Bot 首页，协调 Go 列表、受控模态及用户动作。业务校验和持久状态由 Go Server 负责。 */
import { computed, onMounted, onScopeDispose, provide, ref, shallowRef, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { AiExecutionAccess, readAIRuntimeChoices } from '@/services/ai-runtime'
import { GroupPhase } from '@/services/group-dispatch'
import type { AgentSession } from '@/services/agent'
import {
  listBotConversations,
  loadBot,
  removeBot,
  saveBot,
  selectBot,
  setBotUnread
} from '@/services/bots'
import {
  locateHistory,
  type HistoryEntry,
  type HistoryLocation
} from '@/services/conversation-history'
import BotHomeHeader from './blocks/header/BotHomeHeader.vue'
import BotSidebar from './blocks/navigation/BotSidebar.vue'
import BotWelcome from './blocks/content/BotWelcome.vue'
import BotConfigurationDialog from './blocks/overlays/BotConfigurationDialog.vue'
import BotDeleteDialog from './blocks/overlays/BotDeleteDialog.vue'
import BotGroupDialog from './blocks/overlays/BotGroupDialog.vue'
import BotTemplateDialog from './blocks/overlays/BotTemplateDialog.vue'
import HistoryDrawer from './blocks/history/HistoryDrawer.vue'
import { defaultForm, resolveGroupMembers } from './data'
import {
  BotActivityState,
  BotDialogKind,
  BotKind,
  type BotConfiguration,
  type BotTemplate
} from './types'
import { useBotLibrary } from './composables/useBotLibrary'
import { botWindowKey, useBotWindow } from './composables/useBotWindow'
import './bot.css'

/** Go 列表和查询入口。 */
const library = useBotLibrary()
const { view, index, visible, selectedId, selected, loading, loadError } = library
/** 当前窗口的访问记录、会话草稿和在途对话。 */
const botWindow = useBotWindow()
const { activities, retainedThreads, visits } = botWindow
provide(botWindowKey, botWindow)
/** 历史抽屉在当前 Web 工作台的开关。 */
const historyOpen = defineModel<boolean>('historyOpen', { default: false })
/** 应用外壳提供的页面可见性。 */
const props = defineProps<{
  /** 当前工作台可见时读取本机指标。 */ active: boolean
}>()
/** 工作台仅通知外壳处理共享设置和侧栏避让。 */
const emit = defineEmits<{
  /** 打开关联的共同测试任务。 */ testingTask: [value: TestDevelopmentTask]
  /** 打开测试项目接入。 */ testingProjects: []
  /** 打开全局测试设置。 */ testingSettings: []
  /** 已由 Go 保存草稿的交接会话。 */ handoff: [session: AgentSession]
  /** 打开公共 AI 设置。 */ openSettings: []
  /** 当前会话设置侧栏的可见状态。 */ conversationPanel: [open: boolean]
}>()
/** 最近确认的历史定位地址，从首页传到对话区。 */
const historyLocation = shallowRef<HistoryLocation>()
/** 本窗口的侧栏开关，默认展开。 */
const collapsed = ref(false)
/** 窄屏打开侧栏时收起会话界面，后台任务仍可运行。 */
const narrow = useMediaQuery('(max-width: 640px)')
/** 只有当前工作台和当前对话可见时，允许界面更新焦点与阅读位置。 */
const conversationVisible = computed(() => props.active && (!narrow.value || collapsed.value))
/** 保留选中的对话和仍有工作的实例，按身份固定渲染顺序以保护键盘焦点。 */
const conversationBots = computed(() =>
  [...new Set([...retainedThreads.keys(), selectedId.value])].sort().flatMap((id) => {
    const bot = index.value.get(id)
    return bot ? [bot] : []
  })
)
/** 互斥的列表管理模态，null 表示关闭。 */
const dialog = ref<BotDialogKind | null>(null)
/** 当前编辑或删除的身份，空串表示新建。 */
const targetId = ref('')
/** 打开模态时捕获的配置修订，避免用后台刷新后的版本替代。 */
const deleteVersion = ref(0)
/** 服务提供或从模板预填的编辑副本，弹窗内有独立草稿。 */
const form = ref(defaultForm())
/** 当前写入或读取详情的状态，阻止并发提交。 */
const busy = ref(false)
/** 列表写入期间积累一次刷新，避免后台事件取消当前选择所需的目录请求。 */
let historyRefreshDeferred = false
/** 表单操作的可见错误；无错误时为空。 */
const operationError = ref('')
/** 页面被卸载时取消仍在等待的客户端请求。 */
const lifetime = new AbortController()
/** 当前模态对应的服务列表投影。 */
const target = computed(() => index.value.get(targetId.value))
/** 当前选中群组的关联头像及标题数据。 */
const selectedMembers = computed(() =>
  selected.value ? resolveGroupMembers(selected.value, view.value.catalog) : []
)
/** 群标题区只统计已接手的执行成员，并显示队列或交付结论。 */
const groupSummary = computed(() => {
  const group = selected.value
  const active = group && activities.get(group.id)
  const states = [...(active?.members.values() ?? [])].map((item) => item.state)
  const count = states.filter((state) => state === BotActivityState.Running).length
  const status =
    active?.dispatchPhase === GroupPhase.Routing && !states.includes(BotActivityState.Queued)
      ? '分配中'
      : states.includes(BotActivityState.Queued)
        ? '接力已排队'
        : count
          ? `${count} 位工作中`
          : (active?.dispatchPhase ?? group?.groupPhase) === GroupPhase.Complete
            ? '本轮已完成'
            : ''
  return `${selectedMembers.value.length} 位 Bot${status ? ' · ' + status : ''}`
})
/** 编辑或删除目标当前包含的成员。 */
const targetMembers = computed(() =>
  target.value ? resolveGroupMembers(target.value, view.value.catalog) : []
)
/** 保存前的全局列表操作反馈。 */
const notice = shallowRef('')

/** 将页面中的互斥模态转换为子组件 v-model。
 * @param kinds 此弹窗对应的状态。
 * @returns 支持取消并阻止保存中关闭的受控值。
 */
function modal(...kinds: BotDialogKind[]) {
  return computed({
    /** 返回本模态是否打开。 */
    get: () => dialog.value !== null && kinds.includes(dialog.value),
    /** 只处理外层弹窗发出的取消动作。
     * @param open 关闭时为 false。
     */
    set: (open: boolean) => {
      if (!open && !busy.value) dialog.value = null
    }
  })
}
/** 新建及编辑助手共用一个组件。 */
const configurationOpen = modal(BotDialogKind.Create, BotDialogKind.Configure)
/** 模板选择状态。 */
const templatesOpen = modal(BotDialogKind.Templates)
/** 新建和编辑群聊状态。 */
const groupOpen = modal(BotDialogKind.Group, BotDialogKind.EditGroup)
/** 删除确认状态。 */
const deleteOpen = modal(BotDialogKind.Delete)

/** 独立助手的新建入口正在读取默认工具，避免重叠的弹窗动作。 */
const loadingCreate = ref(false)

/** 打开指定新建入口。独立助手读取 Go 保存的默认工具，模板保留自身配置。
 * @param kind 新建助手、群聊或选用模板。
 * @returns 新建弹窗可以展示后完成。
 */
async function openCreate(kind: BotDialogKind = BotDialogKind.Create): Promise<void> {
  if (loadingCreate.value || lifetime.signal.aborted) return
  let defaults = defaultForm()
  const origin = dialog.value
  if (kind === BotDialogKind.Create) {
    loadingCreate.value = true
    try {
      const [preferred] = await readAIRuntimeChoices(
        lifetime.signal,
        AiExecutionAccess.Configured
      ).catch(() => [])
      if (preferred)
        defaults = { ...defaults, provider: preferred.provider, connectionId: preferred.id }
    } finally {
      loadingCreate.value = false
    }
  }
  if (lifetime.signal.aborted || dialog.value !== origin) return
  form.value = defaults
  targetId.value = ''
  operationError.value = ''
  dialog.value = kind
}

/** 把模板自身的工具和内容填入独立助手表单。
 * @param template Go 提供的内置模板。
 */
function useTemplate(template: BotTemplate): void {
  targetId.value = ''
  operationError.value = ''
  form.value = { ...template.configuration }
  dialog.value = BotDialogKind.Create
}

/** 包装单个服务动作，保留原有状态直到真实响应并反馈失败。
 * @param action 请求及可选的展示更新。
 */
async function perform(action: () => Promise<void>): Promise<void> {
  if (busy.value || lifetime.signal.aborted) return
  busy.value = true
  operationError.value = ''
  notice.value = ''
  try {
    await action()
  } catch (failure) {
    if (lifetime.signal.aborted) return
    const message = failure instanceof Error ? failure.message : '操作失败，请重试'
    if (dialog.value) operationError.value = message
    else notice.value = message
  } finally {
    if (!lifetime.signal.aborted) busy.value = false
  }
}

/** 在收到回复受理或结算时刷新目录，等待正在写入的列表动作先确认。
 * @returns 刷新完成，或已延期到列表动作结束。
 */
async function refreshHistory(): Promise<void> {
  historyRefreshDeferred = busy.value
  if (!historyRefreshDeferred) await library.reload()
}

/** 由 Go 保存选中并标已读；窄屏选择后收起列表。
 * @param id 当前点击的稳定身份。
 */
async function selectEntry(id: string): Promise<void> {
  await perform(async () => {
    await selectBot(id, lifetime.signal)
    if (lifetime.signal.aborted) return
    historyLocation.value = undefined
    selectedId.value = id
    if (narrow.value) collapsed.value = true
    await library.reload()
    const threads = await listBotConversations(id, lifetime.signal)
    if (!lifetime.signal.aborted)
      botWindow.visit((threads.find((thread) => thread.active) ?? threads[0])?.id ?? '')
  })
}

/** 用 Go 的原子定位结果切回原 Bot 与原会话。
 * @param entry 用户在历史抽屉选择的记录。
 * @returns 工作台选中已刷新。
 * @throws 列表正在写入、目标 Bot 仍在处理另一个会话、定位或读回失败时保留抽屉。
 */
async function returnToHistory(entry: Pick<HistoryEntry, 'id' | 'botId'>): Promise<void> {
  if (busy.value) throw new Error('请等待当前列表操作结束后再切回。')
  const activeThread = retainedThreads.get(entry.botId)
  if (activeThread !== undefined && activeThread !== entry.id)
    throw new Error('此 Bot 正在处理另一个会话，请等待该会话操作结束后再切回。')
  busy.value = true
  try {
    const location = await locateHistory(entry.id, lifetime.signal)
    await library.reload()
    if (lifetime.signal.aborted) return
    if (loadError.value || !index.value.has(location.botId))
      throw new Error(loadError.value || '原会话已保存，暂时未能刷新工作台。')
    historyLocation.value = location
    selectedId.value = location.botId
    if (narrow.value) collapsed.value = true
    botWindow.visit(location.conversationId)
  } finally {
    if (!lifetime.signal.aborted) busy.value = false
  }
}

/** 请求 Go 改变指定记录的未读状态。
 * @param id 当前记录。
 * @param unread 目标布尔值。
 */
async function updateUnread(id: string, unread: boolean): Promise<void> {
  await perform(async () => {
    await setBotUnread(id, unread, lifetime.signal)
    await library.reload()
  })
}

/** 打开详情时才读取完整配置，以服务器版本填充编辑表单。
 * @param id 编辑目标。
 */
async function openEdit(id: string): Promise<void> {
  await perform(async () => {
    const configuration = await loadBot(id, lifetime.signal)
    if (lifetime.signal.aborted) return
    form.value = configuration
    targetId.value = id
    dialog.value =
      form.value.kind === BotKind.Group ? BotDialogKind.EditGroup : BotDialogKind.Configure
  })
}

/** 保存配置，服务失败时保留弹窗与输入。
 * @param configuration 受控表单数据。
 */
async function saveConfiguration(configuration: BotConfiguration): Promise<void> {
  await perform(async () => {
    const creating = !targetId.value
    await saveBot(targetId.value, configuration, lifetime.signal)
    if (lifetime.signal.aborted) return
    dialog.value = null
    await library.reload()
    if (creating && !lifetime.signal.aborted) {
      const created = view.value.catalog.find((bot) => bot.name === configuration.name.trim())
      if (created) selectedId.value = created.id
    }
  })
}

/** 把群聊表单输入与服务读出的配置组合后提交。
 * @param name 群聊名称。
 * @param members 有序成员选择。
 */
async function saveGroup(name: string, members: string[]): Promise<void> {
  await saveConfiguration({ ...form.value, kind: BotKind.Group, name, members })
}

/** 打开二次确认并记录用户看到的版本。
 * @param id 被点击的删除目标。
 */
function openDelete(id: string): void {
  const record = index.value.get(id)
  if (!record) return
  targetId.value = id
  deleteVersion.value = record.version
  operationError.value = ''
  dialog.value = BotDialogKind.Delete
}

/** 请求服务软删除，成功后按服务器结果切换列表和当前项。 */
async function confirmDelete(): Promise<void> {
  await perform(async () => {
    if (retainedThreads.has(targetId.value)) throw new Error('此 Bot 仍有对话操作正在处理。')
    await removeBot(targetId.value, deleteVersion.value, lifetime.signal)
    if (lifetime.signal.aborted) return
    dialog.value = null
    await library.reload()
  })
}

watch(busy, (writing) => {
  if (!writing && historyRefreshDeferred) return refreshHistory()
})
watch([selectedId, conversationVisible], () => emit('conversationPanel', false))
watch(dialog, (current, prior) => {
  if (current === null && prior !== null) operationError.value = ''
})
onMounted(library.reload)
onScopeDispose(() => lifetime.abort())
/** 允许应用外壳从 Agent 历史打开已有的 Bot 对话。 */
defineExpose({ returnToHistory })
</script>

<template>
  <div class="web-bot-shell">
    <BotHomeHeader
      :collapsed="collapsed"
      :active="active"
      :group-name="selected?.kind === BotKind.Group ? selected.name : ''"
      :group-summary="groupSummary"
      @toggle="collapsed = !collapsed"
    />
    <div v-if="notice" class="web-bot-notice" role="alert">{{ notice }}</div>
    <div class="bot-workbench" :data-sidebar-expanded="!collapsed">
      <BotSidebar
        v-show="!collapsed"
        :bots="view.catalog"
        :filtered="visible"
        :unread-count="view.unreadCount"
        :activities="activities"
        :selected-id="selectedId"
        :loading="loading"
        :busy="busy"
        :error="loadError"
        @filter="library.applyFilter"
        @retry="library.reload"
        @select="selectEntry"
        @unread="updateUnread"
        @edit="openEdit"
        @delete="openDelete"
        @create="openCreate"
      />
      <BotWelcome
        :selected-id="selectedId"
        :bots="conversationBots"
        :catalog="view.catalog"
        :visible="conversationVisible"
        :busy="busy"
        :loading="loading"
        :error="loadError"
        :history-location="historyLocation"
        :overlay-open="historyOpen"
        @create="openCreate()"
        @retry="library.reload"
        @history-changed="refreshHistory"
        @configure="openEdit"
        @open-settings="emit('openSettings')"
        @testing-task="emit('testingTask', $event)"
        @testing-projects="emit('testingProjects')"
        @testing-settings="emit('testingSettings')"
        @conversation-panel="emit('conversationPanel', $event)"
      />
    </div>
    <HistoryDrawer
      v-model="historyOpen"
      :project-bot-id="selected?.id ?? ''"
      :visits="visits"
      :locate="returnToHistory"
      @handoff="emit('handoff', $event)"
    />
    <BotConfigurationDialog
      v-model:open="configurationOpen"
      :initial="form"
      :configure="dialog === BotDialogKind.Configure"
      :version="form.version"
      :error="operationError"
      :busy="busy"
      @save="saveConfiguration"
    />
    <BotGroupDialog
      v-model:open="groupOpen"
      :bots="view.catalog"
      :initial="dialog === BotDialogKind.EditGroup ? form : undefined"
      :error="operationError"
      :busy="busy"
      @create="saveGroup"
    />
    <BotTemplateDialog v-model:open="templatesOpen" @use="useTemplate" />
    <BotDeleteDialog
      v-model:open="deleteOpen"
      :target="target"
      :members="targetMembers"
      :reason="target?.deleteReason ?? ''"
      :error="operationError"
      :busy="busy"
      @confirm="confirmDelete"
    />
  </div>
</template>
