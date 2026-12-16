<script setup lang="ts">
/** 私有任务验收视图。展示需求版本、覆盖概况和归属此任务的真实报告。 */
import { computed, ref, useTemplateRef } from 'vue'
import { ArrowLeft, Sparkles } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import {
  TestCoverage,
  type TestAsset,
  type TestCoverageAttempt,
  type TestCoverageCandidate,
  TestDevelopmentTask,
  TestProject,
  TestRequirement,
  TestRun,
  TestTaskAcceptance
} from '@/services/testing-types'
import { testing } from '@/services/testing'

import TestingMaterials from './TestingMaterials.vue'
import { coverageLabel, testDate } from '../../presentation'
import RunState from '../runs/RunState.vue'
import TaskAcceptancePanel from './TaskAcceptancePanel.vue'
import RequirementCaseDiff from './RequirementCaseDiff.vue'
import RuleVerificationDialog from './RuleVerificationDialog.vue'
import CoverageHistoryDialog from './CoverageHistoryDialog.vue'
/** 任务、候选用例和本任务报告。 */
const props = defineProps<{
  /** 已登记开发任务。 */ task?: TestDevelopmentTask
  /** 当前项目。 */ project?: TestProject
  /** 当前项目资产。 */ assets: TestAsset[]
  /** 本任务执行报告。 */ runs: TestRun[]
  /** 操作请求未结算。 */ busy: boolean
}>()
/** 将用户选中的验收操作交给页面。 */
const emit = defineEmits<{
  /** 将验收通过的流程送到套件编辑器。 */ regression: [id: string]
  /** 返回项目。 */ back: []
  /** 确认该规则。 */ confirm: [id: string, expected: string]
  /** 针对该规则打开起草。 */ draft: [goal: string]
  /** 在关联环境中按当前规则开始浏览器录制。 */ record: [ruleId: string]
  /** 按已核对的范围发起验收，可选择部分规则。 */ run: [
    preview: TestTaskAcceptance,
    ruleIds?: string[]
  ]
  /** 打开已生成建议或关联用例。 */ asset: [id: string]
  /** 重跑单条未成功的用例核对。 */ retry: [id: string]
  /** 更新已登记资料。 */ refresh: []
  /** 打开历史报告。 */ report: [id: string]
}>()
/** 当前正在确认的规则 ID。 */
const selected = ref('')
/** 规则确认草稿。 */
const expected = ref('')
/** 任务指定的候选测试环境。 */
const environment = computed(() =>
  props.project?.environments.find((item) => item.id === props.task?.environmentId)
)
/** 当前用户正在比较差异的规则，关闭浮层后清空。 */
const comparing = ref<TestRequirement>()
/** 人员正在确认验收依据的规则。 */
const verifying = ref<TestRequirement>()
/** 从建议进入核对时固定推荐发布版本。 */
const suggestedVersion = ref<number>()
/** 当前用户查阅的生成记录。 */
const generation = ref<{ attempt: TestCoverageAttempt; rule: TestRequirement }>()
/** 同一规则人工保存的最新编辑版。 */
const currentGenerationAsset = computed(() =>
  props.assets.find(
    ({ id }) =>
      id ===
      (generation.value?.rule.assetId ||
        generation.value?.rule.priorAssetId ||
        generation.value?.attempt.priorAssetId)
  )
)
/** 可聚焦的验收区，方便从任务页顶部跳转。 */
const acceptanceScope = useTemplateRef('acceptanceScope')
/** 正在查看修订前的可用资产。 */
const prior = computed(() => props.assets.find(({ id }) => id === comparing.value?.priorAssetId))
/** 正在查看修订建议。 */
const proposal = computed(() => props.assets.find(({ id }) => id === comparing.value?.assetId))
/** 最新报告与当前规则的差异。 */
const stale = computed(
  () => !!props.task && !!props.runs[0] && props.runs[0].taskRevision < props.task.revision
)

/** 打开原规则的确认输入，不覆盖来源原话。
 * @param value 已收集的规则。
 */
function edit(value: TestRequirement): void {
  selected.value = value.id
  expected.value = value.expected || value.candidate || ''
}

