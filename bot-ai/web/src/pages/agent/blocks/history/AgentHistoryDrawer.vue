<script setup lang="ts">
/** Agent 历史抽屉，汇合两个工作台的实际对话，支持预览、恢复和经过用户编辑的交接。 */
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onScopeDispose,
  ref,
  shallowRef,
  useTemplateRef,
  watch
} from 'vue'
import {
  Archive,
  ArrowLeft,
  ArrowRightLeft,
  Clock,
  Copy,
  Ellipsis,
  Folder,
  LayoutGrid,
  MessageSquare,
  RotateCcw,
  Search,
  Trash2
} from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'
import HistoryHandoffForm from '@/components/business/conversation/HistoryHandoffForm.vue'
import HistoryPageControls from '@/components/business/conversation/HistoryPageControls.vue'
import { useHistoryPreviewPages } from '@/composables/useHistoryPreviewPages'
import {
  readAgentSessions,
  readAgentTurnPage,
  AgentSessionKind,
  type AgentSession,
  type AgentTurn
} from '@/services/agent'
import {
  HistoryOrder,
  HistoryScope,
  listHistory,
  readHistoryPreview,
  type HistoryCursor,
  type HistoryEntry,
  type HistoryPreview
} from '@/services/conversation-history'
import { aiProviderLabels } from '@/pages/bot/data'
import { AiProvider, BotHistoryRole, BotTurnState } from '@/pages/bot/types'
import type { Workspace } from '@/services/workbench-settings'
import { agentHistoryTurnState } from '../../run-status'
import AgentBrand from '@/components/business/conversation/AgentBrand.vue'

/** 来源决定查看和归档的服务。 */
enum Source {
  /** 现有 Bot 对话。 */ Bot = 'bot',
  /** 独立项目对话。 */ Agent = 'agent'
}
/** 列表中归一的两个工作台会话。 */
interface Row {
  /** 真实历史 ID。 */ id: string
  /** 来源工作台。 */ source: Source
  /** 展示归属。 */ group: string
  /** 保存标题。 */ title: string
  /** 有界正文摘要。 */ summary: string
  /** 厂商品牌。 */ provider: AiProvider
  /** 最近变更 Unix 毫秒。 */ updatedAt: number
  /** 消息数量，若未知则不显示。 */ count?: number
  /** Agent 原记录存在时携带归档与项目。 */ agent?: AgentSession
  /** Bot 原记录，用于回到对应的 Bot。 */ bot?: HistoryEntry
}

