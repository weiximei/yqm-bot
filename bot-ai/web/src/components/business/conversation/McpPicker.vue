<script setup lang="ts">
/** 多入口本轮工具选择器。父级控制目标与选择，切换身份立即撤下旧预览，不操作正文和附件。
 * 暴露 menu 供 CliCommandMenu 按 / 展开，预览失败时停止提供工具，退出时取消请求并清除选择。
 * @example
 * import McpPicker from '@/components/business/conversation/McpPicker.vue'
 * // const picker = useTemplateRef('picker')
 * // <McpPicker ref="picker" v-model="selection" :target="{ ownerId: bot.id }" />
 * // <CliCommandMenu v-model="draft" :mcp-menu="picker?.menu"><ConversationTextInput v-model="draft" /></CliCommandMenu>
 */
import { computed, ref, shallowRef, watch, onScopeDispose } from 'vue'
import { SelectionMode, type SkillTarget, type SkillSelection } from '@/services/skill-center'
import {
  mcpRead,
  previewSchema,
  McpReason,
  type McpSelection,
  type McpItem
} from '@/services/mcp-center'
import type { McpMenu } from './conversation-actions'
import McpStatusDot from './McpStatusDot.vue'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverAnchor } from '@/components/ui/popover'
/** 已确认业务身份，成员只提供 ID 和展示名。 */
const props = defineProps<{
  /** 明确选择的 Skill 版本，只用于依赖提示。 */ skill?: SkillSelection
  /** 所属会话。 */ target: SkillTarget
  /** 群成员，单人省略。 */ members?: {
    /** 成员身份。 */ id: string
    /** 显示名。 */ name: string
  }[]
  /** 发送期间禁止变更。 */ disabled?: boolean
  /** 主任务和群聊默认无工具。 */ manual?: boolean
}>()
/** 本轮选择，由入口在受理后释放。 */
const selected = defineModel<McpSelection>()
/** 预览在每次目标变化后替换。 */
const preview = shallowRef<ReturnType<typeof previewSchema.parse>>()
/** 请求失败时隐藏过期项。 */
const error = ref(false)
/** 手选的工具范围被服务端修订后须重新选择，避免悄悄扩大授权。 */
const changed = ref(false)
/** 弹层定位及关闭时恢复输入焦点的文本域。 */
const anchor = shallowRef<HTMLTextAreaElement>()
/** 选择器只由当前会话的斜杠操作打开。 */
const open = ref(false)
/** 同一时刻只保留一次范围读取。 */
const loading = ref(false)
/** 手动刷新序号。 */
const reload = ref(0)
/** 明确的不可用原因。 */
const reasons: Record<McpReason, string> = {
  [McpReason.Disabled]: '服务已停用',
  [McpReason.Scope]: '项目、连接或执行者未授权',
  [McpReason.Check]: '请重新检查服务器',
  [McpReason.Auth]: '请更新凭据'
}
/** 候选按实际接收者和服务分组。 */
const entries = computed(() =>
  (preview.value?.entries ?? [])
    .filter((entry) => !entry.packageId || !entry.reason || props.skill?.items?.length)
    .map((entry) => ({
      ...entry,
      reasonText: entry.reason
        ? reasons[entry.reason]
        : entry.tools.length
          ? undefined
          : '没有可用工具'
    }))
)
/** 当前有效子集，全部移除时保持关闭。 */
const items = computed(() =>
  selected.value?.mode === SelectionMode.None
    ? []
    : (selected.value?.items ?? (props.manual ? [] : entries.value.filter((e) => !e.reasonText)))
)
/** 依赖按成员及稳定 ID 逐一核对。已删除或重建的服务不能靠同名匹配。 */
const gaps = computed(() =>
  (preview.value?.requirements ?? []).flatMap((need) => {
    const entry = entries.value.find(
      (e) =>
        e.memberId === need.memberId &&
        (e.serverId === need.serverId ||
          'platform_' + e.serverId.replaceAll('-', '') === need.serverId)
    )
    const selectedItem = items.value.find(
      (i) => i.memberId === need.memberId && i.serverId === entry?.serverId
    )
    if (selectedItem && (!need.tool || selectedItem.tools.includes(need.tool))) return []
    const member = props.members?.find((m) => m.id === need.memberId)?.name
    return [[member, entry?.name ?? '请重新绑定服务器', need.tool].filter(Boolean).join(' · ')]
  })
)
/** 当前工具总数。 */
const count = computed(() => items.value.reduce((n, item) => n + item.tools.length, 0))
/** 只重读本机快照，不启动本地程序。范围不变时保留手选工具。 */
function refresh(): void {
  if (!loading.value && !props.disabled) reload.value++
}

