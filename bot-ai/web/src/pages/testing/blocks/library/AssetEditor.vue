<script setup lang="ts">
/** 私有资产编辑器。统一承载人工和 AI 草稿，当前定义由页面保存。 */
import { computed, ref, shallowRef, watch } from 'vue'
import { ArrowDown, ArrowUp, Trash2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import {
  AssetKind,
  TestFlowIssueKind,
  type TestAsset,
  type TestAssetYAMLEdit,
  type TestFlowInspection,
  type TestMember,
  type TestStep
} from '@/services/testing-types'
import { testing } from '@/services/testing'
import {
  actionLabel,
  assetLabel,
  currentDefinition,
  lastVersion,
  phaseLabel,
  testDate
} from '../../presentation'
import AssetDetails from './AssetDetails.vue'
import TestingDataSources from '../sources/TestingDataSources.vue'
import FlowWorkspace from './FlowWorkspace.vue'
import MemberEditor from './MemberEditor.vue'
import StepEditor from './StepEditor.vue'
import AssetYAMLEditor from './AssetYAMLEditor.vue'
import { useAssetYAML } from './useAssetYAML'
import { TestLocator } from '@/services/testing-types'
import { locatorLabel } from '../recording/locatorPresentation'
/** 当前资产、候选能力与保存反馈。 */
const props = defineProps<{
  /** 外部项目显示实时语义定位核对。 */ external?: boolean
  /** 在编辑入口确认的资产。 */ asset: TestAsset
  /** 同项目可引用的资产。 */ assets: TestAsset[]
  /** 已提交写入状态。 */ busy: boolean
  /** 显示编排试跑的右栏设置。 */ flowRunSettings?: boolean
  /** 结果页请求打开用例选择器的待补环节。 */ flowMemberToChoose?: number
  /** 当前项目是否具备可选测试环境。 */ hasEnvironment: boolean
  /** 运行或保存失败反馈。 */ error: string
}>()
/** 编辑器只发出意图，由父级管理网络与路由。 */
const emit = defineEmits<{
  /** 从当前编辑副本核对指定的语义步骤。 */ inspect: [
    asset: TestAsset,
    index: number,
    yaml: TestAssetYAMLEdit
  ]
  /** 返回资产列表。 */ back: []
  /** 补齐已保存用例的步骤或编排的待匹配环节。 */ completeDraft: [asset: TestAsset]
  /** 进入当前项目的环境配置。 */ configureEnvironment: []
  /** 打开已确认的来源用例。 */ source: [id: string]
  /** 已提交登记的脚本资产。 */ registered: [asset: TestAsset]
  /** 控制是否保存为当前定义及可选的 YAML 修订。 */ save: [
    asset: TestAsset,
    activate: boolean,
    yaml?: TestAssetYAMLEdit
  ]
  /** 配置当前运行、草稿试跑或历史运行，草稿可携带 YAML 修订。 */ run: [
    asset: TestAsset,
    version?: number,
    yaml?: TestAssetYAMLEdit
  ]
}>()
defineSlots<{
  /** 流程试跑时由页面注入通用运行设置。 */
  'flow-run'?: (props: { inputs?: string[] }) => unknown
}>()
/** 显式复制编辑定义，避免修改 props 或历史数据。
 * @param value 将要编辑的资产。
 * @returns 可独立变更副本。
 */
function copy(value: TestAsset): TestAsset {
  return {
    ...value,
    draft: {
      ...value.draft,
      dependencies: [...(value.draft.dependencies ?? [])],
      steps: (value.draft.steps ?? []).map((step) => ({ ...step })),
      members: (value.draft.members ?? []).map((member) => ({
        ...member,
        bindings: { ...member.bindings }
      }))
    }
  }
}
/** 只编辑草稿。 */
const draft = ref(copy(props.asset))
/** 表单与 YAML 浮层之间的原文、步骤位置及校验请求。 */
const yaml = useAssetYAML(
  () => draft.value,
  (definition) => {
    draft.value.draft = definition
    semanticIndex.value = undefined
  }
)
/** 当前打开的步骤或环节下标，新建时为 -1。 */
const index = ref(-1)
/** 是否显示步骤弹窗。 */
const stepOpen = ref(false)
/** 右侧定位面板中正在核对的步骤下标。 */
const semanticIndex = ref<number>()
/** 选中的真实浏览器步骤。 */
const semanticStep = computed(() =>
  semanticIndex.value === undefined ? undefined : draft.value.draft.steps[semanticIndex.value]
)
/** 是否显示环节弹窗。 */
const memberOpen = ref(false)
/** 版本历史是否展开。 */
const historyOpen = ref(false)
/** 当前查看的只读快照版本。 */
const selectedVersion = shallowRef(0)
/** 正显示的历史版本；不修改原稿。 */
const versionView = computed(() =>
  draft.value.versions.find((item) => item.number === selectedVersion.value)
)
/** 是否为浏览器步骤资产。 */
const isCase = computed(() => draft.value.kind === AssetKind.Case)
/** 测试编排使用独立画布和参数侧栏。 */
const isFlow = computed(() => draft.value.kind === AssetKind.Flow)
/** 用例步骤和编排环节从同一套 YAML 编辑入口保存。 */
const hasYAML = computed(() => isCase.value || isFlow.value)
/** 目标、模块等说明。 */
const kindLabel = computed(() => assetLabel[draft.value.kind])
/** 服务端计算的环节变量和绑定诊断。 */
const inspection = shallowRef<TestFlowInspection>()
/** 无法获取环节诊断时的错误。 */
const inspectionError = ref('')
/** 正在提交或锁定本轮试跑时暂停草稿写入。 */
const writeLocked = computed(() => props.busy || !!props.flowRunSettings)
/** 未选择用例或使用后序值时，需先回对应环节补齐。 */
const flowBlocked = computed(
  () =>
    isFlow.value &&
    (!draft.value.draft.members.length ||
      !inspection.value ||
      inspection.value.members.some(({ issues }) =>
        issues.some(({ kind }) => kind !== TestFlowIssueKind.RunInput)
      ))
)
/** 用例草稿缺项从服务取得，保存后会重新核对。 */
const caseBlocked = computed(() => isCase.value && !!props.asset.draftGaps?.length)
/** 编排中还没有关联已保存用例的环节数量。 */
const missingMembers = computed(() => draft.value.draft.members.filter(({ id }) => !id).length)
/** 当前草稿已经保存且仍有待补齐环节时提供继续生成入口。 */
const canCompleteFlow = computed(
  () => !!draft.value.id && (!draft.value.draft.members.length || missingMembers.value > 0)
)
/** 补齐以已保存的 YAML 为准，表单有本地改动时先保存。 */
const hasUnstoredChanges = computed(
  () => JSON.stringify(draft.value.draft) !== JSON.stringify(copy(props.asset).draft)
)
/** 当前编辑环节之前存在的输出。 */
const upstream = computed(() =>
  index.value < 0
    ? [...new Set(inspection.value?.members.flatMap(({ outputs }) => outputs) ?? [])]
    : (inspection.value?.members[index.value]?.upstream ?? [])
)
watch(
  () => props.asset,
  (value) => {
    draft.value = copy(value)
    yaml.reset()
  }
)

watch(
  () =>
    [
      draft.value.projectId,
      draft.value.kind,
      JSON.stringify(draft.value.draft.members),
      props.assets
    ] as const,
  async ([projectId, kind], _previous, cleanup) => {
    inspection.value = undefined
    inspectionError.value = ''
    if (kind !== AssetKind.Flow || !projectId || !draft.value.draft.members.length) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      const value = await testing.inspectFlow(
        projectId,
        draft.value.draft.members.map((member) => ({ ...member, version: 0 })),
        controller.signal
      )
      if (!controller.signal.aborted) inspection.value = value
    } catch (reason) {
      if (!controller.signal.aborted)
        inspectionError.value = reason instanceof Error ? reason.message : '无法核对流程绑定。'
    }
  },
  { immediate: true, flush: 'pre' }
)

