<script setup lang="ts">
/** 编排私有工作区。画布和右栏共享选择状态，所有持久化、YAML 位置和运行操作由上层处理。 */
import { computed, ref, toRaw, watch } from 'vue'
import { ArrowUp, CircleAlert } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  AssetKind,
  TestFlowIssueKind,
  type TestAsset,
  type TestFlowInspection,
  type TestMember
} from '@/services/testing-types'
import { currentDefinition, lastVersion } from '../../presentation'
import TestingActionIcon from '../actions/TestingActionIcon.vue'
import FlowCanvas from './FlowCanvas.vue'

/** 可打开的编排侧栏。 */
enum FlowPanel {
  /** 环节参数及输出。 */ Parameters = 'parameters',
  /** 环节设置和已有的明细编辑入口。 */ Settings = 'settings',
  /** 搜索并选择引用。 */ Picker = 'picker',
  /** 从已选输出选择合法的后序输入。 */ Source = 'source',
  /** 提交输出到输入的绑定。 */ Confirm = 'confirm',
  /** 当前整条流程的静态校验。 */ Validation = 'validation'
}

const props = defineProps<{
  /** 可编辑的流程草稿。 */ flow: TestAsset
  /** 同项目已读取的资产索引。 */ assets: TestAsset[]
  /** 与当前草稿顺序对应的服务检查结果。 */ inspection?: TestFlowInspection
  /** 检查请求失败时保留可重试提示。 */ inspectionError: string
  /** 是否将右栏交给试跑设置。 */ running: boolean
  /** 首次打开时请求手工补齐的环节下标，空时保持默认面板。 */ memberToChoose?: number
}>()
const emit = defineEmits<{
  /** 新增或在原位置替换单条用例。 */ choose: [index: number, member: TestMember, replace: boolean]
  /** 调整环节顺序。 */ move: [from: number, to: number]
  /** 移除草稿环节。 */ remove: [index: number]
  /** 更新单个参数绑定。 */ bind: [index: number, name: string, value: string]
  /** 打开已有表单编辑器，适用于自由文本及复合绑定。 */ edit: [index: number]
}>()
defineSlots<{
  /** 复用资产编辑器的流程名称、目标、模块及依赖表单。 */ details?: () => unknown
  /** 页面提供的通用运行设置。 */ run?: () => unknown
}>()

