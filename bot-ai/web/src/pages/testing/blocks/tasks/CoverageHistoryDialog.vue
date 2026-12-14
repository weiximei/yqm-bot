<script setup lang="ts">
/** 任务页私有生成记录。异步读取冻结提案，对照人员当前保存的用例。 */
import { ref, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { testing } from '@/services/testing'
import {
  TestCoverageAttemptState,
  type TestAsset,
  type TestCoverageAttempt,
  type TestCoverageDetail
} from '@/services/testing-types'
import { testDate } from '../../presentation'

/** 当前正在查阅的后台尝试和本项目用例。 */
const props = defineProps<{
  /** 开发任务稳定身份。 */ taskId: string
  /** 已选生成记录，未打开时为空。 */ attempt?: TestCoverageAttempt
  /** 人工已保存的原用例，可能已有后续修订。 */ current?: TestAsset
}>()
/** 关闭后由任务页清空选择。 */
const emit = defineEmits<{ /** 结束查看。 */ close: [] }>()
/** 后端不可变的建议和当时输入。 */
const detail = shallowRef<TestCoverageDetail>()
/** 读取期间的可见反馈。 */
const error = ref('')
/** 后台尝试状态文案。 */
const labels: Record<TestCoverageAttemptState, string> = {
  [TestCoverageAttemptState.Ready]: '核对完成',
  [TestCoverageAttemptState.Stale]: '旧版本建议',
  [TestCoverageAttemptState.Failed]: '生成失败'
}

watch(
  () => [props.taskId, props.attempt?.id] as const,
  async ([taskId, attempt], _prior, cleanup) => {
    detail.value = undefined
    error.value = ''
    if (!attempt) return
    const request = new AbortController()
    cleanup(() => request.abort())
    try {
      const value = await testing.coverageDetail(taskId, attempt, request.signal)
      if (!request.signal.aborted) detail.value = value
    } catch (reason) {
      if (!request.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '读取生成记录失败。'
    }
  }
)
</script>

<template>
  <Dialog :open="!!attempt" @update:open="!$event && emit('close')">
    <DialogContent class="max-h-[88dvh] max-w-[760px] overflow-y-auto">
      <DialogTitle>用例生成记录</DialogTitle>
      <DialogDescription v-if="attempt"
        >需求 R{{ attempt.ruleRevision }} · {{ labels[attempt.state] }} ·
        {{ testDate(attempt.finished) }}</DialogDescription
      >
      <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
      <p v-else-if="!detail" role="status" class="testing-muted">正在读取历史快照…</p>
      <template v-else>
        <p class="text-sm">当时的规则 · {{ detail.expected }}</p>
        <div class="grid gap-3 sm:grid-cols-2">
          <article class="rounded-md bg-warning-bg p-3">
            <h3 class="text-sm text-warning">{{ current ? '当前人工稿' : '生成时的用例' }}</h3>
            <p class="mt-2 break-words text-sm">
              {{ current?.draft.goal || detail.prior?.goal || '没有原用例' }}
            </p>
            <ol class="mt-2 list-inside list-decimal text-xs">
              <li
                v-for="(step, index) in current?.draft.steps ?? detail.prior?.steps ?? []"
                :key="index"
              >
                {{ step.name
                }}<span v-if="step.target || step.value"> · {{ step.target || step.value }}</span>
              </li>
            </ol>
            <p v-if="detail.priorRevision" class="testing-muted mt-2">
              生成时读取修订 {{ detail.priorRevision }}
            </p>
          </article>
          <article class="rounded-md bg-success-bg p-3">
            <h3 class="text-sm text-success">当时的生成建议</h3>
            <p class="mt-2 break-words text-sm">
              {{ detail.proposal?.goal || '此轮没有生成新建议稿' }}
            </p>
            <ol class="mt-2 list-inside list-decimal text-xs">
              <li v-for="(step, index) in detail.proposal?.steps ?? []" :key="index">
                {{ step.name
                }}<span v-if="step.target || step.value"> · {{ step.target || step.value }}</span>
              </li>
            </ol>
          </article>
        </div>
      </template>
      <footer class="testing-dialog-actions">
        <Button size="sm" variant="outline" @click="emit('close')">返回任务</Button>
      </footer>
    </DialogContent>
  </Dialog>
</template>
