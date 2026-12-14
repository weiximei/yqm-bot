<script setup lang="ts">
/** 运行报告私有的浏览器维护区块。读入来源快照，维护进度由服务持久化，复测成功后把新报告交给页面导航。 */
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { testing } from '@/services/testing'
import {
  TestBrowserRecoveryAction,
  TestBrowserRecoveryPhase,
  TestBusinessExecution,
  type TestBrowserRecoveryAdvice
} from '@/services/testing-browser-recovery'
import { TestBrowserMode, type TestRun } from '@/services/testing-types'
import { browserLabel } from '../../presentation'

/** 报告和工作台可见性由父区块管理。 */
const props = defineProps<{
  /** 浏览器故障所属的运行快照，组件按运行身份挂载。 */ run: TestRun
  /** 隐藏报告时暂停读取进度，本机维护仍继续。 */ visible: boolean
}>()
/** 复测成功后交给页面切换到新报告。 */
const emit = defineEmits<{ /** 已入队并持久化的复测报告。 */ retried: [run: TestRun] }>()

/** 缓存最新服务进度；重新打开报告时从持久快照恢复。 */
const progress = shallowRef(props.run.browserRecovery)
/** 维护受理或复测提交期间防止重复点击。 */
const submitting = ref(false)
/** 用户阅读安全提示后才能提交的确认浮层。 */
const confirmation = ref(false)
/** 本次窗口中的请求或进度读取失败提示。 */
const error = ref('')
/** 复制公开诊断成功时的简短反馈。 */
const copied = ref(false)
/** 模型完成后提供的纯文本解释与建议。 */
const advice = shallowRef<TestBrowserRecoveryAdvice>()
/** 模型请求占用状态，取消后允许再次请求。 */
const explaining = ref(false)
/** 当前建议与哪次操作关联，开启新维护时取消旧请求。 */
let adviceRequest: AbortController | undefined
/** 页面离开后结束读取和未完成的模型请求。 */
const life = new AbortController()

/** 维护阶段与中文进度提示一一对应。 */
const phaseLabel: Record<TestBrowserRecoveryPhase, string> = {
  [TestBrowserRecoveryPhase.Waiting]: '等待浏览器维护资源…',
  [TestBrowserRecoveryPhase.Installing]: '正在下载并安装 Chromium…',
  [TestBrowserRecoveryPhase.Checking]: '正在打开空白页并检查浏览器版本…',
  [TestBrowserRecoveryPhase.Ready]: '浏览器检测通过',
  [TestBrowserRecoveryPhase.Failed]: '浏览器维护未完成'
}
/** 服务端仍可能改变阶段时继续跟踪。 */
const active = computed(
  () =>
    progress.value?.phase === TestBrowserRecoveryPhase.Waiting ||
    progress.value?.phase === TestBrowserRecoveryPhase.Installing ||
    progress.value?.phase === TestBrowserRecoveryPhase.Checking
)
/** 维护处于进行中时暂停新的操作。 */
const inactiveControls = computed(() => submitting.value || active.value)
/** 业务状态缺省或已有结果时，沿用与服务一致的保守确认规则。 */
const needsConfirmation = computed(
  () =>
    progress.value?.confirm ||
    props.run.business !== TestBusinessExecution.NotStarted ||
    props.run.results.length > 0
)

/** 随报告可见性顺序读取进度，不叠加请求，离开报告立即清理。 */
watch(
  () => props.visible && active.value,
  (track, _, onCleanup) => {
    if (!track) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    /** 读取到终态后自然停止；暂时断开时延迟下次读取。
     * @returns 本轮读取和下一次调度已结算。
     */
    async function poll(): Promise<void> {
      try {
        const report = await testing.run(props.run.id, controller.signal)
        if (controller.signal.aborted) return
        progress.value = report.browserRecovery
        error.value = ''
      } catch {
        if (!controller.signal.aborted) error.value = '暂时无法读取浏览器维护进度，正在重新连接。'
      }
      if (!controller.signal.aborted && active.value)
        timer = setTimeout(poll, error.value ? 2000 : 650)
    }
    timer = setTimeout(poll, 300)
    onCleanup(() => {
      controller.abort()
      clearTimeout(timer)
    })
  },
  { immediate: true }
)
onScopeDispose(() => life.abort())

/** 发起用户选择的维护动作，旧诊断建议随操作取消。
 * @param action 安装或空白页检测。
 * @param background 是否明确改用后台模式检测，默认沿用原报告。
 * @returns 服务受理或显示失败信息。
 */
