<script setup lang="ts">
/** AI 测试页公用的运行设置区块。用例、试跑和编排共享选择，在流程右栏或浮层提交本轮输入。 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  AssetKind,
  TestStepDelay,
  TestBrowserMode,
  TestBrowserSelection,
  TestViewport,
  type TestAsset,
  type TestProject,
  type TestStart,
  type TestTaskAcceptance
} from '@/services/testing-types'
import {
  assetLabel,
  browserLabel,
  currentDefinition,
  readBindings,
  viewportLabel
} from '../../presentation'
/** 同项目资产列表和预选值。 */
const props = defineProps<{
  /** 已登记项目。 */ projects: TestProject[]
  /** 当前可选资产。 */ assets: TestAsset[]
  /** 预选项目，没有时默认首项。 */ projectId: string
  /** 预选环境。 */ environmentId: string
  /** 从编辑器或列表选择的资产。 */ asset?: TestAsset
  /** 指定版本，0 是草稿。 */ version?: number
  /** 从任务页打开时固定的范围和部署环境。 */ acceptance?: TestTaskAcceptance
  /** 补测时只统计当前选中的规则。 */ ruleIds?: string[]
  /** 以流程画布右栏展示试跑设置。 */ inline?: boolean
  /** 本轮由草稿校验发现、启动前可填写的变量名。 */ flowInputs?: string[]
  /** 是否已提交运行。 */ busy: boolean
  /** 请求失败反馈。 */ error: string
}>()
/** 请求启动测试并冻结当前配置。 */
const emit = defineEmits<{ /** 运行设置。 */ run: [value: TestStart] }>()
/** 当前弹窗可见性。 */
const open = defineModel<boolean>('open', { required: true })
/** 本轮目标项目。 */
const selectedProjectId = ref('')
/** 本轮目标资产。 */
const assetId = ref('')
/** 选择器中的运行定义来源，正数表示历史版本号。 */
enum RunDefinition {
  /** 在 Go 启动时读取当前定义。 */ Current = -1,
  /** 试跑编辑器刚保存的草稿。 */ Draft = 0
}
/** 本轮定义来源或历史版本号。 */
const selectedVersion = ref<number>(RunDefinition.Current)
/** 本轮环境。 */
const selectedEnvironmentId = ref('')
/** 用户选择的 Chromium 视口。 */
const viewport = ref(TestViewport.Desktop)
/** 本轮手动参数，每行 name=value。 */
const params = ref('')
/** 是否为这次测试记录 Playwright 轨迹。 */
const trace = ref(false)
/** 本轮显式覆盖速度，未选过时采用当前选择版本的 YAML 值。 */
const delayOverride = ref<TestStepDelay>()
/** 是否在本机打开真实浏览器窗口，默认后台执行。 */
const headed = ref(false)
/** 本轮启动浏览器，每次打开设置默认自动选择。 */
const browser = ref(TestBrowserSelection.Auto)
/** 同一次表单提交重试使用同一身份，重新打开时生成新 ID。 */
const requestId = ref('')
/** 本地参数格式错误。 */
const formatError = ref('')
/** 已选项目及其环境。 */
const project = computed(() => props.projects.find((item) => item.id === selectedProjectId.value))
/** 本项目登记的可选资产。 */
const choices = computed(() =>
  props.assets.filter(
    (asset) =>
      asset.projectId === selectedProjectId.value &&
      (currentDefinition(asset) || asset.id === props.asset?.id)
  )
)
/** 当前选中的资产。 */
const selected = computed(() => choices.value.find((asset) => asset.id === assetId.value))
/** 仅结构化用例和编排提供浏览器选择、显示及速度设置。 */
const supportsBrowserOptions = computed(
  () =>
    !props.acceptance &&
    (selected.value?.kind === AssetKind.Case || selected.value?.kind === AssetKind.Flow)
)
/** 对应当前选择的草稿、当前脚本或历史版本，不取其他修订中的速度。 */
const defaultDelay = computed(() => {
  const asset = selected.value
  const version = selectedVersion.value
  const definition =
    version === RunDefinition.Current
      ? currentDefinition(asset)
      : version === RunDefinition.Draft
        ? asset?.draft
        : asset?.versions.find(({ number }) => number === version)?.definition
  return definition?.stepDelayMs ?? TestStepDelay.Normal
})
/** 当前表单的有效速度。切换慢速档默认使用 1 秒，继续选择可调成 2 秒。
 * @returns 试跑开始后每个完成步骤要停留的毫秒数。
 */
