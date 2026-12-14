<script setup lang="ts">
/** AI 生成私有结果区块。仅显示已写入资产和实际检查结果，运行由用户从设置确认。 */
import { computed, shallowRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { testing } from '@/services/testing'
import {
  AssetKind,
  TestFlowIssueKind,
  type TestAsset,
  type TestFlowInspection
} from '@/services/testing-types'
import { currentDefinition } from '../../presentation'
import { caseDraftFieldLabel, caseDraftGapKey } from './case-draft-fields'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import TestingDataSources from '../sources/TestingDataSources.vue'

const props = defineProps<{
  /** 本轮返回的草稿。 */ asset: TestAsset
  /** 当前项目的可引用用例和来源标签。 */ assets: TestAsset[]
  /** 项目是否配置了可选测试环境。 */ hasEnvironment: boolean
  /** 生成开始前可引用的用例，缺省时不显示新生成或复用标签。 */ knownCases?: ReadonlySet<string>
}>()
const emit = defineEmits<{
  /** 打开当前草稿。 */ view: []
  /** 继续补齐本轮尚未确认的步骤或环节。 */ complete: []
  /** 打开当前项目的环境配置。 */ configure: []
  /** 打开本轮草稿的试跑设置。 */ trial: []
  /** 打开生成时引用的同项目用例。 */ source: [asset: TestAsset]
}>()

/** 环节校验结果只对应当前已保存编排。 */
const inspection = shallowRef<TestFlowInspection>()
/** 校验请求失败提示，仍可打开草稿处理。 */
const error = shallowRef('')
/** 流程与单条用例有不同的结构。 */
const isFlow = computed(() => props.asset.kind === AssetKind.Flow)
/** 仍未选择同项目用例的环节数。 */
const missing = computed(() => props.asset.draft.members.filter(({ id }) => !id).length)
/** 服务识别的参数及引用阻断问题。 */
const issues = computed(
  () =>
    inspection.value?.members.flatMap(({ issues }) =>
      issues.filter(({ kind }) => kind !== TestFlowIssueKind.RunInput)
    ) ?? []
)
/** 服务端记录在当前用例修订中的缺项。 */
const caseGaps = computed(() => props.asset.draftGaps ?? [])
/** 表示可以打开试跑设置，运行启动时仍由 Go 检查完整定义和本轮输入。 */
const canTrial = computed(() =>
  isFlow.value
    ? !!inspection.value && !missing.value && !issues.value.length
    : props.asset.draft.steps.length > 0 && !caseGaps.value.length
)
watch(
  () => props.asset,
  async (asset, _previous, cleanup) => {
    inspection.value = undefined
    error.value = ''
    if (asset.kind !== AssetKind.Flow || !asset.draft.members.length) return
    const controller = new AbortController()
    cleanup(() => controller.abort())
    try {
      const result = await testing.inspectFlow(
        asset.projectId,
        asset.draft.members.map((member) => ({ ...member, version: 0 })),
        controller.signal
      )
      if (!controller.signal.aborted) inspection.value = result
    } catch (reason) {
      if (!controller.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '无法读取草稿校验。'
    }
  },
  { immediate: true }
)

/** 读取环节标题和项目已有的当前用例名称。
 * @param id 环节引用用例的 ID。
 * @returns 用例名称，未知时返回空值。
 */
function caseName(id: string): string {
  return currentDefinition(props.assets.find((asset) => asset.id === id))?.name ?? ''
}

/** 从当前项目索引打开来源。
 * @param id 保存的用例身份。
 */
function openSource(id: string): void {
  const asset = props.assets.find((entry) => entry.id === id)
  if (asset) emit('source', asset)
}
</script>

<template>
  <div class="grid gap-3 text-xs">
    <p class="testing-muted wrap-anywhere">
      {{ asset.draft.name }} ·
      {{ isFlow ? asset.draft.members.length + ' 个环节' : asset.draft.steps.length + ' 个步骤' }}
    </p>
    <TestingDataSources :sources="asset.draft.dataSources ?? []" navigable @open="openSource" />
    <ol v-if="isFlow" class="grid max-h-52 gap-2 overflow-y-auto" aria-label="编排环节">
      <li
        v-for="(member, index) in asset.draft.members"
        :key="index"
        class="flex items-start justify-between gap-2 rounded-md border p-2"
        :class="{ 'border-warning/60 bg-warning-bg': !member.id }"
      >
        <div class="min-w-0">
          <p class="wrap-anywhere">
            环节 {{ index + 1 }} ·
            {{
              caseName(member.id) ||
              member.purpose ||
              (member.id ? '已关联用例' : '请选择或生成用例')
            }}
          </p>
          <p v-if="inspection?.members[index]?.outputs.length" class="testing-muted">
            输出 {{ inspection.members[index]?.outputs.join('、') }}
          </p>
        </div>
        <span
          class="shrink-0 rounded px-2 py-0.5"
          :class="member.id ? 'bg-accent text-accent-foreground' : 'bg-warning-bg text-warning'"
        >
          {{
            !member.id
              ? '待补齐'
              : !knownCases
                ? '已关联'
                : knownCases.has(member.id)
                  ? '复用'
                  : '新生成'
          }}
        </span>
      </li>
    </ol>
    <p v-if="error" role="alert" class="rounded-md border border-danger/50 p-2 text-danger">
      {{ error }}
    </p>
    <div
      v-else-if="missing || issues.length || (!isFlow && !canTrial)"
      class="grid gap-1 rounded-md border border-warning/60 bg-warning-bg p-3"
    >
      <p class="flex gap-2 font-medium text-warning">
        <TestingActionIcon name="design-warning" />
        {{
          missing
            ? '待补 ' + missing + ' 个环节'
            : caseGaps.length
              ? '待补 ' + caseGaps.length + ' 项'
              : '草稿待处理'
        }}
      </p>
      <ul v-if="issues.length && !missing" class="grid gap-1 pl-6">
        <li v-for="(issue, index) in issues" :key="index">{{ issue.message }}</li>
      </ul>
      <ul v-else-if="caseGaps.length" class="grid gap-1 pl-6">
        <li v-for="gap in caseGaps" :key="caseDraftGapKey(gap)">
          {{ gap.step ? '步骤 ' + gap.step + ' · ' : '' }}{{ caseDraftFieldLabel[gap.field] }}
        </li>
      </ul>
      <p v-else class="pl-6">
        {{
          isFlow ? '补齐用例和参数后可试跑。' : 'AI 尚未提供步骤，请打开草稿补充操作和预期结果。'
        }}
      </p>
    </div>
    <div
      v-else-if="!hasEnvironment"
      class="grid gap-1 rounded-md border border-warning/60 bg-warning-bg p-3"
    >
      <p class="flex gap-2 font-medium text-warning">
        <TestingActionIcon name="design-warning" />试跑待配置
      </p>
      <p class="pl-6">当前项目没有测试环境。可先查看和编辑草稿。</p>
    </div>
    <div
      v-else-if="canTrial"
      class="grid gap-1 rounded-md border border-success/60 bg-success-bg p-3"
    >
      <p class="flex gap-2 font-medium text-success">
        <TestingActionIcon name="design-check" />
        {{ isFlow ? '环节与参数校验通过' : '已通过草稿保存检查' }} · 尚未试跑
      </p>
      <p v-if="inspection?.inputs.length" class="pl-6">
        试跑前需填写 {{ inspection.inputs.join('、') }}。
      </p>
    </div>
    <p v-else class="testing-muted" role="status">正在核对环节与参数…</p>
    <footer class="testing-dialog-actions">
      <Button type="button" size="sm" variant="outline" @click="emit('view')">
        <TestingActionIcon name="design-document" />查看草稿
      </Button>
      <Button v-if="missing || caseGaps.length" type="button" size="sm" @click="emit('complete')">
        <TestingActionIcon name="draft" />继续生成
      </Button>
      <Button v-else-if="!hasEnvironment" type="button" size="sm" @click="emit('configure')">
        <TestingActionIcon name="design-settings" />配置测试环境
      </Button>
      <Button v-else-if="canTrial" type="button" size="sm" @click="emit('trial')">
        <TestingActionIcon name="play" />{{ isFlow ? '试跑流程' : '试跑用例' }}
      </Button>
    </footer>
  </div>
</template>
