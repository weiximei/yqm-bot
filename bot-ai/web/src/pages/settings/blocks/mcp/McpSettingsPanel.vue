<script setup lang="ts">
/** MCP 设置私有入口。协调列表、目录、导入、详情及弹窗；离开时取消读取与检测，已确认的写入继续。 */
import { computed, onMounted, onScopeDispose, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useTimeoutFn } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { SettingsActionIcon } from '@/pages/settings/types'
import { aiProviderLabels } from '@/pages/bot/data'
import { readAIConnections, listWorkspaces } from '@/services/workbench-settings'
import { readAIProfiles } from '@/services/ai-profiles'
import {
  addMcpServers,
  checkMcpServer,
  editMcpServer,
  readMcpOverview,
  parseMcpConfig,
  removeMcpServer,
  updateMcpServer,
  McpCheckState,
  McpTransport,
  type McpDraft,
  type McpImportItem,
  type McpScope,
  type McpServer
} from '@/services/mcp-servers'
import { impactSchema, mcpRead } from '@/services/mcp-center'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import McpCatalog from './McpCatalog.vue'
import McpConfigDialog from './McpConfigDialog.vue'
import McpConfirmDialog from './McpConfirmDialog.vue'
import McpIcon from './McpIcon.vue'
import McpImport from './McpImport.vue'
import McpServerDetail, { type McpScopeOption } from './McpServerDetail.vue'
import McpServerList from './McpServerList.vue'
import { catalogDraft, McpEditorMode, McpView, type McpCatalogEntry } from './catalog'
import './mcp-settings.css'

/** 有互斥数据和事件的 MCP 弹窗。 */
enum ConfirmMode {
  /** 添加勾选的导入草稿。 */ Import = 'import',
  /** 删除已持久化服务器。 */ Delete = 'delete',
  /** 明确同意运行已保存的本地命令。 */ Check = 'check'
}
/** 当前编辑器的数据与草稿归属。 */
interface EditSession {
  /** 决定确认操作的目标。 */ mode: McpEditorMode
  /** 弹窗初始化字段。 */ initial: McpDraft
  /** 目录预览的附加说明。 */ entry?: McpCatalogEntry
  /** 导入时的行下标。 */ index?: number
  /** 已保存认证键名。 */ stored?: string[]
}

/** 手动批量检查同时发出的最大请求数，为其他检查保留额度。 */
const checkConcurrency = 2
/** 启动检查期间读取状态的最小间隔，毫秒。 */
const startupRefreshMs = 1500

