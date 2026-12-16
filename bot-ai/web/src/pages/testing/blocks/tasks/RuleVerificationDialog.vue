<script setup lang="ts">
/** 任务页私有断言核对浮层。编辑同项目用例的固定版本与断言，成功后刷新任务。 */
import { computed, onScopeDispose, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { testing } from '@/services/testing'
import {
  AssetKind,
  TestAction,
  TestPhase,
  type TestAsset,
  type FlowAssertion,
  type TestRequirement
} from '@/services/testing-types'
import { actionLabel, lastVersion } from '../../presentation'

/** 当前任务、规则和可选择的用例快照。 */
const props = defineProps<{
  /** 开发任务身份。 */ taskId: string
  /** 正在核对的规则，未打开时为空。 */ rule?: TestRequirement
  /** 当前项目的用例索引。 */ assets: TestAsset[]
  /** 从候选建议选定的用例版本。 */ suggestedVersion?: number
}>()
/** 页面维护浮层开关及刷新。 */
const emit = defineEmits<{
  /** 取消编辑并关闭。 */ close: []
  /** 已持久化规则断言。 */ saved: []
}>()
/** 当前编辑的已登记用例。 */
const assetId = ref('')
/** 所选正式版本或草稿零版本。 */
const version = ref(0)
/** 当前勾选断言的执行坐标。 */
const steps = ref<number[]>([])
/** 正在提交选中的绑定。 */
const busy = ref(false)
/** 校验失败或版本冲突反馈。 */
const error = ref('')
/** 任务卸载时取消等待。 */
const lifetime = new AbortController()
onScopeDispose(() => lifetime.abort())
/** 可人工选择的同项目用例。 */
const cases = computed(() =>
  props.assets.filter(({ kind }) => kind === AssetKind.Case || kind === AssetKind.Flow)
)
/** 当前资产及其可编辑、已发布内容。 */
const asset = computed(() => cases.value.find(({ id }) => id === assetId.value))
/** 服务已展开并核对过的编排候选。 */
const options = ref<FlowAssertion[]>([])
/** 一次核对同一个成员的多条断言。 */
const member = ref('')
/** 当前成员可用的断言集合。 */
const available = computed(() => options.value.filter((row) => row.memberId === member.value))
watch([assetId, () => props.rule], async (_value, _old, cleanup) => {
  options.value = []
  member.value = ''
  const current = asset.value
  if (!props.rule || current?.kind !== AssetKind.Flow) return
  version.value = 0
  steps.value = []
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    const rows = await testing.flowAssertions(current, controller.signal)
    if (controller.signal.aborted) return
    options.value = rows
    member.value = rows[0]?.memberId ?? ''
    const saved = props.rule?.verification
    if (saved?.memberId && saved.digest === rows[0]?.digest) {
      member.value = saved.memberId
      steps.value = [...saved.steps]
    }
  } catch (reason) {
    if (!controller.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '无法核对编排'
  }
})
/** 与 Go 执行顺序一致的候选断言坐标。 */
const assertions = computed(() => {
  const definition = version.value
    ? asset.value?.versions.find(({ number }) => number === version.value)?.definition
    : asset.value?.draft
  const order = [TestPhase.Prepare, TestPhase.Verify, TestPhase.Cleanup]
  return [...(definition?.steps ?? [])]
    .sort((left, right) => order.indexOf(left.phase) - order.indexOf(right.phase))
    .map((step, index) => ({ step, index }))
    .filter(
      ({ step }) =>
        step.phase === TestPhase.Verify &&
        (step.action === TestAction.Visible ||
          step.action === TestAction.Actionable ||
          step.action === TestAction.HTTPStatus ||
          step.action === TestAction.URLEquals ||
          [
            TestAction.Hidden,
            TestAction.ValueEquals,
            TestAction.AttributeEquals,
            TestAction.CountEquals,
            TestAction.Checked,
            TestAction.Unchecked,
            TestAction.Disabled,
            TestAction.HTTPRequest
          ].includes(step.action) ||
          (step.action === TestAction.TextEquals && !!step.value) ||
          (step.action === TestAction.Download &&
            (!!step.value || !!step.expectedSHA256 || step.expectedDownloadText !== undefined)))
    )
})

watch(
  () => props.rule,
  (rule) => {
    const saved = rule?.verification
    assetId.value = saved?.assetId || rule?.assetId || cases.value[0]?.id || ''
    version.value =
      props.suggestedVersion ?? saved?.version ?? (asset.value ? lastVersion(asset.value) : 0)
    steps.value =
      saved && (saved.version || saved.revision === asset.value?.revision) ? [...saved.steps] : []
    error.value = ''
  }
)

/** 更换用例时采用它最近的保存版本并清除原断言。 */
function chooseAsset(): void {
  version.value = asset.value ? lastVersion(asset.value) : 0
  steps.value = []
}

/** 更新单条断言选择。
 * @param index 有效断言坐标。
 * @param checked 是否选中。
 */
function choose(index: number, checked: boolean): void {
  steps.value = checked
    ? [...new Set([...steps.value, index])]
    : steps.value.filter((item) => item !== index)
}

/** 提交人已核对的业务断言，由 Go 再次验证快照。 */
async function submit(): Promise<void> {
  const rule = props.rule
  const selected = asset.value
  if (!rule || !selected || busy.value || !steps.value.length) return
  busy.value = true
  error.value = ''
  try {
    await testing.bindVerification(
      props.taskId,
      rule.id,
      {
        assetId: selected.id,
        memberId: member.value || undefined,
        digest: available.value[0]?.digest,
        version: version.value,
        revision: version.value ? 0 : selected.revision,
        ruleRevision: rule.coverageRevision,
        steps: steps.value
      },
      lifetime.signal
    )
    if (!lifetime.signal.aborted) emit('saved')
  } catch (reason) {
    if (!lifetime.signal.aborted)
      error.value = reason instanceof Error ? reason.message : '保存断言失败。'
  } finally {
    if (!lifetime.signal.aborted) busy.value = false
  }
}
</script>

<template>
  <Dialog :open="!!rule" @update:open="!$event && !busy && emit('close')">
    <DialogContent class="max-h-[88dvh] max-w-[550px] overflow-y-auto">
      <DialogTitle>核对验收断言</DialogTitle>
      <DialogDescription>{{ rule?.expected }}</DialogDescription>
      <form class="testing-dialog-body" @submit.prevent="submit">
        <label class="testing-field"
          >用例<select v-model="assetId" class="testing-select" @change="chooseAsset">
            <option value="" disabled>选择覆盖本规则的用例</option>
            <option v-for="item in cases" :key="item.id" :value="item.id">
              {{ item.kind === AssetKind.Flow ? '编排 · ' : '' }}{{ item.draft.name }}
            </option>
          </select></label
        >
        <template v-if="asset?.kind === AssetKind.Flow">
          <label class="testing-field"
            >验证环节<select v-model="member" class="testing-select" @change="steps = []">
              <option
                v-for="row in options.filter(
                  (v, i) => options.findIndex((o) => o.memberId === v.memberId) === i
                )"
                :key="row.memberId"
                :value="row.memberId"
              >
                {{ row.memberId }} · {{ row.memberName }}
              </option>
            </select></label
          >
          <p v-if="!options.length" class="testing-muted">尚无可核对的流程断言</p>
          <label v-for="row in available" :key="row.index" class="flex gap-2"
            ><Checkbox
              :model-value="steps.includes(row.index)"
              @update:model-value="choose(row.index, $event === true)"
            />{{ row.assertionId || row.index + 1 }} · {{ row.name }}</label
          >
        </template>
        <label v-else-if="asset" class="testing-field"
          >用例版本<select v-model="version" class="testing-select" @change="steps = []">
            <option :value="0">当前草稿 · 修订 {{ asset.revision }}</option>
            <option v-for="item in asset.versions" :key="item.number" :value="item.number">
              V{{ item.number }}
            </option>
          </select></label
        >
        <fieldset v-if="asset?.kind !== AssetKind.Flow" class="grid gap-2 rounded-md border p-3">
          <legend class="px-1 text-sm">验证步骤</legend>
          <p v-if="!assertions.length" class="testing-muted">
            此版本没有可用于验收的断言，请在用例编辑器添加。
          </p>
          <label
            v-for="item in assertions"
            :key="item.index"
            class="flex items-start gap-2 rounded-md bg-secondary p-2 text-sm"
          >
            <Checkbox
              :model-value="steps.includes(item.index)"
              @update:model-value="choose(item.index, $event === true)"
            />
            <span
              >{{ item.index + 1 }} · {{ item.step.name
              }}<small class="testing-muted block break-words"
                >{{ actionLabel[item.step.action] }} · {{ item.step.target || item.step.value
                }}<template v-if="item.step.action === TestAction.TextEquals">
                  · {{ item.step.value }}</template
                ><template v-if="item.step.action === TestAction.HTTPStatus">
                  · {{ item.step.expectedStatus || 200 }}</template
                ></small
              ></span
            >
          </label>
        </fieldset>
        <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
        <footer class="testing-dialog-actions">
          <Button size="sm" variant="outline" :disabled="busy" @click="emit('close')">取消</Button>
          <Button size="sm" type="submit" :disabled="busy || !steps.length">保存断言</Button>
        </footer>
      </form>
    </DialogContent>
  </Dialog>
</template>
