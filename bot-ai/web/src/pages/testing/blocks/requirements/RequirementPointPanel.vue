<script setup lang="ts">
/** 测试点私有右栏。用户选择由父层持有，业务确认与生成走各自的动作。 */
import { computed, ref } from 'vue'
import { Check, ChevronRight, CircleAlert, LayoutGrid, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { caseDraftFieldLabel, caseDraftGapKey } from '../library/case-draft-fields'
import RequirementIcon from './RequirementIcon.vue'
import { requirementResultAction, requirementResultLabel } from './requirement-presentation'
import {
  RequirementPointState,
  RequirementResult,
  type RequirementPoint
} from '@/services/requirement-chat'

/** 列表的可操作筛选。 */
enum PointFilter {
  /** 包括候选、待澄清和已确认。 */ All = 'all',
  /** 需要额外回答。 */ Clarify = 'clarify',
  /** 预期已由人员确认。 */ Confirmed = 'confirmed'
}

/** 右栏的规则、选择和响应状态由会话提供。 */
const props = defineProps<{
  /** 实际分析出的测试点。 */ points: RequirementPoint[]
  /** 选中的稳定测试点 ID。 */ selected: ReadonlySet<string>
  /** 当前正在提交或切换会话。 */ busy: boolean
  /** 来源短标题，未找到时为空。 */ sourceLabels: ReadonlyMap<string, string>
}>()

/** 右栏只向会话发出用户操作。 */
const emit = defineEmits<{
  /** 关闭面板。 */ close: []
  /** 勾选测试点。 */ toggle: [point: RequirementPoint, enabled: boolean]
  /** 批量确认。 */ confirm: [ids: string[]]
  /** 生成或仅重试指定用例。 */ generate: [ids: string[]]
  /** 查看关联原文。 */ source: [point: RequirementPoint]
  /** 跳回原问题。 */ clarify: [point: RequirementPoint]
  /** 查看结果或差异。 */ result: [point: RequirementPoint]
}>()

/** 当前右栏视图筛选。 */
const filter = ref(PointFilter.All)
/** 可操作视图标签。 */
const filters = [
  { value: PointFilter.All, label: '全部', icon: LayoutGrid },
  { value: PointFilter.Clarify, label: '待确认', icon: CircleAlert },
  { value: PointFilter.Confirmed, label: '已确认', icon: Check }
]
/** 仍需补充规则的数量。 */
const waiting = computed(() =>
  props.points.filter((point) => point.state === RequirementPointState.Clarify)
)
/** 有明确验收预期且已确认的数量。 */
const confirmed = computed(() =>
  props.points.filter((point) => point.state === RequirementPointState.Confirmed)
)
/** 当前可见项目。 */
const visible = computed(() =>
  filter.value === PointFilter.Clarify
    ? waiting.value
    : filter.value === PointFilter.Confirmed
      ? confirmed.value
      : props.points
)
/** 每次批量操作只提交当前业务状态允许的选择。 */
const confirmIDs = computed(() =>
  props.points
    .filter(
      (point) => props.selected.has(point.id) && point.state === RequirementPointState.Candidate
    )
    .map((point) => point.id)
)
/** 生成按钮只接受已确认且未生成的规则，失败项通过行内动作重试。 */
const generationIDs = computed(() =>
  confirmed.value
    .filter((point) => props.selected.has(point.id) && point.result === RequirementResult.None)
    .map((point) => point.id)
)
/** 已有最终用例结果或已领到草稿的项目，以真实返回状态计算。 */
const completed = computed(
  () =>
    props.points.filter(
      ({ result }) =>
        result === RequirementResult.Existing ||
        result === RequirementResult.Draft ||
        result === RequirementResult.Incomplete
    ).length
)
/** 选中信息由本轮实际选择产生，生成后的面板优先回显结果及待确认数。 */
const selectionText = computed(() => {
  if (confirmIDs.value.length) return `已选 ${confirmIDs.value.length} 条有原文依据的场景`
  if (generationIDs.value.length)
    return `已选 ${generationIDs.value.length} 条 · 生成前先检查已有用例`
  if (completed.value)
    return `已处理 ${completed.value} 条 · ${waiting.value.length} 条规则仍待确认`
  return ''
})
/** 各筛选的实际数量供紧凑筛选按钮显示。 */
const counts = computed(() => ({
  [PointFilter.All]: props.points.length,
  [PointFilter.Clarify]: waiting.value.length,
  [PointFilter.Confirmed]: confirmed.value.length
}))

/**
 * 判断规则是否允许进入当前批量选择。
 * @param point 服务端最近保存的规则。
 * @returns 可以确认或生成时为真。
 */
function canSelect(point: RequirementPoint): boolean {
  return (
    point.state === RequirementPointState.Candidate ||
    (point.state === RequirementPointState.Confirmed && point.result === RequirementResult.None)
  )
}
</script>

<template>
  <section class="requirement-points" aria-label="测试点">
    <header class="requirement-points-header border-b">
      <div class="flex min-h-[52px] items-center gap-2 px-3.5">
        <RequirementIcon name="target" class="text-muted-foreground" />
        <h3 class="text-base font-medium">测试点</h3>
        <span v-if="points.length" class="text-xs text-muted-foreground">{{ points.length }}</span>
        <Button
          variant="ghost"
          size="icon-sm"
          class="ml-auto text-muted-foreground"
          aria-label="收起测试点"
          @click="emit('close')"
        >
          <X />
        </Button>
      </div>
      <div v-if="points.length" class="flex flex-wrap gap-1 px-3.5 pb-2" aria-label="测试点筛选">
        <Button
          v-for="item in filters"
          :key="item.value"
          size="sm"
          :variant="filter === item.value ? 'secondary' : 'ghost'"
          :class="{ 'text-muted-foreground': filter !== item.value }"
          :aria-pressed="filter === item.value"
          @click="filter = item.value"
        >
          <component :is="item.icon" />{{ item.label }} {{ counts[item.value] }}
        </Button>
      </div>
    </header>
    <div class="requirement-points-scroll scrollbar-visible scrollbar-slim">
      <div v-if="!points.length" class="grid justify-items-center gap-2 px-5 py-14 text-center">
        <span class="requirement-symbol"><RequirementIcon name="target" /></span>
        <p class="text-sm font-medium">发送需求后生成测试点</p>
        <p class="text-xs text-muted-foreground">你可以在这里核对规则和生成用例。</p>
      </div>
      <p v-else-if="!visible.length" class="p-4 text-xs text-muted-foreground">
        当前没有符合条件的测试点。
      </p>
      <ol v-else class="space-y-2 px-3.5 py-3">
        <li
          v-for="point in visible"
          :id="`requirement-point-${point.id}`"
          :key="point.id"
          class="requirement-point"
          :data-selected="selected.has(point.id) || undefined"
          tabindex="-1"
        >
          <div class="flex min-w-0 items-start gap-2">
            <Checkbox
              v-if="canSelect(point)"
              class="mt-0.5"
              :aria-label="point.title"
              :model-value="selected.has(point.id)"
              :disabled="busy"
              @update:model-value="(value) => emit('toggle', point, value === true)"
            />
            <span class="min-w-0 flex-1 break-words font-medium">{{ point.title }}</span>
            <span
              v-if="point.result !== RequirementResult.None"
              class="requirement-tag shrink-0"
              :data-result="point.result"
            >
              {{ requirementResultLabel[point.result] }}
            </span>
            <span v-else class="requirement-tag shrink-0" :data-point-state="point.state">
              {{
                point.state === RequirementPointState.Clarify
                  ? '待确认'
                  : point.state === RequirementPointState.Confirmed
                    ? '已确认'
                    : '可确认'
              }}
            </span>
          </div>
          <p
            v-if="point.expected || point.question"
            class="mt-1.5 break-words text-xs text-muted-foreground"
          >
            {{ point.expected || point.question }}
          </p>
          <p v-if="point.priorAssetId" class="mt-1 text-xs text-warning">需求已更新</p>
          <p v-if="point.resultHint" class="mt-1 break-words text-xs text-warning">
            {{ point.resultHint }}
          </p>
          <ul
            v-if="point.draftGaps?.length"
            class="mt-1 space-y-0.5 text-xs text-warning"
            aria-label="草稿缺项"
          >
            <li v-for="gap in point.draftGaps" :key="caseDraftGapKey(gap)">
              {{ gap.step ? `第 ${gap.step} 步缺少` : '缺少' }}{{ caseDraftFieldLabel[gap.field] }}
            </li>
          </ul>
          <div class="mt-1 flex min-w-0 flex-wrap items-center gap-x-1 gap-y-0.5">
            <Button
              size="xs"
              variant="ghost"
              class="mr-auto min-w-0 max-w-full justify-start px-1 text-muted-foreground"
              :title="sourceLabels.get(point.sectionId)"
              @click="emit('source', point)"
            >
              <RequirementIcon name="file" /><span class="min-w-0 truncate">{{
                sourceLabels.get(point.sectionId) || '查看原文'
              }}</span>
            </Button>
            <Button
              v-if="point.state === RequirementPointState.Clarify"
              size="xs"
              variant="secondary"
              @click="emit('clarify', point)"
              >去确认</Button
            >
            <Button
              v-if="point.result === RequirementResult.Failed"
              size="xs"
              variant="outline"
              :disabled="busy"
              @click="emit('generate', [point.id])"
              >重试此项</Button
            >
            <Button
              v-else-if="point.assetId"
              size="xs"
              variant="ghost"
              @click="emit('result', point)"
            >
              {{ requirementResultAction(point) }}
            </Button>
          </div>
        </li>
      </ol>
    </div>
    <footer v-if="selectionText" class="space-y-2 border-t px-3.5 py-3">
      <p class="text-xs text-muted-foreground">{{ selectionText }}</p>
      <Button
        v-if="confirmIDs.length"
        size="sm"
        :disabled="busy"
        @click="emit('confirm', confirmIDs)"
      >
        <Check />批量确认 {{ confirmIDs.length }} 条
      </Button>
      <Button
        v-else-if="generationIDs.length"
        size="sm"
        :disabled="busy"
        @click="emit('generate', generationIDs)"
      >
        <RequirementIcon name="sparkles" />生成 {{ generationIDs.length }} 条用例草稿
      </Button>
      <Button
        v-else-if="waiting.length"
        size="sm"
        variant="secondary"
        @click="filter = PointFilter.Clarify"
      >
        <ChevronRight />查看待确认规则
      </Button>
    </footer>
  </section>
</template>
