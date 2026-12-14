<script setup lang="ts">
/** 编排私有画布。从有序环节和服务诊断绘制顺序与参数连线，选择、插入、重排由父级提交。 */
import { computed, ref, useTemplateRef } from 'vue'
import { ArrowDown, CircleAlert, Minus, Plus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  TestFlowIssueKind,
  type TestFlowMemberInspection,
  type TestMember
} from '@/services/testing-types'
import TestingActionIcon from '../actions/TestingActionIcon.vue'

/** 画布上的业务节点，标题和版本来自当前引用。 */
interface FlowNode {
  /** 本次编辑内稳定的节点键。 */ key: number
  /** 成员名称，缺失时使用用途。 */ name: string
  /** 编号和有效版本。 */ reference: string
  /** 原始成员引用与输入绑定。 */ member: TestMember
  /** 服务提供的输入、输出和校验结果。 */ inspection?: TestFlowMemberInspection
}
/** 从生产环节中选择的输出。 */
interface FlowOutput {
  /** 生产环节下标。 */ index: number
  /** 底层变量名。 */ name: string
}

const props = defineProps<{
  /** 可见节点，顺序与草稿一致。 */ nodes: FlowNode[]
  /** 当前检查的节点位置。 */ selected: number
  /** 当前等待选取输入的输出。 */ output?: FlowOutput
  /** 正在校验、无法校验或需要操作的状态。 */ status: string
  /** 保存和试跑受阻时用警示状态。 */ blocked: boolean
  /** 已达到流程上限。 */ full: boolean
  /** 当前试跑设置锁定写入操作。 */ locked: boolean
  /** 顺序计算的变量来源，空值代表本轮输入或其他赋值。 */
  availableBefore: ReadonlyMap<string, number | null>[]
}>()
const emit = defineEmits<{
  /** 选中环节或将当前输出交给环节。 */ select: [index: number]
  /** 选择输出变量，等候输入环节。 */ output: [index: number, name: string]
  /** 在指定位置插入，省略位置时加到末尾。 */ add: [index?: number]
  /** 在两个节点之间调整顺序。 */ move: [from: number, to: number]
  /** 定位首个校验问题或展开校验详情。 */ validate: []
}>()

/** 顺序列表和画布切换共用节点状态。 */
const list = ref(false)
/** 画布缩放倍率，最低 50%。 */
const zoom = ref(100)
/** 画布缩放以自身宽度适配，不读取页面全局尺寸。 */
const viewport = useTemplateRef<HTMLDivElement>('viewport')
/** 正在拖动且尚未完成重排的节点位置。 */
const dragging = ref<number>()
/** 竖向坐标随环节数量增长，保持 Figma 的节点间距。 */
const firstNode = 82
/** 相邻环节的垂直距离，单位 CSS px。 */
const stride = 144
/** 参数端口相对节点顶边的距离，单位 CSS px。 */
const port = 70
/** 内容高度需包含开始、完成与两端留白。 */
const height = computed(() => Math.max(290, firstNode + props.nodes.length * stride + 40))
/** 仅绘制服务能关联到输出的参数，可用时优先级与运行时的最近前序一致。 */
const edges = computed(() =>
  props.nodes.flatMap(({ inspection, member }, to) => {
    const bindings = {
      ...Object.fromEntries((inspection?.inputs ?? []).map((name) => [name, '{{' + name + '}}'])),
      ...member.bindings
    }
    return Object.entries(bindings).flatMap(([target, value]) =>
      [
        ...new Set([...value.matchAll(/\{\{([A-Za-z_][\w.-]*)\}\}/g)].map((match) => match[1]!))
      ].flatMap((name) => {
        const available = props.availableBefore[to]
        const before = available?.get(name)
        if (before === null) return []
        const from =
          before ??
          props.nodes.findIndex((node, at) => at > to && node.inspection?.outputs.includes(name))
        return from < 0 ? [] : [{ from, to, name, target, blocked: before === undefined }]
      })
    )
  })
)

/** 找到与节点右边缘对齐的参数连线。并行连线使用独立列，保持可区分。
 * @param from 起点环节下标。
 * @param to 终点环节下标。
 * @param lane 当前连线列号。
 * @returns SVG 折线路径。
 */
