<script setup lang="ts">
/** 私有 AI 生成面板。用例使用浮层，编排使用右栏；请求状态与结果由页面持有。 */
import { computed, ref, useId, watch } from 'vue'
import { Button } from '@/components/ui/button'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { aiProviderLabels } from '@/pages/bot/data'
import {
  aiConnectionKey,
  AiExecutionAccess,
  readAIRuntimeChoices,
  type AIConnectionChoice
} from '@/services/ai-runtime'
import { AssetKind, type TestAsset, type TestEnvironment } from '@/services/testing-types'
import { currentDefinition } from '../../presentation'
import DraftProgress from './DraftProgress.vue'
import DraftReview from './DraftReview.vue'
import DraftTimeline from './DraftTimeline.vue'
import CaseDraftFields from './CaseDraftFields.vue'
import { caseDraftGapKey } from './case-draft-fields'
import {
  DraftStatus,
  type DraftGeneration,
  type DraftOptions,
  type DraftSupplement
} from './draft-generation'

const props = defineProps<{
  /** 工作台所选项目名称。 */ project: string
  /** 已登记的工作空间，空时隐藏源码选项。 */ workspaceId?: string
  /** 可读取定位的已登记测试环境。 */ environments: TestEnvironment[]
  /** 来自任务的已确认目标，没有时为空。 */ initialGoal: string
  /** 当前起草类型。 */ kind: AssetKind
  /** 按现有顺序补齐的已保存资产，未传入时从头生成。 */ completing?: TestAsset
  /** 当前项目查看草稿时使用的资产索引。 */ assets: TestAsset[]
  /** 同项目、同类型最近一次提交，关闭后可恢复。 */ generation?: DraftGeneration
  /** 在编排列表中以内联面板展示。 */ inline?: boolean
  /** 正在检查生成请求中断后的状态。 */ checking: boolean
  /** 当前项目已有服务侧生成，且本页没有该请求的上下文。 */ remoteBusy: boolean
}>()
const emit = defineEmits<{
  /** 用户明确填写的起草意图。 */ draft: [options: DraftOptions]
  /** 请求服务确认上一轮是否已结束。 */ check: []
  /** 打开已保存草稿，必要时在指定环节打开引用选择。 */ view: [
    asset: TestAsset,
    memberIndex?: number
  ]
  /** 继续补齐本轮资产。 */ complete: [asset: TestAsset]
  /** 查看草稿并配置环境。 */ configure: [asset: TestAsset]
  /** 打开试跑设置。 */ trial: [asset: TestAsset]
  /** 切换到服务端保存的新修订，无需覆盖人工编辑。 */ reload: [asset: TestAsset]
}>()
/** 浮层或右栏受控开关。 */
const open = defineModel<boolean>('open', { required: true })
/** 用户目标，失败或收起后可从提交快照恢复。 */
const goal = ref('')
/** 可选模块。 */
const module = ref('')
/** 空字符串使用服务默认连接。 */
const connection = ref('')
/** 已选定位参考环境，空时不读取页面。 */
const environmentId = ref('')
/** 所选环境的同源相对路径。 */
const pagePath = ref('')
/** 已关联项目默认参考源码。 */
const useSource = ref(true)
/** AI 可参考同项目已保存的用例。 */
const useExisting = ref(true)
/** 提供环境专用的夹具，无页面时可单独选择。 */
const fixtureEnvironmentId = ref('')
/** 可用于受限后台起草的连接列表。 */
const choices = ref<AIConnectionChoice[]>([])
/** 连接列表读取失败时可选用默认连接。 */
const choicesError = ref('')
/** 提交前发现的路径或目标格式问题。 */
const inputError = ref('')
/** 当前浮层的错误说明关联 ID。 */
const errorId = useId()
/** 最近一次提交未收到终态时展示独立进度。 */
const waiting = computed(
  () =>
    props.generation?.status === DraftStatus.Waiting ||
    props.generation?.status === DraftStatus.Unconfirmed
)
/** 本轮已经写入的草稿。 */
const saved = computed(() =>
  props.generation?.status === DraftStatus.Saved ? props.generation.asset : undefined
)
/** 服务拒绝的原因，保留表单可修改。 */
const failure = computed(() =>
  props.generation?.status === DraftStatus.Failed ? props.generation.message : ''
)
/** 失败后，服务索引已提供不同修订时要求用户重新核对。 */
const newerDraft = computed(() => {
  const prior = props.completing
  if (!failure.value || !prior) return undefined
  return props.assets.find(({ id, revision }) => id === prior.id && revision !== prior.revision)
})
/** 页面读取失败时，可显式改用纯文本起草。 */
const pageReadFailed = computed(
  () => !!environmentId.value && failure.value.includes('无法读取所选页面')
)
/** 可读的标题在同一区块内随结果更新。 */
const title = computed(() => {
  if (saved.value?.reused) return '找到已有用例'
  if (saved.value) return saved.value.kind === AssetKind.Flow ? '流程草稿已生成' : '用例草稿已生成'
  if (props.completing)
    return props.completing.kind === AssetKind.Case ? 'AI 补齐用例' : 'AI 补齐环节'
  return props.kind === AssetKind.Flow ? 'AI 编排' : 'AI 起草用例'
})
/** 单用例的已填写信息，按 Go 标出的步骤及字段读取。 */
const caseInputs = ref<Record<string, string>>({})
/** 当前表单是否补齐已保存的单条用例。 */
const completingCase = computed(() => props.completing?.kind === AssetKind.Case)
/** 已确定步骤的单用例续生成只使用用户逐项确认的内容。 */
const completingCaseFields = computed(
  () => completingCase.value && !!props.completing?.draft.steps.length
)
/** 只提交用户本轮填过且当前修订仍缺少的字段。 */
const caseAnswers = computed(() =>
  (props.completing?.draftGaps ?? []).flatMap((gap) => {
    const value = caseInputs.value[caseDraftGapKey(gap)]
    return value?.trim() ? [{ ...gap, value }] : []
  })
)
/** 可逐项补充给 AI 的页面、目标控件与预期，先在本地保留。 */
const details = ref<Record<number, DraftSupplement>>({})
/** 仅对尚未关联用例的环节提供补填输入，已经匹配的环节留在原顺序。 */
const members = computed(
  () =>
    props.completing?.draft.members.map((member, index) => ({
      member,
      index,
      fields: details.value[index]
    })) ?? []
)
/** 对正等待的信息，默认展开首个未匹配环节。 */
const firstMissing = computed(() => members.value.findIndex(({ member }) => !member.id))

