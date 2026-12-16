<script setup lang="ts">
/** 主 Bot 私有输入卡。正文、可选提及与技能由主对话持有，默认插槽接入工具栏。
 * 仅展开补全时读取 Agent，切换目标或退出时取消旧请求。发送与文件选择交由父级处理。
 */
import type { McpSelection } from '@/services/mcp-center'
import McpPicker from '@/components/business/conversation/McpPicker.vue'
import { computed, nextTick, ref, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { Bot, FilePlus2, MessagesSquare, Terminal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import ConversationComposer from '@/components/business/conversation/ConversationComposer.vue'
import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
import CliCommandMenu from '@/components/business/conversation/CliCommandMenu.vue'
import SkillPicker from '@/components/business/conversation/SkillPicker.vue'
import { listBotConversations } from '@/services/bots'
import {
  TargetKind,
  centerRead,
  skillTarget,
  targetList,
  type DispatchTarget,
  type SkillSelection
} from '@/services/skill-center'
import { BotKind, type BotEntry, type BotHistoryConversation } from '../../types'

/** 页面控制可见性、发送锁与补充模式。 */
const props = defineProps<{
  /** 首页已读取的完整轻量目录。 */ catalog: readonly BotEntry[]
  /** 仅当前可见时接收补全。 */ active: boolean
  /** 等待主对话受理期间锁住提交内容。 */ disabled: boolean
  /** 补充已有任务时沿用原执行者。 */ amending: boolean
}>()
/** 当前已点名的执行者提供本轮工具菜单。 */
const mcpPicker = useTemplateRef('mcpPicker')
/** 当前用户草稿。 */
const draft = defineModel<string>({ required: true })
/** 只有用户主动提及时才绑定具体目标。 */
const recipient = defineModel<DispatchTarget>('recipient')
/** 绑定于当前明确目标的可选版本。 */
const skill = defineModel<SkillSelection>('skill')
/** 用户明确交给接收者的工具。 */
const mcp = defineModel<McpSelection>('mcp')
/** 分别请求提交草稿与打开文件选择。 */
const emit = defineEmits<{
  /** 没有待确认候选时提交。 */ send: []
  /** 用户选择文件入口。 */ browse: []
}>()
/** 工具栏可手动展开或关闭列表。 */
defineSlots<{
  /** 操作按钮及发送区。 */ default(props: {
    /** 切换列表。 */ toggle: () => void
    /** 列表是否可见。 */ open: boolean
  }): unknown
}>()
/** 一项真实可派发的对话或本地附件入口。 */
interface Option {
  /** 主显示名。 */ label: string
  /** 展示类型，同时用于过滤。 */ category: string
  /** 文件入口无派发对象。 */ target?: DispatchTarget
}
/** 输入位置和查询文本。按钮展开时不替换选区。 */
const mention = ref<{
  /** 临时提及起点，按钮展开时省略。 */ start?: number
  /** 光标对应的 UTF-16 下标。 */ end: number
  /** 不含 @ 的过滤词。 */ query: string
}>()
/** 与普通对话共用的输入卡根元素。 */
const composer = ref<InstanceType<typeof ConversationComposer>>()
/** 菜单和高亮项的无障碍关联前缀。 */
const listId = useId()
/** 当前候选在过滤结果中的下标。 */
const highlighted = ref(0)
/** 选中目标的显示名称，随用户确认而固定。 */
const label = ref('')
/** 可用的 Agent 文字会话，服务过滤已归档与终端。 */
const agents = shallowRef<Option[]>([])
/** 按目标刷新会话摘要，默认会话保持空 ID。 */
const threads = shallowRef<BotHistoryConversation[]>([])
/** 目录读取期间按回车不会提前提交。 */
const loading = ref(false)
/** 读取失败仅影响对应候选。 */
const error = ref('')
/** 打开到关闭只请求一次，输入过滤词时复用结果。 */
const open = computed(() => !!mention.value)
watch(open, async (show, _, cleanup) => {
  agents.value = []
  error.value = ''
  loading.value = show
  if (!show) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    const items = await centerRead('/targets', targetList, controller.signal)
    if (controller.signal.aborted) return
    agents.value = items
      .filter((item) => item.target.kind === TargetKind.Agent)
      .flatMap(({ label, target }) => [
        { label, category: 'Agent', target },
        {
          label,
          category: '新Agent',
          target: { kind: TargetKind.Agent, ownerId: target.ownerId, newConversation: true }
        }
      ])
  } catch {
    if (!controller.signal.aborted) error.value = 'Agent 读取失败，请重新打开列表'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
})
/** 依赖已选主体，切换会话本身无需重读列表。 */
const owner = computed(() =>
  recipient.value?.kind === TargetKind.Agent ? undefined : recipient.value?.ownerId
)
/** 读取目标历史失败时仍可使用默认会话。 */
const threadError = ref('')
watch(owner, async (id, _, cleanup) => {
  threads.value = []
  threadError.value = ''
  if (!id) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    const rows = await listBotConversations(id, controller.signal)
    if (!controller.signal.aborted) threads.value = rows
  } catch {
    if (!controller.signal.aborted) threadError.value = '历史会话读取失败，当前使用默认会话'
  }
})
/** 按目录身份展开整群和指定成员，保留同名目标的独立身份。 */
const options = computed(() => {
  const items: Option[] = []
  const counts = new Map<string, number>()
  for (const item of props.catalog) counts.set(item.name, (counts.get(item.name) ?? 0) + 1)
  const names = new Map(
    props.catalog.map((item) => [
      item.id,
      counts.get(item.name) === 1 ? item.name : item.name + ' · ' + item.id.slice(0, 8)
    ])
  )
  for (const item of props.catalog) {
    const group = item.kind === BotKind.Group
    const target = { kind: group ? TargetKind.Group : TargetKind.Bot, ownerId: item.id }
    const display = names.get(item.id) ?? item.name
    items.push({ label: display, category: group ? '群聊' : 'Bot', target })
    if (group)
      for (const member of item.members) {
        const name = names.get(member)
        if (name)
          items.push({
            label: display + ' · ' + name,
            category: '群成员',
            target: { ...target, memberIds: [member] }
          })
      }
  }
  items.push(...agents.value, { label: '添加文档或图片', category: '文件' })
  const query = mention.value?.query.normalize('NFKC').toLowerCase().trim() ?? ''
  return items.filter(
    (item) =>
      (!item.target && 'file'.startsWith(query)) ||
      (item.category + item.label).normalize('NFKC').toLowerCase().includes(query)
  )
})
/** 离开页面、提交或补充已有任务时释放列表。 */
watch(() => [props.active, props.disabled, props.amending], close)
/** 只关闭临时补全，保留用户已经输入的原文。 */
function close(): void {
  mention.value = undefined
}
/** 取回卡片内的原生文本域，供恢复选区使用。
 * @returns 已挂载时返回当前正文输入框。
 */
function textarea(): HTMLTextAreaElement | undefined {
  return composer.value?.$el.querySelector('textarea')
}
/** 手动展开时以当前光标为基准，重复点击收起。 */
function toggle(): void {
  if (open.value) return close()
  const input = textarea()
  if (!input || props.disabled || props.amending) return
  input.focus()
  highlighted.value = 0
  mention.value = { end: input.selectionStart, query: '' }
}
/** 按单聊的输入法与邮件边界检测光标前提及，整段粘贴及已写完的文字命令保留原文。
 * @param event 正文输入或组合输入结束。
 */
function track(event: Event): void {
  if (props.amending || props.disabled || !(event.target instanceof HTMLTextAreaElement)) return
  if (event instanceof InputEvent && event.isComposing) return
  if (event instanceof InputEvent && event.inputType?.startsWith('insertFrom')) return close()
  const end = event.target.selectionStart
  const before = event.target.value.slice(0, end)
  const match = /[@＠]([^@＠\s]{0,40})$/.exec(before)
  if (!match || (match.index && /[\w.]/.test(before[match.index - 1]))) return close()
  highlighted.value = 0
  mention.value = { start: match.index, end, query: match[1] }
}
/** 回车或鼠标确认同一候选，移除临时片段并恢复原插入点。
 * @param item 已过滤的候选。
 * @returns 完成草稿与焦点同步。
 */
async function choose(item: Option): Promise<void> {
  const range = mention.value
  if (!range || props.disabled) return
  if (range.start !== undefined)
    draft.value = draft.value.slice(0, range.start) + draft.value.slice(range.end)
  close()
  if (item.target) {
    recipient.value = item.target
    label.value = item.category + ' · ' + item.label
    skill.value = undefined
    mcp.value = undefined
  } else emit('browse')
  await nextTick()
  const input = textarea()
  input?.focus()
  const caret = range.start ?? range.end
  input?.setSelectionRange(caret, caret)
}
/** 菜单展开期间方向键循环切换，回车确认，组合输入留给系统。
 * @param event 文本框的原生捕获事件。
 * @returns 选中后等待焦点恢复，其他按键立即返回。
 */
async function keydown(event: KeyboardEvent): Promise<void> {
  if (
    !(event.target instanceof HTMLTextAreaElement) ||
    !open.value ||
    event.isComposing ||
    event.keyCode === 229
  )
    return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    return close()
  }
  if (
    event.key === 'ArrowLeft' ||
    event.key === 'ArrowRight' ||
    event.key === 'Home' ||
    event.key === 'End'
  )
    return close()
  if (event.key === 'Enter' && !event.shiftKey) {
    event.preventDefault()
    const item = options.value[highlighted.value]
    if (item) await choose(item)
    return
  }
  const count = options.value.length
  if (!count || !['ArrowDown', 'ArrowUp'].includes(event.key)) return
  event.preventDefault()
  highlighted.value = (highlighted.value + (event.key === 'ArrowDown' ? 1 : -1) + count) % count
  document.getElementById(listId + '-' + highlighted.value)?.scrollIntoView({ block: 'nearest' })
}
/** 切换对话后重新核验技能目录，清空时还原自动安排。
 * @param target 派发目标或空值。
 */
