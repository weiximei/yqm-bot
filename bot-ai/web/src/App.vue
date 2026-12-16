<script setup lang="ts">
/** Web 工作台外壳：协调页面和独立于页面布局的全局导航，切换时保留已挂载的工作台。 */
import {
  computed,
  defineAsyncComponent,
  onMounted,
  onScopeDispose,
  provide,
  ref,
  useTemplateRef
} from 'vue'
import { storeToRefs } from 'pinia'
import McpQuestions from '@/components/business/conversation/McpQuestions.vue'
import DesktopTitleBar from '@/components/business/navigation/DesktopTitleBar.vue'
import FloatingNavigation from '@/components/business/navigation/FloatingNavigation.vue'
import { TooltipProvider } from '@/components/ui/tooltip'
import BotHome from '@/pages/bot/BotHome.vue'
import { settingsCategories, SettingsTab } from '@/pages/settings/types'
import { NavigationItem, useNavigationStore, type WorkspacePage } from '@/stores/navigation'
import { useModelCatalogsStore } from '@/stores/model-catalogs'
import { useCLICommandsStore } from '@/stores/cli-commands'
import { setFeedbackExplained } from '@/services/feedback-model'
import { readProfile } from '@/services/profile'
import { readAgentSession, type AgentSession } from '@/services/agent'
import type { TestDevelopmentTask } from '@/services/testing-types'
import { TestingView, testingLocation, type TestingLocation } from '@/pages/testing/presentation'
import type { HistoryEntry } from '@/services/conversation-history'
import {
  desktopAppName,
  desktopDataId,
  desktopDestinationEvent,
  DesktopDestinationKind,
  desktopUsesInsetTrafficLights,
  desktopUsesRightWindowControls,
  takeDesktopDestination
} from '@/services/desktop-workbench'
import { ReviewRecipientKind, type ReviewReceipt } from '@/services/worktree-comments'
import { worktreeReceiptNavigation } from '@/components/business/workspace/reviewReceiptNavigation'

