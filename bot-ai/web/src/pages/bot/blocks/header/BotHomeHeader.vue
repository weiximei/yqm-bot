<script setup lang="ts">
/** Bot 首页私有页眉。保留侧栏折叠和群聊标题。共享入口由应用悬浮栏承载。
 * macOS 内嵌交通灯时，侧栏按钮在展开和收起两种状态下均按原生标题区域居中。
 */
import { Button } from '@/components/ui/button'
import BotIcon from '../shared/BotIcon.vue'
import SystemUsage from '@/components/business/workbench/SystemUsage.vue'

/** 折叠及群聊身份由页面控制。 */
defineProps<{
  /** true 时侧栏收起。 */ collapsed: boolean
  /** 当前页面可见时采样系统占用。 */ active: boolean
  /** 当前群聊名称，独立助手时为空。 */ groupName: string
  /** 当前群聊成员摘要。 */ groupSummary: string
}>()

/** 点击原折叠控件时向页面传递意图。 */
const emit = defineEmits<{
  /** 折叠或展开 Bot 侧栏，无载荷。 */ toggle: []
}>()
</script>

<template>
  <header :class="['bot-window-header', { 'bot-collapsed': collapsed }]">
    <div v-if="!collapsed" class="bot-sidebar-title-background">
      <h1 class="bot-window-heading text-xl font-medium leading-[30px]">我的 Bot</h1>
    </div>
    <Button
      variant="ghost"
      class="bot-sidebar-toggle"
      :aria-label="collapsed ? '展开 Bot 侧栏' : '收起 Bot 侧栏'"
      :aria-expanded="!collapsed"
      @click="emit('toggle')"
      ><BotIcon name="collapse" class="text-muted-foreground"
    /></Button>
    <div v-if="groupName" class="bot-group-window-title">
      <span class="truncate">{{ groupName }}</span>
      <span class="truncate text-xs text-muted-foreground">{{ groupSummary }}</span>
    </div>
    <SystemUsage v-if="collapsed || active" class="bot-title-usage" :active="active" />
  </header>
</template>

<style scoped>
.bot-window-header {
  position: relative;
  flex: 0 0 36px;
}
.bot-title-usage {
  position: absolute;
  right: 24px;
  top: 6px;
}
.bot-sidebar-title-background {
  position: absolute;
  inset: 0 auto auto 0;
  width: var(--workspace-bot-sidebar-width);
  height: 48px;
  padding: 12px;
  background: var(--material-sidebar);
}
.bot-sidebar-toggle {
  position: absolute;
  left: calc(var(--workspace-bot-sidebar-width) - 40px);
  top: 14px;
  width: 28px;
  height: 28px;
  padding: 0;
  border-radius: 8px;
}
.bot-collapsed .bot-sidebar-toggle {
  left: 16px;
  top: 4px;
}
.bot-group-window-title {
  position: absolute;
  top: 6px;
  right: 182px;
  left: calc(var(--workspace-bot-sidebar-width) + 52px);
  display: flex;
  gap: 12px;
  align-items: center;
  font-size: 16px;
  line-height: 24px;
}
.bot-collapsed .bot-group-window-title {
  left: 64px;
}
:where([data-inset-traffic-lights]) .bot-window-header {
  --app-region: drag;
  flex-basis: max(36px, var(--workspace-window-controls-height));
}
:where([data-inset-traffic-lights]) .bot-sidebar-title-background {
  height: 100%;
}
:where([data-inset-traffic-lights]) .bot-window-heading {
  display: none;
}
:where([data-inset-traffic-lights]) .bot-window-header .bot-sidebar-toggle {
  /* MyGo 的标题区在交通灯上下等量留白。用同一高度居中，折叠时只改变横向位置。 */
  top: 50%;
  transform: translateY(-50%);
}
:where([data-inset-traffic-lights]) .bot-collapsed .bot-sidebar-toggle {
  left: calc(16px + var(--workspace-window-controls-width));
}
:where([data-inset-traffic-lights]) .bot-collapsed .bot-group-window-title {
  left: calc(64px + var(--workspace-window-controls-width));
}
@media (max-width: 640px) {
  .bot-title-usage {
    right: 12px;
  }
  .bot-group-window-title,
  .bot-window-header:not(.bot-collapsed) .bot-title-usage {
    display: none;
  }
}
</style>