/** 从页首滚动到任务验收并移动键盘焦点。 */
function showAcceptance(): void {
  acceptanceScope.value?.focus({ preventScroll: true })
  acceptanceScope.value?.scrollIntoView({ block: 'start' })
}

/** 打开断言核对并可从模型候选预填用例版本。
 * @param rule 当前规则。
 * @param candidate 人员选中的候选。
 */
function selectVerification(rule: TestRequirement, candidate?: TestCoverageCandidate): void {
  suggestedVersion.value = candidate?.version
  verifying.value = candidate
    ? { ...rule, assetId: candidate.assetId, verification: undefined }
    : rule
}
</script>
<template>
  <section class="testing-section">
    <Button size="sm" variant="outline" class="justify-self-start" @click="emit('back')"
      ><ArrowLeft />返回开发任务</Button
    >
    <header class="testing-heading">
      <div>
        <h2>{{ task?.name ?? '开发任务' }}</h2>
        <p>{{ project?.name }} · {{ environment?.name ?? '未配置环境' }}</p>
      </div>
      <div v-if="task" class="testing-actions">
        <span class="rounded bg-secondary px-2 py-1">需求版本 R{{ task.revision }}</span>
        <Button size="sm" variant="outline" @click="showAcceptance">查看验收范围</Button>
      </div>
    </header>
    <p v-if="!task" class="testing-empty">没有找到开发任务。</p>
    <template v-else>
      <TestingMaterials
        :task-id="task.id"
        :workspace-id="project?.workspaceId"
        :materials="task.materials ?? []"
        @refresh="emit('refresh')"
      />
      <article class="testing-panel" aria-label="需求来源与用例收集">
        <div class="testing-panel-heading"><h3>需求来源与用例收集</h3></div>
        <p v-if="!task.requirements.length" class="testing-empty">
          尚未收集规则。回到已关联的 Bot 或 Agent 会话确认需求。
        </p>
        <section
          v-for="item in task.requirements"
          :key="item.kind + item.sessionId + item.id"
          class="border-b py-3 last:border-0"
        >
          <div class="testing-actions justify-between">
            <span class="text-sm">{{ item.expected || item.candidate || '待确认' }}</span>
            <div v-if="!item.superseded" class="testing-actions">
              <Button size="xs" variant="outline" @click="edit(item)">核对规则</Button
              ><Button
                v-if="item.expected"
                size="xs"
                variant="outline"
                @click="selectVerification(item)"
                >核对验收断言</Button
              ><Button
                v-if="item.expected"
                size="xs"
                variant="outline"
                @click="emit('draft', item.expected)"
                ><Sparkles />起草用例</Button
              >
              <Button
                v-if="item.expected && project"
                size="xs"
                variant="outline"
                @click="emit('record', item.id)"
                >录制此规则</Button
              >
            </div>
          </div>
          <ul v-if="!item.superseded && item.candidates?.length" class="mt-2 grid gap-1 text-xs">
            <li
              v-for="candidate in item.candidates"
              :key="candidate.assetId"
              class="testing-actions"
            >
              <span
                >{{ assets.find(({ id }) => id === candidate.assetId)?.draft.name }} · V{{
                  candidate.version
                }}
                · {{ candidate.reason }}</span
              >
              <Button size="xs" variant="ghost" @click="selectVerification(item, candidate)"
                >核对候选</Button
              >
            </li>
          </ul>
          <div class="testing-actions mt-2">
            <span class="rounded bg-secondary px-2 py-1">{{
              item.superseded
                ? '已替换'
                : item.priorAssetId && item.coverage === TestCoverage.Draft
                  ? '修改草稿'
                  : coverageLabel[item.coverage]
            }}</span>
            <Button
              v-if="item.assetId"
              size="xs"
              variant="ghost"
              @click="emit('asset', item.assetId)"
              >查看关联用例</Button
            >
            <Button
              v-if="item.priorAssetId && item.assetId"
              size="xs"
              variant="ghost"
              @click="comparing = item"
              >查看差异</Button
            >
            <Button
              v-if="item.coverage === TestCoverage.Failed"
              size="xs"
              variant="outline"
              :disabled="busy"
              @click="emit('retry', item.id)"
              >重试生成</Button
            >
          </div>
          <details class="testing-muted mt-2">
            <summary>
              查看来源 · {{ item.materialName || item.kind
              }}{{ item.materialLine ? ' · 第 ' + item.materialLine + ' 行' : '' }}
            </summary>
            <a
              v-if="item.materialId"
              class="underline"
              :href="testing.materialURL(task.id, item.materialId)"
              target="_blank"
              rel="noopener"
              >查看原件</a
            >
            <p class="mt-1 whitespace-pre-wrap">{{ item.source }}</p>
            <p v-if="item.reference" class="mt-1 whitespace-pre-wrap">
              前文依据 · {{ item.reference }}
            </p>
            <a
              v-if="item.conflictMaterialId"
              class="underline text-warning"
              :href="testing.materialURL(task.id, item.conflictMaterialId)"
              target="_blank"
              rel="noopener"
              >冲突资料 · {{ item.conflictMaterialName }}</a
            >
          </details>
          <details v-if="item.attempts?.length" class="testing-muted mt-2">
            <summary>查看生成历史</summary>
            <Button
              v-for="attempt in item.attempts"
              :key="attempt.id"
              size="xs"
              variant="ghost"
              @click="generation = { attempt, rule: item }"
              >生成记录 R{{ attempt.ruleRevision }} · {{ testDate(attempt.finished) }}</Button
            >
          </details>
          <details v-if="item.history?.length" class="testing-muted mt-2">
            <summary>查看规则历史</summary>
            <div
              v-for="revision in item.history"
              :key="revision.revision"
              class="testing-actions mt-1"
            >
              <span>R{{ revision.revision }} · {{ revision.expected }}</span>
              <Button
                v-if="revision.assetId"
                size="xs"
                variant="ghost"
                @click="emit('asset', revision.assetId)"
                >查看当时的用例</Button
              >
            </div>
          </details>
          <form
            v-if="selected === item.id && !item.superseded"
            class="mt-2 grid gap-2"
            @submit.prevent="emit('confirm', item.id, expected)"
          >
            <label class="testing-field"
              >经用户确认的验收预期<Textarea v-model="expected" required /></label
            ><Button
              type="submit"
              size="sm"
              class="justify-self-start"
              :disabled="busy || !expected.trim()"
              >确认规则</Button
            >
          </form>
        </section>
      </article>
      <p v-if="stale" class="rounded-md bg-warning-bg p-3 text-warning">
        需求已更新，旧报告保持原版本，待按新版本复测。
      </p>
      <div ref="acceptanceScope" tabindex="-1" class="scroll-mt-3">
        <TaskAcceptancePanel
          :task="task"
          :busy="busy"
          :runs="runs"
          @run="(preview, ruleIds) => emit('run', preview, ruleIds)"
          @asset="emit('asset', $event)"
          @diff="comparing = $event"
          @report="emit('report', $event)"
          @regression="emit('regression', $event)"
        />
      </div>
      <article class="testing-panel">
        <div class="testing-panel-heading"><h3>验收报告</h3></div>
        <p v-if="!runs.length" class="testing-empty">暂无该任务的验收报告。</p>
        <div v-for="run in runs" :key="run.id" class="testing-panel-row">
          <div>
            {{ run.name }}
            <p class="testing-muted">R{{ run.taskRevision }} · {{ testDate(run.created) }}</p>
          </div>
          <div class="testing-actions">
            <RunState :status="run.status" /><Button
              size="xs"
              variant="outline"
              @click="emit('report', run.id)"
              >查看报告</Button
            >
          </div>
        </div>
      </article>
      <RequirementCaseDiff
        :open="!!comparing"
        :requirement="comparing"
        :prior="prior"
        :proposal="proposal"
        @close="comparing = undefined"
        @edit="emit('asset', $event)"
      />
      <RuleVerificationDialog
        :task-id="task.id"
        :rule="verifying"
        :assets="assets"
        :suggested-version="suggestedVersion"
        @close="verifying = undefined"
        @saved="
          verifying = undefined;
          emit('refresh')
        "
      />
      <CoverageHistoryDialog
        :task-id="task.id"
        :attempt="generation?.attempt"
        :current="currentGenerationAsset"
        @close="generation = undefined"
      />
    </template>
  </section>
</template>