/** 打开相应的条目编辑浮层。
 * @param at 目标下标，-1 新建。
 */
function edit(at: number): void {
  index.value = at
  if (isCase.value) stepOpen.value = true
  else memberOpen.value = true
}

/** 提交新步骤或替换目标步骤。
 * @param value 已编辑步骤。
 */
function updateStep(value: TestStep): void {
  if (draft.value.draft.sourceId)
    value = {
      ...value,
      id: draft.value.draft.steps[index.value]?.id ?? 'step_' + crypto.randomUUID()
    }
  if (index.value < 0) {
    draft.value.draft.steps.push(value)
    yaml.stepOrder.value.push(-1)
  } else draft.value.draft.steps.splice(index.value, 1, value)
}

/** 提交新环节或替换目标环节。
 * @param value 已编辑的版本引用。
 */
function updateMember(value: TestMember): void {
  if (draft.value.draft.sourceId)
    value = {
      ...value,
      memberId: draft.value.draft.members[index.value]?.memberId ?? 'member_' + crypto.randomUUID()
    }
  if (index.value < 0) {
    draft.value.draft.members.push(value)
    if (hasYAML.value) yaml.stepOrder.value.push(-1)
  } else draft.value.draft.members.splice(index.value, 1, value)
}

/** 保留相邻动作的顺序调整，不跨业务阶段改变准备、验证和收尾语义。
 * @param items 当前步骤或成员数组。
 * @param from 起点下标。
 * @param delta 移动偏移。
 */