/** 当前抽屉可见性由悬浮入口管理。 */
const open = defineModel<boolean>({ required: true })
/** 当前 Agent 的目录以及可复用的宿主动作。 */
const props = defineProps<{
  /** 已保存项目。 */ projects: Workspace[]
  /** 当前登记项目身份，空值为临时对话。 */ project: string
  /** 当前 Agent 的所有可见历史，含归档。 */ sessions: AgentSession[]
  /** Go 确认后打开原对话。 */ locate: (row: Row) => Promise<void>
  /** 更新历史项目归档状态。 */ archive: (id: string, archived: boolean) => Promise<boolean>
  /** 删除由父级发起独立确认。 */ remove: (id: string) => void
}>()
/** 已保存的用户交接进入新的 Agent 标签。 */
const emit = defineEmits<{ /** 进入新会话。 */ handoff: [session: AgentSession] }>()
/** 助手预览使用与 Agent 对话一致的产物渲染。 */
const Reply = defineAsyncComponent(
  () => import('@/components/business/conversation/ChatReplyBody.vue')
)
/** 用户历史维持普通 Markdown，用户正文不会触发产物读取。 */
const Markdown = defineAsyncComponent(
  () => import('@/components/business/bot/BotReplyMarkdown.vue')
)
/** 用户查询当前保存正文。 */ const query = ref('')
/** 全部或当前项目。 */ const scope = ref(HistoryScope.All)
/** 当前时间顺序。 */ const order = ref(HistoryOrder.Recent)
/** 全部 CLI 或一个已知品牌。 */ const provider = ref('')
/** 最近返回的 Bot 搜索结果。 */ const bots = shallowRef<HistoryEntry[]>([])
/** Bot 分页游标。 */ const cursor = ref<HistoryCursor>()
/** 当前 Go 全文检索确认匹配的实际会话。 */
const matches = shallowRef<AgentSession[]>([])
/** 当前正在查看的行。 */ const selected = shallowRef<Row>()
/** 当前会话只加载一页正文，Bot 与 Agent 共用翻页交互。 */
const pages = useHistoryPreviewPages()
const { detail: preview, loading: reading, newerCursors } = pages
/** 正文视口，翻页时定位到当前页首条消息。 */
const previewScroll = useTemplateRef('previewScroll')
/** 从预览进入交接时保留预览记录。 */ const handingOff = ref(false)
/** 列表或操作出现错误的状态。 */ const error = ref('')
/** Bot 搜索是否进行中。 */ const loading = ref(false)
/** 预览或定位操作期间。 */ const busy = ref(false)
/** 历史列表滚动容器。 */ const scroll = useTemplateRef('scroll')
/** 关闭或预览前已读到的滚动位置。 */ let position = 0
/** 自然退出时结束所有后台操作。 */ const life = new AbortController()
onScopeDispose(() => {
  life.abort()
})
/** 工具筛选选项来自业务枚举。 */
const providers = [
  { value: 'all', label: '全部 CLI' },
  ...Object.entries(aiProviderLabels).map(([value, label]) => ({ value, label }))
]
/** 本机日期显示。 */
const time = new Intl.DateTimeFormat('zh-CN', {
  month: 'numeric',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit'
})
/** 查询参数改变时取消之前的搜索，Bot 沿用已有真实后端正文检索。 */
watch(
  [open, query, scope, order, provider, () => props.project],
  ([visible], _old, cleanup) => {
    if (!visible) {
      pages.reset()
      selected.value = undefined
      handingOff.value = false
      return
    }
    const controller = new AbortController()
    const timer = setTimeout(async () => {
      const term = query.value.trim()
      try {
        await Promise.all([
          loadBots(controller.signal),
          term
            ? readAgentSessions(controller.signal, term).then((items) => {
                if (!controller.signal.aborted) matches.value = items
              })
            : Promise.resolve()
        ])
      } catch (failure) {
        if (!controller.signal.aborted)
          error.value = failure instanceof Error ? failure.message : 'Agent 历史查询失败'
      }
    }, 130)
    cleanup(() => {
      clearTimeout(timer)
      controller.abort()
    })
  },
  { immediate: true }
)

/** 恢复侧栏原有滚动位置，关闭时保留筛选和预览。
 * @param element 历史列表可见后传入的 DOM。
 */
watch(scroll, (element) => {
  if (element) element.scrollTop = position
})

/** 读取 Go 的 Bot 历史集合，旧请求无法覆盖新的筛选条件。
 * @param signal 本次查询生命周期。
 * @param after 当前条件下的分页位置。
 * @returns 历史请求完成。
 */
