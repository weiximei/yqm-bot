<script setup lang="ts">
/** Agent 私有侧栏。控制范围、搜索及项目展开，通过事件打开实际项目或会话。 */
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { FolderOpen, FolderPlus } from '@lucide/vue'
import { useEventListener } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { describeExecution } from '@/components/business/conversation/execution-display'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import AgentIcon from '../shared/AgentIcon.vue'
import AgentBrand from '@/components/business/conversation/AgentBrand.vue'
import { AgentActivity, AgentSessionKind, type AgentSession } from '@/services/agent'
import { ExecutionKind, ExecutionState } from '@/services/execution-records'
import type { Workspace } from '@/services/workbench-settings'
import { AgentFilter, AgentProjectAction, AgentRunPhase, type AgentLiveTurn } from '../../types'
import { agentRunLabels, agentRunPhase } from '../../run-status'

/** 项目排序方式，默认为会话最近活动。 */
enum ProjectOrder {
  /** 按最近操作时间。 */ Activity = 'activity',
  /** 按项目名称。 */ Name = 'name'
}

/** 实际项目目录、会话与本窗口仍在等待用户的工具状态。 */
const props = defineProps<{
  /** 已登记项目。 */ projects: Workspace[]
  /** 同源会话摘要。 */ sessions: AgentSession[]
  /** 当前打开的会话标识。 */ active: string
  /** 当前项目标识，空串为临时。 */ workspace: string
  /** 可见时才接收全局搜索快捷键。 */ activePage: boolean
  /** 本窗口按会话 UUID 接收的运行快照。 */ runs: Readonly<Record<string, AgentLiveTurn>>
}>()
/** 所有项目动作由页面处理。 */
const emit = defineEmits<{
  /** 在选中的原项目下创建独立任务。 */ worktree: [id: string]
  /** 打开项目。 */ project: [id: string]
  /** 打开一条会话。 */ select: [id: string]
  /** 打开新对话选择器。 */ create: [id: string]
  /** 打开本机项目对话框。 */ configure: [action: AgentProjectAction]
  /** 打开公共工作空间管理。 */ settings: []
  /** 关闭当前导航。 */ collapse: []
  /** 展开导航并聚焦查询。 */ expand: []
}>()
/** 当前搜索词。 */ const query = ref('')
/** 当前展示的会话范围。 */ const filter = ref(AgentFilter.All)
/** 当前展示顺序。 */ const order = ref(ProjectOrder.Activity)
/** 用户手动折叠的项目，在切换页面后保留。 */ const collapsed = ref<string[]>([])
/** 已展开的额外历史会话组。 */ const expanded = ref<string[]>([])
/** 搜索输入，用于 Cmd/Ctrl+K 定位。 */ const search = useTemplateRef('search')
/** 各范围的图标与文案。 */
const scopes = [
  { id: AgentFilter.All, text: '全部', icon: 'grid' },
  { id: AgentFilter.Running, text: '运行中', icon: 'running' },
  { id: AgentFilter.Pending, text: '待处理', icon: 'pending' }
] as const
/** 原生终端确认需要用户操作时对应的侧栏文案。 */
const terminalPendingLabels: Partial<Record<AgentActivity, string>> = {
  [AgentActivity.WaitingPermission]: agentRunLabels[AgentRunPhase.Permission],
  [AgentActivity.WaitingAnswer]: agentRunLabels[AgentRunPhase.Answer],
  [AgentActivity.WaitingInput]: '等待你操作'
}
/** 一条非归档会话的标题、公开描述及可筛选状态。 */
interface ProjectConversation extends AgentSession {
  /** 需要用户回应的当前问答。 */ pending: boolean
  /** 运行中的会话，含仍由其他窗口持有流的会话。 */ running: boolean
  /** 真实运行或待操作状态，普通完成时为空。 */ status: string
}

/** 提取单行公开文案，省略常见 Markdown 装饰和以代码开头的内容。
 * @param text 有界回复摘录、工具标题或本轮流式正文。
 * @returns 适合侧栏的普通文本，无可用内容时为空。
 */
