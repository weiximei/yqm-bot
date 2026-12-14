<script setup lang="ts">
/**
 * 公共窗口内导航：受控 dock / historyOpen，不持有页面或任务状态。
 * history 切换抽屉，appearance / navigation 定位设置分类。
 * compact 为隐藏悬浮栏后的顶部备用布局；Reka 管理焦点和浮层，无组件外监听。
 * 竖向导航固定在视口侧边，距边缘 8 CSS px，覆盖正文和非模态抽屉。顶部显示 32 CSS px 品牌图。
 * 窄屏或关闭悬浮栏后使用顶部横向入口。
 * @example
 * <FloatingNavigation :history-open="historyOpen" @select="navigate" />
 */
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import yqmtoatLogo from '@/assets/brand/yqmtoat.png'
import NavigationIcon, { type NavigationIconName } from './NavigationIcon.vue'
import ProfileMenu from './ProfileMenu.vue'
import { NavigationDock, NavigationItem, type WorkspacePage } from '@/stores/navigation'

/** 固定导航项；页面入口和共享面板动作使用相同图标体系。 */
interface NavigationEntry {
  /** 同时用作素材名称及事件身份。 */
  id: NavigationIconName
  /** 悬浮提示与读屏名称。 */
  label: string
}
/** Figma 中从上到下排列的六个固定业务 / 共享入口。 */
const entries: readonly NavigationEntry[] = [
  { id: NavigationItem.Bot, label: 'Bot' },
  { id: NavigationItem.Agent, label: 'Agent 工作台' },
  { id: NavigationItem.Testing, label: 'AI 测试' },
  { id: NavigationItem.Usage, label: '用量' },
  { id: NavigationItem.History, label: '代理对话历史' },
  { id: NavigationItem.Settings, label: '设置' }
]
/** 由应用外壳提供的导航状态，不在组件内读取持久化。 */
const props = withDefaults(
  defineProps<{
    /** 当前工作台页面。 */
    page?: WorkspacePage
    /** 个人资料已保存的名称。 */
    profileName?: string
    /** 浮动停靠方向，紧凑布局忽略，默认 right。 */
    dock?: NavigationDock
    /** 历史抽屉是否打开，用于按钮反馈。 */
    historyOpen?: boolean
    /** true 渲染顶部备用导航，默认 false。 */
    compact?: boolean
  }>(),
  {
    dock: NavigationDock.Right,
    historyOpen: false,
    compact: false,
    page: NavigationItem.Bot,
    profileName: ''
  }
)
/** 动作统一交给应用外壳，避免同级组件互相调用。 */
const emit = defineEmits<{
  /** 切换历史抽屉，不改变当前页。 */
  history: []
  /** 切换当前工作台。 */
  select: [page: WorkspacePage]
  /** 打开本机个人资料。 */
  profile: []
  /** 打开设置的外观分类。 */
  appearance: []
  /** 打开导航设置。 */
  navigation: []
}>()

/** 分发按钮动作；固定页面只修改可见入口，共享面板单独通知父级。
 * @param id 被点击的固定导航身份。
 */
function activate(id: NavigationIconName): void {
  if (id === NavigationItem.History) emit('history')
  else emit('select', id)
}
</script>

<template>
  <nav
    data-global-navigation
    :aria-label="compact ? '备用导航' : '全局悬浮导航'"
    :class="['global-navigation', { 'navigation-compact': compact }, `navigation-${dock}`]"
  >
    <img :src="yqmtoatLogo" class="navigation-brand" width="32" height="32" alt="Yqmtoat" />
    <Tooltip v-for="entry in entries" :key="entry.id">
      <TooltipTrigger as-child>
        <Button
          variant="ghost"
          size="icon-lg"
          :data-nav-id="entry.id"
          :id="entry.id === NavigationItem.History ? 'bot-history-trigger' : undefined"
          :aria-label="entry.label"
          :aria-current="page === entry.id ? 'page' : undefined"
          :aria-pressed="entry.id === NavigationItem.History ? historyOpen : undefined"
          :class="[
            'navigation-button rounded-lg p-0 text-muted-foreground',
            {
              'navigation-selected': historyOpen
                ? entry.id === NavigationItem.History
                : page === entry.id
            }
          ]"
          @click="activate(entry.id)"
        >
          <NavigationIcon :name="entry.id" />
          <span class="sr-only">{{ entry.label }}</span>
        </Button>
      </TooltipTrigger>
      <TooltipContent
        :side="compact ? 'bottom' : dock === NavigationDock.Right ? 'left' : 'right'"
        :side-offset="12"
        >{{ entry.label }}</TooltipContent
      >
    </Tooltip>
    <div class="navigation-separator" aria-hidden="true"><span /></div>
    <ProfileMenu
      :side="compact ? 'bottom' : dock === NavigationDock.Left ? 'right' : 'left'"
      :profile-name="profileName"
      @profile="emit('profile')"
      @settings="emit('appearance')"
      @navigation="emit('navigation')"
    />
  </nav>
</template>

<style scoped>
.global-navigation {
  --control-height-lg: 32px;
  position: fixed;
  top: 50%;
  z-index: 30;
  display: flex;
  width: calc(var(--control-height-lg) + 8px);
  transform: translateY(-50%);
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 4px 3px;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--material-surface);
  backdrop-filter: var(--surface-backdrop);
  box-shadow: var(--navigation-shadow);
  /* 标志、分隔线和按钮间隙允许点击或滚动下方内容。 */
  pointer-events: none;
}
.global-navigation :deep(button) {
  pointer-events: auto;
}
.navigation-right {
  right: 8px;
}
.navigation-left {
  left: 8px;
}
.navigation-brand {
  flex-shrink: 0;
  pointer-events: none;
}
.navigation-button {
  border: 1px solid transparent;
  flex-shrink: 0;
}
.navigation-button[aria-disabled='true'] {
  cursor: default;
}
.navigation-button:hover {
  background: var(--hover);
}
.navigation-button.navigation-selected,
.navigation-button.navigation-selected:hover {
  border-color: var(--primary);
  background: var(--accent);
}
.navigation-separator {
  display: grid;
  place-items: center;
  width: 100%;
  height: 8px;
}
.navigation-separator span {
  width: 24px;
  height: 1px;
  background: var(--border);
}
.navigation-compact {
  position: absolute;
  top: 8px;
  right: 8px;
  left: auto;
  width: auto;
  transform: none;
  flex-direction: row;
  gap: 2px;
  padding: 0;
  border: 0;
  border-radius: 0;
  box-shadow: none;
  background: transparent;
}
.navigation-compact .navigation-brand {
  display: none;
}
.navigation-compact .navigation-separator {
  width: 8px;
  height: var(--control-height-lg);
}
.navigation-compact .navigation-separator span {
  width: 1px;
  height: 24px;
}
@media (max-width: 640px) {
  .global-navigation {
    position: absolute;
    top: 8px;
    right: 8px;
    left: auto;
    width: auto;
    transform: none;
    flex-direction: row;
    gap: 2px;
    padding: 0;
    border: 0;
    box-shadow: none;
    background: var(--material-surface);
  }
  .navigation-brand {
    display: none;
  }
  .navigation-separator {
    width: 8px;
    height: var(--control-height-lg);
  }
  .navigation-separator span {
    width: 1px;
    height: 24px;
  }
}
</style>