/** 使用实际发起命令的文本域定位面板，发送期间忽略过期操作。
 * @param field 当前编辑器的正文输入框。
 */
function openPanel(field: HTMLTextAreaElement): void {
  if (props.disabled || !field.isConnected) return
  anchor.value = field
  open.value = true
}

/** 服务器快捷引用限单一目标，避免用一个名称覆盖多位成员的选择。 */
const menu = computed<McpMenu | undefined>(() => {
  if (props.disabled) return undefined
  const selection = selected.value
  const closed = selection?.mode === SelectionMode.None
  const canReference = !loading.value && (!props.manual || props.members?.length === 1)
  // 发送契约只允许快捷引用与同一服务器的显式选择共存。
  const selectedIds = new Set(selection?.items?.map((item) => item.serverId))
  const servers = canReference
    ? entries.value.map((entry) => ({
        name: entry.name,
        insert: '$mcp:platform_' + entry.serverId.replaceAll('-', ''),
        reason: entry.reasonText,
        conflict:
          closed ||
          selectedIds.size > 1 ||
          (selectedIds.size === 1 && !selectedIds.has(entry.serverId))
            ? '请先在 /mcp 调整本轮工具'
            : undefined
      }))
    : []
  let description = '本轮工具 · ' + count.value + ' 个'
  if (error.value) description = '预览不可用'
  else if (loading.value) description = '正在读取…'
  else if (closed) description = '本轮关闭'
  const showInList = entries.value.length > 0 || gaps.value.length > 0 || error.value
  return { showInList, description, servers, refresh, open: openPanel }
})
defineExpose({ menu })

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) open.value = false
  }
)
watch(
  [
    () => JSON.stringify([props.target, props.members]),
    () => JSON.stringify(props.skill?.items),
    reload
  ],
  async ([identity], [prior], cleanup) => {
    const controller = new AbortController()
    cleanup(() => controller.abort())
    if (prior !== identity) {
      open.value = false
      changed.value = false
      if (prior) selected.value = undefined
      preview.value = undefined
    }
    loading.value = true
    error.value = false
    try {
      const next = await mcpRead('/resolve', previewSchema, controller.signal, {
        target: props.target,
        skillSelection: props.skill?.items?.length ? props.skill : undefined,
        members: props.members?.map((v) => v.id)
      })
      if (!controller.signal.aborted) {
        preview.value = next
        const current = selected.value
        if (current?.mode === SelectionMode.Explicit && current.previewId !== next.previewId) {
          changed.value = true
          selected.value = { mode: SelectionMode.None }
        } else if (!props.manual && (!current || current.mode === SelectionMode.Inherit)) {
          if (current?.previewId !== next.previewId)
            selected.value = entries.value.length
              ? { mode: SelectionMode.Inherit, previewId: next.previewId }
              : undefined
        }
      }
    } catch {
      if (!controller.signal.aborted) {
        error.value = true
        preview.value = undefined
        selected.value = { mode: SelectionMode.None }
      }
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  },
  { immediate: true }
)
watch(selected, (value) => {
  if (value?.mode !== SelectionMode.None) changed.value = false
  if (!value && !props.manual && preview.value && entries.value.length)
    selected.value = { mode: SelectionMode.Inherit, previewId: preview.value.previewId }
})
onScopeDispose(() => {
  selected.value = undefined
})
/** 切换工具，避免把展示字段传入发送契约。
 * @param entry 当前服务。
 * @param tool 工具原名。
 */
function toggle(entry: McpItem, tool: string) {
  const next: McpItem[] = []
  for (const { memberId, serverId, revision, tools } of entries.value) {
    const prior =
      items.value.find((v) => v.memberId === memberId && v.serverId === serverId)?.tools ?? []
    const chosen = tools.filter((k) =>
      k === tool && memberId === entry.memberId && serverId === entry.serverId
        ? !prior.includes(k)
        : prior.includes(k)
    )
    if (chosen.length) next.push({ memberId, serverId, revision, tools: chosen })
  }
  selected.value = next.length
    ? { mode: SelectionMode.Explicit, previewId: preview.value?.previewId, items: next }
    : { mode: SelectionMode.None }
}
</script>
<template>
  <span v-if="gaps.length" role="status" class="block break-all text-xs text-danger"
    >Skill 缺少 {{ gaps.join('、') }}，请用 /mcp 补选工具或移除 Skill</span
  >
  <Popover v-model:open="open">
    <PopoverAnchor v-if="anchor" :reference="anchor" class="hidden" />
    <PopoverContent
      side="top"
      align="start"
      aria-label="本轮 MCP 工具"
      class="scrollbar-visible scrollbar-slim max-h-[min(55dvh,var(--reka-popover-content-available-height))] w-96 max-w-[92vw] space-y-3 overflow-y-auto text-sm"
      @escape-key-down="anchor?.focus({ preventScroll: true })"
    >
      <div class="flex items-center justify-between gap-2">
        <strong>MCP · 本轮工具</strong>
        <button type="button" class="text-xs text-primary" :disabled="loading" @click="refresh">
          重新检查范围
        </button>
      </div>
      <p v-if="loading" role="status">正在读取工具…</p>
      <p v-else-if="error" role="status">暂时无法读取 MCP，本轮已关闭。请重新检查范围。</p>
      <p v-else-if="!entries.length" class="text-muted-foreground">请先在设置中添加 MCP 服务器。</p>
      <template v-else>
        <p v-if="changed" class="text-xs text-warning" role="status">
          工具范围已变化，本轮已关闭，请重新选择。
        </p>
        <section
          v-for="entry in entries"
          :key="entry.serverId + (entry.memberId ?? '')"
          class="space-y-1 border-t pt-2"
        >
          <div class="flex items-center gap-2">
            <strong class="min-w-0 break-all font-medium"
              >{{ members?.find((m) => m.id === entry.memberId)?.name }} {{ entry.name }}</strong
            >
            <McpStatusDot :reason="entry.reasonText" />
          </div>
          <p v-if="entry.reasonText" class="text-xs text-muted-foreground">
            {{ entry.reasonText }}
          </p>
          <template v-else>
            <label
              v-for="tool in entry.tools"
              :key="tool"
              class="flex items-center gap-2 break-all text-xs"
            >
              <input
                type="checkbox"
                class="accent-primary"
                :checked="
                  items.some(
                    (v) =>
                      v.memberId === entry.memberId &&
                      v.serverId === entry.serverId &&
                      v.tools.includes(tool)
                  )
                "
                @change="toggle(entry, tool)"
              />{{ tool }}
            </label>
          </template>
        </section>
        <div class="flex justify-between">
          <Button
            type="button"
            size="sm"
            variant="outline"
            @click="selected = { mode: SelectionMode.None }"
            >本轮关闭</Button
          >
          <Button
            type="button"
            size="sm"
            @click="
              selected = manual
                ? undefined
                : { mode: SelectionMode.Inherit, previewId: preview?.previewId }
            "
            >恢复默认</Button
          >
        </div>
      </template>
    </PopoverContent>
  </Popover>
</template>
