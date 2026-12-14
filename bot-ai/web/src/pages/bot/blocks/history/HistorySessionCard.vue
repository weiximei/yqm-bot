<script setup lang="ts">
/** 一条历史记录的私有卡片，消费已保存的摘要并向抽屉发出用户动作。 */
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import type { HistoryEntry } from '@/services/conversation-history'
import { aiProviderLabels } from '../../data'
import HistoryIcon from './HistoryIcon.vue'

defineProps<{
  /** 只读历史摘要。 */ entry: HistoryEntry
  /** 当前卡片是否展开动作区。 */ selected: boolean
  /** 切回原对话仍在等待服务。 */ locating: boolean
}>()
const emit = defineEmits<{
  /** 展开此卡片的动作。 */ select: []
  /** 打开此记录的只读预览。 */ open: []
  /** 切回该记录对应的工作台。 */ locate: []
  /** 复制会话 ID。 */ copy: []
  /** 以公开历史准备 Agent 草稿。 */ handoff: []
}>()
/** 历史列表以浏览器本地时区显示活动时刻。 */
const displayTime = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' })

/** 旧库时间超出浏览器的日期范围时省略日期。
 * @param milliseconds 已保存的 Unix 毫秒。
 * @returns 可显示的本地时间或空串。
 */
function timeLabel(milliseconds: number): string {
  const date = new Date(milliseconds)
  return Number.isNaN(date.getTime()) ? '' : displayTime.format(date)
}
</script>

<template>
  <article
    :aria-label="entry.title"
    class="history-session"
    :class="{ 'history-selected': selected }"
  >
    <div class="flex items-center gap-2">
      <button
        class="min-w-0 flex-1 truncate rounded-sm text-left text-sm font-medium leading-5 outline-none focus-visible:ring-2 focus-visible:ring-ring"
        :title="entry.title"
        :aria-expanded="selected"
        @click="emit('select')"
      >
        {{ entry.title }}
      </button>
      <DropdownMenu :modal="false">
        <DropdownMenuTrigger as-child>
          <Button
            variant="ghost"
            size="icon-sm"
            class="text-muted-foreground"
            :aria-label="entry.title + '操作'"
          >
            <HistoryIcon name="more" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" class="w-48 [&_[data-slot=dropdown-menu-item]]:text-xs">
          <DropdownMenuItem @select="emit('open')"
            ><HistoryIcon name="open" />打开对话</DropdownMenuItem
          >
          <DropdownMenuItem v-if="entry.canLocate" :disabled="locating" @select="emit('locate')">
            <HistoryIcon name="back" />切回对话
          </DropdownMenuItem>
          <DropdownMenuItem :disabled="!entry.messageCount" @select="emit('handoff')">
            <HistoryIcon name="handoff" />交接给其他 Agent
          </DropdownMenuItem>
          <DropdownMenuItem @select="emit('copy')"
            ><HistoryIcon name="copy" />复制会话 ID</DropdownMenuItem
          >
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
    <p
      v-if="entry.summary"
      class="line-clamp-2 whitespace-pre-line wrap-anywhere text-xs leading-[18px] text-muted-foreground"
    >
      {{ entry.summary }}
    </p>
    <div class="flex flex-wrap items-center gap-x-1.5 text-[11px] leading-4 text-muted-foreground">
      <span>{{ aiProviderLabels[entry.provider] }}</span>
      <span
        >Bot · {{ entry.messageCount }} 条消息<span v-if="timeLabel(entry.updatedAt)">
          · {{ timeLabel(entry.updatedAt) }}</span
        ></span
      >
      <span v-if="!entry.canLocate">只读</span>
    </div>
    <div v-if="selected" class="flex gap-2">
      <Button
        variant="outline"
        size="sm"
        class="flex-1 gap-1 border-border bg-muted px-2 text-xs"
        @click="emit('open')"
      >
        <HistoryIcon name="open" />打开对话
      </Button>
      <Button
        size="sm"
        class="flex-1 gap-1 px-2 text-xs"
        :disabled="locating || !entry.messageCount"
        @click="emit('handoff')"
      >
        <HistoryIcon name="handoff" />交接给其他 Agent
      </Button>
    </div>
  </article>
</template>

<style scoped>
.history-session {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 6px;
  padding: 8px 12px;
  border: 1px solid transparent;
  border-radius: 8px;
}
.history-session.history-selected {
  border-color: var(--border);
  background: var(--hover);
}
</style>
