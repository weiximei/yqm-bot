<script setup lang="ts">
/**
 * Bot 和 Agent 共用的会话测试卡。由原消息和持久化提案驱动，提交参数仅在当前卡片保留。
 * 确认后在本卡展示进度和公开报告，完整证据链接使用同一运行号。
 * @example
 * <ConversationRunCard :kind="TestSource.Agent" :session-id="session.id" :proposal="proposal" />
 */
import { computed, onBeforeUnmount, reactive, shallowRef, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { outcomeLabel } from './outcomes'
import { testing } from '@/services/testing'
import {
  TestProposalState,
  TestOutcome,
  TestViewport,
  type TestConversationRun,
  type TestConversationRunProgress,
  type TestSource
} from '@/services/testing-types'

/** 原会话及提案。父页面按可见性刷新状态。 */
const props = defineProps<{
  /** 当前消息所属的工作台。 */ kind: TestSource
  /** 已保存的会话 ID。 */ sessionId: string
  /** Go 生成的预览或已运行结果。 */ proposal: TestConversationRun
  /** 最近一次会话读取失败时显示状态提示。 */ stale?: boolean
  /** 父级最近成功读取时间，仅失联时显示。 */ updated?: string
}>()

/** 当前卡片的参数草稿，值按文本提交且不写入浏览器存储。 */
const parameters = reactive<Record<string, string>>(Object.create(null))
/** 提交返回后先显示已确认的运行，等轮询提供更新。 */
const accepted = shallowRef<TestConversationRunProgress>()
/** 卡片的提交状态，用于防重及反馈。 */
const submitting = ref(false)
/** 最近一次提交失败的可见说明。 */
const error = ref('')
/** 卡片离开后结束前端等待，已受理的运行由 Go 继续。 */
const lifetime = new AbortController()

/** 原范围中暂时取消勾选的规则；提交范围变更后必须复核新预览。 */
const omitted = ref<string[]>([])
/** 等待下一次轮询替换刚修改的令牌，防止提交旧范围。 */
const replaced = ref('')
watch(
  () => props.proposal.preview?.token,
  () => {
    omitted.value = []
    replaced.value = ''
    for (const key of Object.keys(parameters)) delete parameters[key]
    error.value = ''
  }
)
/** 确认前刷新依赖、缩小范围或放弃，失败保留已有选择。
 * @param reject 用户明确拒绝本轮。
 * @returns 调整已持久化或已提示错误。
 */
async function revise(reject: boolean) {
  const preview = props.proposal.preview
  if (!preview || submitting.value) return
  submitting.value = true
  try {
    const ruleIds =
      omitted.value.length && !reject
        ? preview.items
            .filter((i) => i.included && !omitted.value.includes(i.requirement.id))
            .map((i) => i.requirement.id)
        : undefined
    await testing.reviseProposal(
      props.kind,
      props.sessionId,
      props.proposal.id,
      { token: preview.token, reject, ruleIds },
      lifetime.signal
    )
    if (!lifetime.signal.aborted) replaced.value = preview.token
  } catch (cause) {
    if (!lifetime.signal.aborted)
      error.value = cause instanceof Error ? cause.message : '调整失败，请重试'
  } finally {
    if (!lifetime.signal.aborted) submitting.value = false
  }
}
/** 所有已纳入规则的必填参数，去重后同一变量只填一次。 */
const inputNames = computed(() => [
  ...new Set(
    props.proposal.preview?.items
      .filter((item) => item.included)
      .flatMap((item) => item.parameters) ?? []
  )
])
/** 当前可执行的规则数量，可低于验收规则总数。 */
const runnable = computed(
  () => props.proposal.preview?.items.filter((item) => item.included).length ?? 0
)
/** 轮询状态优先于刚受理的初始回执。 */
const report = computed(() => props.proposal.run ?? accepted.value)

watch(
  () => props.proposal.run,
  (run) => {
    if (run) error.value = ''
  }
)

/** 用当前令牌及已填输入确认运行，受理失败保留参数并供重试。
 * @returns 已收到回执或在卡片提示失败。
 */
async function confirm(): Promise<void> {
  const token = props.proposal.preview?.token
  if (
    !token ||
    replaced.value === token ||
    omitted.value.length ||
    submitting.value ||
    report.value ||
    props.proposal.issue ||
    props.stale
  )
    return
  submitting.value = true
  error.value = ''
  try {
    const run = await testing.confirmConversationRun(
      props.kind,
      props.sessionId,
      props.proposal.id,
      token,
      Object.fromEntries(inputNames.value.map((name) => [name, parameters[name] ?? ''])),
      lifetime.signal
    )
    if (!lifetime.signal.aborted) accepted.value = run
  } catch (cause) {
    if (!lifetime.signal.aborted) {
      error.value = cause instanceof Error ? cause.message : '暂时无法确认测试已受理，请重试。'
    }
  } finally {
    if (!lifetime.signal.aborted) submitting.value = false
  }
}

/** 申请取消后继续轮询，等待服务端完成清理。
 * @returns 请求完成，错误保留在卡片。
 */
async function stopRun() {
  if (!report.value || submitting.value) return
  submitting.value = true
  error.value = ''
  try {
    await testing.cancel(report.value.id, lifetime.signal)
  } catch (cause) {
    if (!lifetime.signal.aborted)
      error.value = cause instanceof Error ? cause.message : '停止请求失败'
  } finally {
    if (!lifetime.signal.aborted) submitting.value = false
  }
}
onBeforeUnmount(() => lifetime.abort())
</script>

<template>
  <section
    class="my-2 grid w-full max-w-lg gap-2 self-end justify-self-end rounded-lg border bg-card p-3 text-sm text-card-foreground"
    aria-label="会话测试运行"
  >
    <p v-if="proposal.checking" role="status">正在识别测试请求…</p>
    <template v-else>
      <p v-if="proposal.projectName" class="text-xs text-muted-foreground">
        {{ proposal.projectName }}
      </p>
      <h3 v-if="proposal.taskName" class="font-medium">{{ proposal.taskName }}</h3>
      <template v-if="report">
        <p v-if="proposal.summary" class="text-xs text-muted-foreground">
          当前验收 · 已覆盖 {{ proposal.summary.covered }} · 可执行 {{ proposal.summary.ready }} ·
          有效通过 {{ proposal.summary.passed }} / {{ proposal.summary.total }} · 上轮未纳入
          {{ proposal.summary.excluded }}
        </p>
        <p v-if="report.waiting">等待人工输入，请打开完整报告在现场填写。</p>
        <p class="break-all text-xs text-muted-foreground">运行号 {{ report.id }}</p>
        <Button
          v-if="report.status === TestOutcome.Running || report.status === TestOutcome.Queued"
          size="sm"
          variant="outline"
          :disabled="submitting"
          @click="stopRun"
          >停止运行</Button
        >
        <p role="status" class="font-medium">
          {{ outcomeLabel[report.status] }} · {{ report.completed }} / {{ report.total }} 步
        </p>
        <p
          v-if="report.status === TestOutcome.Running && report.current"
          class="text-muted-foreground"
        >
          {{ report.current }}
        </p>
        <details v-if="report.steps.length" class="text-muted-foreground">
          <summary class="cursor-pointer">本轮步骤报告</summary>
          <ol class="mt-2 grid max-h-52 gap-1 overflow-auto">
            <li v-for="(step, index) in report.steps" :key="index">
              {{ step.name }} · {{ outcomeLabel[step.status] }}
            </li>
          </ol>
        </details>
        <a
          :href="report.reportPath"
          target="_blank"
          rel="noopener noreferrer"
          class="w-fit text-primary underline underline-offset-2"
          >查看完整报告</a
        >
      </template>
      <template v-else>
        <p v-if="proposal.issue" class="text-muted-foreground">{{ proposal.issue }}</p>
        <form v-if="proposal.preview" class="grid gap-2" @submit.prevent="confirm">
          <p class="text-muted-foreground">
            {{ proposal.preview.environment.name }} ·
            {{ proposal.preview.environment.version || '待登记版本' }} ·
            {{
              (proposal.state && !proposal.selectable
                ? proposal.previous
                  ? '复测'
                  : '独立试跑'
                : '需求') + (proposal.preview.revision ? ' R' + proposal.preview.revision : '')
            }}
            · {{ proposal.viewport === TestViewport.Mobile ? '手机' : '桌面' }}视口
          </p>
          <p v-if="proposal.previous" class="break-all">复测来源 {{ proposal.previous }}</p>
          <details v-if="proposal.effects?.length">
            <summary class="cursor-pointer">操作与数据影响</summary>
            <ul>
              <li v-for="(effect, i) in proposal.effects" :key="i">{{ effect }}</li>
            </ul>
          </details>
          <details class="text-muted-foreground">
            <summary class="cursor-pointer">
              <span v-if="proposal.preview.summary"
                >有效通过 {{ proposal.preview.summary.passed }} /
                {{ proposal.preview.summary.total }} · </span
              >{{ runnable }} 条可运行 · {{ proposal.preview.items.length - runnable }} 条待验收
            </summary>
            <ul class="mt-2 grid max-h-52 gap-1 overflow-auto">
              <li v-for="item in proposal.preview.items" :key="item.requirement.id">
                <input
                  v-if="proposal.selectable && item.included"
                  type="checkbox"
                  :aria-label="'纳入 ' + item.name"
                  :checked="!omitted.includes(item.requirement.id)"
                  @change="
                    omitted = omitted.includes(item.requirement.id)
                      ? omitted.filter((x) => x !== item.requirement.id)
                      : [...omitted, item.requirement.id]
                  "
                />
                {{
                  item.requirement.expected || item.requirement.candidate || item.requirement.source
                }}
                · {{ item.included ? item.name : item.reason }}
              </li>
            </ul>
          </details>
          <label v-for="name in inputNames" :key="name" class="grid gap-1">
            <span>{{ name }}</span>
            <Input v-model="parameters[name]" required maxlength="2000" autocomplete="off" />
          </label>
          <div v-if="proposal.state" class="flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              variant="outline"
              :disabled="
                submitting || !!replaced || (!!omitted.length && omitted.length === runnable)
              "
              @click="revise(false)"
              >{{ omitted.length ? '更新范围' : '刷新预览' }}</Button
            >
            <Button
              type="button"
              size="sm"
              variant="ghost"
              :disabled="submitting || !!replaced"
              @click="revise(true)"
              >放弃本次</Button
            >
          </div>
          <Button
            v-if="proposal.state !== TestProposalState.Expired"
            type="submit"
            size="sm"
            class="justify-self-start"
            :disabled="
              submitting || !!replaced || !!omitted.length || !!proposal.issue || !runnable || stale
            "
          >
            {{ submitting ? '正在提交…' : '确认运行' }}
          </Button>
        </form>
      </template>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
    </template>
    <p v-if="stale" class="text-muted-foreground">
      暂时无法读取最新测试状态。{{ updated ? `上次更新 ${updated}` : '' }}
    </p>
  </section>
</template>
