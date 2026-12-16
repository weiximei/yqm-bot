<script setup lang="ts">
/** 独立设置页。由应用外壳控制可见性和分类，保留跨分类及跨工作台的草稿。
 * 依赖应用的 Pinia 与同源 Go 接口；离开时停止可见性相关检查，已确认的写入继续处理。
 * 无插槽或公开方法。父级使用 <SettingsHome :active="settingsActive" :preferred-agent="activeAgentConnection" v-model:tab="tab" />。
 */
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { useMediaQuery } from '@vueuse/core'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { ArrowLeft, RotateCw } from '@lucide/vue'
import SettingsSidebar from '@/pages/settings/blocks/navigation/SettingsSidebar.vue'
import AiAgentDirectory from '@/pages/settings/blocks/ai/AiAgentDirectory.vue'
import AiReleasePanel from '@/pages/settings/blocks/ai/AiReleasePanel.vue'
import AiProfileDecisionDialog from '@/pages/settings/blocks/ai/AiProfileDecisionDialog.vue'
import AiSettingsPanel from '@/pages/settings/blocks/ai/AiSettingsPanel.vue'
import NamedAIProfiles from '@/pages/settings/blocks/ai/NamedAIProfiles.vue'
import WorkspaceSettingsPanel from '@/pages/settings/blocks/workspaces/WorkspaceSettingsPanel.vue'
import GitStatusPanel from '@/components/business/workspace/GitStatusPanel.vue'
import AppearanceSettingsPanel from '@/pages/settings/blocks/appearance/AppearanceSettingsPanel.vue'
import NavigationSettingsPanel from '@/pages/settings/blocks/navigation/NavigationSettingsPanel.vue'
import TestingSettingsPanel from '@/pages/settings/blocks/testing/TestingSettingsPanel.vue'
import MemoryPanel from './blocks/memory/MemoryPanel.vue'
import StoragePanel from './blocks/memory/StoragePanel.vue'
import McpSettingsPanel from '@/pages/settings/blocks/mcp/McpSettingsPanel.vue'
import SkillSettingsPanel from '@/pages/settings/blocks/skills/SkillSettingsPanel.vue'
import ServerSettingsPanel from '@/pages/settings/blocks/server/ServerSettingsPanel.vue'
import DesktopAboutPanel from '@/pages/settings/blocks/about/DesktopAboutPanel.vue'
import DesktopUpdatesPanel from '@/pages/settings/blocks/updates/DesktopUpdatesPanel.vue'
import EnvironmentPanel from '@/pages/settings/blocks/environment/EnvironmentPanel.vue'
import {
  AIInspectionState,
  AIReleasePhase,
  AISettingsView,
  settingsCategories,
  SettingsActionIcon,
  SettingsTab
} from '@/pages/settings/types'
import { useNamedAIProfiles } from '@/pages/settings/composables/useNamedAIProfiles'
import {
  useAgentDirectory,
  type DirectoryChecks
} from '@/pages/settings/composables/useAgentDirectory'
import type { AgentDirectoryEntry } from '@/services/ai-agent-directory'
import { useAIReleases } from '@/pages/settings/composables/useAIReleases'
import { AiProvider } from '@/pages/bot/types'
import { useWorkbenchSettings } from '@/pages/settings/composables/useWorkbenchSettings'
import { useWorkspaceActivity } from '@/pages/settings/composables/useWorkspaceActivity'
import { aiProviderLabels } from '@/pages/bot/data'
import type { AgentProvider } from '@/services/agent'
import { AIDiagnostic, AIInstallComponent } from '@/services/workbench-settings'
import { useCLICommandsStore } from '@/stores/cli-commands'

