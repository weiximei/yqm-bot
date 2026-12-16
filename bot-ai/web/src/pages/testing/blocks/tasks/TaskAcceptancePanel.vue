<script setup lang="ts">
/** 任务页私有验收区。读取范围预览，发出确认时采用的快照与资产操作，无公开方法。 */
import { computed, shallowRef, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { testing } from '@/services/testing'
import { TestOutcome } from '@/services/testing-types'
import type {
  TestAcceptanceItem,
  TestDevelopmentTask,
  TestRun,
  TestTaskAcceptance
} from '@/services/testing-types'

/** 页面索引中的任务与写入状态。 */
const props = defineProps<{
  /** 当前开发任务，索引刷新后更新。 */ task: TestDevelopmentTask
  /** 上层命令正在提交。 */ busy: boolean
  /** 从新到旧的验收报告。 */ runs: TestRun[]
}>()
/** 运行与编辑继续交给页面。 */
const emit = defineEmits<{
  /** 打开本轮设置，规则子集为空时使用全部范围。 */ run: [
    preview: TestTaskAcceptance,
    ruleIds?: string[]
  ]
  /** 查看最近有效报告。 */ report: [id: string]
  /** 将已验收编排带入套件编辑器。 */ regression: [id: string]
  /** 打开已关联用例。 */ asset: [id: string]
  /** 查看规则更正前后用例。 */ diff: [rule: TestAcceptanceItem['requirement']]
}>()
/** 最近一次有效预览，切换任务时清空。 */
const preview = shallowRef<TestTaskAcceptance>()
/** 首次读取或正在重新核对时为真。 */
const loading = ref(false)
/** 读取失败或后端拒绝时显示的原因。 */
const error = ref('')
/** 主动重试触发读取。 */
const refresh = ref(0)
/** 用例结构可执行的现行规则。 */
const ready = computed(() => preview.value?.items.filter(({ included }) => included) ?? [])
/** 需要补齐预期、用例或环境的规则。 */
const pending = computed(() => preview.value?.items.filter(({ included }) => !included) ?? [])
/** 当前部署下最新结算的同一断言不存在或未通过的规则。 */
const retest = computed(() =>
  ready.value.filter(({ requirement, outcome }) => {
    if (preview.value?.summary) return outcome !== TestOutcome.Passed
    const current = requirement.verification
    if (!current) return true
    for (const run of props.runs) {
      if (run.deployment?.version !== preview.value?.environment.version || !run.finished) continue
      const entry = run.acceptance?.find((item) => item.requirement.id === requirement.id)
      const frozen = entry?.requirement.verification
      if (!frozen || !entry?.included || !entry.evidence?.length) continue
      if (
        current.ruleRevision !== frozen.ruleRevision ||
        current.assetId !== frozen.assetId ||
        current.version !== frozen.version ||
        current.revision !== frozen.revision ||
        current.steps.join(',') !== frozen.steps.join(',')
      )
        continue
      return !entry.evidence.every(({ batch, index }) =>
        run.results.some(
          (result) =>
            result.batch === batch && result.index === index && result.status === TestOutcome.Passed
        )
      )
    }
    return true
  })
)

watch(
  () => [props.task, refresh.value] as const,
  async ([task], previous, cleanup) => {
    if (previous?.[0].id !== task.id) preview.value = undefined
    loading.value = true
    error.value = ''
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      const value = await testing.taskAcceptance(task.id, controller.signal)
      if (!controller.signal.aborted) preview.value = value
    } catch (reason) {
      if (!controller.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '无法读取验收范围。'
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true }
)

/** 说明当前覆盖来自正式版本或哪一类草稿。
 * @param item 当前用例预览条目。
 * @returns 与运行快照一致的公开标签。
 */
function caseLabel(item: TestAcceptanceItem): string {
  if (item.requirement.verification?.memberId) return '已核对编排'
  if (item.version) return '复用版本'
  return item.requirement.priorAssetId ? '修改草稿' : '新增草稿'
}
</script>

<template>
  <section aria-label="任务验收" class="grid min-w-0 gap-3">
    <div class="testing-panel-heading">
      <h3>任务验收</h3>
      <div class="testing-actions">
        <Button
          v-if="preview && runs.length && retest.length"
          size="sm"
          variant="outline"
          :disabled="busy || loading || !!error || !preview.environment.version"
          @click="
            emit(
              'run',
              preview,
              retest.map(({ requirement }) => requirement.id)
            )
          "
          >只补测待验收规则</Button
        >
        <Button
          v-if="preview"
          size="sm"
          :disabled="busy || loading || !!error || !ready.length || !preview.environment.version"
          @click="emit('run', preview)"
          ><TestingActionIcon name="play" />开始验收</Button
        >
      </div>
    </div>
    <p v-if="preview?.summary" class="testing-muted">
      共 {{ preview.summary.total }} 条 · 已覆盖 {{ preview.summary.covered }} · 可执行
      {{ preview.summary.ready }} · 有效通过 {{ preview.summary.passed }} · 上轮未纳入
      {{ preview.summary.excluded }}
    </p>
    <p v-if="error" role="alert" class="flex flex-wrap items-center gap-2 text-danger">
      {{ error }}<Button size="xs" variant="outline" @click="refresh++">重新读取</Button>
    </p>
    <p v-if="!preview && loading" class="testing-muted" role="status">正在核对验收范围…</p>
    <div
      v-if="preview"
      class="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1.8fr)_minmax(0,1fr)]"
    >
      <div class="grid min-w-0 gap-3">
        <div
          class="rounded-md p-3 text-sm"
          :class="preview.environment.version ? 'bg-success-bg' : 'bg-warning-bg'"
        >
          <p :class="preview.environment.version ? 'text-success' : 'text-warning'">
            {{ preview.environment.version ? '已登记被测版本，运行前核对' : '等待登记被测版本' }}
          </p>
          <p class="mt-1 break-words text-xs">
            {{ preview.environment.name
            }}{{ preview.environment.version ? ' · ' + preview.environment.version : '' }}
          </p>
        </div>
        <article class="testing-panel">
          <h4 class="text-sm font-medium">本次验收范围</h4>
          <p v-if="!ready.length" class="testing-empty">当前没有可运行的用例。</p>
          <ul v-else class="mt-3 grid gap-2">
            <li
              v-for="item in ready"
              :key="item.requirement.id"
              class="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-md border bg-background p-3"
            >
              <div class="grid min-w-0 gap-1.5 break-words">
                <div class="flex flex-wrap items-center gap-2 text-sm">
                  <span
                    class="rounded px-2 py-0.5 text-xs"
                    :class="item.version ? 'bg-success-bg text-success' : 'bg-accent text-primary'"
                  >
                    {{ caseLabel(item) }}
                  </span>
                  {{ item.name }}
                </div>
                <p class="testing-muted">{{ item.requirement.expected }}</p>
                <p class="testing-muted">
                  {{
                    item.requirement.verification?.memberId
                      ? '编排修订 ' +
                        item.revision +
                        ' · ' +
                        item.requirement.verification.memberId +
                        ' / ' +
                        (item.requirement.verification.assertions?.join('、') ||
                          item.requirement.verification.steps.map((n) => n + 1).join('、'))
                      : item.version
                        ? 'V' + item.version
                        : '草稿修订 ' + item.revision
                  }}
                  <span v-if="item.parameters.length">
                    · 需填写 {{ item.parameters.join('、') }}</span
                  >
                </p>
              </div>
              <div class="testing-actions">
                <Button
                  v-if="item.lastRun"
                  size="xs"
                  variant="outline"
                  @click="emit('report', item.lastRun)"
                  >{{
                    item.outcome === TestOutcome.Passed
                      ? '已通过'
                      : item.outcome === TestOutcome.Failed
                        ? '失败'
                        : '受阻'
                  }}
                  · 查看证据</Button
                >
                <Button
                  v-if="
                    item.requirement.verification?.memberId && item.outcome === TestOutcome.Passed
                  "
                  size="xs"
                  variant="outline"
                  @click="emit('regression', item.requirement.assetId)"
                  >加入回归套件</Button
                >
              </div>
              <Button
                v-if="!item.version && item.requirement.priorAssetId"
                size="xs"
                variant="ghost"
                @click="emit('diff', item.requirement)"
                >查看差异</Button
              >
              <Button
                v-else
                size="xs"
                variant="ghost"
                @click="emit('asset', item.requirement.assetId)"
                ><TestingActionIcon name="document" />查看用例</Button
              >
            </li>
          </ul>
        </article>
        <article v-if="pending.length" class="rounded-md bg-warning-bg p-4">
          <h4 class="text-sm font-medium text-warning">待覆盖规则</h4>
          <ul class="mt-2 grid gap-2 text-xs">
            <li v-for="item in pending" :key="item.requirement.id" class="break-words">
              {{
                item.requirement.expected || item.requirement.candidate || item.requirement.source
              }}
              <span class="block text-muted-foreground">{{ item.reason }}</span>
            </li>
          </ul>
        </article>
      </div>
      <article class="testing-panel">
        <h4 class="text-sm font-medium">运行快照</h4>
        <dl class="mt-3 grid grid-cols-[5em_minmax(0,1fr)] gap-x-2 gap-y-3 text-xs">
          <dt class="testing-muted">目标环境</dt>
          <dd class="break-words">{{ preview.environment.name }}</dd>
          <dt class="testing-muted">需求版本</dt>
          <dd>R{{ preview.revision }}</dd>
          <dt class="testing-muted">被测版本</dt>
          <dd class="break-words">{{ preview.environment.version || '待登记' }}</dd>
          <dt class="testing-muted">用例依据</dt>
          <dd>已保存版本或本次草稿快照</dd>
        </dl>
      </article>
    </div>
  </section>
</template>