function preview(text: string): string {
  const line = text.slice(0, 240).trim().split(/\r?\n/, 1)[0] ?? ''
  if (/^(?:```|~~~)/.test(line)) return ''
  return line
    .replace(/^(?:#{1,6}|>|[-+*])\s+/, '')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/(\*\*|__|`)(.+?)\1/g, '$2')
    .trim()
}

/** 根据真实公开消息构造描述，当前授权、提问和执行优先于已保存的简介。
 * @param item 服务返回的会话摘要。
 * @returns 仅用于导航的行数据。
 */
function present(item: AgentSession): ProjectConversation {
  const live = props.runs[item.id]
  const phase = agentRunPhase(live)
  const pendingLabel =
    phase === AgentRunPhase.Permission || phase === AgentRunPhase.Answer
      ? agentRunLabels[phase]
      : terminalPendingLabels[item.activity]
  const pending = !!pendingLabel
  const running = !!phase || (!live && item.activity === AgentActivity.Running)
  const waitingTerminal = item.kind === AgentSessionKind.Terminal && !item.terminalHasReply
  const runningLabel = waitingTerminal ? '等待回复' : '运行中'
  const status = pendingLabel ?? (running ? runningLabel : '')
  let description = preview(item.description)
  if (pending) description = preview(live?.native?.question?.prompt ?? '')
  else if (phase === AgentRunPhase.Working) {
    const tools = live?.native?.executionRecords?.filter(
      (record) => record.kind === ExecutionKind.Tool
    )
    const current = tools?.filter((record) => record.state === ExecutionState.Running).at(-1)
    const latest = tools?.at(-1)
    const update = preview(live?.reply.slice(latest?.textOffset ?? 0) ?? '')
    description = current
      ? preview(describeExecution(current).title)
      : update || (latest && preview(describeExecution(latest).title)) || agentRunLabels[phase]
  } else if (running && !waitingTerminal)
    description = phase ? agentRunLabels[phase] : '正在处理任务'
  return { ...item, pending, running, status, description }
}

/** 仅显示非归档会话，所有筛选和行展示共用同一份运行投影。 */
const visible = computed(() => props.sessions.filter((item) => !item.archived).map(present))

/** 将本窗口的实时状态和 Go 持久化摘要合并。
 * @param item 当前会话。
 * @param scope 侧栏范围。
 * @returns 该会话是否应显示。
 */
function matches(item: ProjectConversation, scope: AgentFilter): boolean {
  if (scope === AgentFilter.Running) return item.running && !item.pending
  if (scope === AgentFilter.Pending) return item.pending
  return true
}

/** 真实会话时间或空会话的草稿状态。
 * @param item 当前会话。
 * @returns 相对时间的紧凑中文文案。
 */
function time(item: ProjectConversation): string {
  if (item.activity === AgentActivity.Draft && !item.running) return '草稿'
  const minutes = Math.max(0, Math.floor((Date.now() - item.updatedAt) / 60_000))
  if (minutes === 0) return '刚刚'
  if (minutes < 60) return minutes + '分'
  if (minutes < 1440) return Math.floor(minutes / 60) + '时'
  return new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric' }).format(
    item.updatedAt
  )
}

/** 按输入、范围与项目分组，空项目在全部范围可直接建立新对话。 */
const groups = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase()
  const projects = [...props.projects]
  for (const id of new Set(visible.value.map((item) => item.workspaceId))) {
    if (!projects.some((item) => item.id === id))
      projects.push({ id, name: id ? '未登记项目' : '临时对话', root: '', version: 0 })
  }
  return projects
    .filter(
      (project) =>
        !project.worktree || !projects.some((root) => root.id === project.worktree?.projectId)
    )
    .map((project) => {
      const tasks = projects.filter((item) => item.worktree?.projectId === project.id)
      const all = visible.value.filter(
        (item) =>
          item.workspaceId === project.id || tasks.some((task) => task.id === item.workspaceId)
      )
      const nameMatches = (project.name + ' ' + project.root).toLocaleLowerCase().includes(needle)
      const items = all
        .filter(
          (item) =>
            matches(item, filter.value) &&
            (nameMatches ||
              item.title.toLocaleLowerCase().includes(needle) ||
              item.description.toLocaleLowerCase().includes(needle))
        )
        // 真实待操作项优先显示，避免被默认折叠的较旧会话列表藏起来。
        .sort((a, b) => Number(b.pending) - Number(a.pending) || b.updatedAt - a.updatedAt)
      return {
        ...project,
        tasks: tasks.filter((task) => !needle || task.name.toLocaleLowerCase().includes(needle)),
        items,
        count: all.length,
        waitingCount: all.filter((item) => item.pending).length,
        updatedAt: Math.max(0, ...all.map((item) => item.updatedAt)),
        nameMatches
      }
    })
    .filter(
      (project) =>
        project.items.length ||
        (filter.value === AgentFilter.All && (project.nameMatches || project.tasks.length))
    )
    .sort((a, b) =>
      order.value === ProjectOrder.Name
        ? a.name.localeCompare(b.name, 'zh-CN')
        : b.updatedAt - a.updatedAt
    )
})