watch(
  [open, () => props.completing?.revision, () => props.completing?.id],
  ([visible], _previous, cleanup) => {
    if (!visible) return
    const prior = props.generation?.options
    goal.value = prior?.goal ?? (props.completing?.draft.goal || props.initialGoal)
    module.value = prior?.module ?? ''
    connection.value = prior?.connectionId ?? ''
    environmentId.value = prior?.page?.environmentId ?? ''
    pagePath.value = prior?.page?.path ?? ''
    useSource.value = !prior?.skipSource
    useExisting.value = prior?.useExisting ?? true
    fixtureEnvironmentId.value = prior?.fixtureEnvironmentId ?? ''
    caseInputs.value = Object.fromEntries(
      (prior?.caseAnswers ?? []).map((answer) => [caseDraftGapKey(answer), answer.value])
    )
    details.value = Object.fromEntries(
      (props.completing?.draft.members ?? []).flatMap((member, index) =>
        member.id
          ? []
          : [
              [
                index,
                { ...(prior?.supplements?.[index] ?? { path: '', control: '', expected: '' }) }
              ]
            ]
      )
    )
    inputError.value = ''
    choices.value = []
    choicesError.value = ''
    const controller = new AbortController()
    cleanup(() => controller.abort())
    return readAIRuntimeChoices(controller.signal, AiExecutionAccess.Restricted)
      .then((value) => {
        if (!controller.signal.aborted) choices.value = value
      })
      .catch(() => {
        if (!controller.signal.aborted)
          choicesError.value = '无法读取 AI 连接，可尝试使用默认连接。'
      })
  },
  { immediate: true }
)