/** 当前视图，进入该分类先显示服务器列表。 */
const view = ref(McpView.List)
/** 已持久化列表，首次加载显示加载状态。 */
const servers = shallowRef<McpServer[]>([])
/** 区分真实空表及首次加载。 */
const loaded = ref(false)
/** 是否加载列表。 */
const loading = ref(false)
/** 页面、请求失败或需要主动重试的错误。 */
const error = ref('')
/** 当前保存成功或删除反馈。 */
const notice = ref('')
/** 写请求或检查期间阻止重复提交。 */
const busy = ref(false)
/** 独立标识真实协议检查进度。 */
const checking = ref(false)
/** 当前已发请求的服务器 ID，供列表逐行反馈。 */
const checkingIds = shallowRef<string[]>([])
/** 后端仍在检查启动时启用的 HTTP 服务器。 */
const startupChecking = ref(false)
/** 核对过的批量或单条连接配置。确认后仅用对应的服务器 ID 与修订。 */
const pendingChecks = shallowRef<McpServer[]>([])
/** 每次开始写入或主动检查时递增，避免较早的列表读取覆盖新状态。 */
let listVersion = 0
/** 解析请求等待状态。 */
const parsing = ref(false)
/** 当前已打开的服务器。 */
const activeId = ref('')
/** 按最新服务记录派生详情数据。 */
const activeServer = computed(() => servers.value.find(({ id }) => id === activeId.value))
/** 粘贴内容仅保留在当前设置生命周期。 */
const pasted = ref('')
/** 解析结果，含有效、重复和错误项。 */
const imports = shallowRef<McpImportItem[]>([])
/** 当前确认要导入的结果行下标。 */
const chosen = ref<number[]>([])
/** 目前确认的待保存配置。 */
const drafts = computed(() =>
  chosen.value.flatMap((index) => {
    const item = imports.value[index]
    return item && !item.error && !item.existingId ? [item.draft] : []
  })
)
/** 当前编辑或目录预览，空值时弹窗卸载。 */
const editor = shallowRef<EditSession>()
/** 有依赖或活动许可的配置变动保留原修订，确认时仍由服务端判冲突。 */
const pendingChange = shallowRef<{
  /** 操作时服务器。 */ server: McpServer
  /** 用户本次编辑的配置。 */ draft: McpDraft
  /** 生效后的开关。 */ enabled: boolean
  /** 当前活动许可与版本列表。 */ impact: ReturnType<typeof impactSchema.parse>
}>()
/** 批量添加、删除或本机检查的确认弹窗。 */
const confirmation = ref<ConfirmMode>()
/** 操作弹窗中展示的服务错误，关闭后清空。 */
const modalError = ref('')
/** 可配置的 AI 连接选项。 */
const connections = shallowRef<McpScopeOption[]>([])
/** 真实登记的本机工作空间。 */
const workspaces = shallowRef<McpScopeOption[]>([])
/** 远程范围选项加载失败的公开描述。 */
const scopeError = ref('')
/** 范围初次成功后同一设置访问期间复用。 */
const scopeLoaded = ref(false)
/** 标题接收页面导航和成功保存后的焦点。 */
const titleNode = useTemplateRef('titleNode')
/** 设置内容独立滚动，各 MCP 视图进入时回到顶部。 */
const scrollNode = useTemplateRef('scrollNode')
/** 当前光标所在的弹窗触发按钮，用于取消时恢复。 */
let dialogTrigger: HTMLElement | undefined
/** 所有可见性相关读取的共享生命周期，页面销毁时取消。 */
const lifetime = new AbortController()
/** 单次协议检查的取消信号，离开详情时提前终止。 */
let checkController: AbortController | undefined
/** 一次读取范围选项的取消信号，返回时防止更新失效视图。 */
let scopeController: AbortController | undefined
/** 当前标题配合与设计匹配的动作。 */
const heading = computed(
  () =>
    ({
      [McpView.List]: 'MCP 服务器',
      [McpView.Catalog]: '添加服务器',
      [McpView.Import]: '粘贴配置',
      [McpView.Detail]: activeServer.value?.name ?? 'MCP 服务器'
    })[view.value]
)
/** 各子视图说明与主要任务相匹配。 */
const subtitle = computed(
  () =>
    ({
      [McpView.List]: '管理工具服务的连接、登录和使用范围。',
      [McpView.Catalog]: '从内置精选目录添加，或粘贴已有配置。',
      [McpView.Import]: '预览解析结果，选择要添加的服务器。',
      [McpView.Detail]: '管理连接与认证，查看上次检查发现的工具。'
    })[view.value]
)

/** 转换可见错误，避免输出网络对象或请求数据。
 * @param value 请求失败的错误。
 * @returns 一段安全的错误说明。
 */
function message(value: unknown): string {
  return value instanceof Error ? value.message : 'MCP 操作失败，请重试'
}

/** 启动阶段只读取已保存的状态。页面销毁时释放定时器。 */
const { start: scheduleStartupRead, stop: stopStartupRead } = useTimeoutFn(
  () => load(true),
  startupRefreshMs,
  { immediate: false }
)

/** 从本机刷新已保存配置及启动状态。
 * @param background 为 true 时保留当前操作反馈，并等待进行中的用户提交。
 */
