<script setup lang="ts">
/** 工作台私有全屏录制与定位修订，可接回原 Chromium，显式离开才执行回收。 */
import { computed, ref, watch } from 'vue'
import targetIcon from '@/assets/testing/target.svg'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import {
  TestBrowserLogin,
  TestRecordingAction,
  TestRecordingMode,
  TestRecordingState,
  type TestLocatorDiagnostic,
  type TestRecordingControl,
  type TestRecordingRequest
} from '@/services/testing-recording'
import {
  TestAction,
  TestPhase,
  TestViewport,
  type TestAsset,
  type TestProject,
  type TestStep
} from '@/services/testing-types'
import { actionLabel } from '../../presentation'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import ElementLibrary from './ElementLibrary.vue'
import RecordingBrowser from './RecordingBrowser.vue'
import RecordingTargets from './RecordingTargets.vue'
import { locatorFields, matchLabel } from './locatorPresentation'
import { useRecording } from './useRecording'

/** 当前项目、操作范围和失败报告的旧定位。 */
const props = defineProps<{
  /** 已登记的自研或外部测试项目。 */ project: TestProject
  /** 录制新用例或修订旧定位。 */ mode: TestRecordingMode
  /** 从已选环境或报告启动。 */ environmentId?: string
  /** 报告实际运行视口。 */ viewport?: TestViewport
  /** 可选同项目开发任务。 */ taskId?: string
  /** 可选已确认的业务规则。 */ ruleId?: string
  /** 现有定位，保存时保留动作、输入和断言。 */ oldStep?: TestStep
  /** 报告冻结的旧诊断。 */ oldDiagnostic?: TestLocatorDiagnostic
  /** 核验定位时打开的安全同源路径。 */ initialPath?: string
  /** 能否保存为当前定义并按原输入复测。 */ canRetest?: boolean
  /** 从报告返回，仅更新当前站点的登录态。 */ loginOnly?: boolean
}>()
/** 保存草稿、采用已验证定位或关闭页面。 */
const emit = defineEmits<{
  /** 服务已保存的新用例。 */ asset: [value: TestAsset]
  /** 已验证的新定位步骤及是否发布并复测。 */ locator: [value: TestStep, retest: boolean]
  /** 关闭浮层。 */ close: []
  /** 人员登录成功，可重新运行。 */ authenticated: []
}>()
/** 当前选择的测试环境。 */
const environmentId = ref(props.environmentId ?? props.project.environments[0]?.id ?? '')
/** 配置阶段可选择视口。 */
const viewport = ref(
  props.viewport ??
    props.project.environments.find(({ id }) => id === environmentId.value)?.viewport ??
    TestViewport.Desktop
)
/** 受控浏览器会话。 */
const { view, busy, error, resumed, open, close, send } = useRecording()
/** 选中的实际定位候选下标。 */
const selected = ref(0)
/** 录制页是否处于添加断言的点选模式。 */
const adding = ref(false)
/** 人员明确确认的断言操作。 */
const assertion = ref(TestAction.Visible)
/** 人员填写的业务预期。 */
const expected = ref('')
/** 已检查且可采用的新定位。 */
const verified = ref<TestStep>()
/** 当前局部成功反馈。 */
const notice = ref('')
/** 防止重复自动打开报告所涉的站内路径。 */
let entered = false
/** 当前会话匹配的项目环境。 */
const environment = computed(() =>
  props.project.environments.find(({ id }) => id === environmentId.value)
)
/** 修订与录制共享浏览器显示。 */
const isLocator = computed(() => props.mode === TestRecordingMode.Locator)
/** 用户已选候选。 */
const candidate = computed(() => view.value?.targets[selected.value])
/** 登录阶段必须允许用户操作真实页面。 */
const logged = computed(() => view.value?.state !== TestRecordingState.Login)
/** 录制进度文案独立于颜色。 */
const labels: Record<TestRecordingState, string> = {
  [TestRecordingState.Opening]: '正在连接',
  [TestRecordingState.Login]: '待登录',
  [TestRecordingState.Active]: '录制中',
  [TestRecordingState.Paused]: '已暂停',
  [TestRecordingState.Complete]: '已完成',
  [TestRecordingState.Failed]: '连接失败'
}

