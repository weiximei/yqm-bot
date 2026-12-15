<script setup lang="ts">
/** Bot 侧栏私有列表项：通过 Props 展示与 emits 选择，不改 Props；执行标记与未读独立。无插槽／公开方法。 */
import { computed } from 'vue'
import { DropdownMenuItem, DropdownMenuSeparator } from '@/components/ui/dropdown-menu'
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
import BotListRow from './BotListRow.vue'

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
/** 当前回复正在等待用户处理时显示等待标志。 */
const waiting = computed(
  () => memberActivity.value?.state === BotActivityState.Waiting || !!groupActivity.value?.waiting
)
/** 当前这条目有尚未开始的任务。 */
const queued = computed(
  () => memberActivity.value?.state === BotActivityState.Queued || !!groupActivity.value?.queued
)
</script>

<template>
  <BotListRow
    :name="bot.name"
    :selected="selected"
    :disabled="busy"
    :time="formatActivity(bot.updatedAt)"
    :data-bot-id="bot.id"
    @select="emit('select', bot.id)"
  >
    <template #avatar>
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
    </template>
    <template #actions>
      <DropdownMenuItem class="bot-list-menu-action" @select="emit('edit', bot.id)">
        <BotIcon name="list-edit" :size="16" />{{
          bot.kind === BotKind.Group ? '编辑群聊' : '编辑 Bot'
        }}
      </DropdownMenuItem>
      <DropdownMenuItem class="bot-list-menu-action" @select="emit('unread', bot.id, !bot.unread)"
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
    </template>
    <template #preview>
      {{
        activity && (running || waiting || queued)
          ? memberActivity?.task || activity.task
          : preview || bot.purpose || (bot.hasHistory ? '有历史对话' : '还没有对话')
      }}
    </template>
    <template #status>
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
    </template>
    <template #marker>
      <span
        v-if="bot.unread"
        class="pointer-events-none absolute right-3 top-1/2 size-2 -translate-y-1/2 text-primary"
        aria-label="未读消息"
        ><BotIcon name="unread" :size="8"
      /></span>
    </template>
  </BotListRow>
</template>