function move<T>(items: T[], from: number, delta: number): void {
  const target = from + delta
  const element = items[from]
  if (target < 0 || target >= items.length || element === undefined) return
  items.splice(from, 1)
  items.splice(target, 0, element)
}

/** 移动步骤及其在 YAML 中的原有节点位置。
 * @param from 当前步骤下标。
 * @param delta 相邻移动偏移。
 */
function moveStep(from: number, delta: number): void {
  move(draft.value.draft.steps, from, delta)
  move(yaml.stepOrder.value, from, delta)
}

/** 删除一步及其对应的原文位置。
 * @param at 需要删除的步骤下标。
 */
function removeStep(at: number): void {
  draft.value.draft.steps.splice(at, 1)
  yaml.stepOrder.value.splice(at, 1)
}

/** 新增或替换画布引用，插入时同步原文的位置映射。
 * @param at 成员位置。
 * @param member 选中的同项目用例。
 * @param replace 是否替换原成员。
 */
function chooseFlowMember(at: number, member: TestMember, replace: boolean): void {
  if (draft.value.draft.sourceId)
    member = {
      ...member,
      memberId:
        (replace ? draft.value.draft.members[at]?.memberId : undefined) ??
        'member_' + crypto.randomUUID()
    }
  draft.value.draft.members.splice(at, replace ? 1 : 0, member)
  if (!replace) yaml.stepOrder.value.splice(at, 0, -1)
}

/** 给一个环节更新或清除绑定，保留同一 YAML 条目的注释。
 * @param at 当前环节的位置。
 * @param name 该环节的输入名。
 * @param value 完整的变量引用，空串时清除显式绑定。
 */
function bindFlowMember(at: number, name: string, value: string): void {
  const member = draft.value.draft.members[at]
  if (!member) return
  member.bindings = value
    ? { ...member.bindings, [name]: value }
    : Object.fromEntries(Object.entries(member.bindings).filter(([key]) => key !== name))
}

/** 从画布移动到目标位置，与键盘移动复用原文映射。
 * @param from 原环节下标。
 * @param to 调整后的下标。
 */
function reorderFlowMember(from: number, to: number): void {
  moveMember(from, to - from)
}

/** 移动环节或套件成员；编排 YAML 注释随原环节保留。
 * @param from 当前环节下标。
 * @param delta 相邻移动偏移。
 */
function moveMember(from: number, delta: number): void {
  move(draft.value.draft.members, from, delta)
  if (hasYAML.value) move(yaml.stepOrder.value, from, delta)
}

/** 从表单移除环节；编排 YAML 同步移除对应节点。
 * @param at 需要删除的环节下标。
 */
function removeMember(at: number): void {
  draft.value.draft.members.splice(at, 1)
  if (hasYAML.value) yaml.stepOrder.value.splice(at, 1)
}
</script>