async function load(background = false) {
  if (loading.value) return
  if (background && busy.value) {
    scheduleStartupRead()
    return
  }
  const version = listVersion
  let shouldPoll = startupChecking.value
  loading.value = true
  if (!background) error.value = ''
  try {
    const overview = await readMcpOverview(lifetime.signal)
    if (lifetime.signal.aborted || version !== listVersion) return
    servers.value = overview.servers
    startupChecking.value = overview.startupChecking
    shouldPoll = overview.startupChecking
    loaded.value = true
  } catch (failure) {
    if (!lifetime.signal.aborted && version === listVersion) {
      error.value = message(failure)
      startupChecking.value = false
      shouldPoll = false
    }
  } finally {
    if (!lifetime.signal.aborted) {
      loading.value = false
      if (shouldPoll) scheduleStartupRead()
    }
  }
}

/** 在详情入口并行读取真实可配置范围，任何来源失败都给出可见反馈。 */
async function loadScope() {
  if (scopeLoaded.value || scopeController) return
  const controller = new AbortController()
  scopeController = controller
  const [profiles, builtIn, spaces] = await Promise.allSettled([
    readAIProfiles(controller.signal),
    readAIConnections(controller.signal),
    listWorkspaces(controller.signal)
  ])
  if (controller.signal.aborted) return
  scopeController = undefined
  if (profiles.status === 'fulfilled' || builtIn.status === 'fulfilled') {
    connections.value = [
      ...(builtIn.status === 'fulfilled'
        ? builtIn.value.connections
            .filter((item) => item.enabled && !!item.mode)
            .map(({ provider }) => ({ id: provider, name: aiProviderLabels[provider] }))
        : []),
      ...(profiles.status === 'fulfilled'
        ? profiles.value.profiles.filter((item) => item.enabled)
        : [])
    ]
  }
  if (spaces.status === 'fulfilled') workspaces.value = spaces.value
  scopeLoaded.value = [profiles, builtIn, spaces].every((result) => result.status === 'fulfilled')
  scopeError.value = scopeLoaded.value ? '' : '部分使用范围选项读取失败。重新进入详情可重试。'
}

/** 切换子页面并终止与旧页面相关的只读请求。
 * @param target 目标 MCP 视图。
 */
function navigate(target: McpView) {
  if (target !== view.value) checkController?.abort()
  if (target !== McpView.Detail) {
    scopeController?.abort()
    scopeController = undefined
  }
  error.value = ''
  notice.value = ''
  view.value = target
}

/** 打开保存的服务器详情。
 * @param server 要管理的服务器。
 */
function manage(server: McpServer) {
  activeId.value = server.id
  navigate(McpView.Detail)
  return loadScope()
}

/** 根据解析重复项的 ID 打开已保存配置。
 * @param id Go 识别到的服务器。
 */
async function manageExisting(id: string) {
  let server = servers.value.find((item) => item.id === id)
  if (!server) {
    await load()
    server = servers.value.find((item) => item.id === id)
  }
  if (server) await manage(server)
  else if (!error.value) error.value = '已保存的服务器有变更，请重新解析。'
}

/** 请求 Go 解析当前输入，并预选可以新增的草稿。 */
async function parse() {
  if (parsing.value || !pasted.value.trim()) return
  parsing.value = true
  error.value = ''
  try {
    const items = await parseMcpConfig(pasted.value, lifetime.signal)
    if (lifetime.signal.aborted) return
    imports.value = items
    chosen.value = items.flatMap((item, index) => (item.error || item.existingId ? [] : [index]))
  } catch (failure) {
    if (!lifetime.signal.aborted) error.value = message(failure)
  } finally {
    if (!lifetime.signal.aborted) parsing.value = false
  }
}

/** 捕获弹窗的焦点起点并清空上次错误。 */
function captureTrigger() {
  dialogTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : undefined
  modalError.value = ''
}

/** 打开内置目录预览。
 * @param entry 所选择的目录条目。
 */
function previewCatalog(entry: McpCatalogEntry) {
  captureTrigger()
  editor.value = { mode: McpEditorMode.Catalog, entry, initial: catalogDraft(entry) }
}