async function start(action: TestBrowserRecoveryAction, background = false): Promise<void> {
  if (inactiveControls.value) return
  adviceRequest?.abort()
  adviceRequest = undefined
  explaining.value = false
  advice.value = undefined
  error.value = ''
  submitting.value = true
  try {
    progress.value = await testing.startBrowserRecovery(
      props.run.id,
      action,
      background,
      life.signal
    )
  } catch (reason) {
    if (!life.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '无法开始浏览器维护。'
  } finally {
    if (!life.signal.aborted) submitting.value = false
  }
}

/** 发起复测，服务继续校验尝试身份和确认凭据。
 * @param confirmed 当前用户是否已在确认浮层同意重跑。
 * @returns 新运行已打开或显示提交失败。
 */
async function retry(confirmed = false): Promise<void> {
  const attempt = progress.value
  if (!attempt?.browser || inactiveControls.value) return
  if (needsConfirmation.value && !confirmed) {
    confirmation.value = true
    return
  }
  error.value = ''
  submitting.value = true
  confirmation.value = false
  try {
    const run = await testing.retryBrowserRecovery(props.run.id, attempt.id, confirmed, life.signal)
    if (!life.signal.aborted) emit('retried', run)
  } catch (reason) {
    if (!life.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '无法提交复测。'
  } finally {
    if (!life.signal.aborted) submitting.value = false
  }
}

/** 请求模型解释当前故障分类，建议作为纯文本展示。
 * @returns 模型结果、取消或错误提示已经处理。
 */
async function explain(): Promise<void> {
  if (explaining.value || inactiveControls.value) return
  const controller = new AbortController()
  adviceRequest = controller
  error.value = ''
  explaining.value = true
  try {
    const response = await testing.explainBrowserRecovery(
      props.run.id,
      AbortSignal.any([life.signal, controller.signal])
    )
    if (!life.signal.aborted && !controller.signal.aborted) advice.value = response
  } catch (reason) {
    if (!life.signal.aborted && !controller.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '暂时无法生成 AI 诊断。'
  } finally {
    if (!life.signal.aborted && adviceRequest === controller) {
      adviceRequest = undefined
      explaining.value = false
    }
  }
}

/** 复制最近一次可公开的诊断，供用户排查本机环境。
 * @returns 剪贴板写入已结算，失败时显示错误。
 */
async function copyDiagnostic(): Promise<void> {
  const failure = progress.value?.failure ?? props.run.browserFailure
  if (!failure) return
  error.value = ''
  try {
    await navigator.clipboard.writeText(failure.message)
    if (!life.signal.aborted) copied.value = true
  } catch {
    if (!life.signal.aborted) error.value = '无法写入剪贴板，可从报告手动复制诊断。'
  }
}
</script>

<template>
  <article class="testing-panel grid gap-3" aria-label="修复后重试">
    <div class="testing-panel-heading">
      <h3>修复后重试</h3>
    </div>
    <p v-if="progress" class="text-sm" role="status">
      {{ phaseLabel[progress.phase] }}
      <template v-if="progress.browser">
        · {{ browserLabel[progress.browser.kind] }} {{ progress.browser.version }} ·
        {{ progress.mode === TestBrowserMode.Headed ? '有界面' : '后台' }}
      </template>
    </p>
    <p v-if="progress?.failure" class="text-sm text-warning" role="alert">
      {{ progress.failure.message }}
    </p>
    <p v-if="error" class="text-sm text-danger" role="alert">{{ error }}</p>
    <div class="testing-actions">
      <Button
        v-if="progress?.phase === TestBrowserRecoveryPhase.Ready"
        size="sm"
        :disabled="inactiveControls"
        @click="retry()"
      >
        {{ needsConfirmation ? '查看并确认重试' : '按原快照重试' }}
      </Button>
      <Button
        size="sm"
        :variant="progress?.phase === TestBrowserRecoveryPhase.Ready ? 'outline' : 'default'"
        :disabled="inactiveControls"
        @click="start(TestBrowserRecoveryAction.Install)"
        >安装或修复 Chromium</Button
      >
      <Button
        size="sm"
        variant="outline"
        :disabled="inactiveControls"
        @click="start(TestBrowserRecoveryAction.Check)"
      >
        重新检测
      </Button>
      <Button
        v-if="run.start.browserMode === TestBrowserMode.Headed"
        size="sm"
        variant="outline"
        :disabled="inactiveControls"
        @click="start(TestBrowserRecoveryAction.Check, true)"
        >用后台模式检测</Button
      >
      <Button
        size="sm"
        variant="outline"
        :disabled="inactiveControls || explaining"
        @click="explain"
      >
        {{ explaining ? 'AI 正在分析…' : '让 AI 帮我排查' }}
      </Button>
      <Button size="sm" variant="ghost" @click="copyDiagnostic">{{
        copied ? '已复制诊断' : '复制诊断'
      }}</Button>
    </div>
    <div v-if="advice" class="grid gap-2 rounded-md bg-secondary p-3 text-sm" role="status">
      <p class="font-medium">AI 诊断建议</p>
      <p class="break-words">{{ advice.explanation }}</p>
      <ul class="list-disc space-y-1 pl-5">
        <li v-for="(suggestion, index) in advice.suggestions" :key="index" class="break-words">
          {{ suggestion }}
        </li>
      </ul>
    </div>
    <Dialog v-model:open="confirmation">
      <DialogContent>
        <DialogTitle>确认按原快照重试</DialogTitle>
        <DialogDescription>
          沿用原运行的环境、版本和参数。
          <template v-if="run.business === TestBusinessExecution.Started || run.results.length">
            本轮已开始执行，重跑可能再次提交已执行的业务操作。
          </template>
          <template v-else-if="run.business !== TestBusinessExecution.NotStarted">
            无法确认上次是否已提交业务操作，请核对现场后再重跑。
          </template>
          <template v-if="progress?.browser">
            本次使用 {{ browserLabel[progress.browser.kind] }}
            {{ progress.mode === TestBrowserMode.Headed ? '有界面执行' : '后台执行' }}。
          </template>
        </DialogDescription>
        <div class="testing-dialog-actions">
          <Button size="sm" variant="outline" @click="confirmation = false">取消</Button>
          <Button size="sm" :disabled="submitting" @click="retry(true)">确认重试</Button>
        </div>
      </DialogContent>
    </Dialog>
  </article>
</template>