/** 草稿最多允许 30 个可执行环节，与服务契约一致。 */
const limit = 30
/** 空草稿暂无选中节点。 */
const selected = ref(0)
/** 当前右栏默认展示参数。 */
const panel = ref(FlowPanel.Parameters)
/** 可撤销最近一次重排，位置以移动完成后为准。 */
const lastMove = ref<{ from: number; to: number }>()
/** 当前选择的输出变量与所在环节。 */
const source = ref<{ index: number; name: string }>()
/** 等待确认的输入，空时列出可用目标。 */
const target = ref<{ index: number; name: string }>()
/** 正在插入或替换的目标位置。 */
const picker = ref<{ index: number; replace: boolean }>()
/** 搜索和选择状态每次打开候选列表时重置。 */
const query = ref('')
/** 正在选择的引用 ID，空值不可确认。 */
const candidateId = ref('')
/** 草稿节点对象的稳定身份，避免相同用例多次引用时混用焦点。 */
const nodeKeys = new WeakMap<TestMember, number>()
/** 本实例分配的最后一个节点键。 */
let lastKey = 0
/** 草稿成员列表。 */
const members = computed(() => props.flow.draft.members)
/** 按 ID 查找当前用例和版本。 */
const caseIndex = computed(() => new Map(props.assets.map((asset) => [asset.id, asset])))
/** 画布和右栏使用同一组标题、引用和诊断。 */
const nodes = computed(() =>
  members.value.map((member, index) => {
    const raw = toRaw(member)
    const key = nodeKeys.get(raw) ?? ++lastKey
    nodeKeys.set(raw, key)
    const asset = caseIndex.value.get(member.id)
    const name =
      currentDefinition(asset)?.name || member.purpose || (member.id ? '引用不可用' : '待选择用例')
    const version = asset && !asset.current && lastVersion(asset)
    return {
      key,
      name,
      member,
      inspection: props.inspection?.members[index],
      reference: member.id
        ? ['用例', member.id, version ? 'V' + version : '当前脚本'].join(' · ')
        : '待匹配环节'
    }
  })
)
/** 当前侧栏操作使用的环节。 */
const node = computed(() => nodes.value[selected.value])
/** 缺成员、前向引用是阻断问题，运行前手填的变量单独显示。 */
const warnings = computed(() =>
  nodes.value.flatMap(({ inspection }, index) =>
    (inspection?.issues ?? [])
      .filter(({ kind }) => kind !== TestFlowIssueKind.RunInput)
      .map(({ message, kind }) => ({ index, message, kind }))
  )
)
/** 只显示工作台内已保存的当前用例。 */
const candidates = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  return props.assets.filter((asset) => {
    const definition = currentDefinition(asset)
    return (
      asset.kind === AssetKind.Case &&
      definition &&
      [asset.id, definition.name, definition.module].some((part) =>
        part?.toLocaleLowerCase().includes(needle)
      )
    )
  })
})
/** 按运行顺序记录此前变量的来源。绑定赋值可覆盖旧输出，同一环节的绑定同时解析。 */
const availableBefore = computed(() => {
  const available = new Map<string, number | null>()
  return nodes.value.map(({ member, inspection }, index) => {
    const before = new Map(available)
    for (const [name, value] of Object.entries(member.bindings ?? {}))
      available.set(name, before.get(reference(value)) ?? null)
    for (const name of inspection?.outputs ?? []) available.set(name, index)
    return before
  })
})
/** 当前环节能绑定且未被覆盖的前序输出。 */
const upstream = computed(() =>
  [...(availableBefore.value[selected.value] ?? [])].flatMap(([name, index]) => {
    if (index === null || !nodes.value[index]?.inspection?.outputs.includes(name)) return []
    return [{ name, index, label: nodes.value[index].name }]
  })
)
/** 可从所选输出连接的后续输入。 */
const destinations = computed(() => {
  const output = source.value
  if (!output) return []
  return nodes.value.flatMap((item, index) =>
    availableBefore.value[index]?.get(output.name) === output.index
      ? (item.inspection?.inputs ?? []).map((name) => ({ index, name, label: item.name }))
      : []
  )
})
/** 本轮校验状态从实际诊断生成。 */
const status = computed(() => {
  if (!members.value.length) return '待添加环节'
  if (props.inspectionError) return '无法读取参数校验'
  if (!props.inspection) return '正在核对环节与参数…'
  if (warnings.value.length) return `有 ${warnings.value.length} 项阻止试跑的环节或参数问题`
  if (props.inspection.inputs.length)
    return `校验通过 · 开始前需填写 ${props.inspection.inputs.length} 项输入`
  return `校验通过 · ${members.value.length} 个环节已匹配`
})

watch(members, (current) => {
  selected.value = Math.max(0, Math.min(selected.value, current.length - 1))
  lastMove.value = undefined
  source.value = target.value = undefined
  if (panel.value === FlowPanel.Source || panel.value === FlowPanel.Confirm)
    panel.value = FlowPanel.Parameters
})

/** 选择当前节点。选中输出后，直接定位可用的下游输入。
 * @param index 用户选择的环节。
 */
function select(index: number): void {
  selected.value = index
  if (source.value) {
    const inputs = destinations.value.filter((destination) => destination.index === index)
    if (inputs.length === 1 && inputs[0]) return confirm(inputs[0].index, inputs[0].name)
    panel.value = FlowPanel.Source
  } else panel.value = FlowPanel.Parameters
}

/** 打开新增或替换面板。
 * @param index 新成员应处的位置，默认追加。
 * @param replace 是否替换并保留原环节用途。
 */
function openPicker(index = members.value.length, replace = false): void {
  if (props.running || (!replace && members.value.length >= limit)) return
  source.value = target.value = undefined
  picker.value = { index, replace }
  query.value = ''
  candidateId.value = replace ? (members.value[index]?.id ?? '') : ''
  panel.value = FlowPanel.Picker
}

watch(
  () => props.memberToChoose,
  (index) => {
    if (index === undefined || !members.value[index] || members.value[index].id) return
    selected.value = index
    openPicker(index, true)
  },
  { immediate: true }
)

/** 将选定的已保存用例写入指定位置。更换用例时重新设置参数。 */
function choose(): void {
  const current = picker.value
  const asset = candidates.value.find(({ id }) => id === candidateId.value)
  if (!current || !asset) return
  const existing = current.replace ? members.value[current.index] : undefined
  emit(
    'choose',
    current.index,
    {
      id: asset.id,
      version: 0,
      purpose: existing?.purpose,
      bindings: existing?.id === asset.id ? { ...existing.bindings } : {}
    },
    current.replace
  )
  selected.value = current.index
  panel.value = FlowPanel.Parameters
}

