<script setup lang="ts">
/** Desktop 代理对话历史的 Web 私有抽屉。保留本次窗口的筛选、分组和滚动位置。 */
import { computed, nextTick, onScopeDispose, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import {
  HistoryOrder,
  HistoryScope,
  listHistory,
  readHistoryPreview,
  type HistoryCursor,
  type HistoryEntry
} from '@/services/conversation-history'
import { AiProvider, BotProviderFilter } from '../../types'
import HistoryIcon from './HistoryIcon.vue'
import HistoryFilters from './HistoryFilters.vue'
import HistorySessionCard from './HistorySessionCard.vue'
import HistoryPreview from './HistoryPreview.vue'
import HistoryHandoffForm from '@/components/business/conversation/HistoryHandoffForm.vue'
import type { AgentSession } from '@/services/agent'
import { useHistoryPreviewPages } from '@/composables/useHistoryPreviewPages'

const props = defineProps<{
  /** 当前选中 Bot 用于项目范围，空值表示无选中项。 */ projectBotId: string
  /** 当前窗口明确访问的会话，最近优先。 */ visits: readonly string[]
  /** 首页完成选择并更新会话区。失败时抛出可见错误。 */ locate: (
    entry: HistoryEntry
  ) => Promise<void>
}>()
/** 转交 Go 确认的 Agent 草稿会话。 */
const emit = defineEmits<{ /** 交接完成，切到新会话。 */ handoff: [session: AgentSession] }>()
/** 是否显示基于已读取预览的草稿编辑。 */
const handoff = ref(false)
/** 抽屉开关由首页持有。 */ const open = defineModel<boolean>({ required: true })
/** 搜索保存正文、标题或归属。 */ const query = ref('')
/** 保存历史范围。 */ const scope = ref(HistoryScope.All)
/** 保存工具筛选。 */ const provider = ref<AiProvider | BotProviderFilter.All>(
  BotProviderFilter.All
)
/** 保存历史排序。 */ const order = ref(HistoryOrder.Recent)
/** 最近成功读取的合并列表。 */ const entries = shallowRef<HistoryEntry[]>([])
/** 列表还有正文时使用的排他位置。 */ const cursor = shallowRef<HistoryCursor>()
/** 当前范围没有可使用的项目。 */ const noProject = ref(false)
/** 列表延迟查询和 I/O 期间展示加载状态。 */ const loading = ref(false)
/** 当前列表请求失败的说明。 */ const error = ref('')
/** 已展开的会话。 */ const expanded = ref('')
/** 被用户折叠的归属组。 */ const collapsed = shallowRef(new Set<string>())
/** 当前会话仅保留一页预览正文。 */
const pages = useHistoryPreviewPages()
const { detail, newerCursors, loading: reading } = pages
/** 正在等待原工作台选择。 */ const locating = ref(false)
/** 预览、切回与复制的可见反馈。 */ const notice = ref('')
/** 当前列表容器。 */ const scroll = useTemplateRef('scroll')
/** 搜索列表的阅读位置。 */ let readingPosition = 0
/** 防止过期列表覆盖新筛选。 */ let listRequest: AbortController | undefined
/** 快速输入时只保留一次待查询。 */ let debounce: ReturnType<typeof setTimeout> | undefined
/** 与 Desktop 相同，每次最多在抽屉保留 600 个列表项。 */ const visibleLimit = 600

/** 按最近出现的归属分组，窗口范围保留原访问次序。 */
const groups = computed(() => {
  if (scope.value === HistoryScope.Window)
    return [{ key: 'window', label: '', items: entries.value }]
  const items = new Map<
    string,
    {
      /** Bot 身份。 */ key: string
      /** 可见名称。 */ label: string
      /** 组内记录。 */ items: HistoryEntry[]
    }
  >()
  for (const entry of entries.value) {
    const group = items.get(entry.botId)
    if (group) group.items.push(entry)
    else items.set(entry.botId, { key: entry.botId, label: entry.botName, items: [entry] })
  }
  return [...items.values()]
})
/** 原选中的记录离开结果时，展开当前第一条。
 * 隐藏分组不会修改原选择。
 */
const selected = computed(() =>
  entries.value.some((entry) => entry.id === expanded.value) ? expanded.value : entries.value[0]?.id
)

/** 保存滚动位置，离开列表后用于恢复。 */
function rememberScroll(): void {
  if (scroll.value) readingPosition = scroll.value.scrollTop
}

/** 仅切换一组的展开状态。
 * @param key 归属 Bot 的稳定 ID。
 */
function toggleGroup(key: string): void {
  const next = new Set(collapsed.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsed.value = next
}

/** 读取当前筛选下的历史，并在请求完结后检查是否过期。
 * @param controller 本次列表请求的取消控制。
 * @param after 可选的继续分页位置。
 * @returns 列表、错误和加载状态已更新或请求已过期。
 */
async function load(controller: AbortController, after?: HistoryCursor): Promise<void> {
  try {
    const result = await listHistory(
      {
        query: query.value,
        scope: scope.value,
        order: order.value,
        provider: provider.value === BotProviderFilter.All ? undefined : provider.value,
        projectBotId: scope.value === HistoryScope.Project ? props.projectBotId : undefined,
        visitedIds: scope.value === HistoryScope.Window ? props.visits : undefined,
        after
      },
      controller.signal
    )
    if (controller.signal.aborted) return
    const merged = new Map((after ? entries.value : []).map((entry) => [entry.id, entry]))
    for (const entry of result.items) merged.set(entry.id, entry)
    entries.value = [...merged.values()].slice(0, visibleLimit)
    cursor.value = result.next
    noProject.value = result.noProject
    if (!after) {
      await nextTick()
      if (!controller.signal.aborted && scroll.value) scroll.value.scrollTop = readingPosition
    }
  } catch (failure) {
    if (!controller.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法读取对话历史'
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}

/** 刷新或继续分页。过滤输入会短暂合并，刷新按钮即时请求。
 * @param after 继续查询的位置，缺省时从首批开始。
 * @param delay 搜索合并延迟，单位毫秒。
 */
function requestList(after?: HistoryCursor, delay = 0): void {
  listRequest?.abort()
  clearTimeout(debounce)
  if (!open.value) return
  const controller = new AbortController()
  listRequest = controller
  loading.value = true
  error.value = ''
  if (!after) cursor.value = undefined
  debounce = setTimeout(() => load(controller, after), delay)
}

/** 只读打开原记录，保留列表状态及滚动位置。
 * @param entry 用户选择的历史摘要。
 * @param prepare true 时直接编辑交接草稿。
 * @returns 预览内容或可见错误已经更新。
 */
async function openPreview(entry: HistoryEntry, prepare = false): Promise<void> {
  notice.value = ''
  try {
    if (await pages.open((before, signal) => readHistoryPreview(entry.id, signal, before)))
      handoff.value = prepare
  } catch (failure) {
    notice.value = failure instanceof Error ? failure.message : '无法打开对话预览'
  }
}

/** 切换历史正文页，失败时保留已经显示的内容。
 * @param read 读取更早或较新的正文页。
 * @returns 读取完成或错误提示已更新。
 */
async function readPage(read: () => Promise<boolean>): Promise<void> {
  notice.value = ''
  try {
    await read()
  } catch (failure) {
    notice.value = failure instanceof Error ? failure.message : '无法加载对话历史'
  }
}

/** 退出预览并恢复列表的原阅读位置。
 * @returns 列表恢复完成。
 */
async function back(): Promise<void> {
  pages.reset()
  handoff.value = false
  notice.value = ''
  await nextTick()
  if (scroll.value) scroll.value.scrollTop = readingPosition
}

/** 关闭抽屉并通知应用切到已保存的 Agent 草稿。
 * @param session Go 已创建的独立会话。
 */
function completeHandoff(session: AgentSession): void {
  handoff.value = false
  open.value = false
  emit('handoff', session)
}

/** 通过首页切回真实会话，失败留下原列表或预览。
 * @param entry 仍有工作台入口的原会话。
 * @returns 定位成功关闭抽屉或展示失败说明。
 */
async function locateEntry(entry: HistoryEntry): Promise<void> {
  if (!entry.canLocate || locating.value) return
  locating.value = true
  notice.value = ''
  try {
    await props.locate(entry)
    open.value = false
  } catch (failure) {
    if (open.value) notice.value = failure instanceof Error ? failure.message : '未能切回对话'
  } finally {
    locating.value = false
  }
}

/** 在明确的选中动作下复制会话身份。
 * @param id 真实会话地址。
 * @returns 成功或无法访问剪贴板的提示完成。
 */
async function copy(id: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(id)
    if (open.value) notice.value = '已复制会话 ID。'
  } catch {
    if (open.value) notice.value = '无法复制会话 ID，请检查浏览器剪贴板权限。'
  }
}

/** 保持下拉浮层和历史入口的外部交互，避免点筛选项导致抽屉关闭。
 * @param event Reka UI 外部交互事件。
 */
function handleOutside(event: CustomEvent<{ originalEvent: Event }>): void {
  const target = event.detail.originalEvent.target
  if (
    target instanceof Element &&
    target.closest(
      '#bot-history-trigger,[data-slot="select-content"],[data-slot="dropdown-menu-content"]'
    )
  )
    event.preventDefault()
}

/** 关闭后归还标题栏触发入口的键盘焦点。
 * @param event Reka UI 关闭时的焦点事件。
 */
function restoreFocus(event: Event): void {
  event.preventDefault()
  document.getElementById('bot-history-trigger')?.focus()
}

/** 关闭或卸载时取消只读查询和待执行的搜索。 */
function cancelReads(): void {
  clearTimeout(debounce)
  listRequest?.abort()
  pages.reset()
  loading.value = false
}

watch(
  [
    query,
    scope,
    order,
    provider,
    () => (scope.value === HistoryScope.Project ? props.projectBotId : ''),
    () => (scope.value === HistoryScope.Window ? props.visits : null)
  ],
  () => {
    readingPosition = 0
    if (scroll.value) scroll.value.scrollTop = 0
    entries.value = []
    requestList(undefined, 160)
  }
)
watch(open, (visible) => {
  if (visible) requestList()
  else {
    cancelReads()
    handoff.value = false
    notice.value = ''
  }
})
onScopeDispose(cancelReads)
</script>

<template>
  <Dialog v-model:open="open" :modal="false">
    <DialogContent
      class="bot-history-drawer z-20 translate-x-0 translate-y-0"
      @interact-outside="handleOutside"
      @close-auto-focus="restoreFocus"
    >
      <DialogHeader class="history-heading">
        <DialogTitle class="text-sm font-medium leading-[22px]">{{
          handoff ? '交接给其他 Agent' : detail ? '对话预览' : '代理对话历史'
        }}</DialogTitle>
        <DialogDescription class="text-[11px] leading-4">
          {{
            detail
              ? detail.entry.botName + ' · ' + detail.entry.messageCount + ' 条消息'
              : '本地 · Bot 与群聊'
          }}
        </DialogDescription>
      </DialogHeader>
      <template v-if="!detail">
        <HistoryFilters
          v-model:query="query"
          v-model:scope="scope"
          v-model:provider="provider"
          v-model:order="order"
        />
        <div
          ref="scroll"
          class="history-scroll scrollbar-visible"
          tabindex="0"
          aria-label="历史会话列表"
          :aria-busy="loading || reading || locating"
          @scroll="rememberScroll"
        >
          <template v-if="entries.length && !error">
            <section v-for="group in groups" :key="group.key" class="flex flex-col gap-2">
              <Button
                v-if="scope !== HistoryScope.Window"
                variant="ghost"
                size="sm"
                class="w-full gap-2 px-0 text-xs text-muted-foreground"
                :aria-expanded="!collapsed.has(group.key)"
                @click="toggleGroup(group.key)"
              >
                <HistoryIcon name="bot" />
                <span class="min-w-0 flex-1 truncate text-left">{{ group.label }}</span>
                <span>{{ group.items.length }}</span>
              </Button>
              <template v-if="scope === HistoryScope.Window || !collapsed.has(group.key)">
                <HistorySessionCard
                  v-for="entry in group.items"
                  :key="entry.id"
                  :entry="entry"
                  :selected="selected === entry.id"
                  :locating="locating"
                  @select="expanded = entry.id"
                  @open="openPreview(entry)"
                  @handoff="openPreview(entry, true)"
                  @locate="locateEntry(entry)"
                  @copy="copy(entry.id)"
                />
              </template>
            </section>
          </template>
          <p v-if="loading && !entries.length" role="status" class="history-empty">
            正在读取对话历史…
          </p>
          <p v-else-if="error" role="alert" class="history-empty">{{ error }}</p>
          <p v-else-if="noProject" class="history-empty">当前工作台还没有选定项目目录。</p>
          <p v-else-if="!entries.length" class="history-empty">
            {{
              query.trim()
                ? '没有匹配的对话'
                : scope === HistoryScope.Window
                  ? '当前窗口暂无对话'
                  : '暂无已保存的对话'
            }}
          </p>
          <Button
            v-if="cursor && !error && entries.length < visibleLimit"
            variant="outline"
            size="sm"
            class="self-center text-xs"
            :disabled="loading"
            @click="requestList(cursor)"
          >
            {{ loading ? '加载中…' : '加载更多' }}
          </Button>
          <p v-else-if="cursor && entries.length >= visibleLimit" class="history-empty">
            可缩小搜索范围以查看其他记录。
          </p>
        </div>
      </template>
      <HistoryHandoffForm
        v-else-if="handoff"
        :detail="detail"
        @cancel="handoff = false"
        @ready="completeHandoff"
      />
      <HistoryPreview
        v-else
        :detail="detail"
        :locating="locating"
        :loading="reading"
        :newer="!!newerCursors.length"
        @older="readPage(pages.older)"
        @newer="readPage(pages.newer)"
        @back="back"
        @handoff="handoff = true"
        @copy="copy(detail.entry.id)"
        @locate="locateEntry(detail.entry)"
      />
      <p
        v-if="notice || reading || locating"
        role="status"
        class="mx-5 mb-2 rounded-lg border border-border bg-muted px-3 py-2 text-xs text-muted-foreground"
      >
        {{ locating ? '正在切回对话…' : reading ? '正在读取对话…' : notice }}
      </p>
      <footer v-if="!detail" class="history-footer">
        <span>{{ entries.length }} 个会话</span>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="刷新代理对话历史"
          :disabled="loading || noProject"
          @click="requestList()"
        >
          <HistoryIcon name="refresh" />
        </Button>
      </footer>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
:global(.bot-history-drawer[data-slot='dialog-content']) {
  display: flex;
  top: 96px;
  bottom: 0;
  left: auto;
  right: 0;
  width: min(480px, calc(100vw - 64px));
  max-width: none;
  height: auto;
  min-height: 0;
  flex-direction: column;
  gap: 0;
  padding: 0;
  border: 0;
  border-radius: 12px 0 0 0;
  background: var(--surface);
}
.history-heading {
  height: 68px;
  flex-shrink: 0;
  align-items: flex-start;
  justify-content: center;
  gap: 4px;
  padding: 8px 48px 8px 12px;
  text-align: left;
}
.history-scroll {
  display: flex;
  min-height: 0;
  flex: 1;
  flex-direction: column;
  gap: 6px;
  overflow-y: auto;
  scrollbar-gutter: stable;
  padding: 0 12px 20px 20px;
}
.history-empty {
  padding: 32px 8px;
  color: var(--muted-foreground);
  text-align: center;
  font-size: 13px;
}
.history-footer {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: space-between;
  padding: 8px 20px;
  color: var(--muted-foreground);
  font-size: 11px;
}
@media (max-width: 640px) {
  :global(.bot-history-drawer[data-slot='dialog-content']) {
    top: 48px;
    width: calc(100vw - 16px);
  }
}
</style>