/** 打包已确认的补填项并提交；路径校验沿用服务允许的同源格式。 */
function submit(): void {
  const intent = goal.value.trim()
  inputError.value = ''
  if (
    (!intent && !completingCase.value) ||
    waiting.value ||
    props.remoteBusy ||
    newerDraft.value ||
    (completingCase.value && !caseAnswers.value.length)
  )
    return
  const path = pagePath.value.trim()
  if (
    !completingCaseFields.value &&
    environmentId.value &&
    (!/^\/(?!\/)[A-Za-z0-9_./~-]*(#[A-Za-z0-9_./~-]*)?$/.test(path) || path.length > 240)
  ) {
    inputError.value = path
      ? '请选择同源页面路径，例如 /orders 或 /#/orders，路径不含查询参数。'
      : '选择页面参考后，请填写页面路径。'
    return
  }
  const supplements = Object.fromEntries(
    members.value.flatMap(({ index, fields }) => {
      if (!fields) return []
      const values = {
        path: fields.path.trim(),
        control: fields.control.trim(),
        expected: fields.expected.trim()
      }
      return Object.values(values).some(Boolean) ? [[index, values]] : []
    })
  )
  emit('draft', {
    goal: intent,
    supplements,
    caseAnswers: completingCase.value ? caseAnswers.value : undefined,
    module: module.value,
    connectionId: connection.value,
    useExisting: useExisting.value,
    fixtureEnvironmentId: environmentId.value || fixtureEnvironmentId.value || undefined,
    page:
      environmentId.value && !completingCaseFields.value
        ? { environmentId: environmentId.value, path }
        : undefined,
    skipSource:
      completingCaseFields.value || (props.workspaceId && !useSource.value) ? true : undefined
  })
}

/** 用户明确选择不读取页面和源码，重新提交同一目标。 */
function submitText(): void {
  environmentId.value = ''
  useSource.value = false
  submit()
}
</script>

<template>
  <component
    :is="inline ? 'div' : Dialog"
    v-bind="inline ? {} : { open }"
    @update:open="open = $event"
  >
    <component
      :is="inline ? 'section' : DialogContent"
      v-if="!inline || open"
      :class="
        inline
          ? 'testing-panel grid min-w-0 content-start gap-3'
          : 'max-h-[88dvh] w-[calc(100%-2rem)] gap-3 overflow-y-auto bg-card p-4 sm:max-w-[536px]'
      "
      :show-close-button="inline ? undefined : false"
      :aria-label="inline ? 'AI 编排' : undefined"
    >
      <div class="flex min-w-0 items-center justify-between gap-2">
        <component
          :is="inline ? 'h3' : DialogTitle"
          class="flex min-w-0 items-center gap-2 text-sm font-medium"
        >
          <TestingActionIcon
            :name="saved ? 'design-document' : 'design-sparkles'"
            :class="saved ? 'text-success' : 'text-primary'"
          />
          {{ title }}
        </component>
        <span
          class="max-w-44 truncate rounded px-2 py-1 text-xs"
          :class="
            saved
              ? 'bg-success-bg text-success'
              : waiting
                ? 'bg-accent text-accent-foreground'
                : 'bg-secondary text-muted-foreground'
          "
        >
          {{
            saved
              ? saved.reused
                ? '已匹配用例'
                : '已保存草稿'
              : waiting
                ? generation?.status === DraftStatus.Waiting
                  ? '生成中'
                  : '待确认'
                : project
          }}
        </span>
      </div>
      <component :is="inline ? 'p' : DialogDescription" class="testing-muted">
        {{
          saved || waiting
            ? project
            : kind === AssetKind.Flow
              ? '优先复用同项目已保存的用例。信息齐全时，生成并保存缺少的用例。'
              : '写清要验证的业务行为、预期与已知定位。AI 结果保留为可编辑草稿。'
        }}
      </component>
      <DraftProgress
        v-if="waiting && generation"
        :generation="generation"
        :environment="
          environments.find(({ id }) => id === generation?.options.fixtureEnvironmentId)?.name ?? ''
        "
        :has-source="!!workspaceId && !completingCaseFields"
        :checking="checking"
        @hide="open = false"
        @check="emit('check')"
      />
      <template v-else-if="saved">
        <details v-if="generation?.job" class="text-xs text-muted-foreground">
          <summary class="mb-2 cursor-pointer">查看生成阶段</summary>
          <DraftTimeline :job="generation.job" />
        </details>
        <div v-if="saved.reused" class="grid gap-3">
          <p>
            {{
              assets.find(({ id }) => id === saved?.id)?.current?.definition.name ||
              saved.draft.name
            }}
          </p>
          <footer class="testing-dialog-actions">
            <Button type="button" size="sm" @click="emit('view', saved)">打开已有用例</Button>
          </footer>
        </div>
        <DraftReview
          v-else
          :asset="saved"
          :assets="assets"
          :has-environment="!!environments.length"
          :known-cases="generation?.knownCases"
          @view="emit('view', saved)"
          @complete="emit('complete', saved)"
          @configure="emit('configure', saved)"
          @trial="emit('trial', saved)"
          @source="emit('view', $event)"
        />
      </template>
      <div v-else-if="remoteBusy" class="grid gap-3 text-xs">
        <p class="rounded-md border bg-secondary p-3 text-info" role="status">
          本机服务仍在生成草稿。生成结束后可从用例库或测试编排打开已保存草稿。
        </p>
        <footer class="testing-dialog-actions">
          <Button size="sm" variant="outline" @click="open = false"
            ><TestingActionIcon name="cancel" />收起</Button
          >
        </footer>
      </div>
      <form v-else class="testing-dialog-body !gap-3" novalidate @submit.prevent="submit">
        <div
          v-if="failure"
          class="grid gap-2 rounded-md border border-warning/60 bg-warning-bg p-3 text-xs"
        >
          <p class="font-medium text-warning">
            {{
              newerDraft
                ? '草稿已有人工修改'
                : pageReadFailed
                  ? '准备参考 · 读取失败'
                  : '生成请求未完成'
            }}
          </p>
          <p role="alert">{{ failure }}</p>
          <DraftTimeline v-if="generation?.job" :job="generation.job" />
          <div class="flex flex-wrap gap-2">
            <Button
              v-if="newerDraft"
              size="xs"
              type="button"
              variant="outline"
              @click="emit('reload', newerDraft)"
              >重新读取</Button
            >
            <Button
              v-if="newerDraft"
              size="xs"
              type="button"
              variant="outline"
              @click="emit('view', newerDraft)"
              >查看草稿</Button
            >
            <Button
              v-if="pageReadFailed"
              size="xs"
              type="button"
              variant="outline"
              @click="submitText"
              >仅按文字起草</Button
            >
          </div>
        </div>
        <label v-if="inline" class="testing-field"
          >当前项目<Input :model-value="project" readonly
        /></label>
        <label class="testing-field">
          <span
            >{{ kind === AssetKind.Flow ? '测试目标' : 'AI 目标' }}
            <span class="text-danger" aria-hidden="true">*</span></span
          >
          <Textarea
            v-model="goal"
            rows="2"
            class="min-h-9 rounded-md bg-background dark:bg-background"
            required
            :maxlength="8000"
            :readonly="completingCaseFields"
            :placeholder="
              kind === AssetKind.Flow
                ? '例如：打开 /orders，点击「查看订单」按钮，验证跳转到 /details。'
                : '描述要验证的业务行为、预期与已知定位。'
            "
          />
        </label>
        <CaseDraftFields
          v-if="completingCase && completing"
          v-model="caseInputs"
          :asset="completing"
        />
        <ol v-if="completing && members.length" class="grid gap-2" aria-label="待补信息">
          <li v-for="{ member, index, fields } in members" :key="index">
            <p v-if="member.id" class="testing-muted">
              环节 {{ index + 1 }} ·
              {{
                currentDefinition(assets.find(({ id }) => id === member.id))?.name ||
                member.purpose ||
                member.id
              }}
              · 已关联
            </p>
            <details
              v-else-if="fields"
              :open="index === firstMissing"
              class="rounded-md border border-warning/60 bg-warning-bg p-2"
            >
              <summary class="cursor-pointer text-xs font-medium text-warning">
                环节 {{ index + 1 }} · {{ member.purpose || '补充页面、操作和预期结果' }}
              </summary>
              <div class="mt-2 grid gap-2">
                <div class="grid gap-2 sm:grid-cols-2">
                  <label class="testing-field"
                    >环节 {{ index + 1 }} 页面路径<Input
                      v-model="fields.path"
                      placeholder="/orders"
                  /></label>
                  <label class="testing-field"
                    >环节 {{ index + 1 }} 操作控件<Input
                      v-model="fields.control"
                      placeholder="按钮文案或 data-testid"
                  /></label>
                </div>
                <label class="testing-field"
                  >环节 {{ index + 1 }} 预期结果<Input v-model="fields.expected"
                /></label>
                <Button
                  type="button"
                  size="xs"
                  variant="outline"
                  class="justify-self-start"
                  @click="emit('view', completing, index)"
                >
                  <TestingActionIcon name="add" />选择已有用例
                </Button>
              </div>
            </details>
          </li>
        </ol>
        <label v-if="kind === AssetKind.Case && !completingCase" class="testing-field"
          >模块<Input v-model="module" placeholder="可选"
        /></label>
        <label class="testing-field">
          {{ kind === AssetKind.Flow ? '模型连接' : 'AI 连接' }}
          <select v-model="connection" class="testing-select !bg-background">
            <option value="">工作台默认连接</option>
            <option
              v-for="item in choices"
              :key="aiConnectionKey(item)"
              :value="aiConnectionKey(item)"
            >
              {{ item.name || aiProviderLabels[item.provider] }}
            </option>
          </select>
        </label>
        <div v-if="!completingCaseFields" class="grid gap-1">
          <label class="flex items-center justify-between gap-3 text-xs">
            关联已有用例
            <Switch v-model="useExisting" aria-label="关联已有用例" />
          </label>
          <p v-if="!useExisting" class="testing-muted">本轮可继续使用项目测试夹具。</p>
        </div>
        <div v-if="workspaceId && !completingCaseFields" class="grid gap-1">
          <label class="flex items-center justify-between gap-3 text-xs">
            参考关联源码
            <Switch
              v-model="useSource"
              aria-label="参考关联源码"
              :aria-describedby="errorId + '-source'"
            />
          </label>
          <p :id="errorId + '-source'" class="testing-muted">
            只读查找源码中的 data-testid，向所选 AI 连接提供匹配的属性、相对路径和行号。
          </p>
        </div>
        <template v-if="environments.length && !completingCaseFields">
          <label class="testing-field">
            页面定位参考
            <select
              v-model="environmentId"
              class="testing-select !bg-background"
              @change="inputError = ''"
            >
              <option value="">无页面参考</option>
              <option v-for="item in environments" :key="item.id" :value="item.id">
                {{ item.name }}
              </option>
            </select>
          </label>
          <label v-if="environmentId" class="testing-field">
            <span>页面路径 <span class="text-danger" aria-hidden="true">*</span></span>
            <Input
              v-model="pagePath"
              required
              maxlength="240"
              placeholder="/orders 或 /#/orders"
              :aria-invalid="inputError.startsWith('请选择') || inputError.startsWith('选择页面')"
              :aria-describedby="errorId"
              @update:model-value="inputError = ''"
            />
          </label>
          <p v-else-if="inline" class="testing-muted">
            已知页面路径、按钮文案或稳定标识时，可直接写入测试目标。
          </p>
          <label v-if="!environmentId" class="testing-field">
            夹具参考环境
            <select v-model="fixtureEnvironmentId" class="testing-select !bg-background">
              <option value="">仅参考通用夹具</option>
              <option v-for="item in environments" :key="item.id" :value="item.id">
                {{ item.name }}
              </option>
            </select>
          </label>
        </template>
        <p v-if="inputError" :id="errorId" class="text-xs text-danger" role="alert">
          {{ inputError }}
        </p>
        <p v-if="choicesError" class="testing-muted">{{ choicesError }}</p>
        <footer class="testing-dialog-actions">
          <Button size="sm" type="button" variant="outline" @click="open = false"
            ><TestingActionIcon name="cancel" />取消</Button
          >
          <Button
            size="sm"
            type="submit"
            :disabled="
              (!goal.trim() && !completingCase) ||
              (completingCase && !caseAnswers.length) ||
              !!newerDraft
            "
          >
            <TestingActionIcon :name="inline ? 'flow-draft' : 'draft'" />
            {{ completing ? '继续生成' : kind === AssetKind.Flow ? '生成流程' : '生成用例' }}
          </Button>
        </footer>
      </form>
    </component>
  </component>
</template>