/** 编辑导入预览的一行。
 * @param index 该行在解析结果中的下标。
 */
function editImport(index: number) {
  const item = imports.value[index]
  if (!item || item.error || item.existingId) return
  captureTrigger()
  editor.value = { mode: McpEditorMode.Import, initial: item.draft, index }
}

/** 打开已保存配置的编辑弹窗。 */
function editSaved() {
  const server = activeServer.value
  if (!server) return
  captureTrigger()
  editor.value = {
    mode: McpEditorMode.Server,
    initial: editMcpServer(server),
    stored: server.secretNames
  }
}

/** 打开需要用户确认的操作。
 * @param mode 触发确认的业务动作。
 */
function openConfirm(mode: ConfirmMode) {
  captureTrigger()
  confirmation.value = mode
}

/** 关闭弹窗并释放本次弹窗状态。 */
function closeModal() {
  editor.value = undefined
  confirmation.value = undefined
  pendingChecks.value = []
  modalError.value = ''
}

/** Reka 弹窗关闭时恢复有效触发元素，否则焦点留在当前标题。
 * @param event Reka 关闭后的焦点事件。
 */
function restoreFocus(event: Event) {
  event.preventDefault()
  if (dialogTrigger?.isConnected) dialogTrigger.focus()
  else titleNode.value?.focus({ preventScroll: true })
  dialogTrigger = undefined
}

/** 执行一次提交或检查，统一处理错误、重复操作和页面销毁。
 * @param run 实际的同源调用与成功状态更新。
 * @param signal 只读检查的取消信号；写入默认继续到响应或请求超时。
 */
async function action(
  run: (signal: AbortSignal) => Promise<void>,
  signal = new AbortController().signal
) {
  if (busy.value) return
  listVersion++
  busy.value = true
  error.value = ''
  modalError.value = ''
  notice.value = ''
  try {
    await run(signal)
  } catch (failure) {
    if (!lifetime.signal.aborted && !signal.aborted) {
      if (editor.value || confirmation.value) modalError.value = message(failure)
      else error.value = message(failure)
    }
  } finally {
    if (!lifetime.signal.aborted) busy.value = false
  }
}

/** 添加确认的草稿，成功后清除导入文本并回到列表。
 * @param values 已确认的服务器。
 * @param enabled 是否启用它们。
 */
async function add(values: McpDraft[], enabled: boolean) {
  await action(async (signal) => {
    const saved = await addMcpServers(values, enabled, signal)
    if (lifetime.signal.aborted) return
    servers.value = [...servers.value, ...saved]
    closeModal()
    pasted.value = ''
    navigate(McpView.List)
    notice.value = `已添加 ${saved.length} 个服务器`
  })
}

/** 更新单一服务器，保留服务端实际返回的 revision。
 * @param server 被更新的服务器。
 * @param draft 可保存的配置。
 * @param enabled 保存后的开关。
 * @param confirmed 用户已核对本次变更影响时跳过二次询问。
 * @returns 完成保存或进入待确认状态，失败反馈给当前页面。
 */
async function update(server: McpServer, draft: McpDraft, enabled: boolean, confirmed = false) {
  await action(async (signal) => {
    if (
      !confirmed &&
      server.enabled &&
      (!enabled || JSON.stringify(draft) !== JSON.stringify(editMcpServer(server)))
    ) {
      const impact = await mcpRead(
        '/servers/' + server.id + '/impact',
        impactSchema,
        lifetime.signal
      )
      if (lifetime.signal.aborted) return
      if (impact.active || impact.dependencies?.length) {
        pendingChange.value = { server, draft, enabled, impact }
        return
      }
    }
    const saved = await updateMcpServer(server, draft, enabled, signal)
    if (lifetime.signal.aborted) return
    servers.value = servers.value.map((item) => (item.id === saved.id ? saved : item))
    closeModal()
    notice.value = 'MCP 设置已保存'
  })
}