/** 设置页与预览素材在第一次访问时加载。 */
const SettingsHome = defineAsyncComponent(() => import('@/pages/settings/SettingsHome.vue'))
/** 浏览器恢复过的共享浮动菜单偏好。 */
const { preferences } = storeToRefs(useNavigationStore())
/** Agent 与用量按首次进入的目标加载，随后保持挂载。 */
const AgentHome = defineAsyncComponent(() => import('@/pages/agent/AgentHome.vue'))
/** AI 测试界面仅在首次切换时加载。 */
const TestingHome = defineAsyncComponent(() => import('@/pages/testing/TestingHome.vue'))
const UsageHome = defineAsyncComponent(() => import('@/pages/usage/UsageHome.vue'))
/** 本机资料弹窗在第一次打开时加载。 */
const PersonalProfileDialog = defineAsyncComponent(
  () => import('@/components/business/navigation/PersonalProfileDialog.vue')
)
/** 可用性由 Go 的目录确认结果提供。 */
const catalogs = useModelCatalogsStore()
/** 一次性说明确认，仅在用户关闭说明后保存。 */
const feedbackSeen = ref(false)
/** 说明确认键不保存连接或模型信息。 */
const feedbackKey = 'yqm.feedback.notice.v1'
onMounted(() => {
  try {
    feedbackSeen.value = localStorage.getItem(feedbackKey) === '1'
    if (!desktop && feedbackSeen.value) setFeedbackExplained(true)
  } catch {
    feedbackSeen.value = false
  }
})
onScopeDispose(() => setFeedbackExplained(false))
/** 仅隐藏本次说明，修改生成偏好仍需使用设置中的独立字段。 */
function dismissFeedback(): void {
  feedbackSeen.value = true
  try {
    localStorage.setItem(feedbackKey, '1')
  } catch {
    /* 存储不可用时下次启动重新提示。 */
  }
}
/** 当前页面和已加载页面。 */
const bootParams = new URLSearchParams(window.location.search)
/** 桌面原型启动到 Agent，并使用 MyGo 的原生窗口按钮。 */
const desktop = desktopDataId() !== undefined
/** 原生 macOS 壳下移交通灯后，工作台自身的页眉接管布局和拖拽。 */
const insetTrafficLights = desktopUsesInsetTrafficLights()
/** 新版 Windows 壳提供叠在页面上的右侧原生窗口按钮。 */
const rightWindowControls = desktopUsesRightWindowControls()
/** 标题栏优先使用原生应用名称，旧桌面壳使用启动页写入的产品名称。 */
const desktopTitle = desktopAppName() ?? document.title
if (desktop) document.title = desktopTitle
/** 当前页面。显式设置位置优先于工作台启动偏好。 */
const page = ref<WorkspacePage>(
  bootParams.get('workspace') === NavigationItem.Settings
    ? NavigationItem.Settings
    : desktop
      ? NavigationItem.Agent
      : bootParams.get('workspace') === NavigationItem.Testing
        ? NavigationItem.Testing
        : preferences.value.startup
)
/** AI 测试工作台在支持内嵌控件的桌面壳中使用独立的窗口布局。 */
const testingWindowLayout = insetTrafficLights || rightWindowControls
/** 当前测试界面接管顶部窗口控件，切回其他工作台时恢复对应布局。 */
const activeTestingWindowLayout = computed(
  () => testingWindowLayout && page.value === NavigationItem.Testing
)
/** 设置与测试负责在页面内为无边框窗口控件留出空间。 */
const activeSettingsWindowLayout = computed(
  () => testingWindowLayout && page.value === NavigationItem.Settings
)
/** 当前来源保存的测试页面位置，只包含路由身份。 */
const testingLocationKey = 'yqm-bot.testing.location'
/** 当前的 AI 测试位置，供浏览器刷新和对话跳转定位。 */
const testLocation = ref(initialTestingLocation())
/** 首次访问后仍保留测试草稿。 */
const testingMounted = ref(page.value === NavigationItem.Testing)
const agentMounted = ref(page.value === NavigationItem.Agent)
/** Go 确认的交接会话，Agent 打开后释放。 */
const handoff = ref<AgentSession>()
/** 当前 Agent 会话连接键，提供给独立 Skill 创建窗口优先使用。 */
const activeAgentConnection = ref('')
const usageMounted = ref(false)
/** 本机账户资料弹窗与已保存名称。 */
const profileOpen = ref(false)
const profileName = ref('')
/** 弹窗首次打开后保留实例，等待关闭动画与焦点归位。 */
const profileMounted = ref(false)
/** 外壳读取资料的收尾信号。 */
const lifetime = new AbortController()
/** 工作台共享的启用 CLI 命令目录，独立于页面进入顺序。 */
const cliCommands = useCLICommandsStore()
/** 原生定位失败时可见的错误，成功接收下一个目标时清除。 */
const desktopNavigationError = ref('')
/** 防止较早发起的会话定位覆盖更新的菜单栏目标。 */
let desktopNavigationVersion = 0
onScopeDispose(() => {
  lifetime.abort()
  cliCommands.stop()
  window.removeEventListener('popstate', restoreWorkspace)
  window.removeEventListener(desktopDestinationEvent, openDesktopDestination)
})
onMounted(cliCommands.preloadEnabled)
onMounted(() => window.addEventListener('popstate', restoreWorkspace))
onMounted(async () => {
  if (!desktop) return
  window.addEventListener(desktopDestinationEvent, openDesktopDestination)
  await openDesktopDestination()
})

