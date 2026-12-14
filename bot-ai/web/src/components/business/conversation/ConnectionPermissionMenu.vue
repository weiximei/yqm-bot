<script setup lang="ts">
/** Bot 与 Agent 共用的原生权限菜单。进入对话时探测，选择后由父级绑定到下一轮任务。
 * 当前对话按连接及模型共享探测，离开时取消未完成的请求。无公开方法和插槽。
 * @example
 * import ConnectionPermissionMenu from '@/components/business/conversation/ConnectionPermissionMenu.vue'
 * // 模板：<ConnectionPermissionMenu :conversation-id="id" :targets="targets" :selections="selections" label="权限模式" @select="selectPermission" />
 */
import { computed, ref, shallowReactive, watch } from 'vue'
import { Check, ChevronDown, Shield } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import {
  readAIPermissions,
  type PermissionCatalog,
  type PermissionChoice,
  type PermissionTarget
} from '@/services/ai-permissions'

/** 父级提供当前可用连接及其下一轮选项。 */
const props = withDefaults(
  defineProps<{
    /** 当前对话身份，Bot 未建立历史时为空串。 */ conversationId: string
    /** 对话可见且已确定身份时预读，默认可预读。 */ active?: boolean
    /** 一个会话的连接，或群聊当前成员的连接。 */ targets: readonly PermissionTarget[]
    /** 按目标 ID 保存的当前选择和显示文案。 */ selections: Readonly<
      Record<string, PermissionChoice | undefined>
    >
    /** 触发按钮的可访问名称。 */ label: string
    /** 正在提交或执行，暂不编辑下一轮的权限。 */ disabled?: boolean
    /** 是否显示菜单按钮，默认显示。隐藏按钮时保留当前对话的探测。 */ visible?: boolean
  }>(),
  { active: true, visible: true }
)

/** 执行任务的父级负责保留选择。 */
const emit = defineEmits<{
  /** 当前连接以及下一轮明确选择的值，空值恢复工具规则。 */
  select: [target: PermissionTarget, selection?: PermissionChoice]
}>()

/** 当前菜单的可见状态。 */ const open = ref(false)
/** 从群成员中选定的编辑目标。 */ const targetId = ref('')
/** 本机对当前连接及模型的探测状态。 */
enum ProbeState {
  /** 等待读取或正在建立临时会话。 */ Loading = 'loading',
  /** 已取得原生权限列表，可能为空。 */ Ready = 'ready',
  /** 请求失败，可显式重试。 */ Failed = 'failed'
}
/** 探测成功才携带工具提供的列表。 */
type PermissionProbe =
  | { state: ProbeState.Loading | ProbeState.Failed }
  | { state: ProbeState.Ready; catalog: PermissionCatalog }

/** 当前对话的有界探测队列，切换时取消整批。 */
interface ProbeBatch {
  /** 对话及连接上下文的取消信号。 */ controller: AbortController
  /** 等待探测的连接和模型键。 */ queue: string[]
  /** 正在从同一队列取任务的执行数。 */ workers: number
}

/** 一次对话允许的并行探测数，与本机服务共享的探测额度一致。 */
const parallelProbes = 2
/** 当前对话内按连接和模型去重的探测结果。 */
const probes = shallowReactive(new Map<string, PermissionProbe>())
/** 当前对话及配置的探测队列，未激活时为空。 */
let batch: ProbeBatch | undefined

/** 生成等效探测键；同品牌的命名连接或模型覆盖各自读取。
 * @param target 要探测的会话或群成员连接。
 * @returns 本次探测所依赖的固定键。
 */
function connectionKey(target: PermissionTarget): string {
  return JSON.stringify([target.provider, target.connectionId ?? '', target.model ?? ''])
}

/** 同一会话中共享连接和模型的成员只占一个探测。 */
const connections = computed(
  () => new Map(props.targets.map((entry) => [connectionKey(entry), entry]))
)
/** 只在实际探测条件变化时重启，忽略普通渲染和群成员重新排序。 */
const connectionScope = computed(() => JSON.stringify([...connections.value.keys()].sort()))
/** 单个目标直接使用，多目标需要先选成员。 */
const target = computed(() =>
  props.targets.length === 1
    ? props.targets[0]
    : props.targets.find((entry) => entry.id === targetId.value)
)
/** 当前菜单行对应的下一轮选择。 */
const current = computed(() => target.value && props.selections[target.value.id])
/** 当前菜单编辑对象对应的预读状态。 */
const probe = computed(() => target.value && probes.get(connectionKey(target.value)))
/** 可供当前成员选择的最新列表。 */
const catalog = computed(() =>
  probe.value?.state === ProbeState.Ready ? probe.value.catalog : undefined
)

/** 顺序处理同一执行者拿到的连接，限制整批的并行读取，跳过已离开的对话。
 * @param work 创建时绑定到当前对话的探测队列。
 * @returns 队列为空、达并行上限或当前对话取消后完成。
 */
