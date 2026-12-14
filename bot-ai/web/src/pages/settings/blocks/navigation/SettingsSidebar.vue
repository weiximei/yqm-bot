<script setup lang="ts">
/** 设置页私有导航。父页协调受控分类与折叠值，macOS 无边框窗口通过外壳提供的尺寸为原生窗控留位。分类按钮在折叠后仍可通过键盘与读屏操作。无插槽与公开方法。 */
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { settingsCategories, type SettingsTab } from '../../types'

/** 当前分类，对应主内容和可刷新地址。 */
const tab = defineModel<SettingsTab>({ required: true })
/** true 收为图标栏，分类保持原样。 */
const collapsed = defineModel<boolean>('collapsed', { required: true })
/** 当前分类再次被选择时，父级可恢复该分类的根视图。 */
const emit = defineEmits<{ /** 用户重复选择的分类。 */ reselect: [tab: SettingsTab] }>()

/** 处理侧栏导航，同页重复选择通知设置入口。
 * @param target 用户选择的分类。
 */
function select(target: SettingsTab): void {
  if (tab.value === target) emit('reselect', target)
  else tab.value = target
}
</script>

<template>
  <aside class="settings-sidebar" :data-collapsed="collapsed">
    <div class="sidebar-heading">
      <div v-if="!collapsed" class="sidebar-title">
        <span class="sidebar-gear-slot" aria-hidden="true"><span class="sidebar-gear" /></span>设置
      </div>
      <Button
        variant="ghost"
        size="icon-sm"
        class="sidebar-toggle"
        :aria-label="collapsed ? '展开设置侧栏' : '收起设置侧栏'"
        :aria-expanded="!collapsed"
        aria-controls="settings-categories"
        @click="collapsed = !collapsed"
      >
        <span class="sidebar-toggle-icon" aria-hidden="true" />
      </Button>
    </div>
    <nav id="settings-categories" aria-label="设置分类" class="settings-categories">
      <Tooltip v-for="category in settingsCategories" :key="category.id">
        <TooltipTrigger as-child>
          <Button
            variant="ghost"
            :aria-label="category.label"
            :aria-current="tab === category.id ? 'page' : undefined"
            class="category-button"
            @click="select(category.id)"
          >
            <SettingsIcon :name="category.icon" :size="16" />
            <span v-if="!collapsed" class="category-label">{{ category.label }}</span>
          </Button>
        </TooltipTrigger>
        <TooltipContent v-if="collapsed" side="right">{{ category.label }}</TooltipContent>
      </Tooltip>
    </nav>
  </aside>
</template>

<style scoped>
.settings-sidebar {
  position: relative;
  display: flex;
  flex: 0 0 241px;
  flex-direction: column;
  gap: 4px;
  min-height: 0;
  padding: 24px 10px 18px;
  border-inline-end: 1px solid var(--border);
  background: var(--material-sidebar);
  backdrop-filter: var(--surface-backdrop);
}
.settings-sidebar[data-collapsed='true'] {
  flex-basis: 57px;
}
.sidebar-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 34px;
}
.sidebar-title {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-inline-start: 10px;
  white-space: nowrap;
  font-size: 16px;
  font-weight: 500;
  line-height: 26px;
}
.sidebar-gear-slot,
.sidebar-toggle {
  color: var(--muted-foreground);
}
.sidebar-toggle {
  width: 36px;
  height: 28px;
  --app-region: no-drag;
}
.sidebar-toggle-icon {
  width: 13.3333px;
  height: 13.3333px;
  background: currentColor;
  mask-image: url('@/assets/agent/collapse.svg');
  mask-repeat: no-repeat;
  mask-position: center;
}
.sidebar-gear-slot {
  display: grid;
  width: 17px;
  height: 17px;
  place-items: center;
}
.sidebar-gear {
  width: 14.1048px;
  height: 15.5579px;
  background: currentColor;
  mask: url('@/assets/settings/page-gear.svg') no-repeat center;
}
.settings-categories {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding-top: 16px;
  overflow: auto;
}
.category-button {
  width: 100%;
  height: 34px;
  flex-shrink: 0;
  justify-content: flex-start;
  gap: 9px;
  border-radius: 7px;
  padding: 0 10px;
  color: var(--muted-foreground);
}
.category-button[aria-current] {
  background: var(--sidebar-item-selected);
  color: var(--foreground);
  font-weight: 500;
}
.category-button .category-label {
  font-size: 13px;
  line-height: 20px;
}
:where([data-settings-window-layout]) .settings-sidebar::before {
  position: absolute;
  inset: 0 0 auto;
  height: min(24px, var(--mygo-titlebar-height, 0px));
  content: '';
  --app-region: drag;
}
@media (max-width: 760px) {
  .settings-sidebar {
    flex-basis: 132px;
  }
}
@media (max-width: 520px) {
  .settings-sidebar[data-collapsed='true'] {
    flex-basis: 49px;
    padding-inline: 6px;
  }
}

:where([data-inset-traffic-lights]) .settings-sidebar {
  /* MyGo 的自定义标题栏关于交通灯中心对称。原生尺寸为零时沿用主稿的标题行位置。 */
  --settings-heading-top: max(8px, calc((var(--workspace-window-controls-height, 0px) - 34px) / 2));
  padding-top: var(--settings-heading-top);
}
:where([data-inset-traffic-lights]) .settings-sidebar::before {
  height: var(--settings-heading-top);
}
:where([data-inset-traffic-lights]) .sidebar-heading {
  gap: 8px;
  --app-region: drag;
}
:where([data-inset-traffic-lights]) .sidebar-title {
  margin-inline-start: max(10px, calc(var(--workspace-window-controls-width, 0px) - 6px));
  padding-inline-start: 0;
}
:where([data-inset-traffic-lights]) .sidebar-gear-slot {
  display: none;
}
:where([data-inset-traffic-lights]) .settings-sidebar[data-collapsed='true'] {
  /* 顶部透出内容底色，边线与侧栏背景从同一高度开始。 */
  --settings-rail-top: max(42px, var(--workspace-window-controls-bottom, 0px));
  flex-basis: var(--settings-mac-rail-width);
  padding: calc(var(--settings-rail-top) + 2px) 10px 18px;
  border-inline-end: 0;
  background: linear-gradient(
    to bottom,
    transparent var(--settings-rail-top),
    var(--material-sidebar) var(--settings-rail-top)
  );
}
:where([data-inset-traffic-lights]) .settings-sidebar[data-collapsed='true']::before {
  height: var(--settings-rail-top);
}
:where([data-inset-traffic-lights]) .settings-sidebar[data-collapsed='true']::after {
  position: absolute;
  inset-block: var(--settings-rail-top) 0;
  inset-inline-end: 0;
  width: 1px;
  background: var(--border);
  content: '';
  pointer-events: none;
}
@media (max-width: 760px) {
  :where([data-inset-traffic-lights]) .settings-sidebar[data-collapsed='false'] {
    /* 给窗控后的留白、两个汉字、按钮及行内间距保留实际宽度。 */
    flex-basis: max(132px, calc(var(--workspace-window-controls-width, 0px) + 90px));
  }
}
</style>