/** 侧栏可见时聚焦本地搜索，页面销毁由 VueUse 移除监听。
 * @param event 实际键盘事件。
 */
async function focusSearch(event: KeyboardEvent): Promise<void> {
  if (!props.activePage || !(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== 'k')
    return
  const input = search.value?.$el
  if (!(input instanceof HTMLInputElement) || !input.getClientRects().length) return
  event.preventDefault()
  input.focus()
}
useEventListener('keydown', focusSearch)

/** 选择项目，同时展开或折叠项目会话组。
 * @param id 被操作的项目标识。
 */
function toggleProject(id: string): void {
  collapsed.value = collapsed.value.includes(id)
    ? collapsed.value.filter((value) => value !== id)
    : [...collapsed.value, id]
  emit('project', id)
}

/** 切换当前组的历史显示上限。
 * @param id 被操作的项目标识。
 */
function toggleMore(id: string): void {
  expanded.value = expanded.value.includes(id)
    ? expanded.value.filter((value) => value !== id)
    : [...expanded.value, id]
}
</script>

<template>
  <aside class="agent-projects" aria-label="Agent 项目">
    <div class="agent-traffic-light-area" aria-hidden="true" />
    <div class="flex h-7 shrink-0 items-center gap-2">
      <label
        class="agent-search flex min-w-0 flex-1 items-center gap-2 rounded-lg px-2 text-muted-foreground"
      >
        <AgentIcon name="search" />
        <Input
          ref="search"
          v-model="query"
          aria-label="搜索项目或对话"
          placeholder="搜索项目或对话"
          class="h-7 min-w-0 border-0 bg-transparent px-0 text-xs shadow-none focus-visible:ring-0"
        />
        <kbd class="rounded-sm bg-muted px-1.5 py-0.5 text-[11px] text-dim">⌘K</kbd>
      </label>
      <Button variant="ghost" size="icon" aria-label="收起项目侧栏" @click="emit('collapse')">
        <AgentIcon name="collapse" />
      </Button>
    </div>
    <div class="flex flex-wrap items-center gap-1" aria-label="会话范围" role="group">
      <Button
        v-for="scope in scopes"
        :key="scope.id"
        size="sm"
        variant="ghost"
        class="h-7 gap-1 px-2 font-normal text-muted-foreground hover:bg-sidebar-item-hover aria-pressed:bg-muted aria-pressed:text-foreground"
        :aria-pressed="filter === scope.id"
        @click="filter = scope.id"
      >
        <AgentIcon :name="scope.icon" />{{ scope.text }}
        <small class="text-[11px] text-dim">{{
          visible.filter((item) => matches(item, scope.id)).length
        }}</small>
      </Button>
    </div>
    <div class="flex h-5 shrink-0 items-center justify-between text-xs text-muted-foreground">
      <span>项目</span>
      <div class="flex items-center">
        <DropdownMenu>
          <DropdownMenuTrigger as-child
            ><Button variant="ghost" size="icon-xs" aria-label="项目排序与筛选"
              ><AgentIcon name="sort" /></Button
          ></DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem @select="order = ProjectOrder.Activity">按最近活动</DropdownMenuItem>
            <DropdownMenuItem @select="order = ProjectOrder.Name">按项目名称</DropdownMenuItem>
            <DropdownMenuItem v-if="workspace" @select="emit('project', '')"
              >切换到临时对话</DropdownMenuItem
            >
            <DropdownMenuItem @select="emit('settings')">工作空间设置</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <DropdownMenu>
          <DropdownMenuTrigger as-child
            ><Button variant="ghost" size="icon-xs" aria-label="添加本地项目"
              ><AgentIcon name="folderAdd" /></Button
          ></DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem @select="emit('configure', AgentProjectAction.Create)"
              ><FolderPlus />新建项目</DropdownMenuItem
            >
            <DropdownMenuItem @select="emit('configure', AgentProjectAction.Open)"
              ><FolderOpen />打开本地文件夹</DropdownMenuItem
            >
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
    <div class="sidebar-scroll scrollbar-visible scrollbar-slim min-h-0 flex-1 overflow-auto">
      <div v-if="!groups.length" class="grid justify-items-center gap-2 px-2 pt-[48px] text-center">
        <AgentIcon name="folder" :size="32" class="text-muted-foreground" />
        <p class="text-base font-medium">
          {{ query || filter !== AgentFilter.All ? '没有匹配的会话' : '先添加一个项目' }}
        </p>
        <template v-if="!query && filter === AgentFilter.All">
          <p class="text-xs text-muted-foreground">新建目录，或打开本地文件夹。</p>
          <Button size="sm" variant="outline" @click="emit('configure', AgentProjectAction.Open)"
            ><FolderPlus />添加项目</Button
          >
        </template>
      </div>
      <section v-for="group in groups" :key="group.id" class="agent-group">
        <div class="group/project flex h-8 items-center rounded-md hover:bg-sidebar-item-hover">
          <Button
            variant="ghost"
            class="h-full min-w-0 flex-1 justify-start gap-2 px-1 hover:bg-transparent"
            :aria-expanded="!collapsed.includes(group.id)"
            @click="toggleProject(group.id)"
          >
            <AgentIcon
              :name="collapsed.includes(group.id) ? 'expand' : 'chevron'"
              :size="14"
              class="text-muted-foreground"
            />
            <span
              class="grid size-5 shrink-0 place-items-center rounded-md bg-muted text-xs text-primary"
              >{{ group.name.slice(0, 1).toUpperCase() }}</span
            >
            <span class="flex-1 truncate text-left text-[13px]">{{ group.name }}</span>
            <span
              v-if="group.waitingCount && collapsed.includes(group.id)"
              class="shrink-0 text-[11px] font-normal text-warning"
              >{{ group.waitingCount }} 项待处理</span
            >
            <span v-else class="text-[11px] font-normal text-dim group-hover/project:hidden">{{
              group.count
            }}</span>
          </Button>
          <Button
            variant="ghost"
            size="icon-xs"
            class="opacity-0 group-focus-within/project:opacity-100 group-hover/project:opacity-100"
            :aria-label="'在 ' + group.name + ' 新建对话'"
            @click="emit('create', group.id)"
            ><AgentIcon name="tabAdd"
          /></Button>
          <Button
            v-if="group.id && group.root && !group.worktree"
            variant="ghost"
            size="icon-xs"
            :aria-label="'新建独立工作区 · ' + group.name"
            title="新建独立工作区"
            @click="emit('worktree', group.id)"
            ><AgentIcon name="folder"
          /></Button>
        </div>
        <div
          v-if="
            !collapsed.includes(group.id) &&
            (group.items.length || (filter === AgentFilter.All && group.tasks.length))
          "
          class="agent-project-conversations ml-6 mt-1 grid gap-1"
        >
          <Button
            v-for="task in group.tasks.filter(
              (value) => !group.items.some((item) => item.workspaceId === value.id)
            )"
            :key="task.id"
            v-show="filter === AgentFilter.All"
            variant="ghost"
            class="agent-project-conversation"
            :aria-current="workspace === task.id ? 'page' : undefined"
            @click="emit('project', task.id)"
            ><span class="truncate">{{ task.name }} · 独立工作区</span></Button
          >
          <Button
            v-for="item in group.items.slice(
              0,
              expanded.includes(group.id) || filter !== AgentFilter.All || query ? undefined : 4
            )"
            :key="item.id"
            variant="ghost"
            :aria-current="item.id === active ? 'page' : undefined"
            class="agent-project-conversation"
            @click="emit('select', item.id)"
          >
            <span class="flex min-w-0 items-center gap-2">
              <AgentBrand :provider="item.provider" :size="16" />
              <span class="min-w-0 flex-1 truncate text-left" :title="item.title">{{
                item.title
              }}</span>
              <span class="shrink-0 text-[11px] text-dim">{{ time(item) }}</span>
            </span>
            <span
              v-if="
                item.status ||
                item.description ||
                group.tasks.some((task) => task.id === item.workspaceId)
              "
              class="flex min-w-0 items-center gap-1 pl-6 text-[11px] leading-4"
            >
              <span
                v-if="group.tasks.some((task) => task.id === item.workspaceId)"
                class="shrink-0 text-muted-foreground"
                >独立工作区 ·
                {{
                  item.status || (item.activity === AgentActivity.Draft ? '草稿' : '待审查')
                }}</span
              >
              <span
                v-else-if="item.status"
                class="inline-flex shrink-0 items-center gap-1"
                :class="item.pending ? 'text-warning' : 'text-primary'"
              >
                <span aria-hidden="true" class="size-1.5 rounded-full bg-current" />{{
                  item.status
                }}
              </span>
              <span
                v-if="item.description"
                class="min-w-0 truncate text-muted-foreground"
                :title="item.description"
                >{{ item.description }}</span
              >
            </span>
          </Button>
          <Button
            v-if="group.items.length > 4 && filter === AgentFilter.All && !query"
            variant="ghost"
            class="h-6 justify-start pl-8 text-[11px] font-normal text-dim"
            :aria-expanded="expanded.includes(group.id)"
            @click="toggleMore(group.id)"
          >
            {{
              expanded.includes(group.id)
                ? '收起更多'
                : '展开更多 ' + (group.items.length - 4) + ' 条'
            }}<AgentIcon name="chevron" />
          </Button>
        </div>
      </section>
    </div>
  </aside>