/** 处理配置弹层的确认，导入草稿仍留在预览，只有保存分支写入。
 * @param draft 用户确认的草稿。
 * @param enabled 新增时的开关选择。
 */
async function submitEditor(draft: McpDraft, enabled?: boolean) {
  const session = editor.value
  if (session?.mode === McpEditorMode.Catalog) {
    await add([draft], enabled === true)
  } else if (session?.mode === McpEditorMode.Server && activeServer.value) {
    await update(activeServer.value, draft, activeServer.value.enabled)
  } else if (session?.mode === McpEditorMode.Import && session.index !== undefined) {
    const duplicate = servers.value.find(
      (item) =>
        item.transport !== McpTransport.Builtin &&
        item.name.toLowerCase() === draft.name.toLowerCase()
    )
    const index = session.index
    imports.value = imports.value.map((item, i) =>
      i === index ? { draft, existingId: duplicate?.id } : item
    )
    if (duplicate) chosen.value = chosen.value.filter((value) => value !== index)
    closeModal()
  }
}

/** 保存详情编辑的独立范围。
 * @param scope 用户当前选择的范围。
 */
async function saveScope(scope: McpScope) {
  const server = activeServer.value
  if (server) await update(server, { ...editMcpServer(server), scope }, server.enabled)
}

/** 将列表或详情开关保存到本机数据。
 * @param server 要修改的服务器。
 * @param enabled 新开关值。
 */
async function toggle(server: McpServer, enabled: boolean) {
  await update(server, editMcpServer(server), enabled)
}

/** 按已确认修订检查一个或多个服务器，逐批合并服务返回的状态。
 * @param targets 本次检查的配置快照，包含用户确认的本地命令。
 */
async function runChecks(targets: McpServer[]) {
  if (!targets.length || busy.value) return
  const origin = view.value
  closeModal()
  const controller = new AbortController()
  checkController = controller
  checking.value = true
  try {
    await action(async (signal) => {
      let available = 0
      let needsAuth = 0
      let unavailable = 0
      const failures: string[] = []
      for (let index = 0; index < targets.length && !signal.aborted; index += checkConcurrency) {
        const batch = targets.slice(index, index + checkConcurrency)
        checkingIds.value = batch.map(({ id }) => id)
        const results = await Promise.allSettled(
          batch.map((server) => checkMcpServer(server, signal))
        )
        if (lifetime.signal.aborted) return
        const updates = new Map<string, McpServer>()
        for (const [offset, result] of results.entries()) {
          if (result.status === 'rejected') {
            failures.push(`${batch[offset]?.name ?? 'MCP'} · ${message(result.reason)}`)
            continue
          }
          const checked = result.value
          updates.set(checked.id, checked)
          switch (checked.check?.state) {
            case McpCheckState.Available:
              available++
              break
            case McpCheckState.NeedsAuth:
              needsAuth++
              break
            case McpCheckState.Unavailable:
              unavailable++
              break
          }
        }
        servers.value = servers.value.map((server) => updates.get(server.id) ?? server)
      }
      if (view.value !== origin) return
      if (signal.aborted) {
        notice.value = '已取消检查，保留已完成的结果。'
        return
      }
      if (origin === McpView.List)
        notice.value = `检查完成 · 可用 ${available} · 需认证 ${needsAuth} · 不可用 ${unavailable}`
      const [firstFailure] = failures
      if (firstFailure)
        error.value =
          failures.length === 1 ? firstFailure : `${failures.length} 项检查未完成。${firstFailure}`
    }, controller.signal)
  } finally {
    checkController = undefined
    if (!lifetime.signal.aborted) {
      checking.value = false
      checkingIds.value = []
    }
  }
}

/** 只读 HTTP 可立即检查。启动 stdio 前展示目标命令并等待明确确认。
 * @param targets 当前请求检查的服务器。
 */