/** 在浏览器回退时恢复工作台，不再次推入历史。 */
function restoreWorkspace(): void {
  const params = new URLSearchParams(window.location.search)
  if (params.get('workspace') === NavigationItem.Settings) {
    tab.value = readSettingsTab(params)
    showPage(NavigationItem.Settings)
  } else if (params.get('workspace') === NavigationItem.Testing) {
    testLocation.value = testingLocation(params)
    showPage(NavigationItem.Testing)
  } else {
    const previous: unknown = history.state?.workspacePage
    showPage(
      previous === NavigationItem.Bot ||
        previous === NavigationItem.Agent ||
        previous === NavigationItem.Usage
        ? previous
        : desktop
          ? NavigationItem.Agent
          : preferences.value.startup
    )
  }
}

/** 从深链接或上次访问位置恢复测试报告、项目和任务身份。
 * @returns 可用于进入 AI 测试的页面位置。
 */
function initialTestingLocation(): TestingLocation {
  if (bootParams.get('workspace') === NavigationItem.Testing) return testingLocation(bootParams)
  try {
    return testingLocation(new URLSearchParams(localStorage.getItem(testingLocationKey) ?? ''))
  } catch {
    return testingLocation(bootParams)
  }
}

/** 更新内部路由。深链接不写入未保存的草稿正文。
 * @param location 目标测试视图、项目及报告或任务身份。
 */
function routeTesting(location: TestingLocation): void {
  testLocation.value = location
  const url = new URL(window.location.href)
  url.searchParams.set('workspace', NavigationItem.Testing)
  url.searchParams.set('section', location.view)
  if (location.projectId) url.searchParams.set('project', location.projectId)
  else url.searchParams.delete('project')
  if (location.detailId) url.searchParams.set('detail', location.detailId)
  else url.searchParams.delete('detail')
  try {
    const saved = new URLSearchParams({ section: location.view })
    if (location.projectId) saved.set('project', location.projectId)
    if (location.detailId) saved.set('detail', location.detailId)
    localStorage.setItem(testingLocationKey, saved.toString())
  } catch {
    // 浏览器禁用本地存储时，报告仍可从运行历史打开。
  }
  if (url.href !== window.location.href) history.pushState(null, '', url)
}

/** 从开发会话进入已保存的共同测试任务。
 * @param task 已持久化的开发任务。
 */
function openTestingTask(task: TestDevelopmentTask): void {
  navigate(NavigationItem.Testing)
  routeTesting({ view: TestingView.Task, projectId: task.projectId, detailId: task.id })
}

/** 从需求侧栏进入项目接入页。 */
function openTestingProjects(): void {
  navigate(NavigationItem.Testing)
  routeTesting({ view: TestingView.Projects, projectId: '', detailId: '' })
}
onMounted(async () => {
  try {
    const saved = await readProfile(lifetime.signal)
    if (!lifetime.signal.aborted) profileName.value = saved.name
  } catch {
    // 本机默认名称在服务恢复前仍可使用，账户弹窗提供重试。
  }
})

/** 切换显示页面并关闭与原工作台绑定的浮层，保留已挂载页面。
 * @param target 受支持的工作台入口。
 */
function showPage(target: WorkspacePage): void {
  historyOpen.value = false
  agentHistoryOpen.value = false
  page.value = target
  if (target === NavigationItem.Agent) agentMounted.value = true
  if (target === NavigationItem.Usage) usageMounted.value = true
  if (target === NavigationItem.Testing) testingMounted.value = true
  if (target === NavigationItem.Settings) settingsMounted.value = true
}

/** 切换工作台并维护设置和测试的可刷新地址。
 * @param target 受支持的入口。
 */
function navigate(target: WorkspacePage): void {
  if (target === NavigationItem.Settings) {
    openSettings()
    return
  }
  if (target === NavigationItem.Testing) {
    routeTesting(testLocation.value)
  } else if (page.value === NavigationItem.Testing || page.value === NavigationItem.Settings) {
    const url = new URL(window.location.href)
    for (const name of ['workspace', 'section', 'project', 'detail']) url.searchParams.delete(name)
    history.pushState({ workspacePage: target }, '', url)
  }
  showPage(target)
}