function changeTarget(target?: DispatchTarget): void {
  recipient.value = target
  skill.value = undefined
  mcp.value = undefined
  close()
}
/** 按服务返回的会话身份修改派发目标。
 * @param event 用户变更目标会话的原生事件。
 */
function selectThread(event: Event): void {
  if (recipient.value && event.target instanceof HTMLSelectElement)
    changeTarget({ ...recipient.value, conversationId: event.target.value || undefined })
}
</script>
<template>
  <ConversationComposer ref="composer" class="bot-composer-surface" @keydown.capture="keydown">
    <div v-if="open" :id="listId" role="listbox" aria-label="选择 @ 对话" class="bot-member-picker">
      <div class="min-h-0 overflow-y-auto px-2 py-1">
        <Button
          v-for="(item, index) in options"
          :id="listId + '-' + index"
          :key="[item.category, item.target?.ownerId, item.target?.memberIds?.[0]].join(':')"
          type="button"
          role="option"
          :aria-selected="highlighted === index"
          variant="ghost"
          class="h-9 w-full justify-start gap-2 text-[13px] aria-selected:bg-hover"
          @mousedown.prevent
          @pointermove="highlighted = index"
          @click="choose(item)"
        >
          <component
            :is="
              !item.target
                ? FilePlus2
                : item.target.kind === TargetKind.Bot
                  ? Bot
                  : item.target.kind === TargetKind.Group
                    ? MessagesSquare
                    : Terminal
            "
            :size="16"
          />
          <span class="min-w-0 flex-1 truncate text-left">{{ item.label }}</span>
          <span class="text-xs text-muted-foreground">{{ item.category }}</span>
        </Button>
        <p
          v-if="loading || error || !options.length"
          role="status"
          class="px-3 py-2 text-xs text-muted-foreground"
        >
          {{ loading ? '正在读取 Agent…' : error || '没有匹配的对话' }}
        </p>
      </div>
    </div>
    <div v-if="recipient && !amending" class="flex min-w-0 flex-wrap items-center gap-1 text-xs">
      <Button
        type="button"
        size="sm"
        variant="outline"
        class="max-w-full"
        :disabled="disabled"
        aria-label="取消提及"
        @click="changeTarget()"
        ><span class="truncate">@{{ label }}</span> ×</Button
      >
      <select
        v-if="threads.length"
        aria-label="目标会话"
        :value="recipient.conversationId ?? ''"
        :disabled="disabled"
        class="max-w-full rounded border border-border bg-background px-2 py-1"
        @change="selectThread"
      >
        <option value="">当前默认会话</option>
        <option v-for="row in threads" :key="row.id" :value="row.id">
          会话 {{ row.ordinal + 1 }} · {{ row.messageCount }} 条消息
        </option>
      </select>
      <span v-if="threadError" role="alert">{{ threadError }}</span>
      <McpPicker
        ref="mcpPicker"
        :skill="skill"
        v-if="
          !recipient.newConversation &&
          (recipient.kind !== TargetKind.Group || recipient.memberIds?.length)
        "
        v-model="mcp"
        :target="skillTarget(recipient)"
        :disabled="disabled || !active"
        manual
      />
      <SkillPicker
        v-if="
          !recipient.newConversation &&
          (recipient.kind !== TargetKind.Group || recipient.memberIds?.length)
        "
        v-model="skill"
        :disabled="disabled"
        :target="skillTarget(recipient)"
      />
    </div>
    <CliCommandMenu
      :mcp-menu="mcpPicker?.menu"
      v-model="draft"
      :active="active"
      :disabled="disabled || amending || open"
      :platform-only="!recipient"
      v-slot="{ controls, activeOption }"
    >
      <ConversationTextInput
        v-model="draft"
        class="min-h-6 px-0 text-[13px] leading-5"
        aria-label="给 Bot 发消息"
        aria-autocomplete="list"
        :aria-controls="open ? listId : controls"
        :aria-activedescendant="
          open && options[highlighted] ? listId + '-' + highlighted : activeOption
        "
        :placeholder="amending ? '补充当前任务的要求…' : '输入消息，@ 选择对话或文件，$ 选择技能…'"
        rows="1"
        :maxlength="16000"
        :readonly="disabled"
        @input="track"
        @compositionend="track"
        @click="close"
        @blur="close"
        @send="emit('send')"
      />
    </CliCommandMenu>
    <slot :toggle="toggle" :open="open" />
  </ConversationComposer>
</template>