async function loadBots(signal: AbortSignal, after?: HistoryCursor): Promise<void> {
  if (scope.value === HistoryScope.Project && !props.project) {
    bots.value = []
    cursor.value = undefined
    loading.value = false
    return
  }
  error.value = ''
  loading.value = true
  try {
    const result = await listHistory(
      {
        scope: scope.value,
        projectWorkspaceId: scope.value === HistoryScope.Project ? props.project : undefined,
        order: order.value,
        query: query.value.trim(),
        provider: Object.values(AiProvider).find((value) => value === provider.value),
        after
      },
      signal
    )
    if (!signal.aborted) {
      bots.value = after ? [...bots.value, ...result.items] : result.items
      cursor.value = result.next
    }
  } catch (failure) {
    if (!signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法加载 Bot 历史'
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

/** 当前筛选下按项目或 Bot 归组的持久化会话。 */
const groups = computed(() => {
  const agents = (query.value.trim() ? matches.value : props.sessions).filter(
    (item) =>
      props.sessions.some((saved) => saved.id === item.id) &&
      (scope.value !== HistoryScope.Project || item.workspaceId === props.project) &&
      (!provider.value || provider.value === 'all' || item.provider === provider.value)
  )
  const rows: Row[] = [
    ...agents.map(
      (item) =>
        ({
          id: item.id,
          source: Source.Agent,
          group:
            props.projects.find((project) => project.id === item.workspaceId)?.name ?? '临时对话',
          title: item.title,
          provider: item.provider,
          summary: item.summary,
          updatedAt: item.updatedAt,
          agent: item
        }) as Row
    ),
    ...bots.value.map(
      (item) =>
        ({
          id: item.id,
          source: Source.Bot,
          group: item.botName + ' · Bot',
          title: item.title,
          provider: item.provider,
          summary: item.summary,
          updatedAt: item.updatedAt,
          count: item.messageCount,
          bot: item
        }) as Row
    )
  ]
  rows.sort((a, b) =>
    order.value === HistoryOrder.Recent ? b.updatedAt - a.updatedAt : a.updatedAt - b.updatedAt
  )
  const grouped = new Map<string, Row[]>()
  for (const item of rows) {
    const same = grouped.get(item.group) ?? []
    same.push(item)
    grouped.set(item.group, same)
  }
  return [...grouped]
})

/** 转换真实轮次，包含原件目录和已确认的追加。
 * @param turns 已按时间顺序排好的 Agent 轮次。
 * @param row 来源会话摘要。
 * @returns 历史预览消息。
 */
function agentMessages(turns: AgentTurn[], row: Row): HistoryPreview['messages'] {
  return turns.flatMap((turn) => [
    {
      id: turn.id + '-user',
      role: BotHistoryRole.User,
      speaker: '你',
      body: turn.request,
      truncated: false,
      attachments: turn.attachments,
      state: agentHistoryTurnState(turn)
    },
    ...(turn.nativeInputs?.map((text, index) => ({
      id: turn.id + '-' + index,
      role: BotHistoryRole.User,
      speaker: '你',
      body: text,
      truncated: false
    })) ?? []),
    ...(turn.reply
      ? [
          {
            id: turn.id,
            role: BotHistoryRole.Assistant,
            speaker: aiProviderLabels[row.provider],
            body: turn.reply,
            truncated: false
          }
        ]
      : [])
  ])
}

/** 切换或刷新历史正文页，失败时保留当前内容。
 * @param read 读取更早、较新或当前页的动作。
 * @returns 读取完成或错误状态已更新。
 */
async function readPage(read: () => Promise<boolean>): Promise<void> {
  error.value = ''
  try {
    await read()
  } catch (failure) {
    error.value = failure instanceof Error ? failure.message : '无法加载历史正文'
  }
}

/** 使用原始归属加载一页公开正文，交接不会自动执行。
 * @param row 列表中的一行。
 * @param handoff 是否直接打开交接草稿。
 * @returns 预览或错误状态更新完成。
 */
async function inspect(row: Row, handoff = false): Promise<void> {
  if (scroll.value) position = scroll.value.scrollTop
  error.value = ''
  try {
    const loaded = await pages.open(async (before, signal) => {
      if (row.bot) return readHistoryPreview(row.id, signal, before)
      const page = await readAgentTurnPage(row.id, signal, before)
      const messages = agentMessages(page.items, row)
      return {
        entry: {
          id: row.id,
          botId: '',
          botName: row.group,
          canLocate: !row.agent?.archived,
          title: row.title,
          summary: row.summary,
          updatedAt: row.updatedAt,
          provider: row.provider,
          messageCount: messages.length
        },
        messages,
        hasEarlier: !!page.nextBefore,
        nextBefore: page.nextBefore
      }
    })
    if (loaded) {
      selected.value = row
      handingOff.value = handoff
    }
  } catch (failure) {
    error.value = failure instanceof Error ? failure.message : '无法打开历史预览'
  }
}

watch(
  () => preview.value?.messages[0]?.id,
  () => {
    if (previewScroll.value) previewScroll.value.scrollTop = 0
  },
  { flush: 'post' }
)
watch(
  () => props.sessions.find((item) => item.id === selected.value?.id),
  (item, prior) => {
    if (
      open.value &&
      !handingOff.value &&
      prior &&
      item &&
      (item.kind === AgentSessionKind.Terminal ||
        item.activity !== prior.activity ||
        item.updatedAt !== prior.updatedAt)
    )
      return readPage(pages.refresh)
  }
)

/** 关闭预览回到原列表。
 * @returns 已恢复历史位移。
 */
async function back(): Promise<void> {
  selected.value = undefined
  pages.reset()
  handingOff.value = false
  error.value = ''
  await nextTick()
  if (scroll.value) scroll.value.scrollTop = position
}

/** 进入原聊天或 Bot，失败时继续显示来源。
 * @param row 正在操作的历史项。
 * @returns 定位已完成。
 */
async function openRow(row: Row): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await props.locate(row)
    open.value = false
  } catch (failure) {
    error.value = failure instanceof Error ? failure.message : '无法打开原对话'
  } finally {
    busy.value = false
  }
}

/** 已落库的交接返回父级，由其加载新会话。
 * @param session Go 保存的会话。
 */
function complete(session: AgentSession): void {
  open.value = false
  handingOff.value = false
  emit('handoff', session)
}

/** 由明确的用户动作复制历史身份。
 * @param id 可复制的会话 UUID。
 * @returns 复制请求处理完成。
 */
async function copy(id: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(id)
  } catch {
    error.value = '无法写入浏览器剪贴板'
  }
}