<template>
  <section class="testing-section">
    <Button
      v-if="!isFlow"
      size="sm"
      variant="outline"
      class="justify-self-start"
      @click="emit('back')"
      ><TestingActionIcon name="back" />返回{{
        draft.kind === AssetKind.Suite ? '回归套件' : '用例库'
      }}</Button
    >
    <header class="testing-heading" :class="{ 'min-h-[72px] items-center border-b pb-4': isFlow }">
      <div>
        <h2 :class="{ '!text-[28px] !leading-10': isFlow }">
          {{ draft.draft.name || '新建' + kindLabel }}
        </h2>
        <p v-if="isFlow">
          <span v-if="draft.id" :title="draft.id">{{ draft.id }} · </span>
          {{ draft.current ? '已保存' : lastVersion(draft) ? 'V' + lastVersion(draft) : '草稿' }} ·
          {{ draft.draft.members.length }} 个环节
          <span v-if="!flowBlocked && hasEnvironment"> · 可试跑</span>
        </p>
        <p v-else>{{ kindLabel }} · {{ currentDefinition(draft) ? '已保存' : '草稿' }}</p>
      </div>
      <div class="testing-actions">
        <Button
          v-if="hasYAML"
          size="sm"
          variant="outline"
          :disabled="writeLocked"
          @click="yaml.show()"
        >
          <TestingActionIcon name="yaml-code" />编辑 YAML
        </Button>
        <Button
          size="sm"
          variant="outline"
          :disabled="writeLocked || !draft.draft.name.trim()"
          @click="emit('save', draft, false, hasYAML ? yaml.edits() : undefined)"
          ><TestingActionIcon name="document" />保存草稿</Button
        >
        <Button
          size="sm"
          variant="outline"
          :disabled="
            writeLocked ||
            !draft.draft.name.trim() ||
            flowBlocked ||
            caseBlocked ||
            (isFlow && !hasEnvironment)
          "
          @click="emit('run', draft, 0, hasYAML ? yaml.edits() : undefined)"
          ><TestingActionIcon :name="isFlow ? 'flow-play' : 'play'" />试跑{{
            draft.kind === AssetKind.Case ? '用例' : draft.kind === AssetKind.Flow ? '流程' : '套件'
          }}</Button
        >
        <Button
          size="sm"
          :disabled="writeLocked || !draft.draft.name.trim() || flowBlocked || caseBlocked"
          @click="emit('save', draft, true, hasYAML ? yaml.edits() : undefined)"
          ><TestingActionIcon :name="isFlow ? 'flow-save' : 'save'" />保存{{
            draft.kind === AssetKind.Case ? '用例' : draft.kind === AssetKind.Flow ? '流程' : '套件'
          }}</Button
        >
      </div>
    </header>
    <div
      v-if="caseBlocked"
      class="flex flex-wrap items-center gap-2 rounded-lg border border-warning/60 bg-warning-bg p-3 text-sm"
    >
      <p>用例草稿待补齐 · {{ asset.draftGaps?.length }} 项</p>
      <Button
        size="sm"
        variant="outline"
        :disabled="writeLocked || hasUnstoredChanges"
        @click="emit('completeDraft', props.asset)"
      >
        AI 补齐用例
      </Button>
      <p v-if="hasUnstoredChanges" class="testing-muted">请先保存或核对本地改动。</p>
    </div>
    <div
      v-if="isFlow && (missingMembers || !draft.draft.members.length || !hasEnvironment)"
      class="grid gap-2 rounded-lg border border-border bg-muted/40 p-3 text-sm"
    >
      <div
        v-if="missingMembers || !draft.draft.members.length"
        class="flex flex-wrap items-center gap-2"
      >
        <p v-if="missingMembers">
          草稿待补齐 · {{ missingMembers }} 个环节需要用例。补齐后可以试跑。
        </p>
        <p v-else>草稿待补齐 · 请添加或生成用例。</p>
        <Button
          v-if="canCompleteFlow"
          size="sm"
          variant="outline"
          :disabled="writeLocked || hasUnstoredChanges"
          @click="emit('completeDraft', props.asset)"
        >
          AI 补齐环节
        </Button>
        <p v-if="canCompleteFlow && hasUnstoredChanges" class="text-xs text-muted-foreground">
          请先保存草稿中的修改。
        </p>
      </div>
      <div v-if="!hasEnvironment" class="flex flex-wrap items-center gap-2">
        <p>当前项目没有测试环境。</p>
        <Button
          size="sm"
          variant="outline"
          :disabled="writeLocked"
          @click="emit('configureEnvironment')"
        >
          配置测试环境
        </Button>
      </div>
    </div>
    <p v-if="error" class="text-danger" role="alert">{{ error }}</p>
    <p v-if="inspectionError" class="text-danger" role="alert">{{ inspectionError }}</p>
    <div v-if="currentDefinition(draft)" class="testing-actions justify-end">
      <Button
        size="sm"
        variant="outline"
        v-if="draft.versions.length"
        :aria-expanded="historyOpen"
        @click="historyOpen = !historyOpen"
        ><TestingActionIcon name="history" />版本记录</Button
      >
      <Button size="sm" :disabled="writeLocked" @click="emit('run', draft)"
        ><TestingActionIcon name="play" />运行当前</Button
      >
    </div>
    <article v-if="historyOpen" class="testing-panel">
      <h3>版本记录</h3>
      <div v-for="version in draft.versions" :key="version.number" class="testing-panel-row">
        <span>V{{ version.number }} · {{ testDate(version.created) }}</span>
        <div class="testing-actions">
          <Button size="xs" variant="ghost" @click="selectedVersion = version.number"
            >查看快照</Button
          >
          <Button
            size="xs"
            variant="outline"
            :disabled="writeLocked"
            @click="emit('run', draft, version.number)"
            >运行此版本</Button
          >
        </div>
      </div>
      <div v-if="versionView" class="rounded border p-3">
        <p>{{ versionView.definition.name }} · V{{ versionView.number }}</p>
        <p class="testing-muted">{{ versionView.definition.goal || '没有记录目标' }}</p>
        <ol class="ml-5 list-decimal">
          <li v-for="(step, at) in versionView.definition.steps" :key="at">
            {{ step.name }} · {{ actionLabel[step.action] }}
          </li>
        </ol>
        <p v-if="versionView.definition.members?.length" class="testing-muted">
          {{ versionView.definition.members.length }} 个已保存环节
        </p>
      </div>
    </article>
    <TestingDataSources
      :sources="asset.draft.dataSources ?? []"
      navigable
      @open="emit('source', $event)"
    />
    <FlowWorkspace
      v-if="isFlow"
      :flow="draft"
      :assets="assets"
      :inspection="inspection"
      :inspection-error="inspectionError"
      :running="!!flowRunSettings"
      :member-to-choose="flowMemberToChoose"
      @choose="chooseFlowMember"
      @move="reorderFlowMember"
      @bind="bindFlowMember"
      @remove="removeMember"
      @edit="edit"
    >
      <template #details>
        <AssetDetails v-model="draft.draft" />
      </template>
      <template #run><slot name="flow-run" :inputs="inspection?.inputs" /></template>
    </FlowWorkspace>
    <article v-else class="testing-panel">
      <div class="testing-panel-heading"><h3>目标与来源</h3></div>
      <AssetDetails v-model="draft.draft" spacious class="mt-3" />
    </article>
    <div v-if="!isFlow" class="testing-grid">
      <article class="testing-panel">
        <div class="testing-panel-heading">
          <h3>
            {{ isCase ? '用例步骤' : draft.kind === AssetKind.Suite ? '套件成员' : '顺序环节' }}
          </h3>
          <Button size="sm" variant="outline" @click="edit(-1)"
            ><TestingActionIcon name="add" />{{ isCase ? '添加用例步骤' : '添加环节' }}</Button
          >
        </div>
        <p
          v-if="!(isCase ? draft.draft.steps.length : draft.draft.members.length)"
          class="testing-empty"
        >
          还没有{{ isCase ? '测试步骤' : '环节' }}。
        </p>
        <template v-if="isCase">
          <div v-for="(step, at) in draft.draft.steps" :key="at" class="testing-panel-row">
            <div>
              <strong>{{ at + 1 }} · {{ step.name }}</strong>
              <p class="testing-muted">
                {{ phaseLabel[step.phase] }} · {{ actionLabel[step.action] }}
                {{ step.target || step.value }}
              </p>
            </div>
            <div class="testing-actions">
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label="上移步骤"
                :disabled="at === 0"
                @click="moveStep(at, -1)"
                ><ArrowUp
              /></Button>
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label="下移步骤"
                :disabled="at === draft.draft.steps.length - 1"
                @click="moveStep(at, 1)"
                ><ArrowDown
              /></Button>
              <Button size="xs" variant="outline" @click="edit(at)">
                <TestingActionIcon name="edit" />编辑步骤
              </Button>
              <Button v-if="step.target" size="xs" variant="outline" @click="semanticIndex = at"
                ><TestingActionIcon name="pick" />步骤定位</Button
              >
              <Button size="icon-xs" variant="ghost" aria-label="删除步骤" @click="removeStep(at)"
                ><Trash2
              /></Button>
            </div>
          </div>
        </template>
        <template v-else>
          <div v-for="(member, at) in draft.draft.members" :key="at" class="testing-panel-row">
            <div>
              <strong
                >{{ at + 1 }} ·
                {{
                  currentDefinition(assets.find((item) => item.id === member.id))?.name ??
                  member.purpose ??
                  '引用不可用'
                }}</strong
              >
              <p class="testing-muted">
                {{ member.id ? '当前脚本' : '待选择' }} ·
                {{ Object.keys(member.bindings ?? {}).length }} 项绑定
              </p>
              <p
                v-for="issue in inspection?.members[at]?.issues ?? []"
                :key="issue.message"
                class="mt-1 text-xs"
                :class="
                  issue.kind === TestFlowIssueKind.RunInput
                    ? 'text-muted-foreground'
                    : 'text-warning'
                "
              >
                {{ issue.message }}
              </p>
            </div>
            <div class="testing-actions">
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label="上移环节"
                :disabled="at === 0"
                @click="moveMember(at, -1)"
                ><ArrowUp
              /></Button>
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label="下移环节"
                :disabled="at === draft.draft.members.length - 1"
                @click="moveMember(at, 1)"
                ><ArrowDown
              /></Button>
              <Button size="xs" variant="outline" @click="edit(at)">
                <TestingActionIcon name="edit" />编辑环节
              </Button>
              <Button size="icon-xs" variant="ghost" aria-label="删除环节" @click="removeMember(at)"
                ><Trash2
              /></Button>
            </div>
          </div>
        </template>
      </article>
      <article v-if="semanticStep && semanticIndex !== undefined" class="testing-panel">
        <div class="testing-panel-heading"><h3>步骤定位 · {{ semanticStep.name }}</h3></div>
        <dl class="testing-meta">
          <dt>策略</dt>
          <dd>{{ locatorLabel[semanticStep.locator ?? TestLocator.TestID] }}</dd>
          <dt>名称</dt>
          <dd>{{ semanticStep.target }}</dd>
          <dt>角色</dt>
          <dd>{{ semanticStep.role || '随策略匹配' }}</dd>
          <dt>页面</dt>
          <dd>
            {{ semanticStep.pagePath || '当前页面' }} ·
            {{ semanticStep.frames?.join(' → ') || '主文档' }}
          </dd>
          <dt>父区域</dt>
          <dd>{{ semanticStep.scope || '整个页面' }}</dd>
        </dl>
        <Button size="sm" @click="emit('inspect', copy(draft), semanticIndex, yaml.edits())"
          ><TestingActionIcon name="pick" />在浏览器核对定位</Button
        >
      </article>
      <article v-else class="testing-panel">
        <div class="testing-panel-heading">
          <h3>{{ isCase ? '输入与输出' : '环节与参数' }}</h3>
        </div>
        <dl class="testing-meta">
          <dt>执行环境</dt>
          <dd>选择运行环境时配置</dd>
          <dt>{{ isCase ? '本轮输出' : '依赖绑定' }}</dt>
          <dd>
            {{
              isCase
                ? draft.draft.steps
                    .map((step) => step.output)
                    .filter(Boolean)
                    .join('、') || '未声明'
                : '编辑环节以查看和设置'
            }}
          </dd>
          <dt>证据</dt>
          <dd>显式截图及可获取的失败现场</dd>
        </dl>
      </article>
    </div>
  </section>
  <AssetYAMLEditor
    v-if="hasYAML"
    :kind-label="isCase ? '用例' : '流程'"
    v-model:open="yaml.open.value"
    v-model:text="yaml.text.value"
    :saved="!!draft.id"
    :busy="yaml.busy.value"
    :changed="yaml.changed.value"
    :path="yaml.path.value"
    :error="yaml.error.value"
    @reload="yaml.show(true)"
    @apply="yaml.apply"
  />
  <StepEditor v-model:open="stepOpen" :step="draft.draft.steps[index]" @save="updateStep" />
  <MemberEditor
    :project-id="draft.projectId"
    v-model:open="memberOpen"
    :assets="assets"
    :kind="draft.kind"
    :member="draft.draft.members[index]"
    :upstream="upstream"
    @save="updateMember"
    @registered="emit('registered', $event)"
  />
</template>
