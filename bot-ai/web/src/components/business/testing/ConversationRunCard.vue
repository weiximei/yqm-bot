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
  TestOutcome,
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

/** 用当前令牌及已填输入确认运行，受理失败保留参数并供重试。 */
async function confirm(): Promise<void> {
  const token = props.proposal.preview?.token
  if (!token || submitting.value || report.value) return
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

onBeforeUnmount(() => lifetime.abort())
</script>

<template>
  <section
    class="my-2 grid w-full max-w-lg gap-2 self-end justify-self-end rounded-lg border bg-card p-3 text-sm text-card-foreground"
    aria-label="会话测试运行"
  >
    <p v-if="proposal.checking" role="status">正在识别测试请求…</p>
    <template v-else>
      <h3 v-if="proposal.taskName" class="font-medium">{{ proposal.taskName }}</h3>
      <template v-if="report">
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
            {{ proposal.preview.environment.version || '待登记版本' }} · 需求 R{{
              proposal.preview.revision
            }}
            · 桌面视口
          </p>
          <details class="text-muted-foreground">
            <summary class="cursor-pointer">
              {{ runnable }} 条可运行 · {{ proposal.preview.items.length - runnable }} 条待验收
            </summary>
            <ul class="mt-2 grid max-h-52 gap-1 overflow-auto">
              <li v-for="item in proposal.preview.items" :key="item.requirement.id">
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
          <Button
            type="submit"
            size="sm"
            class="justify-self-start"
            :disabled="submitting || !!proposal.issue || !runnable || stale"
          >
            {{ submitting ? '正在提交…' : '确认运行' }}
          </Button>
        </form>
      </template>
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
    </template>
    <p v-if="stale" class="text-muted-foreground">暂时无法读取最新测试状态。</p>
  </section>
</template>
