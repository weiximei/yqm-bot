<script setup lang="ts">
/** Bot 私有侧栏：显示 Go 的列表和筛选结果，将用户操作通过事件交给页面。
 * 列表使用与 Agent 侧栏一致的主题滚动条。
 * macOS 交通灯内嵌时，侧栏标题与新增按钮同排，搜索位于下一行。
 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem
} from '@/components/ui/select'
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem
} from '@/components/ui/dropdown-menu'
import { aiProviderLabels, resolveGroupMembers } from '../../data'
import {
  AiProvider,
  BotActivityState,
  BotDialogKind,
  BotKind,
  BotKindFilter,
  BotProviderFilter,
  type BotActivity,
  type BotEntry,
  type BotListFilter
} from '../../types'
import BotIcon from '../shared/BotIcon.vue'
import BotListItem from './BotListItem.vue'
import MainBotEntry from './MainBotEntry.vue'

/** 受控列表和计数由服务提供，组件不修改记录。 */
const props = defineProps<{
  /** 内置主对话名称。 */ mainName: string
  /** 主对话是否选中。 */ mainSelected: boolean
  /** 是否已读取可编辑配置。 */ mainEditable: boolean
  /** 最新主对话消息摘要，空时无预览。 */ mainPreview: string
  /** 主会话有未读的每日消息。 */ dailyUnread: boolean
  /** 首次加载中。 */ loading: boolean
  /** 持久化操作进行中。 */ busy: boolean
  /** 读取错误，空串表示成功。 */ error: string
  /** 服务目录，用于显示群聊成员。 */ bots: readonly BotEntry[]
  /** Go 返回的筛选结果。 */ filtered: readonly BotEntry[]
  /** 当前选中身份，空串表示没有选中。 */ selectedId: string
  /** Go 计算的未读总数。 */ unreadCount: number
  /** 当前窗口可观察到的在途任务，按独立助手或群聊归属保存。 */ activities: ReadonlyMap<
    string,
    BotActivity
  >
}>()
/** 侧栏仅派发交互，业务操作由 Go 完成。 */
const emit = defineEmits<{
  /** 打开主对话。 */ mainSelect: []
  /** 编辑主对话名称。 */ mainRename: []
  /** 重新请求。 */ retry: []
  /** 当前筛选输入。 */ filter: [value: BotListFilter]
  /** 已读动作。 */ unread: [id: string, value: boolean]
  /** 切换身份。 */ select: [id: string]
  /** 编辑身份。 */ edit: [id: string]
  /** 删除确认。 */ delete: [id: string]
  /** 打开新建菜单对应的模态。 */ create: [kind: BotDialogKind]
}>()
/** 搜索输入，默认空。 */ const search = ref('')
/** 当前视图的未读条件。 */ const unreadOnly = ref(false)
/** 类型筛选选择。 */ const kindFilter = ref(BotKindFilter.All)
/** 工具筛选选择。 */ const providerFilter = ref(BotProviderFilter.All)
/** 当前界面是否有可清除的筛选。 */
const hasFilters = computed(
  () =>
    !!search.value.trim() ||
    unreadOnly.value ||
    kindFilter.value !== BotKindFilter.All ||
    providerFilter.value !== BotProviderFilter.All
)
/** 服务请求失败或提交中时停用写入。 */
const blocked = computed(() => props.loading || props.busy || !!props.error)
/** 独立助手行也显示其群内任务。一个成员有多项任务时，优先显示已开始或待确认的任务。 */
const memberActivities = computed(() => {
  const byMember = new Map<string, BotActivity>()
  for (const activity of props.activities.values()) {
    for (const [id, member] of activity.members) {
      const current = byMember.get(id)?.members.get(id)
      if (!current || (current.state === BotActivityState.Queued && member.state !== current.state))
        byMember.set(id, activity)
    }
  }
  return byMember
})

/** 清空表单筛选，重新向 Go 请求未筛选结果。 */
function clearFilters(): void {
  search.value = ''
  unreadOnly.value = false
  kindFilter.value = BotKindFilter.All
  providerFilter.value = BotProviderFilter.All
}
watch([search, unreadOnly, kindFilter, providerFilter], ([query, unreadOnly, kind, provider]) =>
  emit('filter', { query, unreadOnly, kind, provider })
)
</script>