/** 允许历史浮动入口或内部选择浮层接收操作。
 * @param event Reka 光标交互事件。
 */
function outside(event: CustomEvent<{ originalEvent: Event }>): void {
  const target = event.detail.originalEvent.target
  if (
    target instanceof Element &&
    target.closest(
      '#bot-history-trigger,[data-slot="select-content"],[data-slot="dropdown-menu-content"]'
    )
  )
    event.preventDefault()
}

/** 将焦点还给公共历史按钮。
 * @param event 对话框关闭事件。
 */
function restore(event: Event): void {
  event.preventDefault()
  document.getElementById('bot-history-trigger')?.focus()
}
</script>

<template>
  <Dialog v-model:open="open" :modal="false">
    <DialogContent
      class="agent-history-drawer z-20 flex flex-col gap-3 p-3"
      @interact-outside="outside"
      @close-auto-focus="restore"
    >
      <header class="pr-8">
        <DialogTitle class="text-sm font-medium">{{
          handingOff ? '交接给其他 Agent' : preview?.entry.title || '代理对话历史'
        }}</DialogTitle>
        <DialogDescription class="mt-1 text-[11px]">{{
          handingOff ? '将选定上下文带到新对话' : '本机 · Bot 与 Agent 共用'
        }}</DialogDescription>
      </header>
      <p v-if="error" class="text-xs text-danger" role="alert">{{ error }}</p>
      <template v-if="!preview">
        <label class="flex items-center gap-2 rounded-md border bg-muted px-2 text-muted-foreground"
          ><Search class="size-4 shrink-0" />
          <Input
            v-model="query"
            maxlength="100"
            aria-label="搜索 Agent 对话"
            placeholder="搜索标题或对话内容…"
            class="border-0 bg-transparent px-0 shadow-none focus-visible:ring-0"
          />
        </label>
        <div
          class="grid grid-cols-2 gap-1 rounded-lg bg-muted p-0.5"
          role="group"
          aria-label="历史范围"
        >
          <Button
            size="xs"
            variant="ghost"
            class="aria-pressed:bg-hover"
            :aria-pressed="scope === HistoryScope.All"
            @click="scope = HistoryScope.All"
            ><LayoutGrid />全部</Button
          >
          <Button
            size="xs"
            variant="ghost"
            class="aria-pressed:bg-hover"
            :aria-pressed="scope === HistoryScope.Project"
            @click="scope = HistoryScope.Project"
            ><Folder />当前项目</Button
          >
        </div>
        <div class="grid grid-cols-2 gap-2">
          <SettingsSelect
            label="历史 CLI"
            class="w-full"
            :model-value="provider || 'all'"
            :options="providers"
            @update:model-value="provider = $event"
          />
          <SettingsSelect
            label="历史排序"
            class="w-full"
            :model-value="order"
            :options="[
              { value: HistoryOrder.Recent, label: '最近更新' },
              { value: HistoryOrder.Oldest, label: '最早更新' }
            ]"
            @update:model-value="
              order = $event === HistoryOrder.Oldest ? HistoryOrder.Oldest : HistoryOrder.Recent
            "
          />
        </div>
        <div
          ref="scroll"
          class="min-h-0 flex-1 overflow-auto"
          @scroll.passive="position = scroll?.scrollTop ?? 0"
        >
          <details v-for="[group, items] in groups" :key="group" open class="mb-3">
            <summary class="cursor-pointer px-2 py-2 text-[13px] font-medium">
              {{ group }} <span class="ml-1 text-xs text-dim">{{ items.length }}</span>
            </summary>
            <article
              v-for="item in items"
              :key="item.source + item.id"
              class="group rounded-lg p-2 hover:bg-hover focus-within:bg-hover"
            >
              <div class="flex min-w-0 items-start gap-1">
                <Button
                  type="button"
                  variant="ghost"
                  class="h-auto min-w-0 flex-1 justify-start px-0 text-left text-[13px] hover:bg-transparent"
                  @click="inspect(item)"
                  ><span class="truncate">{{ item.title }}</span></Button
                >
                <DropdownMenu>
                  <DropdownMenuTrigger as-child
                    ><Button variant="ghost" size="icon-xs" :aria-label="'更多操作 ' + item.title"
                      ><Ellipsis /></Button
                  ></DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem @select="inspect(item)"
                      ><MessageSquare />预览对话</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="inspect(item, true)"
                      ><ArrowRightLeft />交接给其他 Agent</DropdownMenuItem
                    >
                    <DropdownMenuItem @select="copy(item.id)"><Copy />复制会话 ID</DropdownMenuItem>
                    <DropdownMenuItem
                      v-if="item.agent"
                      @select="archive(item.id, !item.agent.archived)"
                      ><Archive />{{
                        item.agent.archived ? '恢复归档' : '归档对话'
                      }}</DropdownMenuItem
                    >
                    <DropdownMenuItem
                      v-if="item.agent"
                      class="text-danger"
                      @select="remove(item.id)"
                      ><Trash2 />删除记录…</DropdownMenuItem
                    >
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
              <p v-if="item.summary" class="line-clamp-2 text-xs text-muted-foreground">
                {{ item.summary }}
              </p>
              <p class="my-1 flex flex-wrap items-center gap-1 text-[11px] text-muted-foreground">
                <AgentBrand :provider="item.provider" :size="14" />{{
                  aiProviderLabels[item.provider]
                }}
                {{ item.source === Source.Agent ? 'Agent' : 'Bot' }} ·
                {{ item.count === undefined ? '' : item.count + ' 条消息 · '
                }}{{ time.format(item.updatedAt) }}{{ item.agent?.archived ? ' · 已归档' : '' }}
              </p>
              <div class="grid grid-cols-2 gap-1">
                <Button
                  type="button"
                  variant="outline"
                  size="xs"
                  :disabled="busy || item.bot?.canLocate === false"
                  @click="openRow(item)"
                  ><MessageSquare />{{ item.agent?.archived ? '恢复并打开' : '打开对话' }}</Button
                >
                <Button type="button" size="xs" :disabled="busy" @click="inspect(item, true)"
                  ><ArrowRightLeft />交接给其他 Agent</Button
                >
              </div>
            </article>
          </details>
          <p v-if="!groups.length" class="p-3 text-sm text-muted-foreground">
            {{ loading ? '正在读取历史…' : '没有匹配的会话' }}
          </p>
          <Button
            v-if="cursor"
            variant="ghost"
            class="w-full"
            :disabled="loading"
            @click="loadBots(life.signal, cursor)"
            >加载更多</Button
          >
        </div>
        <footer class="flex items-center justify-between text-[11px] text-muted-foreground">
          <span>{{ groups.reduce((sum, item) => sum + item[1].length, 0) }} 个会话</span>
          <Button
            size="icon-xs"
            variant="ghost"
            aria-label="刷新历史"
            :disabled="loading"
            @click="loadBots(life.signal)"
            ><RotateCcw
          /></Button>
        </footer>
      </template>
      <HistoryHandoffForm
        v-else-if="handingOff"
        :detail="preview"
        :workspace-id="selected?.agent?.workspaceId || project"
        :agent-source="selected?.agent?.id"
        :source-project="!!selected?.agent?.workspaceId"
        @cancel="handingOff = false"
        @ready="complete"
      />
      <template v-else>
        <Button type="button" variant="ghost" class="w-fit" @click="back"
          ><ArrowLeft />返回历史</Button
        >
        <HistoryPageControls
          :older="!!preview.nextBefore"
          :newer="!!newerCursors.length"
          :loading="reading"
          @older="readPage(pages.older)"
          @newer="readPage(pages.newer)"
        />
        <div ref="previewScroll" class="grid min-h-0 flex-1 content-start gap-3 overflow-auto pr-1">
          <p class="flex items-center gap-1 text-xs text-dim">
            <Clock class="size-3.5" />{{ time.format(preview.entry.updatedAt) }} ·
            {{ selected?.bot ? '' : '本页 ' }}{{ preview.entry.messageCount }} 条消息
          </p>
          <article
            v-for="message in preview.messages"
            :key="message.id"
            class="min-w-0 rounded-md bg-muted p-2"
          >
            <p class="mb-1 text-[11px] text-muted-foreground">
              {{ message.speaker || (message.role === BotHistoryRole.User ? '你' : '助手') }}
            </p>
            <Markdown v-if="message.role === BotHistoryRole.User" :text="message.body" />
            <Reply v-else :text="message.body" />
            <p
              v-if="
                message.state === BotTurnState.WaitingReply ||
                message.state === BotTurnState.Interrupted
              "
              class="mt-1 text-xs text-muted-foreground"
            >
              {{ message.state === BotTurnState.WaitingReply ? '等待回复' : '已中断' }}
            </p>
          </article>
          <p v-if="!preview.messages.length" class="text-sm text-muted-foreground">
            会话尚无发送的消息
          </p>
        </div>
        <footer class="flex flex-wrap justify-end gap-2">
          <Button
            v-if="selected"
            type="button"
            variant="outline"
            :disabled="busy || reading || selected.bot?.canLocate === false"
            @click="openRow(selected)"
            >打开对话</Button
          >
          <Button type="button" @click="handingOff = true"
            ><ArrowRightLeft />交接给其他 Agent</Button
          >
        </footer>
      </template>
    </DialogContent>
  </Dialog>
</template>

<style>
.agent-history-drawer[data-slot='dialog-content'] {
  inset: 52px 0 0 auto;
  width: min(480px, calc(100vw - 12px));
  max-width: none;
  translate: none;
  background: var(--material-surface);
  backdrop-filter: var(--surface-backdrop);
  border-bottom-right-radius: 0;
  border-top-right-radius: 0;
}
@media (max-width: 640px) {
  .agent-history-drawer[data-slot='dialog-content'] {
    inset-block-start: 44px;
  }
}
</style>