const stepDelay = computed({
  get: () => delayOverride.value ?? defaultDelay.value,
  set: (value) => {
    delayOverride.value = value
  }
})
/** 慢速开关。用户开启时从 1 秒起步，关闭时显式覆盖为脚本原速。
 * @returns 当前运行是否会在步骤结束后停留。
 */
const slowEnabled = computed({
  get: () => stepDelay.value !== TestStepDelay.Normal,
  set: (enabled: boolean) => {
    stepDelay.value = enabled ? TestStepDelay.OneSecond : TestStepDelay.Normal
  }
})
/** 当前选中的环境。 */
const environment = computed(() =>
  project.value?.environments.find((item) => item.id === selectedEnvironmentId.value)
)
/** 当前运行真正选择的已有规则。 */
const acceptanceItems = computed(
  () =>
    props.acceptance?.items.filter(
      ({ included, requirement }) =>
        included && (!props.ruleIds || props.ruleIds.includes(requirement.id))
    ) ?? []
)
/** 任务中至少一条候选用例需要的输入名，同名输入本轮只填一次。 */
const acceptanceParameters = computed(() => [
  ...new Set(acceptanceItems.value.flatMap(({ parameters }) => parameters))
])

/** 切项目后不保留旧项目的资产或环境。 */
function updateProject(): void {
  selectedEnvironmentId.value = project.value?.environments[0]?.id ?? ''
  assetId.value = choices.value[0]?.id ?? ''
  updateAsset()
}

/** 选择其他资产时使用当前定义。 */
function updateAsset(): void {
  selectedVersion.value = RunDefinition.Current
  delayOverride.value = undefined
}

watch(
  open,
  (visible) => {
    if (!visible) return
    selectedProjectId.value =
      props.asset?.projectId || props.projectId || props.projects[0]?.id || ''
    updateProject()
    selectedEnvironmentId.value = props.environmentId || selectedEnvironmentId.value
    assetId.value = props.asset?.id || assetId.value
    selectedVersion.value = props.version ?? RunDefinition.Current
    viewport.value =
      props.projects
        .find(({ id }) => id === selectedProjectId.value)
        ?.environments.find(({ id }) => id === selectedEnvironmentId.value)?.viewport ??
      TestViewport.Desktop
    params.value = ''
    trace.value = false
    headed.value = false
    browser.value = TestBrowserSelection.Auto
    requestId.value = 'run-' + crypto.randomUUID()
    formatError.value = ''
  },
  { immediate: true }
)

/** 切换运行定义时恢复该版本默认速度。 */
function resetDelay(): void {
  delayOverride.value = undefined
}

/** 解析参数并向父组件确认本轮测试。 */
function submit(): void {
  try {
    formatError.value = ''
    emit('run', {
      projectId: selectedProjectId.value,
      environmentId: selectedEnvironmentId.value,
      assetId: props.acceptance ? '' : assetId.value,
      version:
        props.acceptance || selectedVersion.value === RunDefinition.Current
          ? 0
          : selectedVersion.value,
      current: !props.acceptance && selectedVersion.value === RunDefinition.Current,
      viewport: viewport.value,
      parameters: readBindings(params.value),
      trace: trace.value,
      stepDelayMs: supportsBrowserOptions.value ? delayOverride.value : undefined,
      browserMode:
        supportsBrowserOptions.value && headed.value ? TestBrowserMode.Headed : undefined,
      browser: supportsBrowserOptions.value ? browser.value : undefined,
      requestId: requestId.value,
      acceptanceToken: props.acceptance?.token
    })
  } catch (reason) {
    formatError.value = reason instanceof Error ? reason.message : '无法读取本轮输入。'
  }
}
</script>

