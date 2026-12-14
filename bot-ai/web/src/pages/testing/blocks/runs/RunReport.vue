<script setup lang="ts">
/** 私有运行报告。展开步骤和证据，导出冻结快照，停止和复测由上层调度。 */
import { computed, nextTick, onScopeDispose, ref } from 'vue'
import { Check, Circle, CircleAlert, Download, Image } from '@lucide/vue'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { testing } from '@/services/testing'
import {
  TestAction,
  TestLocatorRepairState,
  TestOutcome,
  TestStepDelay,
  TestBrowserMode,
  TestBrowserSelection,
  TestTrigger,
  type TestAcceptance,
  type TestResult,
  type TestRun
} from '@/services/testing-types'
import {
  actionLabel,
  activeRun,
  browserLabel,
  phaseLabel,
  testDate,
  triggerLabel,
  viewportLabel
} from '../../presentation'
import RunState from './RunState.vue'
import RunBrowser from './RunBrowser.vue'
import RunBrowserRecovery from './RunBrowserRecovery.vue'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import TestingDataSources from '../sources/TestingDataSources.vue'
import RunDefectSummary from './RunDefectSummary.vue'
import { TestLocator } from '@/services/testing-types'
import { TestLocatorIssue } from '@/services/testing-recording'
import { issueLabel, locatorLabel, matchLabel } from '../recording/locatorPresentation'
/** 服务的运行快照及写入状态。 */
const props = defineProps<{
  /** 外部 Web 项目具有语义定位与修订入口。 */ external?: boolean
  /** 被选中报告，查询期间可空。 */ run?: TestRun
  /** 自动复测当前状态，刚受理或索引未加载时为空。 */ repairRetestStatus?: TestOutcome
  /** 当前工作台可见时才更新实时画面。 */ visible: boolean
  /** 取消或重跑正在提交。 */ busy: boolean
  /** 已确认的基准登记反馈。 */ baselineNotice: string
}>()
/** 报告内可执行操作。 */
const emit = defineEmits<{
  /** 当前环境重新建立登录会话后再运行。 */ login: []
  /** 打开旧失败报告的目标定位修订。 */ repair: [step: TestResult]
  /** 将已通过的草稿保存为当前用例。 */ saveTested: [id: string]
  /** 打开本次修订的来源或复测报告。 */ previous: [id: string]
  /** 返回历史列表。 */ back: []
  /** 返回可编辑资产。 */ edit: [id: string]
  /** 停止当前运行。 */ cancel: [id: string]
  /** 重跑当前快照。 */ retry: [id: string]
  /** 浏览器修复后已受理的复测报告。 */ recovered: [run: TestRun]
  /** 独立复测失败的套件成员。 */ retryMember: [id: string, batch: number]
  /** 将所选步骤登记为视觉基准。 */ baseline: [
    runId: string,
    batch: number,
    index: number,
    tolerance: number
  ]
  /** 打开本轮关联的任务。 */ task: [id: string]
}>()
/** 手选步骤结果，不选时显示最早失败。 */
const selection = ref<TestResult>()
/** 查看大图浮层。 */
const artwork = ref(false)
/** 控制当前报告的可分享摘要预览。 */
const defectOpen = ref(false)
/** 用户明确选中的根失败坐标，未选择时由服务判断。 */
const defectStep = ref<TestResult>()
/** 已产生的导出对象 URL。 */
const urls = new Set<string>()
/** 优先突出首个失败步骤。 */
const evidence = computed(
  () =>
    selection.value ??
    props.run?.results.find(({ status }) => status === TestOutcome.Failed) ??
    props.run?.results.find(({ artifact }) => !!artifact)
)
/** 结果定位到快照步骤。 */
const evidenceStep = computed(() =>
  evidence.value ? props.run?.batches[evidence.value.batch]?.steps[evidence.value.index] : undefined
)
/** 定位失败可修订目标，业务断言和登录失败保留自己的处理入口。 */
const repairable = computed(() => {
  const issue = evidence.value?.diagnostic?.issue
  return (
    props.external &&
    evidenceStep.value?.target &&
    (issue === TestLocatorIssue.Missing ||
      issue === TestLocatorIssue.Multiple ||
      issue === TestLocatorIssue.Unusable)
  )
})
/** 已结束的运行需要用户重新确认登录。 */
const loginNeeded = computed(
  () =>
    props.external &&
    (evidence.value?.diagnostic?.issue === TestLocatorIssue.Login ||
      props.run?.error.includes('等待登录'))
)
/** 可核验的图片地址。 */
const image = computed(() =>
  props.run && evidence.value?.artifact
    ? testing.artifact(props.run.id, evidence.value.artifact)
    : ''
)
/** 对照使用的运行基准，当前步骤没有基准时为空。 */
const baseline = computed(() =>
  props.run?.baselines?.find(
    (value) => value.batch === evidence.value?.batch && value.index === evidence.value?.index
  )
)
/** 对照浮层可见状态。 */
const comparisonOpen = ref(false)
/** 允许的差异比例，单位为百分点。 */
const tolerance = ref(0.5)
/** 当前步骤能否登记为基准。 */
const canBaseline = computed(
  () =>
    !!image.value &&
    props.run?.status === TestOutcome.Passed &&
    (props.run.start.current || props.run.start.version > 0) &&
    !props.run.rationale?.length &&
    evidenceStep.value?.action === TestAction.Screenshot
)
/** 登记基准前的确认表单。 */
const baselineOpen = ref(false)

