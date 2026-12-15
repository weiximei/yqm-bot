<script setup lang="ts">
/** Bot 侧栏共用列表行。调用方提供头像、消息预览和菜单内容，行只处理选择和菜单焦点。 */
import { ref } from 'vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import BotIcon from '../shared/BotIcon.vue'

/** 两类会话都使用相同的布局、状态颜色和菜单。 */
defineProps<{
  /** 当前角色名称。 */ name: string
  /** 当前行是否选中。 */ selected: boolean
  /** 暂停选择时为 true。 */ disabled?: boolean
  /** 暂停菜单时为 true。 */ menuDisabled?: boolean
  /** 菜单的无障碍名称，默认组合角色名称。 */ menuLabel?: string
  /** 最近活动的展示文案，空时隐藏。 */ time?: string
}>()
/** 头像包含活动标记；预览、状态和菜单项按各自会话类型提供。 */
defineSlots<{
  avatar(): unknown
  preview?(): unknown
  status?(): unknown
  actions(): unknown
  marker?(): unknown
}>()
/** 选择事件只打开所属会话。 */
const emit = defineEmits<{ /** 请求打开此会话。 */ select: [] }>()
/** 菜单打开期间保持行操作可见。 */
const menuOpen = ref(false)
</script>

<template>
  <div class="bot-list-item" :class="{ 'bot-selected': selected, 'bot-menu-open': menuOpen }">
    <Button
      variant="ghost"
      class="bot-list-select"
      :disabled="disabled"
      :aria-label="name"
      :aria-current="selected ? 'true' : undefined"
      @click="emit('select')"
    />
    <span class="pointer-events-none relative size-10 shrink-0">
      <slot name="avatar" />
    </span>
    <span class="bot-list-summary">
      <span class="bot-list-name-row">
        <span class="truncate text-[13px] font-medium leading-5">{{ name }}</span>
        <span class="bot-list-action-slot">
          <span v-if="time" class="bot-list-time text-[11px] font-normal leading-[18px] text-dim">{{
            time
          }}</span>
          <DropdownMenu v-model:open="menuOpen">
            <DropdownMenuTrigger as-child>
              <Button
                variant="ghost"
                :disabled="menuDisabled || disabled"
                class="bot-list-more"
                :aria-label="menuLabel ?? '更多操作 ' + name"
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
              <slot name="actions" />
            </DropdownMenuContent>
          </DropdownMenu>
        </span>
      </span>
      <span
        v-if="$slots.preview"
        class="truncate text-xs font-normal leading-4 text-muted-foreground"
        ><slot name="preview"
      /></span>
      <span
        v-if="$slots.status"
        class="flex items-center gap-1 text-[11px] font-normal leading-4 text-dim"
        ><slot name="status"
      /></span>
    </span>
    <slot name="marker" />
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