/** 开始从一个输出创建绑定。
 * @param index 输出实际所在环节。
 * @param name 声明的输出名。
 */
function output(index: number, name: string): void {
  source.value = { index, name }
  target.value = undefined
  selected.value = index
  panel.value = FlowPanel.Source
}

/** 预览输入和输出的关联，提交前草稿不改动。
 * @param index 使用该变量的后序环节。
 * @param name 该环节的输入名。
 */
function confirm(index: number, name: string): void {
  if (!destinations.value.some((option) => option.index === index && option.name === name)) return
  target.value = { index, name }
  selected.value = index
  panel.value = FlowPanel.Confirm
}

/** 从右栏下拉直接选取前序来源，清空时回到原始输入名。
 * @param name 当前节点的输入变量。
 * @param event 原生选择事件。
 */
function selectUpstream(name: string, event: Event): void {
  if (!(event.target instanceof HTMLSelectElement)) return
  const input = event.target
  const next = upstream.value.find(({ name }) => name === input.value)
  if (!next) {
    emit('bind', selected.value, name, '')
    return
  }
  source.value = { index: next.index, name: next.name }
  confirm(selected.value, name)
}

/** 应用当前预览绑定并退出选择。 */
function applyBinding(): void {
  if (!source.value || !target.value) return
  emit('bind', target.value.index, target.value.name, '{{' + source.value.name + '}}')
  source.value = target.value = undefined
  panel.value = FlowPanel.Parameters
}

/** 移动节点并保持选中状态，保存一条可撤销记录。
 * @param from 移动前下标。
 * @param to 目标下标。
 */
function move(from: number, to: number): void {
  if (props.running || from === to || !nodes.value[from] || !nodes.value[to]) return
  emit('move', from, to)
  lastMove.value = { from, to }
  selected.value = to
  source.value = target.value = undefined
  panel.value = FlowPanel.Parameters
}

/** 撤销最近一次移动，再向服务核对新顺序。 */
function restore(): void {
  if (lastMove.value) move(lastMove.value.to, lastMove.value.from)
  lastMove.value = undefined
}

/** 删除选中环节并定位余下的相邻节点。 */
function remove(): void {
  emit('remove', selected.value)
  selected.value = Math.max(0, Math.min(selected.value, members.value.length - 1))
  lastMove.value = undefined
}

/** 获取当前环节的显式绑定，继承的 JavaScript 属性不属于测试输入。
 * @param name 输入变量名。
 * @returns 已配置的绑定值，未设置为空。
 */
function bindingValue(name: string): string {
  const bindings = node.value?.member.bindings
  return bindings && Object.hasOwn(bindings, name) ? (bindings[name] ?? '') : ''
}

/** 读取完整变量引用以匹配输入来源下拉。
 * @param value 表单保存的绑定值。
 * @returns 完整引用的变量名，其余值为空。
 */
function reference(value?: string): string {
  return value?.match(/^\{\{([A-Za-z_][\w.-]*)\}\}$/)?.[1] ?? ''
}

/** 打开校验摘要并定位首个阻断问题。 */
function validate(): void {
  if (warnings.value[0]) selected.value = warnings.value[0].index
  panel.value = FlowPanel.Validation
}
</script>