/** 根据该规则对应环节的实测步骤推导验收结果。
 * @param run 当前持久报告。
 * @param entry 该条规则在本轮的范围快照。
 * @returns 已纳入规则的进度或结论，未纳入及旧报告缺少绑定时为空。
 */
function acceptanceOutcome(run: TestRun, entry: TestAcceptance): TestOutcome | undefined {
  if (!entry.included || !entry.evidence?.length) return undefined
  const results = entry.evidence.map(({ batch, index }) =>
    run.results.find((item) => item.batch === batch && item.index === index)
  )
  if (results.some((result) => result?.status === TestOutcome.Failed)) return TestOutcome.Failed
  if (results.some((result) => result?.status === TestOutcome.Blocked)) return TestOutcome.Blocked
  if (results.some((result) => result?.status === TestOutcome.Canceled)) return TestOutcome.Canceled
  if (results.every((result) => result?.status === TestOutcome.Passed)) return TestOutcome.Passed
  if (run.status === TestOutcome.Canceled) return TestOutcome.Canceled
  return activeRun(run.status) ? run.status : TestOutcome.Interrupted
}

/** 提交当前截图和阈值，由工作台处理 API 反馈。 */
function saveBaseline(): void {
  if (!props.run || !evidence.value || !canBaseline.value) return
  emit(
    'baseline',
    props.run.id,
    evidence.value.batch,
    evidence.value.index,
    Number(tolerance.value)
  )
  baselineOpen.value = false
}

/** 导出设置开关。 */
const exportOpen = ref(false)
onScopeDispose(() => {
  for (const url of urls) URL.revokeObjectURL(url)
})

/** 在当前步骤找已确认结果。
 * @param batch 环节下标。
 * @param index 步骤下标。
 * @returns 已记录结果，仍执行时可空。
 */
function lookup(batch: number, index: number): TestResult | undefined {
  return props.run?.results.find((item) => item.batch === batch && item.index === index)
}

/** 判断套件成员是否存在可复测的失败或受阻步骤。
 * @param batch 独立成员的起始环节。
 * @returns 成员及其共享流程范围内存在失败。
 */
function retryable(batch: number): boolean {
  const run = props.run
  if (!run?.suite || run.browserFailure || activeRun(run.status) || !run.batches[batch]?.reset)
    return false
  const next = run.batches.findIndex((value, index) => index > batch && value.reset)
  return run.results.some(
    (item) =>
      item.batch >= batch &&
      (next < 0 || item.batch < next) &&
      (item.status === TestOutcome.Failed || item.status === TestOutcome.Blocked)
  )
}