</template>

<style scoped>
.agent-projects {
  --sidebar-padding-inline: 12px;
  display: flex;
  flex: 0 0 316px;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
  min-width: 0;
  padding-block: 12px;
  padding-inline: var(--sidebar-padding-inline);
  background: var(--material-sidebar);
}
.agent-traffic-light-area {
  display: none;
}
:where([data-inset-traffic-lights]) .agent-traffic-light-area {
  --app-region: drag;
  display: block;
  flex: 0 0 var(--workspace-window-controls-height);
  /* 抵消侧栏上方的内边距，原生控件与侧栏背景一起从窗口顶端开始。 */
  margin: -12px calc(-1 * var(--sidebar-padding-inline)) 4px;
}
.agent-group + .agent-group {
  margin-top: 6px;
}
.agent-group:has(> .agent-project-conversations) + .agent-group {
  margin-top: 20px;
}
.agent-search:focus-within {
  box-shadow: inset 0 0 0 1px var(--ring);
}
.agent-project-conversation {
  display: grid;
  width: 100%;
  min-width: 0;
  height: auto;
  min-height: 32px;
  grid-template-columns: minmax(0, 1fr);
  gap: 4px;
  justify-content: stretch;
  padding: 6px 8px;
  text-align: left;
  font-size: 13px;
  font-weight: 400;
}
.agent-project-conversation:hover {
  background: var(--sidebar-item-hover);
}
.agent-project-conversation[aria-current='page'] {
  background: var(--sidebar-item-selected);
}
@media (max-width: 900px) {
  .agent-projects {
    flex-basis: 270px;
  }
}
@media (max-width: 640px) {
  .agent-projects {
    position: absolute;
    inset: 44px auto 0 0;
    z-index: 5;
    width: min(316px, 85vw);
    background: var(--sidebar);
    border-inline-end: 1px solid var(--border);
  }
  :where([data-inset-traffic-lights]) .agent-projects {
    inset-block-start: 0;
  }
}
</style>