function wire(from: number, to: number, lane: number): string {
  const x = 660 + 64 + (lane % 6) * 42
  const start = firstNode + from * stride + port
  const end = firstNode + to * stride + port + 16 + (lane % 3) * 6
  return `M 660 ${start} H ${x} V ${end} H 660`
}

/** 设置画布缩放，保持常用倍率边界。
 * @param value 目标百分比。
 */
function setZoom(value: number): void {
  zoom.value = Math.min(150, Math.max(50, value))
}

/** 根据现有视口宽度调整缩放以显示节点和连线。 */
function fit(): void {
  const width = viewport.value?.clientWidth
  if (width) setZoom(Math.min(100, Math.floor(width / 5.2)))
}

/** 仅接受此画布当前正在拖动的环节。
 * @param event HTML 拖动事件。
 * @param index 目标环节下标。
 */
function drop(event: DragEvent, index: number): void {
  event.preventDefault()
  const from = dragging.value
  dragging.value = undefined
  if (from !== undefined && from !== index) emit('move', from, index)
  else if (from === undefined && props.output) emit('select', index)
}

/** 原生拖动输出，确认前不更改绑定。
 * @param event 原生拖动事件。
 * @param index 输出所在节点。
 * @param name 输出变量名。
 */
function beginOutputDrag(event: DragEvent, index: number, name: string): void {
  if (!event.dataTransfer) return
  event.dataTransfer.effectAllowed = 'all'
  event.dataTransfer.setData('text/plain', '')
  emit('output', index, name)
}

/** 拖动开始时暂存内部位置，并让系统使用移动光标。
 * @param event 原生拖动事件。
 * @param index 原环节下标。
 */
function beginDrag(event: DragEvent, index: number): void {
  if (!event.dataTransfer) return
  dragging.value = index
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', '')
}
</script>