async function drain(work: ProbeBatch): Promise<void> {
  const { signal } = work.controller
  if (signal.aborted || work.workers >= parallelProbes) return
  work.workers++
  try {
    while (!signal.aborted) {
      const key = work.queue.shift()
      if (key === undefined) break
      const connection = connections.value.get(key)
      if (!connection) continue
      try {
        const result = await readAIPermissions(connection, signal)
        if (signal.aborted) return
        probes.set(key, { state: ProbeState.Ready, catalog: result })
        if (!result.options.length) {
          for (const entry of props.targets) {
            if (connectionKey(entry) === key && props.selections[entry.id]) emit('select', entry)
          }
        }
      } catch {
        if (!signal.aborted) probes.set(key, { state: ProbeState.Failed })
      }
    }
  } finally {
    work.workers--
  }
}

/** 将当前菜单中失败的连接重新放入本对话的队列。
 * @returns 立即读取或交给已有执行者处理后完成。
 */
async function retry(): Promise<void> {
  if (!batch || !target.value || probe.value?.state !== ProbeState.Failed) return
  const key = connectionKey(target.value)
  probes.set(key, { state: ProbeState.Loading })
  batch.queue.unshift(key)
  await drain(batch)
}

watch(
  [() => props.active, () => props.conversationId, connectionScope],
  async ([active], _previous, onCleanup) => {
    open.value = false
    targetId.value = ''
    probes.clear()
    batch = undefined
    if (active === false || !connections.value.size) return
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    const queue = [...connections.value.keys()]
    for (const key of queue) probes.set(key, { state: ProbeState.Loading })
    const work = { controller, queue, workers: 0 }
    batch = work
    await Promise.all(
      Array.from({ length: Math.min(parallelProbes, queue.length) }, () => drain(work))
    )
  },
  { immediate: true }
)
watch(open, (visible) => {
  if (!visible) targetId.value = ''
})
watch(
  () => props.visible,
  (visible) => {
    if (visible === false) open.value = false
  }
)
</script>

<template>
  <DropdownMenu v-if="visible !== false && targets.length" v-model:open="open">
    <DropdownMenuTrigger as-child>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        class="gap-1 text-muted-foreground"
        :aria-label="label"
        :disabled="disabled"
      >
        <Shield aria-hidden="true" />{{
          targets.length === 1 ? (current?.label ?? '工具默认') : '成员权限'
        }}<ChevronDown aria-hidden="true" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="start" class="max-h-80 max-w-72 overflow-y-auto">
      <DropdownMenuLabel>{{ target?.name ?? label }}</DropdownMenuLabel>
      <template v-if="!target">
        <DropdownMenuItem
          v-for="entry in targets"
          :key="entry.id"
          @select.prevent="targetId = entry.id"
        >
          {{ entry.name
          }}<span v-if="selections[entry.id]" class="ml-auto text-muted-foreground">{{
            selections[entry.id]?.label
          }}</span>
        </DropdownMenuItem>
      </template>
      <template v-else>
        <DropdownMenuItem v-if="targets.length > 1" @select.prevent="targetId = ''"
          >返回成员列表</DropdownMenuItem
        >
        <DropdownMenuItem
          role="menuitemradio"
          :aria-checked="!current"
          @select="emit('select', target)"
        >
          <Check :class="!current ? '' : 'invisible'" aria-hidden="true" />工具默认
        </DropdownMenuItem>
        <DropdownMenuLabel
          v-if="!probe || probe.state === ProbeState.Loading"
          class="text-xs text-muted-foreground"
          >正在读取权限模式…</DropdownMenuLabel
        >
        <template v-else-if="probe.state === ProbeState.Failed">
          <DropdownMenuLabel class="text-xs text-muted-foreground"
            >暂时无法读取权限模式。</DropdownMenuLabel
          >
          <DropdownMenuItem @select.prevent="retry">重试读取权限模式</DropdownMenuItem>
        </template>
        <DropdownMenuLabel
          v-else-if="!catalog?.options.length"
          class="text-xs text-muted-foreground"
        >
          该连接沿用工具自己的权限规则。工具请求授权时，可在当前对话处理。
        </DropdownMenuLabel>
        <template v-else>
          <DropdownMenuItem
            v-for="option in catalog.options"
            :key="option.value"
            role="menuitemradio"
            :aria-checked="
              current?.optionId === catalog.optionId && current?.value === option.value
            "
            @select="
              emit('select', target, {
                optionId: catalog.optionId,
                value: option.value,
                label: option.label
              })
            "
          >
            <Check
              :class="
                current?.optionId === catalog.optionId && current?.value === option.value
                  ? ''
                  : 'invisible'
              "
              aria-hidden="true"
            />
            <span class="min-w-0 whitespace-normal">
              {{ option.label }}
              <small v-if="option.description" class="block text-muted-foreground">{{
                option.description
              }}</small>
            </span>
          </DropdownMenuItem>
          <DropdownMenuLabel class="text-xs text-muted-foreground"
            >发送时由工具确认所选模式。</DropdownMenuLabel
          >
        </template>
      </template>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