/** 切到已经保存好草稿的新 Agent 标签。
 * @param session Go 创建成功的 Agent 会话。
 */
function showHandoff(session: AgentSession): void {
  handoff.value = session
  navigate(NavigationItem.Agent)
}

/** 已经打开某次交接后，只有同一结果能清除交接请求。
 * @param id 已打开的新会话地址。
 */
function clearHandoff(id: string): void {
  if (handoff.value?.id === id) handoff.value = undefined
}

/** Bot 宿主实例保留原会话导航能力。 */
const botHome = useTemplateRef('botHome')

/** 跨工作台定位请求始终绑定真实回执，接收方显式确认。 */
const reviewReceipt = ref<ReviewReceipt>()
provide(worktreeReceiptNavigation, {
  pending: reviewReceipt,
  open: openReviewReceipt,
  accept: (value) => {
    if (reviewReceipt.value?.batchId === value.batchId) reviewReceipt.value = undefined
  }
})

/** 从其他工作台返回批注实际发送到的会话。
 * @param result 已受理的批次。
 * @returns 已切到原工作台。
 * @throws Bot 目标无法定位时保留来源页。
 */
async function openReviewReceipt(result: ReviewReceipt): Promise<void> {
  const { recipient } = result
  if (recipient.kind === ReviewRecipientKind.Agent) {
    reviewReceipt.value = result
    navigate(NavigationItem.Agent)
  } else if (
    recipient.kind === ReviewRecipientKind.Bot &&
    recipient.id &&
    recipient.conversationId
  ) {
    if (!botHome.value) throw new Error('Bot 工作台正在加载')
    await botHome.value.returnToHistory({ id: recipient.conversationId, botId: recipient.id })
    reviewReceipt.value = result
    navigate(NavigationItem.Bot)
  }
}

/** 从全局 Agent 历史定位已保存的 Bot 对话，确认后切换工作台。
 * @param entry Go 记录的真实历史身份。
 * @returns 原会话已选中。
 * @throws Bot 不可定位或本机服务读取失败。
 */
async function showBotHistory(entry: HistoryEntry): Promise<void> {
  if (!botHome.value) throw new Error('Bot 工作台正在加载')
  await botHome.value.returnToHistory(entry)
  navigate(NavigationItem.Bot)
}

/** 接收原生菜单栏选择，复用工作台的原会话和报告定位。失败时由当前窗口展示原因。
 * @returns 本次定位已完成或因页面关闭而放弃。
 */
async function openDesktopDestination(): Promise<void> {
  const target = takeDesktopDestination()
  if (!target) return
  const version = ++desktopNavigationVersion
  desktopNavigationError.value = ''
  try {
    switch (target.kind) {
      case DesktopDestinationKind.Settings:
        openSettings()
        break
      case DesktopDestinationKind.Agent: {
        const session = await readAgentSession(target.id, lifetime.signal)
        if (lifetime.signal.aborted || version !== desktopNavigationVersion) return
        if (session.archived) throw new Error('该 Agent 会话已归档，请从历史记录恢复后查看。')
        showHandoff(session)
        break
      }
      case DesktopDestinationKind.Bot:
        if (!botHome.value) throw new Error('Bot 工作台正在加载，请稍后重试。')
        await botHome.value.returnToHistory({ id: target.id, botId: target.owner })
        if (!lifetime.signal.aborted && version === desktopNavigationVersion)
          navigate(NavigationItem.Bot)
        break
      case DesktopDestinationKind.Testing:
        navigate(NavigationItem.Testing)
        routeTesting({ view: TestingView.Report, projectId: target.owner, detailId: target.id })
        break
    }
  } catch (failure) {
    if (!lifetime.signal.aborted && version === desktopNavigationVersion)
      desktopNavigationError.value = failure instanceof Error ? failure.message : '无法打开原任务。'
  }
}