<template>
  <div class="flow-workspace grid min-w-0 items-stretch gap-3">
    <FlowCanvas
      :nodes="nodes"
      :selected="selected"
      :output="source"
      :available-before="availableBefore"
      :locked="running"
      :status="status"
      :blocked="!!warnings.length || !!inspectionError"
      :full="members.length >= limit"
      @select="select"
      @output="output"
      @add="openPicker"
      @move="move"
      @validate="validate"
    />
    <aside class="testing-panel grid content-start gap-3" aria-label="流程环节与参数">
      <slot v-if="running" name="run" />
      <template v-else-if="panel === FlowPanel.Picker">
        <h3 class="flex items-center gap-2">
          <TestingActionIcon name="flow-create" />{{ picker?.replace ? '替换用例' : '添加环节' }}
        </h3>
        <p v-if="picker?.index && nodes[picker.index - 1]" class="testing-muted">
          放在「{{ nodes[picker.index - 1]?.name }}」之后。
        </p>
        <label class="testing-field">
          搜索项目用例
          <span class="relative">
            <TestingActionIcon
              name="flow-search"
              class="pointer-events-none absolute top-1.5 left-2 text-muted-foreground"
            />
            <Input v-model="query" class="pl-8" placeholder="搜索名称或编号" type="search" />
          </span>
        </label>
        <div class="grid max-h-72 gap-2 overflow-auto">
          <button
            v-for="asset in candidates"
            :key="asset.id"
            type="button"
            :aria-pressed="candidateId === asset.id"
            class="grid gap-1 rounded-lg border bg-background p-2 text-left focus-visible:outline-2 focus-visible:outline-ring"
            :class="{ 'border-primary bg-accent text-accent-foreground': candidateId === asset.id }"
            @click="candidateId = asset.id"
          >
            <strong class="text-[13px] font-medium">{{ currentDefinition(asset)?.name }}</strong>
            <span class="break-all text-muted-foreground"
              >{{ asset.id }} ·
              {{
                !asset.current && lastVersion(asset) ? 'V' + lastVersion(asset) : '当前脚本'
              }}</span
            >
          </button>
          <p v-if="!candidates.length" class="testing-muted">没有可选的已保存用例。</p>
        </div>
        <div class="testing-actions justify-end">
          <Button size="sm" variant="outline" @click="panel = FlowPanel.Parameters">取消</Button>
          <Button
            size="sm"
            :disabled="!candidates.some(({ id }) => id === candidateId)"
            @click="choose"
          >
            <TestingActionIcon :name="picker?.replace ? 'check' : 'add'" />{{
              picker?.replace ? '确认替换' : '添加所选环节'
            }}
          </Button>
        </div>
      </template>
      <template v-else-if="panel === FlowPanel.Source && source">
        <h3 class="flex items-center gap-2">
          <TestingActionIcon name="flow-layer" />从输出端口连接
        </h3>
        <p class="testing-muted">选择后序环节的输入参数。</p>
        <p class="rounded-lg bg-info-bg p-2 text-info">
          {{ nodes[source.index]?.name }} · {{ source.name }}
        </p>
        <Button
          v-for="item in destinations"
          :key="item.index + ':' + item.name"
          size="sm"
          variant="outline"
          class="justify-start"
          @click="confirm(item.index, item.name)"
          >选择 {{ item.name }} · {{ item.label }}</Button
        >
        <p v-if="!destinations.length" class="testing-muted">后序环节没有可绑定的输入。</p>
        <Button
          size="sm"
          variant="outline"
          @click="
            source = undefined;
            panel = FlowPanel.Parameters
          "
          >取消</Button
        >
      </template>
      <template v-else-if="panel === FlowPanel.Confirm && source && target">
        <h3 class="flex items-center gap-2"><TestingActionIcon name="flow-layer" />确认参数绑定</h3>
        <p class="testing-muted">{{ nodes[target.index]?.name }}</p>
        <p class="rounded-lg bg-info-bg p-2 text-info">
          {{ nodes[source.index]?.name }} · {{ source.name }} → {{ target.name }}
        </p>
        <p class="text-success">前序来源 · 文本</p>
        <div class="testing-actions justify-end">
          <Button
            size="sm"
            variant="outline"
            @click="
              source = target = undefined;
              panel = FlowPanel.Parameters
            "
            >取消</Button
          >
          <Button size="sm" @click="applyBinding"
            ><TestingActionIcon name="check" />确认绑定</Button
          >
        </div>
      </template>
      <template v-else>
        <h3 class="flex items-center gap-2">
          <TestingActionIcon name="flow-inspector" class="text-muted-foreground" />环节与参数
        </h3>
        <template v-if="node">
          <p class="font-medium">{{ String(selected + 1).padStart(2, '0') }} · {{ node.name }}</p>
          <p class="truncate border-b pb-2 text-muted-foreground" :title="node.reference">
            {{ node.reference }}
          </p>
          <div class="testing-actions">
            <Button
              size="sm"
              :variant="panel === FlowPanel.Parameters ? 'default' : 'outline'"
              @click="panel = FlowPanel.Parameters"
              ><TestingActionIcon name="flow-layer" />参数绑定</Button
            >
            <Button
              size="sm"
              :variant="panel === FlowPanel.Settings ? 'default' : 'outline'"
              @click="panel = FlowPanel.Settings"
              ><TestingActionIcon name="flow-settings" />环节配置</Button
            >
          </div>
          <div
            v-if="
              panel === FlowPanel.Validation || warnings.some(({ index }) => index === selected)
            "
            class="grid gap-1 rounded-lg border border-warning bg-warning-bg p-2 text-warning"
          >
            <p class="flex items-center gap-1.5 font-medium">
              <CircleAlert class="size-4" aria-hidden="true" />{{
                warnings.length ? '参数校验发现问题' : status
              }}
            </p>
            <ul v-if="warnings.length" class="grid gap-1">
              <li
                v-for="issue in warnings.filter(
                  ({ index }) => panel === FlowPanel.Validation || index === selected
                )"
                :key="issue.index + issue.message"
              >
                <button
                  v-if="panel === FlowPanel.Validation"
                  type="button"
                  class="text-left underline"
                  @click="select(issue.index)"
                >
                  {{ issue.message }}
                </button>
                <span v-else>{{ issue.message }}</span>
              </li>
            </ul>
            <Button
              v-if="
                lastMove && warnings.some(({ kind }) => kind === TestFlowIssueKind.ForwardOutput)
              "
              size="sm"
              class="mt-1"
              @click="restore"
            >
              <TestingActionIcon name="history" />恢复原顺序
            </Button>
          </div>
          <template v-if="panel === FlowPanel.Parameters">
            <h4 class="font-medium">输入参数</h4>
            <div
              v-for="name in node.inspection?.inputs"
              :key="name"
              class="grid gap-1 rounded-lg border bg-background p-2"
            >
              <label class="testing-field"
                >{{ name }}
                <select
                  class="testing-select border-info bg-info-bg text-info"
                  :value="reference(bindingValue(name))"
                  @change="selectUpstream(name, $event)"
                >
                  <option value="">自动使用同名变量或本轮输入</option>
                  <option
                    v-if="
                      reference(bindingValue(name)) &&
                      !upstream.some((output) => output.name === reference(bindingValue(name)))
                    "
                    :value="reference(bindingValue(name))"
                  >
                    {{ reference(bindingValue(name)) }} · 检查来源
                  </option>
                  <option v-for="item in upstream" :key="item.name" :value="item.name">
                    {{ String(item.index + 1).padStart(2, '0') }} · {{ item.label }} ·
                    {{ item.name }}
                  </option>
                </select>
              </label>
              <p v-if="bindingValue(name)" class="break-all text-info">
                {{ bindingValue(name) }} → {{ name }}
              </p>
            </div>
            <p v-if="!node.inspection?.inputs.length" class="testing-muted">此环节未声明输入。</p>
            <h4 class="font-medium">声明输出</h4>
            <div
              v-if="node.inspection?.outputs.length"
              class="grid gap-1 rounded-lg border bg-background p-2"
            >
              <Button
                v-for="name in node.inspection.outputs"
                :key="name"
                size="xs"
                variant="ghost"
                class="justify-start text-info"
                @click="output(selected, name)"
                >{{ name }} →</Button
              >
            </div>
            <p v-else class="testing-muted">此环节未声明输出。</p>
          </template>
          <div class="grid gap-2 rounded-lg border bg-background p-2">
            <p class="font-medium">调整次序或替换引用</p>
            <div class="testing-actions gap-1">
              <Button
                size="xs"
                variant="outline"
                aria-label="上移环节"
                :disabled="selected === 0"
                @click="move(selected, selected - 1)"
                ><ArrowUp aria-hidden="true" />上移</Button
              >
              <Button
                size="xs"
                variant="outline"
                aria-label="下移环节"
                :disabled="selected === members.length - 1"
                @click="move(selected, selected + 1)"
                ><TestingActionIcon name="flow-down" />下移</Button
              >
              <Button size="xs" variant="outline" @click="openPicker(selected, true)"
                ><TestingActionIcon name="flow-replace" />替换用例</Button
              >
              <Button
                v-if="panel === FlowPanel.Settings"
                size="xs"
                variant="outline"
                @click="emit('edit', selected)"
                >编辑环节</Button
              >
              <Button
                size="xs"
                variant="ghost"
                class="text-danger"
                aria-label="删除环节"
                @click="remove"
                ><TestingActionIcon name="flow-delete" />移除环节</Button
              >
            </div>
          </div>
        </template>
        <details :open="!nodes.length || undefined" class="rounded-lg border p-2">
          <summary class="cursor-pointer font-medium">流程设置</summary>
          <div class="mt-2"><slot name="details" /></div>
        </details>
      </template>
    </aside>
  </div>
</template>

<style scoped>
@media (min-width: 980px) {
  .flow-workspace {
    grid-template-columns: minmax(0, 1fr) minmax(250px, 26%);
    min-height: max(560px, calc(100dvh - 155px));
  }
}
</style>