/** 把冻结报告保存为 JSON，浏览器对象 URL 在下载触发后清理。 */
async function download(): Promise<void> {
  if (!props.run) return
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(props.run, null, 2)], { type: 'application/json' })
  )
  urls.add(url)
  const link = document.createElement('a')
  link.href = url
  link.download = `testing-report-${props.run.id}.json`
  link.click()
  exportOpen.value = false
  await nextTick()
  queueMicrotask(() => {
    URL.revokeObjectURL(url)
    urls.delete(url)
  })
}
</script>
<template>
  <section class="testing-section">
    <header class="testing-heading">
      <div class="flex items-center gap-2">
        <h2>{{ run?.name ?? '运行详情与报告' }}</h2>
        <RunState :status="run?.status" />
      </div>
    </header>
    <div class="flex flex-wrap justify-between gap-2">
      <div class="testing-actions">
        <Button size="sm" variant="outline" @click="emit('back')">
          <TestingActionIcon name="back" />返回运行历史
        </Button>
        <Button
          v-if="run?.start.assetId"
          size="sm"
          variant="outline"
          @click="emit('edit', run.start.assetId)"
          ><TestingActionIcon name="back" />返回编辑</Button
        >
        <Button v-if="run?.taskId" size="sm" variant="outline" @click="emit('task', run.taskId)"
          >需求版本 R{{ run.taskRevision }}</Button
        >
      </div>
      <div v-if="run" class="testing-actions">
        <Button v-if="loginNeeded" size="sm" :disabled="busy" @click="emit('login')"
          ><TestingActionIcon name="login" />重新登录并复测</Button
        >
        <Button
          v-if="repairable && evidence"
          size="sm"
          :disabled="busy"
          @click="emit('repair', evidence)"
          ><TestingActionIcon name="pick" />重新点选定位</Button
        >
        <Button
          v-if="
            external &&
            run.status === TestOutcome.Passed &&
            !run.start.current &&
            !!run.batches[0]?.revision &&
            run.trigger !== TestTrigger.LocatorRetest &&
            run.start.assetId &&
            !run.suite &&
            run.batches.length === 1
          "
          size="sm"
          :disabled="busy"
          @click="emit('saveTested', run.id)"
          ><TestingActionIcon name="save" />保存为当前用例</Button
        >
        <Button
          v-if="(external || run.trigger === TestTrigger.LocatorRetest) && run.previous"
          size="sm"
          variant="outline"
          @click="emit('previous', run.previous)"
          ><TestingActionIcon name="history" />打开原运行报告</Button
        >
        <Button size="sm" variant="outline" @click="exportOpen = true">
          <TestingActionIcon name="download" />导出报告
        </Button>
        <Button
          v-if="activeRun(run.status)"
          size="sm"
          variant="destructive"
          :disabled="busy || run.status === TestOutcome.Stopping"
          @click="emit('cancel', run.id)"
          ><TestingActionIcon name="cancel" />取消运行</Button
        >
        <Button
          v-else-if="!run.browserFailure"
          size="sm"
          :disabled="busy"
          @click="emit('retry', run.id)"
          ><TestingActionIcon name="rerun" />按原版本复测</Button
        >
      </div>
    </div>
    <template v-if="run">
      <RunBrowserRecovery
        v-if="run.browserFailure"
        :run="run"
        :visible="visible"
        @retried="emit('recovered', $event)"
      />
      <div
        v-if="external && evidence?.diagnostic?.issue"
        class="rounded-md bg-danger-bg p-3 text-sm text-danger"
        role="status"
      >
        {{ issueLabel[evidence.diagnostic.issue] }} · {{ evidenceStep?.name || evidence.actual }}
      </div>
      <div
        v-else-if="external && run.status === TestOutcome.Passed"
        class="rounded-md bg-success-bg p-3 text-sm text-success"
        role="status"
      >
        {{
          run.previous
            ? '复测通过'
            : run.start.current || run.start.version
              ? '用例通过'
              : '试跑通过'
        }}
      </div>
      <p v-if="run.activatedDrafts?.length" role="status" class="text-sm text-success">
        自动复测通过，已更新 {{ run.activatedDrafts.length }} 个当前用例。
      </p>
      <p v-else-if="run.retestedDrafts?.length && run.finished" role="status" class="testing-muted">
        {{
          run.status === TestOutcome.Passed
            ? '复测通过，当前用例未更新，请核对最新修订。'
            : '复测未通过，修订保留在草稿中。'
        }}
      </p>
      <article v-if="run.locatorRepair" class="testing-panel" aria-label="自动定位修订">
        <div class="testing-panel-heading"><h3>自动定位修订</h3></div>
        <p v-if="run.locatorRepair.state === TestLocatorRepairState.Pending" role="status">
          正在对照失败页面和关联源码。
        </p>
        <p v-else-if="run.locatorRepair.state === TestLocatorRepairState.Unresolved" role="status">
          定位需要人工核对。
        </p>
        <ul v-else class="grid gap-2">
          <li
            v-for="change in run.locatorRepair.changes"
            :key="change.batch + ':' + change.index"
            class="flex flex-wrap items-center justify-between gap-2 text-sm"
          >
            <span class="min-w-0 break-all">{{ change.before }} → {{ change.after }}</span>
            <Button size="xs" variant="outline" @click="emit('edit', change.assetId)">
              查看修订草稿
            </Button>
          </li>
        </ul>
        <div v-if="run.locatorRepair.retestRunId" class="testing-actions mt-2">
          <Button
            size="sm"
            variant="outline"
            @click="emit('previous', run.locatorRepair.retestRunId)"
          >
            <TestingActionIcon name="rerun" />查看自动复测
          </Button>
          <RunState v-if="repairRetestStatus" :status="repairRetestStatus" />
        </div>
        <p v-else-if="run.locatorRepair.retestIssue" class="testing-muted mt-2" role="status">
          {{ run.locatorRepair.retestIssue }}
        </p>
      </article>
      <article class="testing-panel">
        <div class="testing-panel-heading">
          <h3>本轮运行快照</h3>
          <span class="testing-muted">{{ triggerLabel[run.trigger] }}</span>
        </div>
        <p class="mt-3">
          {{ run.id }} ·
          {{
            run.start.acceptanceToken
              ? '任务验收快照'
              : run.start.current
                ? '当前脚本'
                : run.start.version
                  ? 'V' + run.start.version
                  : '本轮草稿'
          }}
          ·
          {{ testDate(run.created) }}
        </p>
        <p class="mt-2">
          {{ run.environment.name }} ·
          <span class="break-all">{{ run.environment.version || '未标记部署版本' }}</span> ·
          {{ viewportLabel[run.start.viewport] }}
        </p>
        <dl class="my-3 grid gap-2 text-xs">
          <div
            v-if="run.browser || run.start.browser"
            class="flex items-center justify-between gap-2"
          >
            <dt class="shrink-0">运行浏览器</dt>
            <dd class="rounded bg-accent px-2 py-1 text-right text-accent-foreground">
              <template v-if="run.browser">
                {{ browserLabel[run.browser.kind] }} {{ run.browser.version }}
                <span
                  v-if="
                    run.start.browser === TestBrowserSelection.Auto &&
                    run.browser.kind !== TestBrowserSelection.Chromium
                  "
                >
                  （自动选择）
                </span>
              </template>
              <template v-else-if="run.start.browser">
                {{ browserLabel[run.start.browser] }}{{ activeRun(run.status) ? '' : '（未启动）' }}
              </template>
            </dd>
          </div>
          <div class="flex items-center justify-between gap-2">
            <dt>浏览器模式</dt>
            <dd class="rounded bg-accent px-2 py-1 text-accent-foreground">
              {{ run.start.browserMode === TestBrowserMode.Headed ? '有界面浏览器' : '后台浏览器' }}
            </dd>
          </div>
          <div class="flex items-center justify-between gap-2">
            <dt>运行速度</dt>
            <dd class="rounded bg-accent px-2 py-1 text-accent-foreground">
              {{
                (run.stepDelayMs ?? TestStepDelay.Normal) === TestStepDelay.Normal
                  ? '正常速度'
                  : `每步停留 ${(run.stepDelayMs ?? TestStepDelay.Normal) / 1000} 秒`
              }}
            </dd>
          </div>
        </dl>
        <p v-if="run.previous" class="testing-muted mt-2">
          复测原运行 {{ run.previous }} · 沿用原运行的显示方式和速度。
        </p>
        <p v-if="run.deployment" class="testing-muted mt-2">
          已核对部署 <span class="break-all">{{ run.deployment.version }}</span> ·
          <span class="break-all">{{ run.deployment.path || '/' }}</span> ·
          {{ testDate(run.deployment.checkedAt) }}
        </p>
        <p v-for="reason in run.rationale" :key="reason" class="testing-muted mt-2">{{ reason }}</p>
        <div v-if="run.traces?.length" class="testing-actions mt-3">
          <Button
            v-for="trace in run.traces"
            :key="trace.name"
            role="link"
            as="a"
            :href="testing.artifact(run.id, trace.name)"
            download
            size="sm"
            variant="outline"
            ><Download />浏览器轨迹<span v-if="run.traces.length > 1"
              >· 环节 {{ trace.batch + 1 }}</span
            ></Button
          >
        </div>
        <div
          v-if="run.error"
          role="alert"
          class="mt-2 grid gap-1 rounded-md border border-warning/60 bg-warning-bg p-2.5 text-xs"
        >
          <p
            v-if="run.error.includes('无法打开有界面浏览器')"
            class="flex items-center gap-2 text-warning"
          >
            <TestingActionIcon name="design-warning" />独立浏览器未启动
          </p>
          <p>{{ run.error }}</p>
        </div>
      </article>
      <article v-if="run.acceptance?.length" class="testing-panel">
        <div class="testing-panel-heading">
          <h3>需求验收快照</h3>
          <span class="testing-muted">R{{ run.taskRevision }}</span>
        </div>
        <div v-for="entry in run.acceptance" :key="entry.requirement.id" class="testing-panel-row">
          <details>
            <summary>
              {{ entry.requirement.expected || entry.requirement.candidate || '待确认规则' }}
            </summary>
            <p class="testing-muted mt-1 whitespace-pre-wrap">{{ entry.requirement.source }}</p>
            <p v-if="entry.reason" class="testing-muted mt-1">{{ entry.reason }}</p>
            <ul v-if="entry.evidence?.length" class="testing-muted mt-1">
              <li v-for="item in entry.evidence" :key="item.batch + ':' + item.index">
                断言 · {{ run.batches[item.batch]?.steps[item.index]?.name }}
              </li>
            </ul>
          </details>
          <RunState
            v-if="entry.included && acceptanceOutcome(run, entry)"
            :status="acceptanceOutcome(run, entry)"
          />
          <span v-else :class="entry.included ? 'text-muted-foreground' : 'text-warning'">{{
            entry.included ? '缺少断言记录' : '待验收'
          }}</span>
        </div>
      </article>
      <RunBrowser :run="run" :visible="visible" />
      <div class="testing-grid">
        <article class="testing-panel">
          <div class="testing-panel-heading">
            <h3>执行步骤</h3>
            <span class="testing-muted">{{ run.results.length }} 步已结束</span>
          </div>
          <section v-for="(batch, group) in run.batches" :key="group">
            <div
              v-if="run.batches.length > 1 || run.suite"
              class="testing-actions mt-4 justify-between"
            >
              <h4 class="font-medium">{{ group + 1 }} · {{ batch.name }}</h4>
              <Button
                v-if="retryable(group)"
                size="xs"
                variant="outline"
                :disabled="busy"
                @click="emit('retryMember', run.id, group)"
                >复测失败成员</Button
              >
            </div>
            <div
              v-for="(step, at) in batch.steps"
              :key="at"
              class="testing-panel-row testing-timeline"
            >
              <span class="testing-timeline-point" aria-hidden="true">
                <Check
                  v-if="lookup(group, at)?.status === TestOutcome.Passed"
                  class="size-4 text-success"
                />
                <CircleAlert
                  v-else-if="lookup(group, at)?.status === TestOutcome.Failed"
                  class="size-4 text-danger"
                />
                <CircleAlert
                  v-else-if="lookup(group, at)?.status === TestOutcome.Blocked"
                  class="size-4 text-warning"
                />
                <Circle v-else class="size-4 text-muted-foreground" />
              </span>
              <div class="min-w-0 flex-1">
                <p>
                  {{ phaseLabel[step.phase] }} {{ String(at + 1).padStart(2, '0') }} ·
                  {{ step.name }}
                </p>
                <p class="testing-muted">
                  {{
                    lookup(group, at)?.actual || (activeRun(run.status) ? '等待步骤结果' : '未执行')
                  }}
                </p>
                <a
                  v-if="lookup(group, at)?.download"
                  class="text-primary underline-offset-4 hover:underline"
                  :href="testing.artifact(run.id, lookup(group, at)!.download!.artifact)"
                  :download="lookup(group, at)!.download!.name"
                  >下载 {{ lookup(group, at)?.download?.name }}</a
                >
              </div>
              <div class="testing-actions">
                <RunState :status="lookup(group, at)?.status" />
                <Button
                  v-if="lookup(group, at)"
                  size="xs"
                  variant="outline"
                  @click="selection = lookup(group, at)"
                  >查看步骤</Button
                >
              </div>
            </div>
            <TestingDataSources :sources="batch.dataSources ?? []" />
          </section>
        </article>
        <article class="testing-panel">
          <div class="testing-panel-heading">
            <h3>失败步骤与现场</h3>
            <Button
              v-if="run.status === TestOutcome.Failed || run.status === TestOutcome.Blocked"
              variant="outline"
              size="sm"
              @click="
                defectStep = selection?.status === TestOutcome.Failed ? selection : undefined;
                defectOpen = true
              "
              >复制缺陷摘要</Button
            >
          </div>
          <RunDefectSummary
            v-if="visible"
            v-model:open="defectOpen"
            :run-id="run.id"
            :step="defectStep"
          />
          <dl v-if="evidence && evidenceStep" class="testing-meta">
            <template v-if="external && evidenceStep.target">
              <dt>定位方式</dt>
              <dd>{{ locatorLabel[evidenceStep.locator ?? TestLocator.TestID] }}</dd>
              <dt>父区域</dt>
              <dd>{{ evidenceStep.scope || '整个页面' }}</dd>
              <dt>页面范围</dt>
              <dd>
                {{ evidenceStep.pagePath || '当前标签页' }} ·
                {{ evidenceStep.frames?.join(' → ') || '主文档' }}
              </dd>
              <template v-if="evidence.diagnostic"
                ><dt>匹配结果</dt>
                <dd>{{ matchLabel(evidence.diagnostic) }}</dd></template
              >
            </template>
            <dt>定位</dt>
            <dd>
              {{ evidenceStep.target ? evidenceStep.target : actionLabel[evidenceStep.action] }}
            </dd>
            <dt>预期 / 输入</dt>
            <dd>
              {{
                evidenceStep.action === TestAction.Fill
                  ? '用户提供的测试输入'
                  : evidenceStep.value || actionLabel[evidenceStep.action]
              }}
            </dd>
            <dt>实际</dt>
            <dd>{{ evidence.actual }}</dd>
          </dl>
          <p v-else class="testing-empty">尚无可查看的步骤证据。</p>
          <Button
            v-if="repairable && evidence"
            size="sm"
            class="mt-3"
            @click="emit('repair', evidence)"
            ><TestingActionIcon name="pick" />重新点选定位</Button
          >
          <template v-if="image">
            <div class="testing-actions">
              <Button size="sm" variant="outline" @click="artwork = true"><Image />现场截图</Button>
              <Button v-if="canBaseline" size="sm" variant="outline" @click="baselineOpen = true"
                >设为截图基准</Button
              >
              <Button v-if="baseline" size="sm" variant="outline" @click="comparisonOpen = true"
                >基准与差异</Button
              >
            </div>
            <p v-if="baselineNotice" class="mt-2 text-xs text-success" role="status">
              {{ baselineNotice }}
            </p>
            <img
              :src="image"
              alt="本轮步骤现场截图"
              class="mt-3 max-h-64 max-w-full rounded border object-contain"
            />
          </template>
        </article>
      </div>
    </template>
  </section>
  <Dialog v-model:open="artwork"
    ><DialogContent class="max-h-[90dvh] max-w-[1224px] overflow-auto">
      <DialogTitle>现场截图</DialogTitle
      ><DialogDescription
        >{{ evidenceStep?.name }} ·
        {{ run ? viewportLabel[run.start.viewport] : '' }}</DialogDescription
      >
      <img
        v-if="image"
        :src="image"
        alt="浏览器步骤证据"
        class="mx-auto max-h-[75dvh] object-contain"
      /> </DialogContent
  ></Dialog>
  <Dialog v-model:open="baselineOpen">
    <DialogContent class="max-w-[538px]">
      <DialogTitle>设为截图基准</DialogTitle>
      <DialogDescription>此截图用于当前资产正式版本、视口和步骤的后续运行。</DialogDescription>
      <form class="testing-dialog-body" @submit.prevent="saveBaseline">
        <label class="testing-field"
          >允许差异（%）<Input
            v-model="tolerance"
            type="number"
            :min="0"
            :max="100"
            step="0.01"
            required
        /></label>
        <footer class="testing-dialog-actions">
          <Button variant="outline" @click="baselineOpen = false"
            ><TestingActionIcon name="cancel" />取消</Button
          ><Button type="submit" :disabled="busy">确认基准</Button>
        </footer>
      </form>
    </DialogContent>
  </Dialog>
  <Dialog v-model:open="comparisonOpen">
    <DialogContent class="max-h-[88dvh] max-w-[1224px] overflow-auto">
      <DialogTitle>基准与差异</DialogTitle
      ><DialogDescription>{{ evidence?.actual }}</DialogDescription>
      <div v-if="baseline && run" class="grid grid-cols-1 gap-3 md:grid-cols-3">
        <figure>
          <figcaption>基准图</figcaption>
          <img
            :src="testing.artifact(baseline.runId, baseline.artifact)"
            alt="已确认截图基准"
            class="max-h-[60dvh] object-contain"
          />
        </figure>
        <figure v-if="image">
          <figcaption>现场截图</figcaption>
          <img :src="image" alt="本轮实际截图" class="max-h-[60dvh] object-contain" />
        </figure>
        <figure v-if="evidence?.comparison?.diff">
          <figcaption>差异图</figcaption>
          <img
            :src="testing.artifact(run.id, evidence.comparison.diff)"
            alt="差异像素图"
            class="max-h-[60dvh] object-contain"
          />
        </figure>
      </div>
    </DialogContent>
  </Dialog>
  <Dialog v-model:open="exportOpen"
    ><DialogContent class="max-w-[538px]">
      <DialogTitle>导出报告</DialogTitle
      ><DialogDescription
        >导出 JSON 运行快照、步骤结果和截图索引。截图可从报告中查看。</DialogDescription
      >
      <footer class="testing-dialog-actions">
        <Button variant="outline" @click="exportOpen = false"
          ><TestingActionIcon name="cancel" />取消</Button
        ><Button @click="download"><TestingActionIcon name="download" />导出 JSON</Button>
      </footer>
    </DialogContent></Dialog
  >
</template>

<style scoped>
.testing-timeline {
  min-height: 70px;
  position: relative;
  padding-inline-start: 32px;
  border: 0;
}
.testing-timeline::before {
  content: '';
  position: absolute;
  left: 11px;
  top: 45px;
  bottom: -25px;
  border-left: 1px solid var(--border);
}
.testing-timeline:last-child::before {
  display: none;
}
.testing-timeline-point {
  position: absolute;
  left: 2px;
  top: 24px;
  display: grid;
  width: 20px;
  height: 20px;
  place-items: center;
  border: 1px solid var(--border);
  border-radius: 100%;
  background: var(--card);
}
</style>