<template>
  <section
    aria-label="测试流程画布"
    class="flex min-w-0 flex-col overflow-hidden rounded-xl border bg-card"
  >
    <header class="testing-actions border-b px-2.5 py-1.5">
      <Button size="sm" :disabled="full || locked" @click="emit('add')"
        ><TestingActionIcon name="flow-create" />添加环节</Button
      >
      <Button size="sm" variant="outline" :aria-pressed="list" @click="list = !list">
        <TestingActionIcon name="flow-list" />{{ list ? '画布视图' : '顺序视图' }}
      </Button>
      <div
        class="ml-auto hidden items-center gap-3 text-[11px] text-muted-foreground md:flex"
        aria-hidden="true"
      >
        <span class="flex items-center gap-1.5"><i class="w-4 border-t" />执行顺序</span>
        <span class="flex items-center gap-1.5"
          ><i class="w-4 border-t border-dashed border-info" />参数传递</span
        >
      </div>
    </header>
    <div
      ref="viewport"
      class="flow-viewport relative min-h-[360px] flex-1 overflow-auto bg-background"
      :class="{ 'flow-grid': !list }"
    >
      <div
        class="relative min-w-0"
        :class="list ? 'mx-auto max-w-3xl px-3 py-3' : 'flow-stage'"
        :style="list ? undefined : { '--flow-zoom': zoom / 100, minHeight: height + 'px' }"
      >
        <svg
          v-if="!list"
          class="pointer-events-none absolute inset-0 h-full w-full overflow-visible"
          :viewBox="`0 0 1000 ${height}`"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          <g
            v-for="(edge, lane) in edges"
            :key="`${edge.from}:${edge.to}:${edge.name}:${edge.target}`"
            :class="edge.blocked ? 'text-warning' : 'text-info'"
          >
            <path
              :d="wire(edge.from, edge.to, lane)"
              fill="none"
              stroke="currentColor"
              stroke-dasharray="5 4"
              stroke-width="1.4"
              vector-effect="non-scaling-stroke"
            />
            <circle
              cx="660"
              :cy="firstNode + edge.from * stride + port"
              r="3.5"
              fill="currentColor"
            />
            <circle
              cx="660"
              :cy="firstNode + edge.to * stride + port + 16 + (lane % 3) * 6"
              r="3.5"
              fill="currentColor"
            />
            <text
              :x="724 + (lane % 6) * 42"
              :y="firstNode + ((edge.from + edge.to) * stride) / 2 + port + (lane % 3) * 12"
              text-anchor="middle"
              fill="currentColor"
              class="flow-edge-label"
            >
              {{
                edge.blocked
                  ? '来源已在后序'
                  : edge.name === edge.target
                    ? edge.name
                    : edge.name + ' → ' + edge.target
              }}
            </text>
          </g>
        </svg>
        <div v-if="!list" class="flow-terminal top-5">开始</div>
        <p
          v-if="!nodes.length"
          class="mx-auto my-16 max-w-xs rounded-lg border bg-card p-4 text-center text-muted-foreground"
        >
          还没有环节。添加项目中已保存的用例开始编排。
        </p>
        <ol :class="list ? 'grid gap-2' : 'flow-nodes'">
          <li
            v-for="(node, index) in nodes"
            :key="node.key"
            :class="{ 'flow-node-position': !list }"
          >
            <div v-if="!list" class="flow-sequence" aria-hidden="true">
              <ArrowDown class="size-4" />
            </div>
            <div
              class="flow-card relative min-w-0 rounded-xl border bg-card"
              :class="
                node.inspection?.issues.some(({ kind }) => kind !== TestFlowIssueKind.RunInput)
                  ? 'border-warning'
                  : selected === index
                    ? 'border-primary'
                    : 'border-border'
              "
              @dragover="(dragging !== undefined || output) && $event.preventDefault()"
              @drop="drop($event, index)"
            >
              <button
                type="button"
                :aria-pressed="selected === index"
                :draggable="!locked"
                class="flex w-full min-w-0 items-start gap-2 rounded-t-xl px-2.5 pt-2 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                @click="emit('select', index)"
                @dragstart="beginDrag($event, index)"
                @dragend="dragging = undefined"
              >
                <span
                  class="rounded-md bg-secondary px-2 py-1 tabular-nums text-muted-foreground"
                  :class="{ 'bg-accent text-primary': selected === index }"
                  >{{ String(index + 1).padStart(2, '0') }}</span
                >
                <span class="grid min-w-0 flex-1 gap-0.5">
                  <strong class="truncate text-[13px] font-medium" :title="node.name">{{
                    node.name
                  }}</strong>
                  <span
                    class="truncate text-[11px] text-muted-foreground"
                    :title="node.reference"
                    >{{ node.reference }}</span
                  >
                </span>
                <TestingActionIcon
                  name="flow-document"
                  :class="selected === index ? 'text-primary' : 'text-muted-foreground'"
                />
              </button>
              <p
                class="mx-2.5 my-1 truncate text-[11px] text-muted-foreground"
                :title="node.member.purpose"
              >
                {{ node.member.purpose || (node.member.id ? '用例引用' : '待选择用例') }}
              </p>
              <div
                class="flex min-w-0 items-center justify-between gap-1 border-t px-2.5 py-1 text-[11px] text-info"
              >
                <span
                  v-if="node.inspection?.inputs.length"
                  class="flex min-w-0 items-center gap-1 [&>span:last-child]:truncate"
                  :title="node.inspection.inputs.join('、')"
                  ><TestingActionIcon name="flow-arrow" /><span
                    >输入 {{ node.inspection.inputs.join('、') }}</span
                  ></span
                >
                <span v-else-if="!node.inspection?.outputs.length" class="text-muted-foreground"
                  >无输入或输出</span
                >
                <div class="ml-auto flex min-w-0 items-center gap-1 overflow-x-auto">
                  <button
                    v-for="name in node.inspection?.outputs"
                    :key="name"
                    type="button"
                    class="shrink-0 rounded px-1 hover:bg-info-bg focus-visible:outline-2 focus-visible:outline-ring"
                    :class="{ 'bg-info-bg': output?.index === index && output.name === name }"
                    :disabled="locked"
                    :aria-label="'输出 ' + name"
                    :aria-pressed="output?.index === index && output.name === name"
                    :draggable="!locked"
                    @click="emit('output', index, name)"
                    @dragstart.stop="beginOutputDrag($event, index, name)"
                  >
                    输出 {{ name }} →
                  </button>
                </div>
              </div>
            </div>
            <Button
              v-if="!full && !locked && index < nodes.length - 1"
              size="xs"
              variant="outline"
              class="flow-insert"
              :aria-label="'在第 ' + (index + 1) + ' 个环节之后插入'"
              @click="emit('add', index + 1)"
              ><Plus aria-hidden="true" />在两节点之间插入</Button
            >
          </li>
        </ol>
        <div v-if="!list" class="flow-terminal bottom-5">
          <div v-if="nodes.length" class="flow-sequence" aria-hidden="true">
            <ArrowDown class="size-4" />
          </div>
          完成
        </div>
      </div>
      <div
        v-if="!list"
        class="sticky bottom-2 left-2 m-2 inline-flex items-center rounded-lg border bg-secondary"
      >
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label="缩小画布"
          :disabled="zoom <= 50"
          @click="setZoom(zoom - 10)"
          ><Minus
        /></Button>
        <span class="text-[11px] tabular-nums" aria-live="polite">{{ zoom }}%</span>
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label="放大画布"
          :disabled="zoom >= 150"
          @click="setZoom(zoom + 10)"
          ><Plus
        /></Button>
        <Button size="xs" variant="ghost" @click="fit">适应画布</Button>
      </div>
    </div>
    <footer class="flex min-h-10 items-center justify-between gap-2 border-t px-2.5">
      <p
        class="flex min-w-0 items-center gap-2 text-xs"
        :class="blocked ? 'text-warning' : 'text-muted-foreground'"
        role="status"
      >
        <CircleAlert v-if="blocked" class="size-4 shrink-0" aria-hidden="true" />
        <TestingActionIcon v-else name="check" class="text-success" />{{ status }}
      </p>
      <Button size="xs" variant="ghost" class="text-primary" @click="emit('validate')"
        >查看校验</Button
      >
    </footer>
  </section>