/** 由工作台控制页面可见性，离开设置后仍保留页面实例。 */
const props = defineProps<{
  /** 当前工作台是否是设置。 */ active: boolean
  /** 当前 Agent 工作台选择的连接键，未选择时为空。 */ preferredAgent: string
}>()
/** 首次打开个人库后保留独立创建任务，切换分类不中断。 */
const skillsMounted = ref(false)
/** 技能详情返回列表的父级入口，首次进入后可用。 */
const skillsPanel = useTemplateRef('skillsPanel')
/** 技能分类是否真正可见，用于取消列表与文件读取。 */
const skillsActive = computed(() => props.active && tab.value === SettingsTab.Skills)
/** 当前分类，切换时通知外壳更新地址。 */
const tab = defineModel<SettingsTab>('tab', { required: true })
/** 展开的内置 AI 连接在同一页面内保留。 */
const expanded = ref(false)
/** 窄屏默认图标栏，用户可在当前会话手动调整。 */
const narrow = useMediaQuery('(max-width: 520px)')
/** 用户手动设置的折叠值，未设置时跟随视口。 */
const sidebarPreference = ref<boolean>()
/** 图标栏当前展开状态，切换分类时保留。 */
const collapsed = computed({
  get: () => sidebarPreference.value ?? narrow.value,
  set: (value: boolean) => {
    sidebarPreference.value = value
  }
})
/** 仅显示 AI 分类时检查本机连接。 */
const aiVisible = computed(() => props.active && tab.value === SettingsTab.Ai)
/** 环境检测打开后也读取同一笔 AI 安装任务。 */
const environmentVisible = computed(() => props.active && tab.value === SettingsTab.Environment)
/** 两个分类共用一次版本确认和后台进度追踪。 */
const installVisible = computed(() => aiVisible.value || environmentVisible.value)
/** 环境检测内是否打开了共用的 AI 安装详情。 */
const environmentRelease = ref(false)
/** 本机服务首次进入后保留终端草稿及已确认的重启结果。 */
const serverMounted = ref(false)
/** Agent 目录持有搜索与新增表单的访问入口。 */
const agentDirectory = useTemplateRef('agentDirectory')
/** 页面标题接收工作台导航后的首焦点。 */
const title = useTemplateRef('title')
/** Go 设置草稿及操作各自独立。 */
const {
  ai,
  aiProvider,
  aiConnections,
  aiNotice,
  catalog,
  catalogBusy,
  catalogError,
  loadCatalog,
  changeConnection,
  selectAI,
  aiDraft,
  aiBusy,
  aiError,
  aiDirty,
  diagnostics,
  inspecting,
  inspectAIConnections,
  loadAI,
  refreshAI,
  commitAI,
  cancelAI,
  spaces,
  selectedSpace,
  workspaceDrafts,
  workspaceBusy,
  workspaceError,
  workspaceDirty,
  workspaceNotice,
  loadSpaces,
  selectSpace,
  setWorkspace,
  createSpace,
  cancelWorkspace,
  commitWorkspace
} = useWorkbenchSettings(aiVisible)
/** 只有与 Go 原路径一致的草稿才展示已登记目录的占用。 */
const registeredSpace = computed(() =>
  spaces.value?.find(
    (space) => space.id === selectedSpace.value?.id && space.root === selectedSpace.value?.root
  )
)
/** 关闭设置、离开分类或修改目录时停止轮询。 */
const monitoredSpace = computed(() =>
  props.active && tab.value === SettingsTab.Workspace ? registeredSpace.value : undefined
)
/** 当前所选工作空间的 Go 活动。 */
const { activity: workspaceActivity, error: workspaceActivityError } =
  useWorkspaceActivity(monitoredSpace)