watch(environmentId, () => {
  if (!props.viewport) viewport.value = environment.value?.viewport ?? TestViewport.Desktop
})
watch(
  () => view.value?.state,
  async (state) => {
    if (state !== TestRecordingState.Active || entered || resumed.value || !props.initialPath)
      return
    entered = true
    if (props.initialPath !== view.value?.path)
      await send({ action: TestRecordingAction.Navigate, text: props.initialPath })
  }
)

/** 根据当前选择启动独立 Chromium。
 * @returns 浏览器受理请求完成。
 */
async function begin(): Promise<void> {
  if (!environmentId.value) return
  entered = false
  const request: TestRecordingRequest = {
    projectId: props.project.id,
    environmentId: environmentId.value,
    mode: props.mode,
    viewport: viewport.value,
    taskId: props.taskId,
    ruleId: props.ruleId
  }
  await open(request)
}

/** 提交当前用户动作，完成后同步候选或草稿。
 * @param command 本轮有界浏览器控制。
 * @returns 回执已结算。
 */
async function control(command: TestRecordingControl): Promise<void> {
  if (command.action === TestRecordingAction.Pick || command.action === TestRecordingAction.Scan) {
    selected.value = 0
    verified.value = undefined
    notice.value = ''
  }
  const next = await send(command)
  if (next?.asset && command.action === TestRecordingAction.Finish) emit('asset', next.asset)
  if (
    props.loginOnly &&
    next?.state === TestRecordingState.Active &&
    command.action === TestRecordingAction.Login
  ) {
    await close()
    emit('authenticated')
  }
}

/** 切换候选并废弃上一次核对。
 * @param index 新候选下标。
 */
function select(index: number): void {
  selected.value = index
  verified.value = undefined
}

/** 根据录制或修订用途重新验证选中候选。
 * @returns 真实浏览器核对完成。
 */
async function verify(): Promise<void> {
  if (!candidate.value || !props.oldStep) return
  const step = { ...props.oldStep, ...locatorFields(candidate.value.step) }
  const next = await send({ action: TestRecordingAction.Inspect, step })
  selected.value = 0
  verified.value = next?.targets[0]?.diagnostic.actionable ? step : undefined
}

/** 追加人员明确选择的断言，提供现场文本或参数的预期。
 * @returns 验证定位和新增断言已结算。
 */
async function addAssertion(): Promise<void> {
  if (!candidate.value || (assertion.value === TestAction.TextEquals && !expected.value.trim()))
    return
  const step: TestStep = {
    ...candidate.value.step,
    name: `核对 ${candidate.value.step.target}`,
    phase: TestPhase.Verify,
    action: assertion.value,
    value: assertion.value === TestAction.TextEquals ? expected.value : '',
    output: ''
  }
  const next = await send({ action: TestRecordingAction.Assert, step })
  if (next && !next.error) {
    adding.value = false
    notice.value = '断言已添加，可在用例编辑器继续核对预期。'
    expected.value = ''
  }
}

/** 正常退回业务页面，先释放正在使用的浏览器。 */
async function leave(): Promise<void> {
  await close()
  emit('close')
}

/** 完成点选后交回原步骤。
 * @param retest 是否发布并立即复测。
 */
async function useLocator(retest: boolean): Promise<void> {
  if (!verified.value) return
  const step = verified.value
  await close()
  emit('locator', step, retest)
}

if (isLocator.value && props.environmentId) void begin()
</script>

