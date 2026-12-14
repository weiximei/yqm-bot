<script setup lang="ts">
/** 历史抽屉私有的搜索和筛选区，由抽屉持有四个受控值。 */
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import { HistoryOrder, HistoryScope } from '@/services/conversation-history'
import { AiProvider, BotProviderFilter } from '../../types'
import { aiProviderLabels } from '../../data'
import HistoryIcon from './HistoryIcon.vue'

/** 搜索标题、归属和已保存正文。 */ const query = defineModel<string>('query', { required: true })
/** 当前已选择的历史范围。 */ const scope = defineModel<HistoryScope>('scope', { required: true })
/** 当前排序方向。 */ const order = defineModel<HistoryOrder>('order', { required: true })
/** 筛选已知工具，All 表示不限。 */ const provider = defineModel<
  AiProvider | BotProviderFilter.All
>('provider', { required: true })
/** 范围控件的文案与原图。 */
const scopes: Record<
  HistoryScope,
  { /** 按钮文字。 */ label: string; /** Desktop 图标。 */ icon: 'grid' | 'clock' | 'project' }
> = {
  [HistoryScope.All]: { label: '全部', icon: 'grid' },
  [HistoryScope.Window]: { label: '当前窗口', icon: 'clock' },
  [HistoryScope.Project]: { label: '当前项目', icon: 'project' }
}
</script>

<template>
  <div class="flex shrink-0 flex-col gap-2 px-5 pt-1 pb-3">
    <div class="relative">
      <span
        class="pointer-events-none absolute top-1/2 left-2.5 flex -translate-y-1/2 text-muted-foreground"
      >
        <HistoryIcon name="search" />
      </span>
      <Input
        v-model="query"
        aria-label="搜索历史"
        placeholder="搜索标题或对话内容…"
        :maxlength="100"
        class="h-[var(--control-height-sm)] rounded-md border-border bg-muted pl-8 text-xs leading-4 dark:bg-muted"
      />
    </div>
    <div class="flex gap-1 rounded-md bg-muted p-0.5" role="group" aria-label="历史范围">
      <Button
        v-for="value in Object.values(HistoryScope)"
        :key="value"
        variant="ghost"
        size="sm"
        :aria-pressed="scope === value"
        class="flex-1 gap-1 px-2 text-xs leading-4 text-muted-foreground aria-pressed:bg-hover aria-pressed:text-foreground"
        @click="scope = value"
      >
        <HistoryIcon :name="scopes[value].icon" :size="14" />{{ scopes[value].label }}
      </Button>
    </div>
    <div class="grid grid-cols-2 gap-2">
      <Select v-model="provider">
        <SelectTrigger
          size="sm"
          aria-label="历史 CLI"
          class="w-full border-border bg-muted px-2.5 text-xs"
        >
          <HistoryIcon name="terminal" class="text-muted-foreground" /><SelectValue
            class="flex-1 text-left"
          />
        </SelectTrigger>
        <SelectContent class="[&_[data-slot=select-item]]:text-xs">
          <SelectItem :value="BotProviderFilter.All">全部 CLI</SelectItem>
          <SelectItem v-for="tool in Object.values(AiProvider)" :key="tool" :value="tool">
            {{ aiProviderLabels[tool] }}
          </SelectItem>
        </SelectContent>
      </Select>
      <Select v-model="order">
        <SelectTrigger
          size="sm"
          aria-label="历史排序"
          class="w-full border-border bg-muted px-2.5 text-xs"
        >
          <HistoryIcon name="clock" class="text-muted-foreground" /><SelectValue
            class="flex-1 text-left"
          />
        </SelectTrigger>
        <SelectContent class="[&_[data-slot=select-item]]:text-xs">
          <SelectItem :value="HistoryOrder.Recent">{{
            scope === HistoryScope.Window ? '最近访问' : '最近更新'
          }}</SelectItem>
          <SelectItem :value="HistoryOrder.Oldest">{{
            scope === HistoryScope.Window ? '最早访问' : '最早更新'
          }}</SelectItem>
        </SelectContent>
      </Select>
    </div>
  </div>
</template>
