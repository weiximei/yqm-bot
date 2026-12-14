<script setup lang="ts">
/** AI 补填面板私有表单。已确认步骤仅展示，只有服务标出的当前缺项可以提交。 */
import { computed } from 'vue'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { TestCaseDraftField, type TestAsset, type TestCaseDraftGap } from '@/services/testing-types'
import { actionLabel } from '../../presentation'
import { caseDraftFieldLabel, caseDraftGapKey } from './case-draft-fields'

const props = defineProps<{
  /** 本次选中的用例及 Go 标出的待补项。 */ asset: TestAsset
}>()
/** 当前表单按步骤和字段记录用户填写的文本。 */
const answers = defineModel<Record<string, string>>({ required: true })
/** 依据实际修订和有序步骤生成补填分组，空用例单独填写业务场景。 */
const steps = computed(() =>
  props.asset.draft.steps.map((step, index) => ({
    step,
    number: index + 1,
    gaps: props.asset.draftGaps?.filter(({ step }) => step === index + 1) ?? []
  }))
)
/** 第一个尚未确认的步骤默认展开。 */
const firstMissing = computed(() => steps.value.find(({ gaps }) => gaps.length)?.number)

/** 更新受控表单中的一个字段。
 * @param gap 当前缺项。
 * @param value 用户输入。
 */
function update(gap: TestCaseDraftGap, value: string | number): void {
  answers.value = { ...answers.value, [caseDraftGapKey(gap)]: String(value) }
}
</script>

<template>
  <div class="grid gap-2 text-xs" aria-label="用例待补信息">
    <ol v-if="steps.length" class="grid gap-2">
      <li v-for="{ step, number, gaps } in steps" :key="number">
        <p v-if="!gaps.length" class="flex flex-wrap justify-between gap-2 rounded-md border p-2">
          <span>{{ '步骤 ' + number + ' · ' + step.name }}</span>
          <span class="text-success">已确认</span>
        </p>
        <details
          v-else
          :open="number === firstMissing"
          class="rounded-md border border-warning/60 bg-warning-bg p-2"
        >
          <summary class="cursor-pointer font-medium text-warning">
            步骤 {{ number }} · {{ step.name || actionLabel[step.action] }}
          </summary>
          <div class="mt-2 grid gap-2">
            <label v-for="gap in gaps" :key="caseDraftGapKey(gap)" class="testing-field">
              {{ '步骤 ' + number + ' ' + caseDraftFieldLabel[gap.field] }}
              <Input
                :model-value="answers[caseDraftGapKey(gap)] ?? ''"
                :maxlength="4000"
                class="bg-background"
                @update:model-value="update(gap, $event)"
              />
            </label>
          </div>
        </details>
      </li>
    </ol>
    <template v-else>
      <label v-for="gap in asset.draftGaps ?? []" :key="caseDraftGapKey(gap)" class="testing-field">
        {{ caseDraftFieldLabel[TestCaseDraftField.Steps] }}
        <Textarea
          :model-value="answers[caseDraftGapKey(gap)] ?? ''"
          class="bg-background"
          :maxlength="4000"
          placeholder="写明起始页面、要做的操作和应该看到的结果"
          @update:model-value="update(gap, $event)"
        />
      </label>
    </template>
  </div>
</template>