/** 打开公共 Bot 历史入口，便于从任一页面定位已有 Bot。 */
function toggleHistory(): void {
  if (page.value === NavigationItem.Agent) {
    agentHistoryOpen.value = !agentHistoryOpen.value
  } else {
    if (page.value !== NavigationItem.Bot) navigate(NavigationItem.Bot)
    historyOpen.value = !historyOpen.value
  }
}

/** Bot 历史抽屉的受控状态。 */
const historyOpen = ref(false)
/** Agent 历史抽屉状态，与 Bot 分开。 */
const agentHistoryOpen = ref(false)
/** 当前可见工作台的活动历史抽屉。 */
const anyHistoryOpen = computed(() => historyOpen.value || agentHistoryOpen.value)
/** 设置页显示时供工作台协调预览和刷新。 */
const settingsActive = computed(() => page.value === NavigationItem.Settings)
/** 首访后保留各分类未提交的草稿。 */
const settingsMounted = ref(settingsActive.value)
/** 当前设置分类，地址缺失或无效时进入 AI 设置。 */
const tab = ref(readSettingsTab(bootParams))

/** 将地址参数转换为实际支持的设置分类。
 * @param params 当前浏览器地址的查询参数。
 * @returns 已登记分类或默认的 AI 设置。
 */
function readSettingsTab(params: URLSearchParams): SettingsTab {
  return settingsCategories.find(({ id }) => id === params.get('section'))?.id ?? SettingsTab.Ai
}

/** 定位设置入口或分类，并保存原工作台身份供浏览器返回。
 * @param category 要显示的分类，缺省时保留已选分类。
 */
function openSettings(category = tab.value): void {
  if (!settingsActive.value && page.value !== NavigationItem.Testing) {
    history.replaceState({ workspacePage: page.value }, '', window.location.href)
  }
  const url = new URL(window.location.href)
  url.searchParams.set('workspace', NavigationItem.Settings)
  url.searchParams.set('section', category)
  url.searchParams.delete('project')
  url.searchParams.delete('detail')
  if (url.href !== window.location.href) history.pushState(null, '', url)
  tab.value = category
  showPage(NavigationItem.Settings)
}

/** 打开本机资料，同时允许首次加载弹窗。 */
function openProfile(): void {
  profileMounted.value = true
  profileOpen.value = true
}
</script>