<template>
  <component
    :is="inline ? 'div' : Dialog"
    v-bind="inline ? {} : { open }"
    @update:open="open = $event"
  >
    <component
      :is="inline ? 'section' : DialogContent"
      :class="inline ? 'grid gap-3' : 'max-h-[88dvh] max-w-[610px] overflow-auto'"
      :aria-label="inline ? '试跑设置' : undefined"
    >
      <component :is="inline ? 'h3' : DialogTitle" class="flex items-center gap-2">
        <TestingActionIcon name="design-settings" class="text-primary" />{{
          inline ? '试跑设置' : '运行设置'
        }}
      </component>
      <component :is="inline ? 'p' : DialogDescription" class="text-xs text-muted-foreground">
        {{
          inline
            ? '试跑当前草稿，冻结本轮环节和参数绑定。'
            : '选定环境、视口和本轮输入。运行配置将随报告保留。'
        }}
      </component>
      <form class="testing-dialog-body" @submit.prevent="submit">
        <p v-if="acceptance" class="rounded-md bg-secondary p-3 text-sm">
          需求版本 R{{ acceptance.revision }} · {{ acceptanceItems.length }} 条规则可执行 ·
          开始前核对实际部署
        </p>
        <label v-if="!asset && !acceptance" class="testing-field"
          >测试项目<select
            v-model="selectedProjectId"
            class="testing-select"
            required
            @change="updateProject"
          >
            <option value="" disabled>选择测试项目</option>
            <option v-for="item in projects" :key="item.id" :value="item.id">
              {{ item.name }}
            </option>
          </select></label
        >
        <p v-if="inline" class="rounded-lg border bg-background p-2 text-xs">
          {{ asset?.draft.name }} · 当前草稿
        </p>
        <label v-if="!acceptance && !inline" class="testing-field"
          >运行目标<select
            v-model="assetId"
            class="testing-select"
            required
            :disabled="!!asset"
            @change="updateAsset"
          >
            <option value="" disabled>请选择已保存用例、流程或套件</option>
            <option v-for="item in choices" :key="item.id" :value="item.id">
              {{ assetLabel[item.kind] }} · {{ currentDefinition(item)?.name ?? item.draft.name }}
            </option>
          </select></label
        >
        <label v-if="!acceptance && !inline" class="testing-field"
          >运行内容<select
            v-model="selectedVersion"
            class="testing-select"
            :disabled="props.version !== undefined"
            @change="resetDelay"
          >
            <option v-if="version === RunDefinition.Draft" :value="RunDefinition.Draft">
              本次草稿
            </option>
            <option v-if="currentDefinition(selected)" :value="RunDefinition.Current">
              当前脚本
            </option>
            <option v-for="item in selected?.versions" :key="item.number" :value="item.number">
              V{{ item.number }}
            </option>
          </select></label
        >
        <label class="testing-field"
          >测试环境<select
            v-model="selectedEnvironmentId"
            class="testing-select"
            :disabled="!!acceptance"
            required
          >
            <option value="" disabled>未配置环境</option>
            <option v-for="item in project?.environments" :key="item.id" :value="item.id">
              {{ item.name }} · {{ item.version || '未标记版本' }}
            </option>
          </select></label
        >
        <label class="testing-field"
          >视口<select v-model="viewport" class="testing-select">
            <option v-for="item in TestViewport" :key="item" :value="item">
              {{ viewportLabel[item] }}
            </option>
          </select></label
        >
        <div v-if="supportsBrowserOptions" class="grid gap-2.5">
          <div class="grid gap-2 rounded-lg border bg-background p-2.5">
            <label class="testing-field">
              运行浏览器
              <select v-model="browser" class="testing-select">
                <option v-for="item in TestBrowserSelection" :key="item" :value="item">
                  {{ browserLabel[item] }}
                </option>
              </select>
            </label>
            <p class="testing-muted">
              {{
                browser === TestBrowserSelection.Auto
                  ? '优先使用 Chromium，启动失败时尝试本机 Chrome、Edge。'
                  : '仅使用所选浏览器。'
              }}
            </p>
            <label class="flex items-center justify-between gap-2 text-xs">
              <span class="flex items-center gap-2"
                ><TestingActionIcon name="design-monitor" />有界面浏览器</span
              >
              <Switch v-model="headed" aria-label="有界面浏览器" />
            </label>
            <p class="testing-muted">
              {{ headed ? '在执行电脑上打开浏览器，点击前会标出目标。' : '使用后台浏览器。' }}
            </p>
          </div>
          <fieldset class="grid gap-2 rounded-lg border bg-background p-2.5">
            <legend class="sr-only">慢速设置</legend>
            <p class="text-xs font-medium" aria-hidden="true">慢速设置</p>
            <label class="flex items-center justify-between gap-2 text-xs">
              <span class="flex items-center gap-2"
                ><TestingActionIcon name="design-clock" />慢速演示</span
              >
              <Switch v-model="slowEnabled" aria-label="慢速演示" />
            </label>
            <label v-if="slowEnabled" class="testing-field">
              每步停留
              <select v-model="stepDelay" class="testing-select">
                <option :value="TestStepDelay.OneSecond">1 秒</option>
                <option :value="TestStepDelay.TwoSeconds">2 秒</option>
              </select>
            </label>
            <p v-if="!slowEnabled" class="testing-muted">按脚本原速执行。</p>
            <p v-if="defaultDelay !== TestStepDelay.Normal" class="testing-muted">
              YAML 默认每步停留 {{ defaultDelay / 1000 }} 秒。当前选择仅用于本次运行。
            </p>
            <p v-else-if="slowEnabled" class="testing-muted">当前选择仅用于本次运行。</p>
          </fieldset>
        </div>
        <label class="testing-field"
          >本轮输入<Textarea v-model="params" rows="3" placeholder="每行 name=value，不填写凭据"
        /></label>
        <p v-if="inline && flowInputs?.length" class="testing-muted">
          本轮需要填写 {{ flowInputs.join('、') }}。
        </p>
        <p v-if="acceptanceParameters.length" class="testing-muted">
          本轮可填写 {{ acceptanceParameters.join('、') }}。缺少输入的用例会留在待验收范围。
        </p>
        <p
          v-if="environment?.conditions || environment?.credentialRef || environment?.account"
          class="rounded-md border bg-secondary p-3 text-xs"
        >
          {{ environment.conditions }}
          {{
            environment.credentialRef || environment.account
              ? '· ' + (environment.credentialRef || environment.account)
              : ''
          }}
        </p>
        <label class="flex items-center gap-2 text-xs"
          ><Switch v-model="trace" />记录浏览器轨迹（仅使用隔离测试数据）</label
        >
        <p v-if="error || formatError" role="alert" class="text-xs text-danger">
          {{ formatError || error }}
        </p>
        <footer class="testing-dialog-actions">
          <Button size="sm" variant="outline" @click="open = false"
            ><TestingActionIcon name="cancel" />取消</Button
          ><Button
            size="sm"
            type="submit"
            :disabled="busy || (!selected && !acceptance) || !environment"
            ><TestingActionIcon name="play" />{{
              busy ? '正在提交…' : acceptance ? '确认验收' : '开始运行'
            }}</Button
          >
        </footer>
      </form>
    </component>
  </component>
</template>