/** 目录发现、连接保存和错误反馈由本机服务返回。 */
const {
  entries: directoryEntries,
  updates: directoryUpdates,
  error: directoryError,
  busy: directoryBusy,
  refresh: refreshDirectory,
  add: addDirectory
} = useAgentDirectory(aiVisible)
/** 全部命名连接和可跨关闭保留的草稿。 */
const profileEditor = useNamedAIProfiles(aiVisible, refreshDirectory)
/** 启停以 Go 已保存的品牌及命名连接快照为准，草稿不会启动目录探测。 */
const cliCommands = useCLICommandsStore()
watch(
  [aiConnections, profileEditor.saved],
  async ([brands, profiles], [previousBrands, previousProfiles]) => {
    await cliCommands.confirmEnabled(
      brands !== previousBrands ? brands : undefined,
      profiles !== previousProfiles ? profiles : undefined
    )
  }
)
/** 页面需要单独处理的命名连接状态。 */
const {
  dirty: profileDirty,
  decision: profileDecision,
  hasNameProblems: profileNameInvalid
} = profileEditor
/** 单独管理的命名连接 ID，空值表示未进入管理。 */
const activeProfile = ref('')
/** 目录与总览共享同一次命名连接诊断。 */
const directoryChecks = computed<DirectoryChecks>(() => {
  const results: DirectoryChecks = {}
  for (const entry of directoryEntries.value)
    results[entry.id] = profileEditor.diagnostics.value[entry.profileId]
  return results
})
/** AI 设置右侧独立的目录与安装详情导航。 */
const aiView = ref(AISettingsView.Overview)
/** 管理区是否打开账号操作，行内登录入口可直接开启。 */
const showAuth = ref(false)
/** 版本查询及进度由设置页持有，离开页面不会终止已确认的安装。 */
const {
  versions: releases,
  task: releaseTask,
  review,
  confirm,
  leave,
  installing
} = useAIReleases(installVisible, diagnostics, refreshAIDirectory, environmentVisible)
/** 正在安装且总览已有对应连接行时，直接使用行内进度入口。 */
const operationOnRow = computed(() => {
  const task = releaseTask.value
  if (!task || !installing.value || aiView.value !== AISettingsView.Overview || activeProfile.value)
    return false
  if (!task.agentId)
    return aiConnections.value?.connections.some(
      ({ provider, mode }) => provider === task.provider && !!mode
    )
  const entry = directoryEntries.value.find(({ id }) => id === task.agentId)
  return !!entry && profileEditor.profiles.value.some(({ id }) => id === entry.profileId)
})
/** 是否正在显示 Agent 目录。 */
const aiDirectory = computed(
  () => tab.value === SettingsTab.Ai && aiView.value === AISettingsView.Directory
)
/** 安装与更新页显示已选任务，其他页空缺。 */
const aiRelease = computed(() =>
  (tab.value === SettingsTab.Ai && aiView.value === AISettingsView.Release) ||
  (tab.value === SettingsTab.Environment && environmentRelease.value)
    ? releaseTask.value
    : undefined
)
/** 当前版本页面的品牌名称，外部安装使用官方 OpenCode。 */
const releaseName = computed(
  () =>
    aiRelease.value?.name ??
    aiRelease.value?.agent?.name ??
    (aiRelease.value?.provider === AiProvider.External
      ? 'OpenCode'
      : aiRelease.value
        ? aiProviderLabels[aiRelease.value.provider]
        : '')
)
/** 设置内容独立滚动，分类切换时回到顶部。 */
const scroller = useTemplateRef('scroller')
/** 标题和说明来自同一分类注册表。 */
const category = computed(
  () => settingsCategories.find((item) => item.id === tab.value) ?? settingsCategories[0]!
)
/** 当前页面标题与说明，同步目录和版本状态。 */
const heading = computed(() => {
  if (aiDirectory.value) return '添加 AI'
  const task = aiRelease.value
  if (!task)
    return tab.value === SettingsTab.Ai && activeProfile.value
      ? '管理命名连接'
      : category.value.label
  const action = task.update ? '更新' : '安装'
  switch (task.phase) {
    case AIReleasePhase.Waiting:
      return `${releaseName.value} · 等待空闲`
    case AIReleasePhase.Running:
      return `正在${action} ${releaseName.value}`
    case AIReleasePhase.Done:
      return `${releaseName.value} ${action}完成`
    case AIReleasePhase.Failed:
      return `${releaseName.value} ${action}未完成`
    default:
      return `${action} ${releaseName.value}`
  }
})
/** 当前标题下的说明，反映真实操作阶段。 */
const subtitle = computed(() => {
  if (aiDirectory.value) return '从本机支持的 Agent 中选择。'
  if (aiRelease.value) {
    if (aiRelease.value.phase === AIReleasePhase.Waiting) return '现有会话结束后自动开始。'
    if (installing.value) return '操作进行中，完成后会重新检查连接。'
    if (aiRelease.value.phase === AIReleasePhase.Done) return '已发布到工作台目录。'
    return '通过官方发行版管理这台电脑上的 Agent。'
  }
  if (tab.value === SettingsTab.Ai && activeProfile.value)
    return `${profileEditor.selected.value?.name || '命名连接'} · 管理登录、模型与启动设置。`
  return tab.value === SettingsTab.Ai && expanded.value
    ? `${aiProviderLabels[aiProvider.value]} · 管理登录、模型与启动设置。`
    : category.value.description
})
/** 正在处理当前分类时避免重复操作。 */
const busy = computed(() =>
  tab.value === SettingsTab.Ai
    ? aiBusy.value || profileEditor.saving.value
    : tab.value === SettingsTab.Workspace && workspaceBusy.value
)
/** 当前分类的真实操作失败反馈。 */
const error = computed(() =>
  tab.value === SettingsTab.Ai
    ? aiError.value || (aiDirectory.value || aiRelease.value ? '' : profileEditor.error.value)
    : tab.value === SettingsTab.Workspace
      ? workspaceError.value
      : ''
)
/** 保存按钮文案按照当前分类及编辑状态显示。 */
const primaryText = computed(() => {
  if (aiRelease.value) {
    switch (aiRelease.value.phase) {
      case AIReleasePhase.Confirm:
        if (aiRelease.value.release?.component === AIInstallComponent.Adapter) return '安装适配器'
        if (aiRelease.value.release?.component === AIInstallComponent.Runtime) return '补齐运行时'
        if (aiRelease.value.release?.component === AIInstallComponent.Existing) return '完成'
        return aiRelease.value.update ? '更新' : '安装并添加'
      case AIReleasePhase.Running:
      case AIReleasePhase.Waiting:
        if (environmentRelease.value) return '返回环境检测'
        return aiRelease.value.agentId ? '返回目录' : '返回总览'
      case AIReleasePhase.Failed:
        return '重新检查版本'
      case AIReleasePhase.Loading:
        return '查询中'
      default:
        return '完成'
    }
  }
  if (tab.value === SettingsTab.Workspace) return '保存空间'
  return profileDirty.value && !aiDirty.value ? '保存连接' : '保存设置'
})
/** 有保存内容或发行操作时显示主按钮。 */
const showPrimaryAction = computed(
  () =>
    !!aiRelease.value ||
    (tab.value === SettingsTab.Workspace && workspaceDirty.value) ||
    (tab.value === SettingsTab.Ai &&
      !aiDirectory.value &&
      !activeProfile.value &&
      (aiDirty.value || profileDirty.value))
)
/** 即使固定品牌尚未编辑，也可取消管理并回到默认工具。 */
const showCancelAction = computed(() =>
  tab.value === SettingsTab.Workspace
    ? workspaceDirty.value || !!workspaceActivityError.value
    : tab.value === SettingsTab.Ai &&
      aiView.value === AISettingsView.Overview &&
      !activeProfile.value &&
      (expanded.value || aiDirty.value || profileDirty.value)
)
/** 有任何操作时使用表单操作区的样式。 */
const showActions = computed(() => showPrimaryAction.value || showCancelAction.value)
/** 保存区的真实活动状态。 */
const footerNotice = computed(() => {
  if (tab.value === SettingsTab.Workspace)
    return workspaceDirty.value ? '有未保存的空间修改。' : workspaceNotice.value
  if (tab.value !== SettingsTab.Ai) return ''
  if (releaseTask.value?.phase === AIReleasePhase.Waiting) return '操作已排队，当前会话继续执行。'
  if (aiRelease.value) {
    if (installing.value) return '稍后可以返回查看进度。'
    return aiRelease.value.phase === AIReleasePhase.Confirm &&
      aiRelease.value.release?.component !== AIInstallComponent.Existing
      ? '安装完成后会自动重新检查。'
      : ''
  }
  if (activeProfile.value || aiDirectory.value) return ''
  if (profileDirty.value) return '有未保存的连接设置。'
  if (aiDirty.value) return '有未保存的默认配置。'
  const hasFailedCheck =
    Object.values(diagnostics.value).some(
      (state) =>
        state === AIInspectionState.RequestFailed ||
        (typeof state === 'object' && state.status === AIDiagnostic.Failed)
    ) ||
    Object.values(profileEditor.diagnostics.value).some(
      ({ status }) => status === AIDiagnostic.Failed
    )
  return hasFailedCheck ? '已保留其他连接的结果，可逐项重试。' : aiNotice.value
})
/** 本机检查未全部结束时避免重复提交。 */
const checking = computed(
  () => aiBusy.value || inspecting.value || profileEditor.checking.value.length > 0
)
/** 立即保存连接启停。总览切换到 Go 确认的默认连接，展开区保留当前管理目标。
 * @param provider 当前操作的连接品牌。
 * @param enabled 用户选择的启停状态。
 * @returns 清单及当前显示偏好同步结束。
 */