<template>
  <aside class="bot-sidebar" aria-label="我的 Bot">
    <div class="bot-sidebar-tools flex shrink-0 items-center gap-2">
      <h1 class="bot-sidebar-heading text-xl font-medium leading-[30px]">我的 Bot</h1>
      <div class="bot-sidebar-search relative min-w-0 flex-1">
        <span
          class="pointer-events-none absolute top-1/2 left-2.5 z-10 flex -translate-y-1/2 text-muted-foreground"
          ><BotIcon name="search" :size="16" /></span
        ><Input
          v-model="search"
          aria-label="搜索 Bot"
          placeholder="搜索 Bot…"
          :maxlength="100"
          class="h-7 bg-muted rounded-md pl-8 text-xs leading-4"
        />
      </div>
      <DropdownMenu>
        <DropdownMenuTrigger as-child
          ><Button size="icon-sm" class="bot-sidebar-add" :disabled="blocked" aria-label="新增 Bot"
            ><BotIcon name="add-bot" :size="16" /></Button
        ></DropdownMenuTrigger>
        <DropdownMenuContent
          align="end"
          class="bot-menu w-52 [&_[data-slot=dropdown-menu-item]]:text-xs"
        >
          <DropdownMenuItem @select="emit('create', BotDialogKind.Create)"
            ><BotIcon name="menu-bot" :size="16" class="text-muted-foreground" />新建
            Bot</DropdownMenuItem
          >
          <DropdownMenuItem @select="emit('create', BotDialogKind.Templates)"
            ><BotIcon name="templates" :size="16" class="text-muted-foreground" />从模板新建
            Bot</DropdownMenuItem
          >
          <DropdownMenuItem @select="emit('create', BotDialogKind.Group)"
            ><BotIcon
              name="group"
              :size="16"
              class="text-muted-foreground"
            />添加群组聊天</DropdownMenuItem
          >
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
    <div class="flex shrink-0 gap-2" role="group" aria-label="Bot 筛选">
      <Button
        variant="ghost"
        size="sm"
        :aria-pressed="!unreadOnly"
        :class="['bot-filter', { 'bot-active': !unreadOnly }]"
        @click="unreadOnly = false"
        ><BotIcon name="action-grid" :size="16" />全部&nbsp; {{ bots.length }}</Button
      >
      <Button
        variant="ghost"
        size="sm"
        :aria-pressed="unreadOnly"
        :class="['bot-filter', { 'bot-active': unreadOnly }]"
        @click="unreadOnly = true"
        ><BotIcon name="action-mail" :size="16" />未读&nbsp; {{ unreadCount }}</Button
      >
      <Popover>
        <PopoverTrigger as-child>
          <Button variant="ghost" size="icon-sm" aria-label="更多 Bot 筛选">
            <BotIcon name="more" :size="16" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="start" class="bot-portal w-56 p-2">
          <div class="grid grid-cols-2 gap-2">
            <Select v-model="kindFilter"
              ><SelectTrigger size="sm" aria-label="Bot 类型筛选" class="w-full text-xs"
                ><SelectValue /></SelectTrigger
              ><SelectContent class="bot-portal [&_[data-slot=select-item]]:text-xs"
                ><SelectItem :value="BotKindFilter.All">所有类型</SelectItem
                ><SelectItem :value="BotKindFilter.Assistant">独立助手</SelectItem
                ><SelectItem :value="BotKindFilter.Group">群聊</SelectItem></SelectContent
              ></Select
            >
            <Select v-model="providerFilter"
              ><SelectTrigger size="sm" aria-label="Bot 工具筛选" class="w-full text-xs"
                ><SelectValue /></SelectTrigger
              ><SelectContent class="bot-portal [&_[data-slot=select-item]]:text-xs"
                ><SelectItem :value="BotProviderFilter.All">所有工具</SelectItem
                ><SelectItem :value="BotProviderFilter.Codex">Codex</SelectItem
                ><SelectItem :value="BotProviderFilter.Claude">Claude Code</SelectItem
                ><SelectItem :value="BotProviderFilter.Google">Google Antigravity</SelectItem
                ><SelectItem :value="BotProviderFilter.External">{{
                  aiProviderLabels[AiProvider.External]
                }}</SelectItem></SelectContent
              ></Select
            >
          </div>
        </PopoverContent>
      </Popover>
    </div>
    <MainBotEntry
      :name="mainName"
      :selected="mainSelected"
      :editable="mainEditable"
      :preview="mainPreview"
      :unread="dailyUnread"
      @select="emit('mainSelect')"
      @rename="emit('mainRename')"
    />
    <div
      v-if="hasFilters"
      class="flex shrink-0 items-center justify-between px-1 text-[11px] leading-[18px] text-muted-foreground"
    >
      <span>显示 {{ filtered.length }} 项</span
      ><Button variant="ghost" class="h-6 px-2 text-[11px]" @click="clearFilters">清除筛选</Button>
    </div>
    <p v-if="loading" role="status" class="px-3 py-4 text-[13px] text-muted-foreground">
      正在加载 Bot…
    </p>
    <div
      v-if="error"
      role="alert"
      class="rounded-lg border border-danger p-3 text-[12px] leading-5 text-danger"
    >
      <p>{{ error }}</p>
      <Button
        variant="outline"
        size="sm"
        class="mt-2 text-xs"
        :disabled="loading"
        @click="emit('retry')"
        >重试加载</Button
      >
    </div>
    <div
      class="sidebar-scroll scrollbar-visible scrollbar-slim flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto"
    >
      <template v-for="kind in [BotKind.Group, BotKind.Assistant]" :key="kind">
        <template v-if="filtered.some((bot) => bot.kind === kind)">
          <h2 class="text-[11px] font-normal leading-4 text-dim">
            {{ kind === BotKind.Group ? '群聊' : '独立助手' }}
          </h2>
          <BotListItem
            v-for="bot in filtered.filter((item) => item.kind === kind)"
            :key="bot.id"
            :bot="bot"
            :busy="blocked"
            :selected="selectedId === bot.id"
            :members="resolveGroupMembers(bot, bots)"
            :activity="
              kind === BotKind.Group ? activities.get(bot.id) : memberActivities.get(bot.id)
            "
            @select="emit('select', $event)"
            @edit="emit('edit', $event)"
            @delete="emit('delete', $event)"
            @unread="(id, value) => emit('unread', id, value)"
          />
        </template>
      </template>
      <p
        v-if="!filtered.length && !loading && !error"
        class="px-3 py-8 text-center text-[13px] text-muted-foreground"
      >
        {{
          !bots.length
            ? '还没有 Bot，点击上方加号创建'
            : search.trim() ||
                kindFilter !== BotKindFilter.All ||
                providerFilter !== BotProviderFilter.All
              ? '没有找到匹配的 Bot'
              : '没有未读消息'
        }}
      </p>
    </div>
  </aside>
</template>

<style scoped>
.bot-sidebar {
  --sidebar-padding-inline: 12px;
  width: var(--workspace-bot-sidebar-width);
  min-height: 0;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-block: 16px 20px;
  padding-inline: var(--sidebar-padding-inline);
  background: var(--material-sidebar);
  backdrop-filter: var(--surface-backdrop);
}
.bot-sidebar-heading {
  display: none;
}
:where([data-inset-traffic-lights]) .bot-sidebar-tools {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
}
:where([data-inset-traffic-lights]) .bot-sidebar-heading {
  display: block;
  grid-area: 1 / 1;
}
:where([data-inset-traffic-lights]) .bot-sidebar-add {
  grid-area: 1 / 2;
}
:where([data-inset-traffic-lights]) .bot-sidebar-search {
  grid-area: 2 / 1 / auto / -1;
}
.bot-filter {
  gap: 4px;
  padding: 0 10px;
  border: 1px solid transparent;
  font-size: 12px;
  color: var(--muted-foreground);
}
.bot-filter.bot-active {
  background: var(--muted);
  border-color: var(--border);
  color: var(--foreground);
}
</style>
