<script setup lang="ts">
/** Bot 侧栏私有列表项：通过 Props 展示与 emits 选择，不改 Props；执行标记与未读独立。无插槽／公开方法。 */
import { computed, ref } from 'vue'
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator
} from '@/components/ui/dropdown-menu'
import { Button } from '@/components/ui/button'
import { GroupPhase, GroupQueueCause } from '@/services/group-dispatch'
import { BotActivityState, BotKind, type BotActivity, type BotEntry } from '../../types'
import {
  aiProviderLabels,
  botProviderIcon,
  formatActivity,
  summarizeGroupMembers
} from '../../data'
import BotAvatar from '../shared/BotAvatar.vue'
import BotIcon from '../shared/BotIcon.vue'

/** 列表展示数据与已选择身份由侧栏持有。 */
const props = defineProps<{
  /** 提交或读取失败时阻止列表操作。 */ busy?: boolean
  /** 当前行的记录。 */ bot: BotEntry
  /** true 保持 selected 背景，优先于 hover。 */ selected: boolean
  /** 当前群聊成员记录；独立助手为空。 */ members: readonly BotEntry[]
  /** 当前窗口内正在执行的回复。 */ activity?: BotActivity
}>()
/** 选择只通知父级；不会启动或停止任务。 */
const emit = defineEmits<{
  /** 手动已读／未读，不切换会话。 */ unread: [id: string, value: boolean]
  /** 请求选择已存在的记录。 */ select: [id: string]
  /** 编辑此行身份，不选择此行。 */ edit: [id: string]
  /** 请求删除确认，不直接修改数据。 */ delete: [id: string]
}>()
/** 更多菜单展开时保持按钮显示；Reka 负责 Esc、外部关闭和焦点恢复。 */
const menuOpen = ref(false)
/** 当前行对应成员的状态，未接收流式活动时为空。 */
const memberActivity = computed(() => props.activity?.members.get(props.bot.id))
/** 群聊只汇总本群的轮次，保持未读与执行标记独立。 */
const groupActivity = computed(() => {
  if (props.bot.kind !== BotKind.Group || props.activity?.owner !== props.bot.id) return undefined
  const states = [...props.activity.members.values()]
  return {
    running: states.filter(({ state }) => state === BotActivityState.Running).length,
    queued: states.filter(({ state }) => state === BotActivityState.Queued).length,
    waiting: states.filter(({ state }) => state === BotActivityState.Waiting).length
  }
})
/** 实际执行才显示运行环，成员忙碌时可同时有一项排队接力。 */
const running = computed(
  () =>
    memberActivity.value?.state === BotActivityState.Running ||
    memberActivity.value?.queueCause === GroupQueueCause.Member ||
    !!groupActivity.value?.running
)
/** 侧栏只显示最新正文的第一行，移除标题的 Markdown 标记。 */
const preview = computed(() => props.bot.preview?.split('\n', 1)[0]?.replace(/^#{1,6}\s+/, ''))
const waiting = computed(
  () => memberActivity.value?.state === BotActivityState.Waiting || !!groupActivity.value?.waiting
)
/** 当前这条目有尚未开始的任务。 */
const queued = computed(
  () => memberActivity.value?.state === BotActivityState.Queued || !!groupActivity.value?.queued
)
</script>

<template>
  <div
    class="bot-list-item"
    :class="{ 'bot-selected': selected, 'bot-menu-open': menuOpen }"
    :data-bot-id="bot.id"
  >
    <Button
      variant="ghost"
      class="bot-list-select"
      :disabled="busy"
      :aria-label="bot.name"
      :aria-current="selected ? 'true' : undefined"
      @click="emit('select', bot.id)"
    />
    <span class="pointer-events-none relative size-10 shrink-0">
      <BotAvatar
        :kind="bot.avatar"
        :size="40"
        :group="bot.kind === BotKind.Group ? members.map((member) => member.avatar) : []"
      />
      <span
        v-if="running || waiting || queued"
        class="absolute -right-1 -bottom-1 flex size-4 items-center justify-center rounded-full bg-sidebar"
        :aria-label="running ? '执行中' : waiting ? '等待确认' : '已排队'"
      >
        <BotIcon v-if="running" name="running" :size="12" class="bot-running text-primary" />
        <BotIcon v-else name="waiting" :size="12" class="text-warning" />
      </span>
    </span>
    <span class="bot-list-summary">
      <span class="bot-list-name-row">
        <span class="truncate text-[13px] font-medium leading-5">{{ bot.name }}</span>
        <span class="bot-list-action-slot">
          <span class="bot-list-time text-[11px] font-normal leading-[18px] text-dim">{{
            formatActivity(bot.updatedAt)
          }}</span>
          <DropdownMenu v-model:open="menuOpen">
            <DropdownMenuTrigger as-child>
              <Button
                variant="ghost"
                :disabled="busy"
                class="bot-list-more"
                :aria-label="'更多操作 ' + bot.name"
              >
                <BotIcon name="list-more" :size="16" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              align="end"
              :side-offset="8"
              :collision-padding="12"
              class="bot-menu bot-list-menu"
            >
              <DropdownMenuItem class="bot-list-menu-action" @select="emit('edit', bot.id)">
                <BotIcon name="list-edit" :size="16" />{{
                  bot.kind === BotKind.Group ? '编辑群聊' : '编辑 Bot'
                }}
              </DropdownMenuItem>
              <DropdownMenuItem
                class="bot-list-menu-action"
                @select="emit('unread', bot.id, !bot.unread)"
                ><BotIcon name="check-check" :size="16" />{{
                  bot.unread ? '标为已读' : '标为未读'
                }}</DropdownMenuItem
              >
              <DropdownMenuSeparator class="m-0 bg-border" />
              <DropdownMenuItem
                variant="destructive"
                class="bot-list-menu-action"
                :disabled="!!bot.deleteReason || running || waiting"
                :aria-describedby="bot.deleteReason ? 'bot-delete-reason-' + bot.id : undefined"
                @select="emit('delete', bot.id)"
              >
                <BotIcon name="list-trash" :size="16" />{{
                  bot.kind === BotKind.Group ? '删除群聊' : '删除 Bot'
                }}
              </DropdownMenuItem>
              <p
                v-if="bot.deleteReason"
                :id="'bot-delete-reason-' + bot.id"
                class="px-2 pb-1 text-[11px] leading-[18px] text-dim"
              >
                {{ bot.deleteReason }}
              </p>
            </DropdownMenuContent>
          </DropdownMenu>
        </span>
      </span>
      <span class="truncate text-xs font-normal leading-4 text-muted-foreground">{{
        activity && (running || waiting || queued)
          ? memberActivity?.task || activity.task
          : preview || bot.purpose || (bot.hasHistory ? '有历史对话' : '还没有对话')
      }}</span>
      <span class="flex items-center gap-1 text-[11px] font-normal leading-4 text-dim">
        <template v-if="bot.kind === BotKind.Group">
          {{
            groupActivity?.queued
              ? `${members.length} 位 Bot · 接力已排队`
              : groupActivity && (groupActivity.running || groupActivity.waiting)
                ? `${groupActivity.running} 位工作中 · ${groupActivity.waiting} 位待确认`
                : bot.groupPhase === GroupPhase.Complete
                  ? `${members.length} 位 Bot · 本轮已完成`
                  : summarizeGroupMembers(members)
          }}
        </template>
        <template v-else
          ><BotIcon :name="botProviderIcon(bot.provider)" :size="14" />{{
            aiProviderLabels[bot.provider]
          }}
          · {{ waiting ? '等待确认' : running ? '执行中' : queued ? '排队中' : '可用' }}</template
        >
      </span>
    </span>
    <span
      v-if="bot.unread"
      class="pointer-events-none absolute right-3 top-1/2 size-2 -translate-y-1/2 text-primary"
      aria-label="未读消息"
      ><BotIcon name="unread" :size="8"
    /></span>
  </div>
</template>

<style scoped>
.bot-list-item {
  position: relative;
  display: flex;
  justify-content: flex-start;
  align-items: center;
  width: 100%;
  flex-shrink: 0;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  text-align: left;
  background: transparent;
  color: var(--foreground);
}
.bot-list-item:hover,
.bot-list-item:focus-within,
.bot-list-item.bot-menu-open {
  background: var(--sidebar-item-hover);
}
.bot-list-item.bot-selected,
.bot-list-item.bot-selected:hover,
.bot-list-item.bot-selected:focus-within {
  background: var(--sidebar-item-selected);
}
.bot-list-summary {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  pointer-events: none;
}
.bot-list-select {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  border-radius: inherit;
  background: transparent !important;
}
.bot-list-name-row {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 20px;
  width: 100%;
}
.bot-list-name-row > :first-child {
  flex: 1;
  min-width: 0;
}
.bot-list-action-slot {
  position: relative;
  width: 28px;
  height: 24px;
  flex-shrink: 0;
}
.bot-list-time {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  white-space: nowrap;
}
.bot-list-more {
  position: absolute;
  right: 0;
  top: 0;
  width: 24px;
  height: 24px;
  padding: 0;
  border-radius: 6px;
  opacity: 0;
  pointer-events: auto;
}
.bot-list-item:hover .bot-list-more,
.bot-list-item:focus-within .bot-list-more,
.bot-menu-open .bot-list-more {
  opacity: 1;
}
.bot-list-item:hover .bot-list-time,
.bot-list-item:focus-within .bot-list-time,
.bot-menu-open .bot-list-time {
  visibility: hidden;
}
.bot-list-more[data-state='open'] {
  background: var(--hover);
}
</style>
<style>
.bot-list-menu {
  width: 208px;
  padding: 4px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  border-radius: 8px;
  background: var(--surface);
  box-shadow: var(--navigation-shadow);
}
.bot-list-menu-action {
  font-size: 12px;
  font-weight: 500;
  border-radius: 6px;
}
.bot-list-menu-action[data-disabled] {
  color: var(--dim);
  opacity: 1;
}
</style>