async function toggleAI(provider: AgentProvider, enabled: boolean): Promise<void> {
  await changeConnection(provider, { enabled }, !expanded.value)
}

/** 取消本次编辑，返回默认连接总览。
 * @returns 当前偏好回读及切换完成。
 */
async function cancelAIEdit(): Promise<void> {
  profileEditor.discard()
  activeProfile.value = ''
  await cancelAI()
  expanded.value = false
  if (aiConnections.value?.defaultProvider) await selectAI(aiConnections.value.defaultProvider)
}

/** 切换 AI 区块，重置滚动并聚焦内容区以便继续操作。
 * @param view 目标区块。
 * @returns 目标区块准备可交互。
 */
async function navigateAI(view: AISettingsView): Promise<void> {
  aiView.value = view
  await focusTitle()
}

/** 将主内容滚动复位并将键盘焦点定位到页标题。
 * @returns 页面更新并可聚焦后完成。
 */
async function focusTitle(): Promise<void> {
  await nextTick()
  if (!props.active) return
  if (scroller.value) scroller.value.scrollTop = 0
  title.value?.focus({ preventScroll: true })
}

/** 重选个人库分类时返回列表，供详情内的侧栏导航使用。
 * @param next 当前被重复选择的设置分类。
 * @returns 适用的列表导航已结算。
 */
async function reselectCategory(next: SettingsTab): Promise<void> {
  if (next === SettingsTab.Skills) await skillsPanel.value?.back()
}

/** 从目录打开已有连接及可选登录区。
 * @param provider 目标品牌。
 * @param login 是否直接打开账号管理。
 * @returns 连接设置已尝试读取。
 */
async function manageFromDirectory(provider: AiProvider, login: boolean): Promise<void> {
  activeProfile.value = ''
  expanded.value = true
  showAuth.value = login
  await navigateAI(AISettingsView.Overview)
  await selectAI(provider)
}

/** 更新品牌诊断及独立工具目录，读取各自的实际状态。
 * @returns 两组本机状态更新完成。
 */
async function refreshAIDirectory(): Promise<void> {
  await Promise.all([refreshAI(), refreshDirectory(), profileEditor.load()])
}

/** 打开指定命名连接的管理页，保留同一份编辑副本。
 * @param id 连接的稳定身份。
 * @returns 页面标题已接收焦点。
 */
async function openNamedProfile(id: string): Promise<void> {
  expanded.value = false
  showAuth.value = false
  profileEditor.edit(id)
  activeProfile.value = id
  await focusTitle()
}

/** 返回 AI 总览，保留未提交的命名连接草稿。
 * @returns 总览标题已接收焦点。
 */
async function closeNamedProfile(): Promise<void> {
  activeProfile.value = ''
  await focusTitle()
}

/** 将启停动作加入连接草稿并展开对应管理区。
 * @param id 用户选择的命名连接。
 * @param enabled 草稿中的启停值。
 * @returns 管理页已打开且有效启停值已更新。
 */
async function toggleNamedEnabled(id: string, enabled: boolean): Promise<void> {
  if (activeProfile.value !== id) await openNamedProfile(id)
  const selected = profileEditor.selected.value
  if (selected?.id === id && id !== profileEditor.draft.value?.defaultId) selected.enabled = enabled
}