<template>
  <TooltipProvider :delay-duration="300">
    <DesktopTitleBar
      v-if="desktop && !insetTrafficLights"
      :title="desktopTitle"
      :in-content="activeTestingWindowLayout || activeSettingsWindowLayout"
    />
    <div
      class="web-workspace"
      :data-inset-traffic-lights="insetTrafficLights || undefined"
      :data-testing-window-layout="activeTestingWindowLayout || undefined"
      :data-settings-window-layout="activeSettingsWindowLayout || undefined"
      :data-compact-navigation="!preferences.enabled || undefined"
    >
      <p
        v-if="desktopNavigationError"
        role="alert"
        class="absolute top-2 left-1/2 z-50 -translate-x-1/2 rounded-md bg-popover px-3 py-2 text-sm text-popover-foreground shadow-md"
      >
        {{ desktopNavigationError }}
        <button type="button" class="ml-2 underline" @click="desktopNavigationError = ''">
          关闭
        </button>
      </p>
      <aside
        v-if="
          !desktop &&
          !feedbackSeen &&
          catalogs.feedbackAvailable &&
          (page === NavigationItem.Bot || page === NavigationItem.Agent)
        "
        aria-label="轻量模型用量说明"
        @vue:mounted="setFeedbackExplained(true)"
        class="absolute top-14 left-1/2 z-40 flex max-w-[90%] -translate-x-1/2 flex-wrap items-center gap-2 rounded-lg border border-border bg-popover px-3 py-2 text-xs text-popover-foreground shadow-sm"
      >
        <span>轻量模型可润色回执和进度，可能额外消耗账号额度。</span>
        <button type="button" class="text-primary underline" @click="openSettings(SettingsTab.Ai)">
          管理或关闭
        </button>
        <button type="button" class="text-muted-foreground" @click="dismissFeedback">知道了</button>
      </aside>
      <BotHome
        ref="botHome"
        v-show="page === NavigationItem.Bot"
        v-model:history-open="historyOpen"
        :active="page === NavigationItem.Bot"
        @open-settings="openSettings(SettingsTab.Ai)"
        @handoff="showHandoff"
        @testing-task="openTestingTask"
        @testing-projects="openTestingProjects"
        @testing-settings="openSettings(SettingsTab.Testing)"
      />
      <AgentHome
        v-if="agentMounted"
        v-model:history-open="agentHistoryOpen"
        v-show="page === NavigationItem.Agent"
        :active="page === NavigationItem.Agent"
        :handoff="handoff"
        :locate-bot="showBotHistory"
        @settings="openSettings(SettingsTab.Ai)"
        @handoff-opened="clearHandoff"
        @selected-connection="activeAgentConnection = $event"
        @workspace="openSettings(SettingsTab.Workspace)"
        @testing-task="openTestingTask"
        @testing-projects="openTestingProjects"
        @testing-settings="openSettings(SettingsTab.Testing)"
      />
      <TestingHome
        v-if="testingMounted"
        v-show="page === NavigationItem.Testing"
        :active="page === NavigationItem.Testing"
        :desktop-window-layout="testingWindowLayout"
        :location="testLocation"
        @workspace="navigate"
        @location="routeTesting"
      />
      <UsageHome
        v-if="usageMounted"
        v-show="page === NavigationItem.Usage"
        :active="page === NavigationItem.Usage"
      />
      <SettingsHome
        v-if="settingsMounted"
        v-show="settingsActive"
        :active="settingsActive"
        :tab="tab"
        :preferred-agent="activeAgentConnection"
        @update:tab="openSettings"
      />

      <FloatingNavigation
        :page="page"
        :profile-name="profileName"
        @profile="openProfile"
        @select="navigate"
        :dock="preferences.dock"
        :compact="!preferences.enabled"
        :history-open="anyHistoryOpen"
        @history="toggleHistory"
        @appearance="openSettings(SettingsTab.Appearance)"
        @navigation="openSettings(SettingsTab.Navigation)"
      />
      <PersonalProfileDialog
        v-if="profileMounted"
        v-model:open="profileOpen"
        @profile="profileName = $event"
      />
    </div>
    <McpQuestions />
  </TooltipProvider>
</template>

<style scoped>
:global(#app) {
  display: flex;
  flex-direction: column;
  height: 100dvh;
}
.web-workspace {
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
}
.web-workspace[data-inset-traffic-lights] {
  --workspace-window-controls-width: var(--mygo-titlebar-inset-left, 0px);
  --workspace-window-controls-bottom: var(--mygo-titlebar-controls-bottom, 0px);
  --workspace-window-controls-height: var(--mygo-titlebar-height, 0px);
}
.web-workspace[data-testing-window-layout][data-compact-navigation] {
  --testing-compact-navigation-width: 252px;
}
.web-workspace:is([data-testing-window-layout], [data-settings-window-layout])
  :deep(.navigation-compact) {
  right: calc(8px + var(--mygo-titlebar-inset-right, 0px));
}
@media (max-width: 640px) {
  .web-workspace[data-testing-window-layout] {
    --testing-compact-navigation-width: 252px;
  }
  .web-workspace[data-testing-window-layout] :deep(.global-navigation) {
    right: calc(8px + var(--mygo-titlebar-inset-right, 0px));
  }
  .web-workspace[data-settings-window-layout] :deep(.global-navigation) {
    top: calc(8px + var(--mygo-titlebar-height, 0px));
    right: 8px;
  }
}
</style>