<template>
  <Dialog :open="true" @update:open="!$event && leave()">
    <DialogContent
      class="flex h-[100dvh] w-screen max-w-none flex-col gap-0 overflow-y-auto rounded-none p-0 sm:max-w-none"
    >
      <header
        class="flex flex-wrap items-center justify-between gap-3 border-b bg-card px-5 py-3 pr-12"
      >
        <div class="flex items-center gap-3">
          <img :src="targetIcon" alt="" class="size-5" />
          <div>
            <DialogTitle>{{
              loginOnly ? '测试环境登录' : isLocator ? '重新点选定位' : '浏览器录制'
            }}</DialogTitle>
            <DialogDescription
              >{{ project.name }} · {{ environment?.name || '选择测试环境' }}</DialogDescription
            >
          </div>
        </div>
        <div class="testing-actions">
          <span
            v-if="view"
            class="rounded px-2 py-1 text-xs"
            :class="
              view.state === TestRecordingState.Active
                ? 'bg-accent text-primary'
                : 'bg-warning-bg text-warning'
            "
            >{{
              isLocator && view.state === TestRecordingState.Active
                ? '定位核对'
                : labels[view.state]
            }}</span
          >
          <Button
            v-if="view?.state === TestRecordingState.Login"
            size="sm"
            :disabled="busy"
            @click="control({ action: TestRecordingAction.Login })"
            ><TestingActionIcon name="login" />{{
              loginOnly ? '确认登录并复测' : isLocator ? '完成登录并点选定位' : '完成登录并开始录制'
            }}</Button
          >
          <template
            v-if="
              view &&
              !isLocator &&
              [TestRecordingState.Active, TestRecordingState.Paused].includes(view.state)
            "
          >
            <Button
              size="sm"
              variant="outline"
              :disabled="busy"
              @click="
                control({
                  action:
                    view.state === TestRecordingState.Active
                      ? TestRecordingAction.Pause
                      : TestRecordingAction.Resume
                })
              "
              ><TestingActionIcon
                :name="view.state === TestRecordingState.Active ? 'pause' : 'play'"
              />{{ view.state === TestRecordingState.Active ? '暂停录制' : '继续录制' }}</Button
            >
            <Button
              size="sm"
              :disabled="busy || !view.steps.length"
              @click="control({ action: TestRecordingAction.Finish })"
              ><TestingActionIcon name="stop" />结束并生成草稿</Button
            >
          </template>
          <Button
            v-if="view?.state === TestRecordingState.Complete && !view.asset && !isLocator"
            size="sm"
            :disabled="busy"
            @click="control({ action: TestRecordingAction.Finish })"
            ><TestingActionIcon name="save" />重试保存草稿</Button
          >
          <Button v-if="isLocator" size="sm" variant="outline" @click="leave"
            ><TestingActionIcon name="back" />返回{{
              oldDiagnostic ? '运行报告' : '用例编辑器'
            }}</Button
          >
        </div>
      </header>
      <p
        v-if="error || view?.error"
        role="alert"
        class="mx-5 mt-3 rounded bg-danger-bg p-3 text-danger"
      >
        {{ error || view?.error }}
      </p>
      <form
        v-if="!view || view.state === TestRecordingState.Failed"
        class="testing-dialog-body mx-auto w-full max-w-lg px-5 py-6"
        @submit.prevent="begin"
      >
        <label class="testing-field"
          >测试环境<select v-model="environmentId" class="testing-select" required>
            <option v-for="env in project.environments" :key="env.id" :value="env.id">
              {{ env.name }}
            </option>
          </select></label
        >
        <label class="testing-field"
          >录制视口<select v-model="viewport" class="testing-select">
            <option :value="TestViewport.Desktop">桌面 · 1440 × 900</option>
            <option :value="TestViewport.Mobile">手机 · 390 × 844</option>
          </select></label
        >
        <Button type="submit" :disabled="busy || !environmentId">{{
          view ? '重试连接' : '打开受控浏览器'
        }}</Button>
      </form>
      <div v-else class="grid gap-4 p-4 lg:grid-cols-[minmax(0,1.72fr)_minmax(0,1fr)] lg:p-6">
        <RecordingBrowser
          :view="view"
          :busy="busy"
          :origin="environment?.url ?? ''"
          :picking="logged && (isLocator || adding)"
          @control="control"
        />
        <article class="testing-panel grid content-start gap-3">
          <ElementLibrary
            v-if="
              !loginOnly &&
              (view.state === TestRecordingState.Active || view.state === TestRecordingState.Paused)
            "
            :view="view"
            :busy="busy"
            @scan="control({ action: TestRecordingAction.Scan })"
          />
          <h3>{{ isLocator ? '定位修订' : '已记录步骤' }}</h3>
          <div v-if="!logged" class="grid gap-2 rounded-md bg-warning-bg p-3 text-sm">
            <strong class="text-warning">等待手动登录</strong>
            <p>在受控浏览器内完成登录，确认后开始记录业务操作。</p>
            <Button
              v-if="environment?.login === TestBrowserLogin.Credential"
              class="justify-self-start"
              size="sm"
              variant="outline"
              :disabled="busy"
              @click="control({ action: TestRecordingAction.Credential })"
              >填写测试账号引用</Button
            >
          </div>
          <template v-else-if="isLocator">
            <div v-if="oldStep" class="grid gap-1 rounded-md border p-3 text-sm">
              <strong>原定位</strong
              ><span>{{ oldStep.scope || '整个页面' }} → {{ oldStep.target }}</span>
              <span v-if="oldDiagnostic" class="text-warning">{{ matchLabel(oldDiagnostic) }}</span>
            </div>
            <RecordingTargets :targets="view.targets" :selected="selected" @select="select" />
            <div class="testing-actions">
              <Button size="sm" variant="outline" :disabled="busy || !candidate" @click="verify"
                ><TestingActionIcon name="check" />验证选择</Button
              >
              <Button
                size="sm"
                :variant="canRetest ? 'outline' : 'default'"
                :disabled="busy || !verified"
                @click="useLocator(false)"
                ><TestingActionIcon name="check" />采用已验证定位</Button
              >
              <Button
                v-if="canRetest"
                size="sm"
                :disabled="busy || !verified"
                @click="useLocator(true)"
                ><TestingActionIcon name="save" />保存并复测</Button
              >
            </div>
            <p class="rounded-md bg-info-bg p-3 text-sm text-info">
              本次修订保留原步骤的操作、业务预期和输入参数。
            </p>
          </template>
          <template v-else>
            <p
              v-if="view.state === TestRecordingState.Paused"
              class="rounded-md bg-warning-bg p-3 text-sm text-warning"
            >
              录制已暂停，可继续在浏览器准备页面。
            </p>
            <p
              v-if="notice"
              role="status"
              class="rounded-md bg-success-bg p-3 text-sm text-success"
            >
              {{ notice }}
            </p>
            <ol class="grid max-h-[42vh] gap-2 overflow-y-auto" aria-label="已记录步骤">
              <li
                v-for="(step, index) in view.steps"
                :key="index"
                class="grid gap-1 rounded-md border bg-background p-3 text-sm"
              >
                <strong>{{ index + 1 }} · {{ step.name }}</strong
                ><span class="testing-muted"
                  >{{ actionLabel[step.action] }} ·
                  {{ step.scope || step.target || step.value }}</span
                >
              </li>
            </ol>
            <div class="testing-actions">
              <Button
                size="sm"
                variant="outline"
                :disabled="busy || view.state !== TestRecordingState.Active"
                @click="
                  adding = !adding;
                  selected = 0
                "
                ><TestingActionIcon :name="adding ? 'cancel' : 'add'" />{{
                  adding ? '取消添加断言' : '添加断言'
                }}</Button
              >
              <Button size="sm" variant="ghost" @click="leave">
                <TestingActionIcon name="back" />返回用例库
              </Button>
            </div>
            <template v-if="adding">
              <p class="testing-muted">点选画面中的业务结果，再确认预期。</p>
              <RecordingTargets :targets="view.targets" :selected="selected" @select="select" />
              <form class="grid gap-2" @submit.prevent="addAssertion">
                <label class="testing-field"
                  >断言方式<select v-model="assertion" class="testing-select">
                    <option :value="TestAction.Visible">目标可见</option>
                    <option :value="TestAction.TextEquals">文本相等</option>
                  </select></label
                >
                <label v-if="assertion === TestAction.TextEquals" class="testing-field"
                  >预期文本<Input v-model="expected" required
                /></label>
                <Button type="submit" size="sm" :disabled="busy || !candidate"
                  ><TestingActionIcon name="check" />确认并添加断言</Button
                >
              </form>
            </template>
          </template>
        </article>
      </div>
    </DialogContent>
  </Dialog>
</template>