/** 管理目录中已添加的连接时回到总览对应行。
 * @param id Go 确认的连接身份。
 * @returns 总览完成切换。
 */
async function manageNamedFromDirectory(id: string): Promise<void> {
  aiView.value = AISettingsView.Overview
  await openNamedProfile(id)
}

/** 添加已经安装的目录工具，由 Go 保存并回读目录。
 * @param agent 用户明确选择的目录项。
 * @returns 连接操作已结束。
 */
async function addFromDirectory(agent: AgentDirectoryEntry): Promise<void> {
  const id = await addDirectory(agent)
  if (id) await profileEditor.load()
}

/** 从目录进入单个工具的发行版确认。
 * @param agent 工具的固定目录身份与名称。
 * @param update 是否安装新版本。
 * @returns 版本检查已结束。
 */
async function reviewDirectoryAgent(agent: AgentDirectoryEntry, update: boolean): Promise<void> {
  if (installing.value) return
  const query = review(agent.provider, update, agent)
  await navigateAI(AISettingsView.Release)
  await query
}

/** 返回目录安装的发起页，品牌单独管理继续返回 AI 总览。
 * @returns 已恢复发起页。
 */
async function backFromRelease(): Promise<void> {
  const agent = aiRelease.value?.agentId
  if (environmentRelease.value) {
    if (!aiRelease.value?.operationId && !installing.value) leave()
    environmentRelease.value = false
    await focusTitle()
    return
  }
  leave()
  await navigateAI(agent ? AISettingsView.Directory : AISettingsView.Overview)
}

/** 在环境检测内打开当前安装的同一份详情。
 * @returns 安装详情已经显示，标题获得焦点。
 */
async function showEnvironmentRelease(): Promise<void> {
  environmentRelease.value = true
  await focusTitle()
}

/** 从环境检测选择工具后读出实际版本，沿用同一份明确的安装确认。
 * @param provider 被选定的工具。
 * @param update 本机已有版本时使用更新流程。
 * @returns 发行版确认信息已取得或查询失败已显示。
 */
async function reviewEnvironmentRelease(provider: AiProvider, update: boolean): Promise<void> {
  if (installing.value) return
  const query = review(provider, update)
  await showEnvironmentRelease()
  await query
}

/** 关闭完成的安装详情并直接展示已保存的命名连接。
 * @param id Go 在安装回执中确认的连接身份。
 * @returns 连接管理页已打开。
 */
async function manageInstalledProfile(id: string): Promise<void> {
  if (environmentRelease.value) {
    environmentRelease.value = false
    tab.value = SettingsTab.Ai
  }
  if (!profileEditor.profiles.value.some((item) => item.id === id)) await profileEditor.load()
  leave()
  await manageNamedFromDirectory(id)
}

/** 打开检查确认。获取版本只读，页脚明确确认后才安装。
 * @param provider 目标品牌。
 * @param update 是否为现有连接的更新。
 * @returns 下载目标已载入或已报告查询失败。
 */
async function reviewRelease(provider: AiProvider, update: boolean): Promise<void> {
  if (installing.value) return
  const query = review(provider, update)
  await navigateAI(AISettingsView.Release)
  await query
}

/** 从确认或运行页面回到总览。已确认的安装继续等待 Go。
 * @returns 总览已显示。
 */
async function returnToAI(): Promise<void> {
  leave()
  activeProfile.value = ''
  await navigateAI(AISettingsView.Overview)
}

/** 保存当前分类草稿，或执行已明确选择的发行操作。
 * @returns 程序等待所需的写入确认。
 */
async function finish(): Promise<void> {
  if (aiRelease.value) {
    if (
      aiRelease.value.phase === AIReleasePhase.Confirm &&
      aiRelease.value.release?.component === AIInstallComponent.Existing
    ) {
      await backFromRelease()
      return
    }
    if (
      aiRelease.value.phase === AIReleasePhase.Confirm ||
      aiRelease.value.phase === AIReleasePhase.Failed
    )
      await confirm()
    else if (aiRelease.value.phase === AIReleasePhase.Done) await backFromRelease()
    else if (installing.value) await backFromRelease()
  } else if (tab.value === SettingsTab.Workspace && selectedSpace.value) {
    await commitWorkspace()
  } else if (tab.value === SettingsTab.Ai && aiDirty.value) {
    await commitAI()
  } else if (tab.value === SettingsTab.Ai && profileDirty.value) {
    await profileEditor.save()
  }
}

// 移除草稿或重新读取后，回到总览继续保存或取消，不能把另一条连接显示在原管理页里。
watch(profileEditor.profiles, (profiles) => {
  if (activeProfile.value && !profiles.some(({ id }) => id === activeProfile.value))
    return closeNamedProfile()
})

watch(
  () => releaseTask.value?.phase,
  (phase) => {
    if (
      aiVisible.value &&
      phase === AIReleasePhase.Waiting &&
      aiView.value === AISettingsView.Release
    )
      return navigateAI(AISettingsView.Overview)
  }
)