async function requestChecks(targets: McpServer[]) {
  if (targets.some(({ transport }) => transport === McpTransport.Stdio)) {
    pendingChecks.value = targets
    openConfirm(ConfirmMode.Check)
  } else {
    await runChecks(targets)
  }
}

/** 删除当前服务器及秘密值，完成后返回列表。 */
async function remove() {
  const server = activeServer.value
  if (!server) return
  await action(async (signal) => {
    await removeMcpServer(server, signal)
    if (lifetime.signal.aborted) return
    servers.value = servers.value.filter((item) => item.id !== server.id)
    closeModal()
    navigate(McpView.List)
    notice.value = 'MCP 服务器已删除'
  })
}

watch(pasted, () => {
  imports.value = []
  chosen.value = []
  error.value = ''
})
watch(
  view,
  () => {
    scrollNode.value?.scrollTo(0, 0)
    titleNode.value?.focus({ preventScroll: true })
  },
  { flush: 'post' }
)
onMounted(async () => {
  titleNode.value?.focus({ preventScroll: true })
  await load()
})
onScopeDispose(() => {
  lifetime.abort()
  stopStartupRead()
  scopeController?.abort()
  checkController?.abort()
})
</script>

<template>
  <div class="settings-detail mcp-settings">
    <header class="settings-header">
      <div class="settings-column settings-header-content">
        <div class="min-w-0">
          <Button
            v-if="view !== McpView.List"
            variant="ghost"
            class="settings-back"
            aria-label="返回 MCP 服务器"
            @click="navigate(McpView.List)"
            ><McpIcon name="arrowLeft" />MCP 服务器</Button
          >
          <h1 ref="titleNode" class="break-all" tabindex="-1">{{ heading }}</h1>
          <p class="settings-subtitle">{{ subtitle }}</p>
        </div>
        <div v-if="view === McpView.List && loaded" class="settings-actions">
          <Button v-if="checking" variant="ghost" @click="checkController?.abort()"
            >取消检查</Button
          >
          <Button
            v-if="servers.some((server) => server.transport !== McpTransport.Builtin)"
            variant="outline"
            :disabled="busy"
            @click="
              requestChecks(servers.filter((server) => server.transport !== McpTransport.Builtin))
            "
          >
            <SettingsIcon :name="SettingsActionIcon.Refresh" :size="16" />{{
              checking ? '检查中…' : '检查连接'
            }}
          </Button>
          <Button :disabled="checking" @click="navigate(McpView.Catalog)">
            <SettingsIcon :name="SettingsActionIcon.Plus" :size="16" />添加服务器
          </Button>
        </div>
        <div v-else-if="view === McpView.Detail && activeServer" class="flex flex-wrap gap-2">
          <Button v-if="checking" variant="ghost" @click="checkController?.abort()"
            >取消检查</Button
          >
          <Button
            v-if="activeServer.transport !== McpTransport.Builtin"
            variant="outline"
            :disabled="busy"
            @click="requestChecks([activeServer])"
          >
            <SettingsIcon :name="SettingsActionIcon.Refresh" :size="16" />{{
              checking ? '检查中…' : '检查连接'
            }}
          </Button>
        </div>
      </div>
    </header>
    <div
      ref="scrollNode"
      class="settings-scroll scrollbar-visible"
      tabindex="0"
      aria-label="MCP 设置内容"
    >
      <div class="settings-column settings-body">
        <div v-if="error" class="settings-card mcp-block mcp-split" role="alert">
          <p class="text-danger">{{ error }}</p>
          <Button v-if="view === McpView.List" variant="outline" :disabled="loading" @click="load()"
            >重新读取</Button
          >
        </div>
        <p v-if="startupChecking" class="settings-caption" role="status">
          本机服务正在检查已启用的 HTTP MCP 服务器…
        </p>
        <p v-if="notice" class="settings-caption" role="status">{{ notice }}</p>
        <p v-if="view === McpView.List && loading && !loaded" role="status">正在读取 MCP 服务器…</p>
        <McpServerList
          v-if="view === McpView.List && loaded"
          :servers="servers"
          :checking-ids="checkingIds"
          :busy="busy"
          @add="navigate(McpView.Catalog)"
          @manage="manage"
          @toggle="toggle"
        />
        <template v-if="view === McpView.Catalog || view === McpView.Import">
          <div class="flex flex-wrap gap-1" role="group" aria-label="添加方式">
            <Button
              :aria-pressed="view === McpView.Catalog"
              :variant="view === McpView.Catalog ? 'secondary' : 'ghost'"
              @click="navigate(McpView.Catalog)"
              ><McpIcon name="layers" />精选目录</Button
            >
            <Button
              :aria-pressed="view === McpView.Import"
              :variant="view === McpView.Import ? 'secondary' : 'ghost'"
              @click="navigate(McpView.Import)"
              ><McpIcon name="tabCode" />粘贴配置</Button
            >
          </div>
          <McpCatalog
            v-if="view === McpView.Catalog"
            :servers="servers"
            @preview="previewCatalog"
            @manage="manage"
          />
          <McpImport
            v-else
            v-model:text="pasted"
            v-model:chosen="chosen"
            :items="imports"
            :parsing="parsing"
            @parse="parse"
            @edit="editImport"
            @manage="manageExisting"
            @preview="openConfirm(ConfirmMode.Import)"
          />
        </template>
        <McpServerDetail
          v-if="view === McpView.Detail && activeServer"
          :key="activeServer.id"
          :server="activeServer"
          :connections="connections"
          :workspaces="workspaces"
          :scope-error="scopeError"
          :checking="checking"
          :busy="busy"
          @edit="editSaved"
          @toggle="toggle(activeServer, $event)"
          @remove="openConfirm(ConfirmMode.Delete)"
          @save-scope="saveScope"
          @refresh="load()"
          @saved="
            (saved) => {
              listVersion++
              servers = servers.map((v) => (v.id === saved.id ? saved : v))
              notice = '工具授权已保存'
            }
          "
        />
      </div>
    </div>
    <McpConfigDialog
      v-if="editor"
      :mode="editor.mode"
      :initial="editor.initial"
      :stored="editor.stored"
      :entry="editor.entry"
      :busy="busy"
      :error="modalError"
      @cancel="closeModal"
      @submit="submitEditor"
      @restore-focus="restoreFocus"
    />
    <Dialog v-if="pendingChange" :open="true" @update:open="!$event && (pendingChange = undefined)">
      <DialogContent class="mcp-modal">
        <DialogTitle>确认变更 {{ pendingChange.server.name }}</DialogTitle>
        <DialogDescription
          >保存会撤销 {{ pendingChange.impact.active }} 个活动许可。以下 Skill
          版本可能需要重新绑定或调整范围。</DialogDescription
        >
        <ul class="max-h-48 overflow-auto text-sm">
          <li v-for="v in pendingChange.impact.dependencies" :key="v" class="break-all">{{ v }}</li>
        </ul>
        <div class="flex justify-end gap-2">
          <Button variant="outline" @click="pendingChange = undefined">取消</Button>
          <Button
            @click="
              update(pendingChange.server, pendingChange.draft, pendingChange.enabled, true);
              pendingChange = undefined
            "
            >确认变更</Button
          >
        </div>
      </DialogContent>
    </Dialog>
    <McpConfirmDialog
      v-if="confirmation"
      :drafts="drafts"
      :server="confirmation === ConfirmMode.Delete ? activeServer : undefined"
      :check-targets="confirmation === ConfirmMode.Check ? pendingChecks : []"
      :batch-check="view === McpView.List"
      :connections="connections"
      :workspaces="workspaces"
      :busy="busy"
      :error="modalError"
      @cancel="closeModal"
      @confirm="add(drafts, $event)"
      @remove="remove"
      @check="runChecks(pendingChecks)"
      @restore-focus="restoreFocus"
    />
  </div>
</template>