</template>

<style scoped>
.flow-viewport {
  max-height: max(380px, calc(100dvh - 225px));
}
.flow-grid {
  background-image:
    linear-gradient(
      to right,
      color-mix(in oklab, var(--border) 33%, transparent) 1px,
      transparent 1px
    ),
    linear-gradient(
      to bottom,
      color-mix(in oklab, var(--border) 33%, transparent) 1px,
      transparent 1px
    );
  background-size: 24px 24px;
}
.flow-stage {
  min-width: 520px;
  zoom: var(--flow-zoom);
}
.flow-nodes {
  position: relative;
  width: min(52%, 374px);
  margin-left: auto;
  margin-right: 34%;
  padding-top: 82px;
}
.flow-node-position {
  position: relative;
  height: 144px;
}
.flow-nodes .flow-card {
  display: grid;
  grid-template-rows: auto 1fr auto;
  height: 104px;
}
.flow-sequence {
  position: absolute;
  bottom: 100%;
  left: 50%;
  display: flex;
  height: 40px;
  transform: translateX(-50%);
  flex-direction: column;
  align-items: center;
  color: var(--muted-foreground);
}
.flow-node-position:first-child .flow-sequence,
.flow-terminal .flow-sequence {
  height: 30px;
}
.flow-sequence::before {
  width: 1px;
  flex: 1;
  background: currentColor;
  content: '';
}
.flow-terminal {
  position: absolute;
  right: calc(34% + min(26%, 187px));
  transform: translateX(50%);
  min-width: 6rem;
  border: 1px solid var(--border);
  border-radius: 99px;
  padding: 5px;
  background: var(--card);
  text-align: center;
}
.flow-insert {
  margin: 0.25rem auto 0;
  display: flex;
}
.flow-insert:not(:focus-visible) {
  opacity: 0;
}
.flow-node-position:hover .flow-insert,
.flow-node-position:focus-within .flow-insert {
  opacity: 1;
}
@media (hover: none) {
  .flow-insert:not(:focus-visible) {
    opacity: 1;
  }
}
ol:not(.flow-nodes) .flow-insert {
  display: flex;
  opacity: 1;
}
.flow-edge-label {
  font-size: 11px;
  paint-order: stroke;
  stroke: var(--background);
  stroke-width: 5px;
  stroke-linejoin: round;
}
</style>
