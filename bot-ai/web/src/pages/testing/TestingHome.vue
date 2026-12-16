<script setup lang="ts">
/** AI 测试页面入口。同步内部路由、协调区块、本机服务及桌面侧栏折叠状态。 */
import { computed, nextTick, onScopeDispose, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import SystemUsage from '@/components/business/workbench/SystemUsage.vue'
import target from '@/assets/testing/target.svg'
import { testing } from '@/services/testing'
import { LocalRequestError } from '@/services/local-request'
import {
  AssetKind,
  TestAction,
  TestDraftJobStatus,
  type TestDraftJob,
  type TestAsset,
  type TestAssetYAMLEdit,
  TestLocatorRepairState,
  TestOptionMatch,
  type TestProject,
  type TestResult,
  type TestRule,
  type TestRun,
  type TestStart,
  type TestStep,
  type TestTaskAcceptance
} from '@/services/testing-types'
import { TestProjectKind, TestRecordingMode } from '@/services/testing-recording'
import { NavigationItem } from '@/stores/navigation'
import {
  TestingView,
  activeRun,
  emptySnapshot,
  newAsset,
  viewLabel,
  type TestingLocation
} from './presentation'
import TestingNavigation from './blocks/navigation/TestingNavigation.vue'
import TestingOverview from './blocks/overview/TestingOverview.vue'
import TestingProjects from './blocks/projects/TestingProjects.vue'
import ExternalProjectPanel from './blocks/projects/ExternalProjectPanel.vue'
import RecordingScreen from './blocks/recording/RecordingScreen.vue'
import { locatorFields } from './blocks/recording/locatorPresentation'
import ProjectSettings from './blocks/projects/ProjectSettings.vue'
import TestingLibrary from './blocks/library/TestingLibrary.vue'
import FlowLibrary from './blocks/library/FlowLibrary.vue'
import AssetEditor from './blocks/library/AssetEditor.vue'
import DraftDialog from './blocks/library/DraftDialog.vue'
import {
  DraftStatus,
  type DraftGeneration,
  type DraftOptions
} from './blocks/library/draft-generation'
import RunSettings from './blocks/runs/RunSettings.vue'
import RunHistory from './blocks/runs/RunHistory.vue'
import RunReport from './blocks/runs/RunReport.vue'
import TestingAutomation from './blocks/automation/TestingAutomation.vue'
import TestingTask from './blocks/tasks/TestingTask.vue'
import TestingTaskList from './blocks/tasks/TestingTaskList.vue'
import RequirementChatWorkspace from './blocks/requirements/RequirementChatWorkspace.vue'
import './testing.css'

/** 外壳入口状态，浏览器回退时替换 location。 */
const props = defineProps<{
  /** 工作台是否可见。 */ active: boolean
  /** 当前桌面壳提供内嵌窗口按钮时启用无独立标题栏的测试布局。 */
  desktopWindowLayout: boolean
  /** 深链接或外部切换位置。 */ location: TestingLocation
}>()
/** 在不中断其他工作台的前提下更新浏览器 URL。 */
const emit = defineEmits<{
  /** 新内部路由。 */ location: [value: TestingLocation]
  /** 打开开发工作台，用户选择要关联的会话。 */ workspace: [
    page: NavigationItem.Bot | NavigationItem.Agent
  ]
}>()
/** 最近一次 Go 观察到的项目索引。 */
const snapshot = shallowRef(emptySnapshot)
/** 桌面侧栏默认展开，切换内部页面期间保留用户选择。 */
const sidebarCollapsed = ref(false)
/** 由最近的 Go 快照统计各项目未结束的运行，零项不显示。 */
const runningByProject = computed(() => {
  const counts = new Map<string, number>()
  for (const run of snapshot.value.runs) {
    if (!activeRun(run.status)) continue
    const id = run.start.projectId
    counts.set(id, (counts.get(id) ?? 0) + 1)
  }
  return counts
})
/** 当前视图与已选项目由外壳统一协调。 */
const view = computed(() => props.location.view)
/** 桌面内容滚动容器。 */
const scroller = useTemplateRef('scroller')
/** 全局概览统计筛选。 */
const filter = ref('all')
/** 最新与编辑器同步的草稿。 */
const editor = shallowRef<TestAsset>()
/** 由需求会话打开的资产在退出编辑后回到原会话。 */
const requirementReturn = shallowRef<{ projectId: string; sessionId: string; assetId: string }>()
/** 最近的报告快照，与索引独立更新。 */
const report = shallowRef<TestRun>()
/** 原报告关联的复测状态，跟随现有项目索引轮询。 */
const repairRetestStatus = computed(
  () =>
    snapshot.value.runs.find((item) => item.id === report.value?.locatorRepair?.retestRunId)?.status
)
/** 当前报告的基准写入反馈。 */
const baselineNotice = ref('')
/** 初次或手动索引加载。 */
const loading = ref(false)
/** 页面错误提示。 */
const error = ref('')
/** 对话框错误，关闭后清空。 */
const dialogError = ref('')
/** 串行 Web 写入，阻止重复提交。 */
const busy = ref(false)
/** 项目表单状态。 */
const projectOpen = ref(false)
/** 外部接入表单创建状态，既有项目直接按项目类型展示。 */
const newExternal = ref(false)
/** 正在设置的项目，空即创建。 */
const editingProject = shallowRef<TestProject>()
/** 已完成连接检查，按环境身份索引。 */
const checked = ref<Record<string, TestResult>>({})
/** 正执行连接检查的环境 ID。 */
const checking = ref('')
/** AI 起草浮层。 */
const draftOpen = ref(false)
/** 被采纳的任务目标，可用于预填起草。 */
const draftGoal = ref('')
/** 起草目标类别在打开表单时确定。 */
const draftKind = ref(AssetKind.Case)
/** 当前面板补齐的资产，首次起草时为空。 */
const draftToComplete = shallowRef<TestAsset>()
/** 每项目、每类资产的最近生成记录，与弹窗及业务写入状态独立。 */
const draftSessions = ref(new Map<string, DraftGeneration>())
/** 正进行中断状态核对的项目，离开时不影响 Go 继续执行。 */
const checkingDrafts = ref(new Set<string>())
/** 由结果面板请求定位的待补环节下标，普通编辑为空。 */
const flowMemberToChoose = ref<number>()

/** 此次录制关联的任务和已确认规则，可从 Bot／Agent 共享任务进入。 */
const recordingTask = shallowRef<{ taskId: string; ruleId: string; environmentId: string }>()
/** 当前是否打开录制新用例。 */
const recordOpen = ref(false)
/** 从通过的试跑保存后，用例库显示当前用例。 */
const savedFromTrial = shallowRef<TestAsset>()
/** 若旧报告会话已失效，重新登录后按原版本复测。 */
const loginReport = shallowRef<TestRun>()
/** 定位修订保留打开时的资产副本、步骤索引和历史报告。 */
const repair = shallowRef<{
  /** 正在核对的用例副本。 */ asset: TestAsset
  /** 被核对步骤的位置。 */ index: number
  /** 核对的原始步骤。 */ step: TestStep
  /** 从报告进入时的失败结果。 */ result?: TestResult
  /** 从报告进入时的原运行。 */ run?: TestRun
  /** 受控浏览器可打开的同源页面。 */ path?: string
  /** 当前表单已应用的原文及步骤位置。 */ yaml?: TestAssetYAMLEdit
}>()
/** 运行设置浮层。 */
const runOpen = ref(false)
/** 发起运行前选择的资产。 */
const runAsset = shallowRef<TestAsset>()
/** 可选版本，0 表示草稿。 */
const runVersion = ref<number>()
/** 在开发任务中触发运行时记录任务身份。 */
const runTask = ref('')
/** 本次验收打开运行设置时确认的服务快照，普通运行时为空。 */
const runAcceptance = shallowRef<TestTaskAcceptance>()
/** 任务补测的规则子集，空时使用完整范围。 */
const runRuleIds = shallowRef<string[]>()
/** 自动化规则浮层。 */
const ruleOpen = ref(false)
/** 组件卸载释放本地命令。 */
const life = new AbortController()
onScopeDispose(() => life.abort())
/** 最新索引请求代号，防止过期读取覆盖写入后的视图。 */
let loadTicket = 0
/** 本页项目，报告等可暂时没有项目。 */
const project = computed(
  () =>
    snapshot.value.projects.find(({ id }) => id === props.location.projectId) ??
    snapshot.value.projects[0]
)
/** 当前面板关联的项目及资产类型。 */
const currentDraftKey = computed(() => draftKey(project.value?.id ?? '', draftKind.value))
/** 当前项目当前类型的已提交记录。 */
const generation = computed(() => draftSessions.value.get(currentDraftKey.value))
/** 资产列表恢复入口对应的类型。 */
const libraryDraftKind = computed(() =>
  view.value === TestingView.Flows ? AssetKind.Flow : AssetKind.Case
)
/** 只从分类匹配的资产列表恢复当前 Web 会话的草稿或进度。 */
const recentDraft = computed(() =>
  draftSessions.value.get(draftKey(project.value?.id ?? '', libraryDraftKind.value))
)
/** 本机服务报告项目生成锁，可能来自其它浏览器或刷新前的会话。 */
const remoteDraft = computed(
  () => !!project.value && !!snapshot.value.draftingProjects?.includes(project.value.id)
)
/** 另一类面板的在途任务与远端生成锁都阻止重复提交。 */
const draftBlocked = computed(
  () =>
    remoteDraft.value ||
    [AssetKind.Case, AssetKind.Flow].some((kind) => {
      const status = draftSessions.value.get(draftKey(project.value?.id ?? '', kind))?.status
      return (
        kind !== draftKind.value &&
        (status === DraftStatus.Waiting || status === DraftStatus.Unconfirmed)
      )
    })
)
/** 只有用例库与编排列表提供最近生成的入口。 */
const inDraftLibrary = computed(
  () => view.value === TestingView.Library || view.value === TestingView.Flows
)
/** 当前项目是否使用浏览器接入。 */
const isExternal = computed(() => project.value?.kind === TestProjectKind.External)
/** 项目与环境页显式选中的项目。由首页进入项目管理时为空，显示全局列表。 */
const managedProject = computed(() =>
  snapshot.value.projects.find(({ id }) => id === props.location.projectId)
)
/** 侧栏突出当前项目，全局项目列表由用户主动选择。 */
const navigationProjectId = computed(
  () => (view.value === TestingView.Projects ? managedProject.value : project.value)?.id ?? ''
)
/** 编辑页依所属资产在项目导航保持选中。 */
const navigationView = computed(() => {
  if (view.value !== TestingView.Editor) return view.value
  if (editor.value?.kind === AssetKind.Flow) return TestingView.Flows
  return editor.value?.kind === AssetKind.Suite ? TestingView.Suites : TestingView.Library
})
/** 仅流程草稿试跑以内联设置显示，其他运行复用原有浮层。 */
const flowTrialSettings = computed(
  () =>
    view.value === TestingView.Editor &&
    runOpen.value &&
    runAsset.value?.kind === AssetKind.Flow &&
    runVersion.value === 0
)
/** 当前项目的资产。 */
const assets = computed(() =>
  snapshot.value.assets.filter(({ projectId }) => projectId === project.value?.id)
)
/** 选择当前项目中可展示的测试流程。 */
const flows = computed(() => assets.value.filter(({ kind }) => kind === AssetKind.Flow))
/** 当前项目报告。 */
const projectRuns = computed(() =>
  snapshot.value.runs.filter(({ start }) => !project.value || start.projectId === project.value.id)
)
/** 当前选择的全局统计报告。 */
const overviewRuns = computed(() =>
  view.value === TestingView.Dashboard
    ? snapshot.value.runs.filter(
        ({ start }) => filter.value === 'all' || start.projectId === filter.value
      )
    : projectRuns.value
)
/** 当前项目的自动运行规则。 */
const rules = computed(() =>
  snapshot.value.rules.filter(({ start }) => start.projectId === project.value?.id)
)
/** 当前开发任务。 */
const task = computed(() => snapshot.value.tasks.find(({ id }) => id === props.location.detailId))
/** 当前项目的开发任务入口。 */
const projectTasks = computed(() =>
  snapshot.value.tasks.filter(({ projectId }) => projectId === project.value?.id)
)
/** 当前任务的真实报告。 */
const taskRuns = computed(() => projectRuns.value.filter(({ taskId }) => taskId === task.value?.id))

/** 指定的读取失败可显示在页面。
 * @param signal 界面生命周期或单次读取的信号。
 * @param foreground 是否显示加载与错误。
 * @returns 已完成本次读取，后台失败不覆盖其他错误。
 */
async function refresh(signal = life.signal, foreground = false): Promise<void> {
  const ticket = ++loadTicket
  if (foreground) loading.value = true
  try {
    const next = await testing.snapshot(signal)
    if (ticket === loadTicket && !signal.aborted) {
      snapshot.value = next
      if (foreground) error.value = ''
    }
  } catch (reason) {
    if (ticket === loadTicket && !signal.aborted && foreground)
      error.value = reason instanceof Error ? reason.message : '无法读取测试工作台。'
  } finally {
    if (!signal.aborted && foreground) loading.value = false
  }
}
watch(
  () => props.active,
  (visible, _before, cleanup) => {
    if (!visible) {
      draftOpen.value = false
      loading.value = false
      return
    }
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    /** 页面可见时刷新索引，不重叠发起后台请求。 */
    async function update(first: boolean): Promise<void> {
      await refresh(controller.signal, first)
      if (!controller.signal.aborted) timer = setTimeout(() => update(false), 5000)
    }
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
    return update(true)
  },
  { immediate: true }
)

watch(
  () => [props.active, props.location.view, props.location.detailId] as const,
  ([visible, page, id], _previous, cleanup) => {
    if (!visible || page !== TestingView.Report || !id) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    if (report.value?.id !== id) report.value = undefined
    /** 依次读取报告，运行及其自动定位修订结算后停止。 */
    async function update(): Promise<void> {
      try {
        const result = await testing.run(id, controller.signal)
        if (controller.signal.aborted) return
        if (
          activeRun(result.status) ||
          result.locatorRepair?.state === TestLocatorRepairState.Pending
        ) {
          report.value = result
          timer = setTimeout(update, 650)
        } else {
          await refresh(controller.signal)
          if (!controller.signal.aborted) report.value = result
        }
      } catch (reason) {
        if (!controller.signal.aborted) {
          error.value = reason instanceof Error ? reason.message : '读取报告失败。'
          timer = setTimeout(update, 2500)
        }
      }
    }
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
    return update()
  },
  { immediate: true }
)

watch(
  () => props.location,
  () => {
    error.value = ''
    draftOpen.value = false
    if (runAsset.value?.kind === AssetKind.Flow && runVersion.value === 0) runOpen.value = false
    scroller.value?.scrollTo(0, 0)
  }
)

/** 切换内部视图和项目，不卸载工作台。
 * @param next 目标视图。
 * @param id 稳定项目 ID。
 * @param detail 可恢复的报告或任务身份。
 */
function go(next: TestingView, id = project.value?.id ?? '', detail = ''): void {
  emit('location', {
    view: next,
    projectId: next === TestingView.Dashboard ? '' : id,
    detailId: detail
  })
}

/** 处理侧栏视图导航。
 * @param next 内部目标。
 */
function section(next: TestingView): void {
  newExternal.value = false
  go(next)
}

/** 在项目选择器打开项目概览。
 * @param id 已知项目身份。
 */
function openProject(id: string): void {
  newExternal.value = false
  go(TestingView.Overview, id)
}

/** 打开项目列表，或从项目概览打开当前项目的环境。空 ID 对应可恢复的全局列表。 */
function openProjectManagement(): void {
  newExternal.value = false
  go(TestingView.Projects, view.value === TestingView.Overview ? project.value?.id : '')
}

/** 从外部项目配置返回全局列表。 */
function returnToProjects(): void {
  newExternal.value = false
  go(TestingView.Projects, '')
}

/** 打开新建或环境配置副本。
 * @param existing 当前已保存项目，新建时未传。
 */
function configure(existing?: TestProject): void {
  editingProject.value = existing
  dialogError.value = ''
  projectOpen.value = true
}

/** 统一串行写请求与错误反馈。
 * @param action 需要持有写入状态的操作，可包含已提交后的导航。
 * @param dialog 是否把反馈显示在可交互浮层。
 */
async function mutate(action: () => Promise<void>, dialog = false): Promise<void> {
  if (busy.value) return
  busy.value = true
  dialogError.value = ''
  error.value = ''
  try {
    await action()
  } catch (reason) {
    if (life.signal.aborted) return
    const message = reason instanceof Error ? reason.message : '本机测试操作未完成。'
    if (dialog) dialogError.value = message
    else error.value = message
  } finally {
    if (!life.signal.aborted) busy.value = false
  }
}

/** 持久化环境配置并展示实际保存的项目。
 * @param value 用户确认的项目草稿。
 */
function saveProject(value: TestProject): Promise<void> {
  const fromEditor = view.value === TestingView.Editor
  return mutate(async () => {
    const saved = await testing.saveProject(value, life.signal)
    projectOpen.value = false
    checked.value = {}
    await refresh()
    if (!fromEditor) go(TestingView.Projects, saved.id)
  }, true)
}

/** 保存外部配置后按实际状态检查，或进入录制用例库。
 * @param value 项目编辑副本。
 * @param index 选中的环境位置。
 * @param probe 是否保持表单并检查连接。
 * @returns 服务保存及探测已结算。
 */
function saveExternal(value: TestProject, index: number, probe: boolean): Promise<void> {
  return mutate(async () => {
    const saved = await testing.saveProject(value, life.signal)
    const env = saved.environments[index]
    newExternal.value = false
    await refresh()
    go(probe ? TestingView.Projects : TestingView.Library, saved.id)
    if (probe && env)
      checked.value[env.id] = await testing.checkEnvironment(saved.id, env.id, life.signal)
  })
}

/** 打开用例录制，来自 Bot／Agent 的规则只为新草稿提供已确认目标。
 * @param ruleId 可选关联规则。
 */
function openRecording(ruleId?: string): void {
  const item = task.value
  recordingTask.value =
    ruleId && item ? { taskId: item.id, ruleId, environmentId: item.environmentId } : undefined
  recordOpen.value = true
}

/** 接收已保存的录制草稿并切换到同一个用例编辑器。
 * @param asset 已持久化的草稿。
 */
function recordedAsset(asset: TestAsset): void {
  recordOpen.value = false
  rememberAsset(asset)
  edit(asset)
}

/** 依据用例执行计划找定位前最近的显式页面，保留原报告取证路径。
 * @param steps 已有步骤。
 * @param index 当前要修订的位置。
 * @returns 确定的站内路径，依赖变量时由用户在浏览器选择当前页面。
 */
function locationAt(steps: TestStep[], index: number): string | undefined {
  const path =
    steps[index]?.pagePath ||
    steps
      .slice(0, index)
      .reverse()
      .find(({ action }) => action === TestAction.Open)?.value
  return path && !path.includes('{{') ? path : undefined
}

/** 从当前编辑草稿进行语义定位核对。
 * @param asset 当前编辑回传的副本。
 * @param index 选中的步骤。
 * @param yaml YAML 原文修订与步骤位置。
 */
function inspectStep(asset: TestAsset, index: number, yaml: TestAssetYAMLEdit): void {
  const step = asset.draft.steps[index]
  if (step) repair.value = { asset, index, step, path: locationAt(asset.draft.steps, index), yaml }
}

/** 从失败快照开始重选，避免把旧版本的修订覆盖到已更新的不同步骤。
 * @param failure 报告中被选中的真实步骤。
 */
function repairFailure(failure: TestResult): void {
  const run = report.value
  const batch = run?.batches[failure.batch]
  const step = batch?.steps[failure.index]
  const asset = assets.value.find(({ id }) => id === batch?.assetId)
  if (!run || !step || !asset) return
  const distinct = asset.draft.steps
    .map((current, index) => ({ current, index }))
    .filter(
      ({ current }) =>
        current.phase === step.phase &&
        current.action === step.action &&
        current.name === step.name &&
        current.value === step.value &&
        (current.optionBy ?? TestOptionMatch.Value) === (step.optionBy ?? TestOptionMatch.Value) &&
        current.target === step.target &&
        current.scope === step.scope
    )
  if (distinct.length !== 1) {
    error.value = '当前草稿已有修改，请从用例编辑器选择对应步骤重新点选。'
    edit(asset)
    return
  }
  repair.value = {
    asset,
    index: distinct[0].index,
    step,
    result: failure,
    run,
    path: locationAt(batch?.steps ?? [], failure.index)
  }
}

/** 采用单步经办人核验后的新定位，保留原动作、参数和预期。
 * @param step 已核验的浏览器定位。
 * @param retest 保存为当前用例后使用历史输入直接复测。
 * @returns 新草稿、或报告保存完成。
 */
function adoptLocator(step: TestStep, retest: boolean): Promise<void> {
  const current = repair.value
  repair.value = undefined
  if (!current) return Promise.resolve()
  return mutate(async () => {
    const steps = current.asset.draft.steps.map((item, index) =>
      index === current.index ? { ...item, ...locatorFields(step) } : item
    )
    const update = { ...current.asset, draft: { ...current.asset.draft, steps } }
    const saved = retest
      ? await testing.saveCurrentAsset(update, life.signal, current.yaml)
      : await testing.saveDraft(update, life.signal, current.yaml)
    rememberAsset(saved)
    if (retest && current.run) {
      try {
        const run = await testing.retestRevision(current.run.id, saved.revision, life.signal)
        report.value = run
        go(TestingView.Report, run.start.projectId, run.id)
      } catch (reason) {
        edit(saved)
        throw reason
      }
    } else edit(saved)
  })
}

/** 从通过的草稿报告保存同一份当前用例。
 * @param id 已通过的试跑报告。
 * @returns 服务已保存当前用例或页面显示冲突。
 */
function saveTested(id: string): Promise<void> {
  return mutate(async () => {
    const saved = await testing.saveTested(id, life.signal)
    rememberAsset(saved)
    savedFromTrial.value = saved
    go(TestingView.Library, saved.projectId)
  })
}

/** 对选定环境发起真实 Chromium 探测。
 * @param id 环境身份。
 */
async function check(id: string): Promise<void> {
  if (!project.value || checking.value) return
  checking.value = id
  error.value = ''
  try {
    const result = await testing.checkEnvironment(project.value.id, id, life.signal)
    if (!life.signal.aborted) checked.value[id] = result
  } catch (reason) {
    if (!life.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '环境检查失败。'
  } finally {
    if (!life.signal.aborted) checking.value = ''
  }
}

/** 将确认写入的资产放入本地索引，防止在途读取覆盖。
 * @param asset 本轮已保存的脚本或草稿。
 */
function rememberAsset(asset: TestAsset): void {
  loadTicket++
  snapshot.value = {
    ...snapshot.value,
    assets: [...snapshot.value.assets.filter(({ id }) => id !== asset.id), asset]
  }
}

/** 打开草稿或既有资产版本记录。
 * @param value 项目内的已保存或新建资产。
 */
function edit(value: TestAsset): void {
  flowMemberToChoose.value = undefined
  editor.value = value
  go(TestingView.Editor, value.projectId, value.id)
}

/** 从报告定位当前可编辑资产。
 * @param id 已保存资产身份。
 */
function editFromReport(id: string): void {
  const item = snapshot.value.assets.find((value) => value.id === id)
  if (item) edit(item)
  else error.value = '当前无法定位报告对应的资产。'
}

/** 打开需求会话生成的真实用例，已知缺项时进入同一草稿的补齐入口。
 * @param asset Go 读取的用例。
 * @param sessionId 返回的需求会话。
 * @param complete 是否立即补齐。
 */
function editRequirementAsset(asset: TestAsset, sessionId: string, complete: boolean): void {
  requirementReturn.value = { projectId: asset.projectId, sessionId, assetId: asset.id }
  rememberAsset(asset)
  edit(asset)
  if (complete) completeDraft(asset)
}

/** 从资产列表返回正确页签。 */
function leaveEditor(): void {
  const target = requirementReturn.value
  requirementReturn.value = undefined
  if (target && editor.value?.id === target.assetId) {
    go(TestingView.Requirements, target.projectId, target.sessionId)
    return
  }
  go(navigationView.value)
}

/** 从通过的编排准备回归套件，用户保存前不激活也不自动运行。
 * @param id 已核对的同项目流程。
 */
function prepareRegression(id: string): void {
  const flow = assets.value.find((a) => a.id === id && a.kind === AssetKind.Flow)
  if (!flow?.current) return
  const suite = newAsset(flow.projectId, AssetKind.Suite)
  suite.draft.name = flow.current.definition.name + ' · 回归'
  suite.draft.members = [{ id, version: 0, bindings: {} }]
  edit(suite)
}
/** 创建当前列表种类的空草稿。
 * @param assetKind 资产类别。
 */
function createAsset(assetKind: AssetKind): void {
  if (project.value) edit(newAsset(project.value.id, assetKind))
}

/** 写入草稿或立即保存为当前定义。
 * @param value 当前编辑资产。
 * @param activate 是否用于后续运行。
 * @param yaml 可选的用例原文修订及步骤位置。
 * @returns 保存和界面刷新完成。
 */
function saveAsset(value: TestAsset, activate: boolean, yaml?: TestAssetYAMLEdit): Promise<void> {
  return mutate(async () => {
    editor.value = activate
      ? await testing.saveCurrentAsset(value, life.signal, yaml)
      : await testing.saveDraft(value, life.signal, yaml)
    await refresh()
  })
}

/** 构造项目的生成记录索引键。
 * @param projectId 稳定项目身份。
 * @param kind 起草对象类别。
 * @returns 项目内同一类别的稳定键。
 */
function draftKey(projectId: string, kind: AssetKind): string {
  return projectId + ':' + kind
}

/** 打开用例或编排生成；等待中的同类请求恢复面板。
 * @param goal 可选的已确认任务预期。
 * @param resume 是否恢复最近一次已保存结果。
 */
function openDraft(goal = '', resume = false): void {
  if (!project.value) return
  const kind = libraryDraftKind.value
  const key = draftKey(project.value.id, kind)
  const current = draftSessions.value.get(key)
  if (current?.status === DraftStatus.Saved && !resume) draftSessions.value.delete(key)
  draftToComplete.value = draftSessions.value.get(key)?.prior
  draftGoal.value = goal
  draftKind.value = kind
  draftOpen.value = true
}

/** 打开同一资产的待补项，保存并发身份沿用当前已读修订。
 * @param asset 已保存且包含待补项的用例或编排。
 */
function completeDraft(asset: TestAsset): void {
  const key = draftKey(asset.projectId, asset.kind)
  const current = draftSessions.value.get(key)
  if (current?.status === DraftStatus.Waiting || current?.status === DraftStatus.Unconfirmed) {
    draftToComplete.value = current.prior
  } else {
    const sameAsset =
      current?.prior?.id === asset.id ||
      (current?.status === DraftStatus.Saved && current.asset.id === asset.id)
    if (current && sameAsset) {
      const reloaded =
        current.status === DraftStatus.Failed && current.prior?.revision !== asset.revision
      const options = reloaded
        ? {
            ...current.options,
            goal: asset.draft.goal,
            caseAnswers: undefined,
            supplements: undefined
          }
        : current.options
      draftSessions.value.set(key, {
        ...current,
        options,
        status: DraftStatus.Editing,
        prior: asset
      })
    } else {
      draftSessions.value.delete(key)
    }
    draftToComplete.value = asset
  }
  draftGoal.value = asset.draft.goal
  draftKind.value = asset.kind
  draftOpen.value = true
}

/** 打开已保存草稿，必要时直接定位到环节引用选择器。
 * @param asset 已保存资产。
 * @param memberIndex 可选待补环节下标。
 */
function openGenerated(asset: TestAsset, memberIndex?: number): void {
  draftOpen.value = false
  const current = snapshot.value.assets.find(({ id }) => id === asset.id)
  edit(current && current.revision >= asset.revision ? current : asset)
  flowMemberToChoose.value = memberIndex
}

/** 从结果打开草稿后，显式启动配置步骤。
 * @param asset 本轮生成草稿。
 * @param run 是否打开试跑设置，否则打开项目配置。
 * @returns 对应设置已打开，导航失效或工作台卸载时结束。
 */
async function nextAfterDraft(asset: TestAsset, run: boolean): Promise<void> {
  openGenerated(asset)
  if (!run) {
    configure(project.value)
    return
  }
  // 先等内部路由更新，否则切页清理会关闭刚打开的编排试跑侧栏。
  await nextTick()
  if (life.signal.aborted || editor.value?.id !== asset.id || view.value !== TestingView.Editor)
    return
  prepareRun(editor.value, 0)
}

/** 将同一轮的服务进度放回原项目，即使用户已经切换视图。
 * @param key 本轮所属项目与类别的本地索引键。
 * @param job 已校验的服务进度。
 */
function applyDraftProgress(key: string, job: TestDraftJob): void {
  const current = draftSessions.value.get(key)
  if (!current || current.requestId !== job.id || current.status === DraftStatus.Editing) return
  if (
    current.job &&
    (current.job.status !== TestDraftJobStatus.Running ||
      current.job.stages.length > job.stages.length)
  )
    return
  draftSessions.value.set(key, { ...current, job })
}

watch(
  [
    draftOpen,
    () => project.value?.id,
    currentDraftKey,
    () => generation.value?.requestId,
    () => generation.value?.status
  ],
  ([shown, owner, key, requestId, state], _previous, cleanup) => {
    if (!shown || !owner || !requestId || state !== DraftStatus.Waiting) return
    const query = { owner, requestId }
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    cleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
    /** 按实际服务进度读取，关闭面板停止查询，生成仍由 Go 管理。 */
    async function poll(): Promise<void> {
      try {
        const job = await testing.draftProgress(query.owner, query.requestId, controller.signal)
        if (controller.signal.aborted) return
        applyDraftProgress(key, job)
        if (job.status !== TestDraftJobStatus.Running) return
      } catch {
        // 生成 POST 仍在等待时，GET 可能先到或暂时不可用，保留上次真实阶段。
      }
      if (!controller.signal.aborted) timer = setTimeout(poll, 350)
    }
    return poll()
  }
)

/** 查询中断的准确请求。结果已经保存时恢复草稿，否则按真实终态开放重试。
 * @returns 结束当前核对，传输失败时仍要求确认。
 */
async function checkDraftStatus(): Promise<void> {
  const owner = project.value
  const key = currentDraftKey.value
  const current = generation.value
  if (
    !owner ||
    current?.status !== DraftStatus.Unconfirmed ||
    !current.requestId ||
    checkingDrafts.value.has(owner.id)
  )
    return
  checkingDrafts.value.add(owner.id)
  try {
    const job = await testing.draftProgress(owner.id, current.requestId, life.signal)
    if (life.signal.aborted || draftSessions.value.get(key)?.requestId !== current.requestId) return
    if (job.status === TestDraftJobStatus.Saved && job.asset) {
      await refresh()
      if (life.signal.aborted) return
      const saved = job.asset.reused
        ? job.asset
        : (snapshot.value.assets.find(({ id }) => id === job.asset?.id) ?? job.asset)
      draftSessions.value.set(key, { ...current, job, asset: saved, status: DraftStatus.Saved })
    } else {
      draftSessions.value.set(key, {
        ...current,
        job,
        status:
          job.status === TestDraftJobStatus.Failed ? DraftStatus.Failed : DraftStatus.Unconfirmed,
        message: job.error || '本机服务仍在生成草稿，请稍后再次确认。'
      })
    }
  } catch (reason) {
    if (life.signal.aborted) return
    if (reason instanceof LocalRequestError && reason.status === 404) {
      try {
        const next = await testing.snapshot(life.signal)
        if (life.signal.aborted) return
        if (!next.draftingProjects?.includes(owner.id)) {
          draftSessions.value.set(key, {
            ...current,
            status: DraftStatus.Failed,
            message: '本机已无本轮生成记录。请先查看已保存的草稿，再决定是否重试。'
          })
          return
        }
      } catch {
        // 服务仍不可达时禁止重复提交，等待用户继续核对。
      }
    }
    if (!life.signal.aborted)
      draftSessions.value.set(key, {
        ...current,
        message: '暂时无法确认本机生成状态，请稍后再次确认。'
      })
  } finally {
    checkingDrafts.value.delete(owner.id)
  }
}

/** 用已选连接生成草稿，隐藏期间只更新原项目的记录。
 * @param options 本轮提交的表单选项。
 * @returns 请求结算，失败反馈留在生成面板。
 */
async function draft(options: DraftOptions): Promise<void> {
  const owner = project.value
  const key = currentDraftKey.value
  const kind = draftKind.value
  const prior = draftToComplete.value
  if (
    !owner ||
    draftBlocked.value ||
    generation.value?.status === DraftStatus.Waiting ||
    generation.value?.status === DraftStatus.Unconfirmed
  )
    return
  const supplementalText = Object.entries(options.supplements ?? {}).map(
    ([index, details]) =>
      '环节 ' +
      (Number(index) + 1) +
      ' · 页面路径 ' +
      details.path +
      ' · 操作控件 ' +
      details.control +
      ' · 预期结果 ' +
      details.expected
  )
  const goal = [options.goal, ...supplementalText].join('\n')
  const attempt = {
    options,
    requestId: 'draft-' + crypto.randomUUID(),
    started: Date.now(),
    prior,
    knownCases: new Set(
      assets.value.filter((item) => item.kind === AssetKind.Case).map(({ id }) => id)
    )
  }
  draftSessions.value.set(key, { ...attempt, status: DraftStatus.Waiting })
  try {
    const saved = await testing.draft(
      {
        projectId: owner.id,
        requestId: attempt.requestId,
        kind,
        goal,
        caseAnswers: options.caseAnswers,
        module: options.module,
        connectionId: options.connectionId,
        page: options.page,
        useExisting: options.useExisting,
        fixtureEnvironmentId: options.fixtureEnvironmentId,
        resume: prior ? { id: prior.id, revision: prior.revision } : undefined,
        skipSource: options.skipSource
      },
      life.signal
    )
    if (life.signal.aborted) return
    if (!saved.reused) rememberAsset(saved)
    draftSessions.value.set(key, {
      ...attempt,
      job: draftSessions.value.get(key)?.job,
      status: DraftStatus.Saved,
      asset: saved
    })
    const [progress] = await Promise.allSettled([
      testing.draftProgress(owner.id, attempt.requestId, life.signal),
      refresh()
    ])
    if (!life.signal.aborted && progress.status === 'fulfilled')
      applyDraftProgress(key, progress.value)
  } catch (reason) {
    if (life.signal.aborted) return
    const reported = reason instanceof LocalRequestError && !!reason.response
    const [progress] = await Promise.allSettled([
      testing.draftProgress(owner.id, attempt.requestId, life.signal),
      refresh()
    ])
    const job = progress.status === 'fulfilled' ? progress.value : draftSessions.value.get(key)?.job
    if (life.signal.aborted) return
    if (job?.status === TestDraftJobStatus.Saved && job.asset) {
      const saved = job.asset.reused
        ? job.asset
        : (snapshot.value.assets.find(({ id }) => id === job.asset?.id) ?? job.asset)
      draftSessions.value.set(key, { ...attempt, job, status: DraftStatus.Saved, asset: saved })
      return
    }
    const failed = job?.status === TestDraftJobStatus.Failed || (!job && reported)
    draftSessions.value.set(key, {
      ...attempt,
      job,
      status: failed ? DraftStatus.Failed : DraftStatus.Unconfirmed,
      message:
        job?.error ||
        (failed && reason instanceof Error ? reason.message : '连接中断，请先确认本机生成状态。')
    })
  }
}

/** 打开通用运行设置，使用当前项目或资产预选条件。
 * @param asset 选定资产，可空。
 * @param version 固定版本号，可空。
 */
function prepareRun(asset?: TestAsset, version?: number): void {
  runAsset.value = asset
  runVersion.value = version
  runTask.value = ''
  runAcceptance.value = undefined
  runRuleIds.value = undefined
  dialogError.value = ''
  runOpen.value = true
}

/** 草稿试跑先保存编辑；当前和历史运行直接使用已保存内容。
 * @param asset 正在编辑的资产。
 * @param version 历史版本号，0 为草稿，省略时运行当前定义。
 * @param yaml 试跑用例需要保留的原文修订及步骤位置。
 * @returns 草稿保存或打开运行设置完成。
 */
function trial(asset: TestAsset, version?: number, yaml?: TestAssetYAMLEdit): Promise<void> {
  if (version !== 0) {
    prepareRun(asset, version)
    return Promise.resolve()
  }
  const location = props.location
  const openAsset = editor.value
  return mutate(async () => {
    const members = asset.draft.members.map((member) => ({ ...member, version: 0 }))
    const saved = await testing.saveDraft(
      { ...asset, draft: { ...asset.draft, members } },
      life.signal,
      yaml
    )
    // 保存仍归原资产，即使用户在响应到达前已离开编辑器。
    if (props.location === location && editor.value === openAsset) editor.value = saved
    await refresh()
    if (props.location === location && editor.value === saved) prepareRun(saved, 0)
  })
}

/** 从索引或深链接打开报告。
 * @param id 运行报告 ID。
 * @param owner 历史聚合返回的所属项目，报告不在索引时使用。
 */
function showRun(id: string, owner?: string): void {
  const cached = snapshot.value.runs.find((item) => item.id === id)
  report.value = cached
  go(TestingView.Report, cached?.start.projectId ?? owner ?? project.value?.id ?? '', id)
}

/** 在任务内发起验收，由服务重新核对相同快照。
 * @param preview 当前任务的覆盖范围与环境。
 * @param ruleIds 可选的补测规则子集。
 */
function taskRun(preview: TestTaskAcceptance, ruleIds?: string[]): void {
  if (!task.value) return
  prepareRun()
  runTask.value = task.value.id
  runAcceptance.value = preview
  runRuleIds.value = ruleIds
}

/** 发起运行并打开已受理的持久报告。
 * @param value 当前运行选择。
 */
function start(value: TestStart): Promise<void> {
  return mutate(async () => {
    const saved = await testing.start(
      { ...value, ruleIds: runRuleIds.value },
      runTask.value,
      life.signal
    )
    runOpen.value = false
    report.value = saved
    go(TestingView.Report, saved.start.projectId, saved.id)
  }, true)
}

/** 登记停止，继续轮询到清理完成。
 * @param id 运行身份。
 */
function cancel(id: string): Promise<void> {
  return mutate(async () => {
    await testing.cancel(id, life.signal)
    const next = await testing.run(id, life.signal)
    if (props.location.detailId === id) report.value = next
  })
}

/** 在当前环境下重新运行旧快照。
 * @param id 原报告身份。
 */
function retry(id: string): Promise<void> {
  return mutate(async () => {
    report.value = await testing.retry(id, life.signal)
    go(TestingView.Report, report.value.start.projectId, report.value.id)
  })
}

/** 打开由浏览器恢复区块提交的复测报告。
 * @param run 服务已持久化并入队的新报告。
 */
function openRecoveredRun(run: TestRun): void {
  report.value = run
  go(TestingView.Report, run.start.projectId, run.id)
}

/** 在套件失败后独立复测对应成员。
 * @param id 原套件报告 ID。
 * @param batch 该成员的起始环节。
 */
function retryMember(id: string, batch: number): Promise<void> {
  return mutate(async () => {
    report.value = await testing.retryMember(id, batch, life.signal)
    go(TestingView.Report, report.value.start.projectId, report.value.id)
  })
}

/** 以报告中的实测截图登记指定步骤基准。
 * @param id 报告 ID。
 * @param batch 环节下标。
 * @param index 步骤下标。
 * @param tolerance 允许差异百分比。
 */
function saveBaseline(id: string, batch: number, index: number, tolerance: number): Promise<void> {
  return mutate(async () => {
    await testing.baseline(id, batch, index, tolerance, life.signal)
    if (props.location.detailId === id)
      baselineNotice.value = '基准已保存，将用于同版本同视口的后续运行。'
  })
}

/** 保存自动运行规则。
 * @param value 已配置规则。
 */
function saveRule(value: TestRule): Promise<void> {
  return mutate(async () => {
    await testing.saveRule(value, life.signal)
    ruleOpen.value = false
    await refresh()
  }, true)
}

/** 确认开发任务中的一条需求。
 * @param id 规则身份。
 * @param expected 明确的业务预期。
 */
function confirmRule(id: string, expected: string): Promise<void> {
  const current = task.value
  if (!current) return Promise.resolve()
  return mutate(async () => {
    await testing.confirmRequirement(current.id, id, expected, life.signal)
    await refresh()
  })
}

/** 对失败的规则重新排队，已确认的需求版本保持不变。
 * @param id 规则来源 ID。
 */
function retryCoverage(id: string): Promise<void> {
  const current = task.value
  if (!current) return Promise.resolve()
  return mutate(async () => {
    await testing.retryCoverage(current.id, id, life.signal)
    await refresh()
  })
}
</script>

<template>
  <div
    class="testing-page"
    :data-desktop-window-layout="desktopWindowLayout || undefined"
    :data-flow-layout="navigationView === TestingView.Flows || undefined"
    :data-requirement-layout="view === TestingView.Requirements || undefined"
    :data-sidebar-collapsed="(desktopWindowLayout && sidebarCollapsed) || undefined"
  >
    <TestingNavigation
      :projects="snapshot.projects"
      :project-id="navigationProjectId"
      :view="navigationView"
      :desktop-window-layout="desktopWindowLayout"
      :collapsed="sidebarCollapsed"
      :running-by-project="runningByProject"
      @view="section"
      @project="openProject"
      @create="configure()"
      @toggle="sidebarCollapsed = !sidebarCollapsed"
    />
    <main class="testing-main" aria-label="AI 测试工作台" data-testid="testing.workbench">
      <RequirementChatWorkspace
        v-if="view === TestingView.Requirements && project"
        :key="project.id"
        :project="project"
        :session-id="location.detailId"
        :active="active"
        :tasks="projectTasks"
        @session="go(TestingView.Requirements, project?.id, $event)"
        @task="go(TestingView.Task, project?.id, $event)"
        @asset="editRequirementAsset"
        @refresh="refresh()"
      />
      <header v-if="view !== TestingView.Requirements || !project" class="testing-toolbar">
        <div class="flex min-w-0 items-center gap-2">
          <span
            class="testing-icon"
            :style="{ maskImage: 'url(' + JSON.stringify(target) + ')' }"
          /><span class="text-foreground">AI 测试</span><span>/</span>
          <template v-if="view !== TestingView.Dashboard && navigationProjectId && project"
            ><span class="truncate">{{ project.name }}</span><span>/</span></template
          >
          <span class="truncate">{{
            view === TestingView.Dashboard
              ? '工作台'
              : view === TestingView.Projects && !navigationProjectId
                ? '管理项目'
                : viewLabel[
                    view === TestingView.Editor && navigationView === TestingView.Flows
                      ? navigationView
                      : view
                  ]
          }}</span>
        </div>
        <SystemUsage class="testing-system-usage" :active="active" />
      </header>
      <div
        v-if="view !== TestingView.Requirements || !project"
        ref="scroller"
        class="testing-scroll scrollbar-visible scrollbar-slim scrollbar-gutter-stable"
      >
        <p v-if="loading" role="status" class="testing-muted">正在读取本机测试数据…</p>
        <section
          v-if="inDraftLibrary && !draftOpen && (recentDraft || remoteDraft)"
          class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-card p-3 text-xs"
          aria-label="最近一次生成"
        >
          <div class="min-w-0">
            <p class="font-medium">最近一次生成</p>
            <p class="testing-muted truncate">
              {{ recentDraft?.options.goal || '本机服务正在生成测试草稿。' }}
            </p>
          </div>
          <Button size="sm" variant="outline" @click="openDraft('', true)">
            {{ recentDraft?.status === DraftStatus.Saved ? '查看生成结果' : '查看生成进度' }}
          </Button>
        </section>
        <div
          v-if="error"
          class="my-2 flex items-center justify-between gap-2 rounded-md border bg-secondary p-2 text-xs text-danger"
          role="alert"
        >
          {{ error
          }}<Button size="xs" variant="outline" @click="refresh(undefined, true)">刷新数据</Button>
        </div>
        <TestingOverview
          v-if="view === TestingView.Dashboard || view === TestingView.Overview"
          :project="view === TestingView.Overview ? project : undefined"
          :projects="snapshot.projects"
          :runs="overviewRuns"
          :tasks="projectTasks"
          :filter="filter"
          @filter="filter = $event"
          @requirements="section(TestingView.Requirements)"
          @resume="go(TestingView.Task, project?.id, $event)"
          @create="configure()"
          @project="openProject"
          @run="showRun"
          @projects="openProjectManagement"
          @library="section(TestingView.Library)"
          @history="go(TestingView.History)"
          @start="prepareRun()"
        />
        <ExternalProjectPanel
          v-else-if="
            view === TestingView.Projects &&
            (newExternal || managedProject?.kind === TestProjectKind.External)
          "
          :project="newExternal ? undefined : managedProject"
          :busy="busy"
          :results="checked"
          @save="saveExternal"
          @back="returnToProjects"
        />
        <TestingProjects
          v-else-if="view === TestingView.Projects"
          :projects="snapshot.projects"
          :project="managedProject"
          :results="checked"
          :checking="checking"
          @create="configure()"
          @external="newExternal = true"
          @configure="configure(managedProject)"
          @project="openProject"
          @check="check"
        />
        <TestingLibrary
          v-else-if="view === TestingView.Library || view === TestingView.Suites"
          :kind="view === TestingView.Suites ? AssetKind.Suite : AssetKind.Case"
          :assets="assets"
          :runs="projectRuns"
          :has-project="!!project"
          :project="project"
          @refresh="refresh()"
          :saved-from-trial="savedFromTrial?.projectId === project?.id ? savedFromTrial : undefined"
          @flows="section(TestingView.Flows)"
          @create="createAsset(view === TestingView.Suites ? AssetKind.Suite : AssetKind.Case)"
          @draft="openDraft()"
          @record="openRecording()"
          @edit="edit"
          @run="prepareRun($event)"
        />
        <FlowLibrary
          v-else-if="view === TestingView.Flows"
          :key="project?.id"
          :project="project?.name ?? ''"
          :flows="flows"
          :runs="projectRuns"
          :drafting="draftOpen"
          @create="createAsset(AssetKind.Flow)"
          @draft="openDraft()"
          @edit="edit"
        >
          <template #draft>
            <DraftDialog
              v-model:open="draftOpen"
              :kind="AssetKind.Flow"
              :project="project?.name ?? ''"
              :workspace-id="project?.workspaceId"
              :environments="project?.environments ?? []"
              :initial-goal="draftGoal"
              :assets="assets"
              :generation="generation"
              :completing="draftToComplete"
              :remote-busy="draftBlocked"
              :checking="checkingDrafts.has(project?.id ?? '')"
              @check="checkDraftStatus"
              @view="openGenerated"
              @complete="completeDraft"
              @configure="nextAfterDraft($event, false)"
              @trial="nextAfterDraft($event, true)"
              @reload="completeDraft"
              inline
              @draft="draft"
            />
          </template>
        </FlowLibrary>
        <AssetEditor
          v-else-if="view === TestingView.Editor && editor"
          :key="editor.projectId + ':' + editor.id + ':' + editor.kind"
          :asset="editor"
          :assets="assets"
          :flow-run-settings="flowTrialSettings"
          :flow-member-to-choose="flowMemberToChoose"
          :has-environment="!!project?.environments.length"
          :busy="busy"
          :error="error"
          :external="isExternal"
          @back="leaveEditor"
          @registered="rememberAsset"
          @save="saveAsset"
          @run="trial"
          @inspect="inspectStep"
          @complete-draft="completeDraft"
          @source="editFromReport"
          @configure-environment="configure(project)"
        >
          <template #flow-run="{ inputs }">
            <RunSettings
              v-if="flowTrialSettings"
              v-model:open="runOpen"
              :project-id="project?.id ?? ''"
              environment-id=""
              :projects="snapshot.projects"
              :assets="snapshot.assets"
              :asset="runAsset"
              :version="runVersion"
              :busy="busy"
              :error="dialogError"
              :flow-inputs="inputs"
              inline
              @run="start"
            />
          </template>
        </AssetEditor>
        <TestingAutomation
          v-else-if="view === TestingView.Automation"
          v-model:open="ruleOpen"
          :project="project"
          :assets="assets"
          :rules="rules"
          :tasks="projectTasks"
          :busy="busy"
          :error="dialogError"
          @save="saveRule"
        />
        <RunHistory
          v-else-if="view === TestingView.History"
          :runs="projectRuns"
          :project-id="project?.id ?? ''"
          :active="active"
          @run="showRun"
        />
        <RunReport
          v-else-if="view === TestingView.Report"
          :key="location.detailId"
          :run="report"
          :repair-retest-status="repairRetestStatus"
          :visible="active"
          :baseline-notice="baselineNotice"
          @baseline="saveBaseline"
          :busy="busy"
          :external="isExternal"
          @back="go(TestingView.History)"
          @edit="editFromReport"
          @cancel="cancel"
          @retry="retry"
          @recovered="openRecoveredRun"
          @retry-member="retryMember"
          @repair="repairFailure"
          @save-tested="saveTested"
          @previous="showRun"
          @login="loginReport = report"
          @task="go(TestingView.Task, report?.start.projectId, $event)"
        />
        <TestingTask
          v-else-if="view === TestingView.Task && location.detailId"
          :project="project"
          :task="task"
          :assets="assets"
          :runs="taskRuns"
          :busy="busy"
          @back="go(TestingView.Task)"
          @confirm="confirmRule"
          @regression="prepareRegression"
          @refresh="refresh()"
          @asset="editFromReport"
          @record="openRecording"
          @retry="retryCoverage"
          @draft="openDraft"
          @run="taskRun"
          @report="showRun"
        />
        <TestingTaskList
          v-else-if="view === TestingView.Task"
          :project="project"
          :tasks="projectTasks"
          :runs="projectRuns"
          @task="go(TestingView.Task, project?.id, $event)"
          @workspace="emit('workspace', $event)"
        />
      </div>
    </main>
    <ProjectSettings
      v-model:open="projectOpen"
      :project="editingProject"
      :busy="busy"
      :error="dialogError"
      @save="saveProject"
    />
    <RecordingScreen
      v-if="recordOpen && project && active"
      :project="project"
      :mode="TestRecordingMode.Case"
      :environment-id="recordingTask?.environmentId"
      :task-id="recordingTask?.taskId"
      :rule-id="recordingTask?.ruleId"
      @asset="recordedAsset"
      @close="recordOpen = false"
    />
    <RecordingScreen
      v-if="repair && project && active"
      :project="project"
      :mode="TestRecordingMode.Locator"
      :environment-id="repair.run?.environment.id"
      :viewport="repair.run?.start.viewport"
      :old-step="repair.step"
      :old-diagnostic="repair.result?.diagnostic"
      :initial-path="repair.path"
      :can-retest="
        !!repair.run && !repair.run.suite && !repair.run.taskId && repair.run.batches.length === 1
      "
      @locator="adoptLocator"
      @close="repair = undefined"
    />
    <RecordingScreen
      v-if="loginReport && project && active"
      :project="project"
      :mode="TestRecordingMode.Locator"
      :environment-id="loginReport.environment.id"
      :viewport="loginReport.start.viewport"
      login-only
      @authenticated="
        retry(loginReport.id);
        loginReport = undefined
      "
      @close="loginReport = undefined"
    />
    <DraftDialog
      v-if="view !== TestingView.Flows"
      v-model:open="draftOpen"
      :kind="draftKind"
      :project="project?.name ?? ''"
      :workspace-id="project?.workspaceId"
      :environments="project?.environments ?? []"
      :initial-goal="draftGoal"
      :assets="assets"
      :generation="generation"
      :completing="draftToComplete"
      :remote-busy="draftBlocked"
      :checking="checkingDrafts.has(project?.id ?? '')"
      @check="checkDraftStatus"
      @view="openGenerated"
      @complete="completeDraft"
      @configure="nextAfterDraft($event, false)"
      @trial="nextAfterDraft($event, true)"
      @reload="completeDraft"
      @draft="draft"
    />
    <RunSettings
      v-if="!flowTrialSettings"
      v-model:open="runOpen"
      :project-id="
        view === TestingView.Dashboard ? (filter === 'all' ? '' : filter) : (project?.id ?? '')
      "
      :environment-id="runAcceptance?.environment.id ?? ''"
      :acceptance="runAcceptance"
      :rule-ids="runRuleIds"
      :projects="snapshot.projects"
      :assets="snapshot.assets"
      :asset="runAsset"
      :version="runVersion"
      :busy="busy"
      :error="dialogError"
      @run="start"
    />
  </div>
</template>