watch(aiVisible, (visible) => {
  if (visible) return
  showAuth.value = false
  if (
    releaseTask.value?.phase === AIReleasePhase.Loading ||
    releaseTask.value?.phase === AIReleasePhase.Confirm
  ) {
    leave()
    aiView.value = AISettingsView.Overview
  }
})

watch(environmentVisible, (visible) => {
  if (visible || !environmentRelease.value) return
  environmentRelease.value = false
  if (
    releaseTask.value?.phase === AIReleasePhase.Loading ||
    releaseTask.value?.phase === AIReleasePhase.Confirm
  )
    leave()
})

watch(
  [() => props.active, tab],
  async ([visible, active], [wasVisible, previous]) => {
    if (!visible) return
    if (active === SettingsTab.Server) serverMounted.value = true
    if (active === SettingsTab.Skills) skillsMounted.value = true
    if (!wasVisible || active !== previous) await focusTitle()
    if (!props.active || active !== tab.value) return
    if (active === SettingsTab.Ai && !ai.value) await loadAI()
    else if (active === SettingsTab.Workspace && !spaces.value) await loadSpaces()
  },
  { immediate: true }
)
</script>

<template>
  <main class="web-settings" aria-label="设置">
    <SettingsSidebar v-model="tab" v-model:collapsed="collapsed" @reselect="reselectCategory" />
    <SkillSettingsPanel
      v-if="skillsMounted"
      ref="skillsPanel"
      v-show="skillsActive"
      :active="skillsActive"
      :preferred-agent="preferredAgent"
    />
    <McpSettingsPanel v-if="active && tab === SettingsTab.Mcp" />
    <div v-else-if="tab !== SettingsTab.Skills" class="settings-detail">
      <header class="settings-header">
        <div class="settings-column settings-header-content">
          <div class="min-w-0">
            <Button
              v-if="aiDirectory || aiRelease || (tab === SettingsTab.Ai && activeProfile)"
              size="sm"
              variant="ghost"
              class="settings-back"
              :aria-label="
                environmentRelease
                  ? '返回环境检测'
                  : aiRelease
                    ? '回到 AI 设置总览'
                    : '返回 AI 设置'
              "
              @click="environmentRelease ? backFromRelease() : returnToAI()"
            >
              <ArrowLeft :size="16" :stroke-width="1.5" aria-hidden="true" />
              {{ environmentRelease ? '环境检测' : 'AI 设置' }}
            </Button>
            <h1 ref="title" tabindex="-1">{{ heading }}</h1>
            <p class="settings-subtitle">{{ subtitle }}</p>
          </div>
          <div
            v-if="tab === SettingsTab.Ai && !aiRelease && !activeProfile"
            class="settings-actions"
          >
            <Button
              v-if="aiDirectory"
              :disabled="directoryBusy || !profileEditor.canAdd.value"
              @click="agentDirectory?.openNamedEditor()"
            >
              <SettingsIcon :name="SettingsActionIcon.Plus" :size="16" />新增连接
            </Button>
            <template v-else>
              <Button variant="outline" :disabled="checking" @click="refreshAIDirectory">
                <SettingsIcon :name="SettingsActionIcon.Refresh" :size="16" />重新检查
              </Button>
              <Button @click="navigateAI(AISettingsView.Directory)">
                <SettingsIcon :name="SettingsActionIcon.Plus" :size="16" />添加 AI
              </Button>
            </template>
          </div>
          <Button
            v-else-if="tab === SettingsTab.Workspace && spaces"
            :disabled="workspaceBusy || workspaceDrafts.length >= 50"
            @click="createSpace"
          >
            <SettingsIcon :name="SettingsActionIcon.Plus" :size="16" />新增空间
          </Button>
        </div>
      </header>
      <div
        ref="scroller"
        class="settings-scroll scrollbar-visible"
        tabindex="0"
        aria-label="设置内容"
      >
        <div class="settings-column settings-body">
          <template v-if="aiVisible">
            <div v-if="releaseTask && !aiRelease && !operationOnRow" class="release-tracking">
              <Button variant="outline" @click="navigateAI(AISettingsView.Release)"
                ><SettingsIcon
                  :name="
                    releaseTask.update ? SettingsActionIcon.Update : SettingsActionIcon.Install
                  "
                  :size="16"
                />查看{{ releaseTask.update ? '更新' : '安装' }}状态</Button
              >
            </div>
            <AiAgentDirectory
              ref="agentDirectory"
              v-if="aiDirectory"
              :entries="directoryEntries"
              :editor="profileEditor"
              :checks="directoryChecks"
              :updates="directoryUpdates"
              :connections="aiConnections?.connections ?? []"
              :error="directoryError"
              :diagnostics="diagnostics"
              :releases="releases"
              :busy="aiBusy || directoryBusy"
              :installing="installing"
              @manage="manageFromDirectory"
              @profile="manageNamedFromDirectory"
              @refresh="refreshDirectory"
              @install="reviewDirectoryAgent"
              @add="addFromDirectory"
              @antigravity="reviewRelease(AiProvider.Google, false)"
            />
            <AiReleasePanel
              v-else-if="aiRelease"
              :task="aiRelease"
              @back="backFromRelease"
              @profile="manageInstalledProfile"
            />
            <NamedAIProfiles
              v-else-if="activeProfile"
              :key="activeProfile"
              :editor="profileEditor"
              :directory-entries="directoryEntries"
              inline
              @close="closeNamedProfile"
            />
            <AiSettingsPanel
              v-else
              v-model:draft="aiDraft"
              v-model:expanded="expanded"
              v-model:auth="showAuth"
              :releases="releases"
              :directory-entries="directoryEntries"
              :editor="profileEditor"
              :directory-updates="directoryUpdates"
              :installing="installing"
              :operation="installing ? releaseTask : undefined"
              :failed="!!aiError"
              :provider="aiProvider"
              :settings="ai"
              :connections="aiConnections"
              :catalog="catalog"
              :catalog-busy="catalogBusy"
              :catalog-error="catalogError"
              :diagnostics="diagnostics"
              :inspecting="inspecting"
              :busy="aiBusy"
              @check-login="inspectAIConnections"
              @provider="
                (provider) => {
                  activeProfile = ''
                  selectAI(provider)
                }
              "
              @catalog="loadCatalog(true)"
              @default="(provider) => changeConnection(provider, { makeDefault: true })"
              @enable="toggleAI"
              @profile="openNamedProfile"
              @enable-profile="toggleNamedEnabled"
              @directory-install="reviewDirectoryAgent"
              @install="reviewRelease"
              @tracking="navigateAI(AISettingsView.Release)"
            />
          </template>
          <template v-else-if="active && tab === SettingsTab.Workspace">
            <WorkspaceSettingsPanel
              :spaces="workspaceDrafts"
              :current="selectedSpace"
              :busy="workspaceBusy"
              :loaded="!!spaces"
              :registered="!!registeredSpace"
              :activity="workspaceActivity"
              :activity-error="workspaceActivityError"
              @select="selectSpace"
              @change="setWorkspace"
              @retry="loadSpaces"
            />
            <GitStatusPanel :workspace-id="registeredSpace?.id" />
          </template>
          <template v-else-if="environmentVisible">
            <AiReleasePanel
              v-if="aiRelease"
              :task="aiRelease"
              @back="backFromRelease"
              @profile="manageInstalledProfile"
            />
            <EnvironmentPanel
              v-else
              :task="releaseTask"
              :installing="installing"
              @review="reviewEnvironmentRelease"
              @details="showEnvironmentRelease"
            />
          </template>
          <MemoryPanel v-else-if="active && tab === SettingsTab.Memory" />
          <StoragePanel v-else-if="active && tab === SettingsTab.Storage" />
          <AppearanceSettingsPanel v-else-if="tab === SettingsTab.Appearance" />
          <TestingSettingsPanel v-else-if="active && tab === SettingsTab.Testing" />
          <NavigationSettingsPanel v-else-if="tab === SettingsTab.Navigation" />
          <DesktopAboutPanel v-else-if="tab === SettingsTab.About" />
          <DesktopUpdatesPanel v-else-if="active && tab === SettingsTab.Updates" />

          <ServerSettingsPanel
            v-if="serverMounted"
            v-show="tab === SettingsTab.Server"
            :active="active && tab === SettingsTab.Server"
          />
          <footer
            v-if="showActions || error || footerNotice"
            class="settings-footer"
            :class="{ 'settings-card': showActions }"
          >
            <p v-if="error" class="settings-caption min-w-0 flex-1 text-danger" role="alert">
              {{ error }}
            </p>
            <p v-else class="settings-caption min-w-0 flex-1" role="status">{{ footerNotice }}</p>
            <Button
              v-if="showCancelAction"
              variant="ghost"
              :disabled="busy"
              @click="tab === SettingsTab.Ai ? cancelAIEdit() : cancelWorkspace()"
            >
              <SettingsIcon :name="SettingsActionIcon.Cancel" :size="16" />取消
            </Button>
            <Button
              v-if="showPrimaryAction"
              :disabled="
                busy ||
                aiRelease?.phase === AIReleasePhase.Loading ||
                (aiRelease?.phase === AIReleasePhase.Confirm &&
                  aiRelease.update &&
                  !aiRelease.agentId &&
                  aiRelease.release?.component !== AIInstallComponent.Existing &&
                  aiRelease.release?.managed === aiRelease.release?.latest) ||
                (tab === SettingsTab.Ai &&
                  !aiDirectory &&
                  !aiRelease &&
                  ((aiDirty && catalogBusy) ||
                    (!aiDirty &&
                      ((expanded && !profileDirty) || (profileDirty && profileNameInvalid)))))
              "
              :variant="
                aiRelease?.phase === AIReleasePhase.Running ||
                aiRelease?.phase === AIReleasePhase.Waiting ||
                aiRelease?.phase === AIReleasePhase.Failed
                  ? 'outline'
                  : 'default'
              "
              @click="finish"
            >
              <SettingsIcon
                v-if="aiRelease?.phase === AIReleasePhase.Confirm"
                :name="aiRelease.update ? SettingsActionIcon.Update : SettingsActionIcon.Install"
                :size="16"
              />
              <RotateCw
                v-else-if="aiRelease?.phase === AIReleasePhase.Failed"
                :size="16"
                aria-hidden="true"
              />
              <SettingsIcon
                v-else
                :name="
                  installing && aiRelease
                    ? SettingsActionIcon.Cancel
                    : (tab === SettingsTab.Ai &&
                          !aiDirectory &&
                          !aiRelease &&
                          (aiDirty || expanded || profileDirty)) ||
                        tab === SettingsTab.Workspace ||
                        tab === SettingsTab.Navigation
                      ? SettingsActionIcon.Save
                      : SettingsActionIcon.Check
                "
                :size="16"
              />
              {{ primaryText }}
            </Button>
          </footer>
        </div>
      </div>
    </div>
    <AiProfileDecisionDialog
      v-if="aiVisible"
      v-model="profileDecision"
      @confirm="profileEditor.confirm"
    />
  </main>
</template>

<style>
.web-settings {
  display: flex;
  flex: 1;
  min-height: 0;
  min-width: 0;
  --control-height: 28px;
  --settings-preview-control-height: 32px;
  --settings-column-width: 930px;
  --settings-gutter: 20px;
  --settings-start: var(--settings-gutter);
  background: var(--background);
  font-family: 'Noto Sans SC', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
  font-size: 12px;
  line-height: 18px;
}
.web-settings .settings-detail {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
.web-settings .settings-header,
.web-settings .settings-scroll {
  padding-inline: var(--settings-gutter);
}
.web-settings .settings-column {
  width: 100%;
  max-width: var(--settings-column-width);
  margin-inline: auto;
}
.web-settings .settings-header {
  border-bottom: 1px solid var(--border);
}
.web-settings .settings-header-content {
  display: flex;
  min-height: 96px;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-block: 10px 6px;
}
.web-settings .settings-header h1 {
  font-size: 20px;
  font-weight: 500;
  line-height: 30px;
  outline: none;
}
.web-settings .settings-subtitle {
  margin-top: 4px;
  color: var(--muted-foreground);
  font-size: 13px;
  line-height: 20px;
}
.web-settings :is(.settings-header, .settings-footer) [data-slot='button'] {
  border-radius: 6px;
}
.web-settings .settings-actions,
.web-settings .settings-footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.web-settings .settings-back {
  height: 20px;
  margin-inline-start: -4px;
  padding-inline: 4px;
  color: var(--muted-foreground);
}
.web-settings .settings-footer.settings-card {
  padding: 12px 14px;
}
.web-settings .settings-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  outline-offset: -2px;
}
.web-settings .settings-body {
  display: grid;
  align-content: start;
  gap: 16px;
  min-width: 0;
  padding-block: 24px;
}
.web-settings .settings-stack {
  display: grid;
  min-width: 0;
  gap: 16px;
}
.web-settings .settings-card,
.web-settings .ai-lifecycle-list {
  min-width: 0;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface);
}
.web-settings h3 {
  font-size: 14px;
  font-weight: 500;
  line-height: 22px;
}
.web-settings [data-slot='button'] {
  gap: 6px;
  font-size: 12px;
  line-height: 18px;
  --app-region: no-drag;
}
.web-settings :is([data-slot='input'], [data-slot='select-trigger']) {
  height: 28px;
  font-size: 12px;
  line-height: 18px;
}
.web-settings [data-slot='select-trigger'] {
  background: var(--background);
}
[data-settings-window-layout] .web-settings .settings-header {
  --app-region: drag;
  padding-inline-end: max(
    var(--settings-gutter),
    calc(var(--mygo-titlebar-inset-right, 0px) + 12px)
  );
}
[data-inset-traffic-lights] .web-settings {
  --settings-mac-rail-width: 56px;
}
[data-inset-traffic-lights]
  .web-settings
  .settings-sidebar[data-collapsed='true']
  + .settings-detail
  .settings-header-content {
  /* 居中留白不足时，补齐窄窗口中伸出图标栏的原生控件空间。 */
  padding-inline-start: max(
    0px,
    calc(
      var(--workspace-window-controls-width, 0px) + 8px - var(--settings-mac-rail-width) -
        var(--settings-start) - max(0px, (100% - var(--settings-column-width)) / 2)
    )
  );
}
[data-settings-window-layout][data-compact-navigation] .web-settings .settings-header-content {
  padding-top: max(42px, var(--mygo-titlebar-height, 0px));
  padding-bottom: 12px;
}
@media (max-width: 920px) {
  .web-settings {
    --settings-gutter: 12px;
  }
  .web-settings .settings-header-content {
    flex-wrap: wrap;
  }
}
@media (max-width: 640px) {
  .web-settings .settings-header-content {
    padding-top: 46px;
  }
  [data-settings-window-layout] .web-settings .settings-header {
    padding-inline-end: var(--settings-gutter);
  }
  [data-settings-window-layout] .web-settings .settings-detail .settings-header-content {
    padding-top: calc(46px + var(--mygo-titlebar-height, 0px));
  }
}
@media (max-width: 400px) {
  .web-settings {
    --settings-gutter: 8px;
  }
}
</style>
