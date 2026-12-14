<script setup lang="ts">
/** 设置页私有导航区：直接复用 useNavigation 即时偏好；示意导航不响应业务点击，配置通过受控 Select 保存。无 Props、事件、公开方法或插槽。 */
import { storeToRefs } from 'pinia'
import {
  NavigationDock,
  NavigationItem,
  NavigationVisibility,
  useNavigationStore
} from '@/stores/navigation'
import NavigationIcon, {
  type NavigationIconName
} from '@/components/business/navigation/NavigationIcon.vue'
import ProfileSmile from '@/components/business/navigation/ProfileSmile.vue'
import SettingsSelect from '@/components/business/settings/SettingsSelect.vue'

/** 全应用共享导航状态、保存错误与既有操作，不创建第二份偏好。 */
const store = useNavigationStore()
/** 由同一 store 提供的实时可见状态及存储错误。 */
const { preferences, storageError } = storeToRefs(store)
/** 与原稿一致的静态预览顺序；不是可操作导航，避免预览影响当前工作台。 */
const previewIcons: readonly NavigationIconName[] = [
  NavigationItem.Bot,
  NavigationItem.Agent,
  NavigationItem.Testing,
  NavigationItem.Usage,
  NavigationItem.Settings
]

/** 将下拉值映射为共享停靠偏好，忽略未知值。
 * @param value left 左侧或 right 右侧。
 */
function updateDock(value: string): void {
  if (value === NavigationDock.Left || value === NavigationDock.Right) store.setDock(value)
}
</script>

<template>
  <div class="settings-stack">
    <section class="settings-card grid gap-3 p-4">
      <h3>导航预览</h3>
      <div class="navigation-previews">
        <div
          :class="[
            'navigation-position-preview',
            { 'dock-left': preferences.dock === NavigationDock.Left }
          ]"
        >
          <div class="preview-description">
            <h3>
              {{
                preferences.enabled
                  ? `在窗口${preferences.dock === NavigationDock.Left ? '左' : '右'}侧，随时切换工作台`
                  : '使用顶部导航切换工作台'
              }}
            </h3>
            <p class="settings-caption">业务切换不创建、不停止任务，也不提交当前表单。</p>
          </div>
          <div v-if="preferences.enabled" class="navigation-preview" aria-hidden="true">
            <div
              v-for="name in previewIcons"
              :key="name"
              :class="['preview-entry', { 'preview-current': name === NavigationItem.Settings }]"
            >
              <NavigationIcon :name="name" />
            </div>
            <div class="preview-divider" />
            <div class="preview-entry">
              <span class="preview-face"><ProfileSmile /></span>
            </div>
          </div>
        </div>
        <div class="navigation-position-preview">
          <div class="preview-description">
            <h3>关闭后的顶部导航</h3>
            <p class="settings-caption">工作台、设置和个人资料仍可从顶栏访问。</p>
            <div class="preview-compact-items" aria-hidden="true">
              <NavigationIcon v-for="name in previewIcons" :key="name" :name="name" />
            </div>
          </div>
        </div>
      </div>
    </section>
    <div class="settings-card divide-y divide-border px-4">
      <div class="navigation-setting-row">
        <div>
          <h3>悬浮导航</h3>
          <p>开启后显示在当前主窗口内</p>
        </div>
        <SettingsSelect
          :model-value="preferences.enabled ? NavigationVisibility.On : NavigationVisibility.Off"
          label="悬浮导航"
          :options="[
            { value: NavigationVisibility.On, label: '开启' },
            { value: NavigationVisibility.Off, label: '关闭悬浮导航' }
          ]"
          class="w-auto min-w-32"
          @update:model-value="store.setEnabled($event === NavigationVisibility.On)"
        />
      </div>
      <div class="navigation-setting-row">
        <div>
          <h3>停靠位置</h3>
          <p>
            覆盖在窗口{{ preferences.dock === NavigationDock.Left ? '左' : '右' }}侧，不参与内容布局
          </p>
        </div>
        <SettingsSelect
          :model-value="preferences.dock"
          label="停靠位置"
          :options="[
            { value: NavigationDock.Left, label: '左侧' },
            { value: NavigationDock.Right, label: '右侧' }
          ]"
          class="w-auto min-w-32"
          @update:model-value="updateDock"
        />
      </div>
      <div class="navigation-setting-row">
        <div>
          <h3>下次启动入口</h3>
          <p>下次启动进入所选工作台</p>
        </div>
        <SettingsSelect
          :model-value="preferences.startup"
          label="下次启动入口"
          :options="[
            { value: NavigationItem.Bot, label: 'Bot' },
            { value: NavigationItem.Agent, label: 'Agent 工作台' }
          ]"
          class="w-auto min-w-32"
          @update:model-value="store.setStartup"
        />
      </div>
    </div>
    <p class="settings-caption">导航偏好即时保存。切换工作台会保留原来的对话与输入。</p>
    <p v-if="storageError" role="status" class="settings-error">{{ storageError }}</p>
  </div>
</template>

<style scoped>
.navigation-previews {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
@media (max-width: 760px) {
  .navigation-previews {
    grid-template-columns: minmax(0, 1fr);
  }
}
.navigation-position-preview {
  display: flex;
  width: 100%;
  height: 120px;
  align-items: center;
  gap: 24px;
  padding: 4px 16px;
  background: var(--background);
  border: 1px solid var(--border);
  border-radius: 8px;
}
.preview-compact-items {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  padding: 6px;
  border-radius: 6px;
  background: var(--sidebar);
  color: var(--muted-foreground);
}
.preview-description {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 8px;
}
.preview-description h3 {
  font-size: 13px;
  line-height: 20px;
  font-weight: 500;
}
.dock-left .navigation-preview {
  order: -1;
}
.navigation-preview {
  display: flex;
  flex-direction: column;
  align-items: center;
  flex-shrink: 0;
  gap: 1.512px;
  width: 18.144px;
  padding: 1.512px;
  border: 0.378px solid var(--border);
  border-radius: 6.048px;
  background: var(--material-surface);
  backdrop-filter: var(--surface-backdrop);
  color: var(--muted-foreground);
}
.preview-entry {
  position: relative;
  display: grid;
  place-items: center;
  width: 15.12px;
  height: 15.12px;
  border: 0.378px solid transparent;
  border-radius: 3.024px;
}
/* 缩略示意按 Figma 导出的 0.378 比例显示已有导航素材，只缩小此预览，不缩放设置界面。 */
.preview-entry :deep(.navigation-icon),
.preview-face {
  position: absolute;
  transform: scale(0.378);
}
.preview-current {
  border-color: var(--primary);
  background: var(--accent);
}
.preview-divider {
  width: 9.072px;
  height: 3.024px;
  position: relative;
}
.preview-divider::after {
  content: '';
  position: absolute;
  top: 1.512px;
  left: 0;
  right: 0;
  height: 0.378px;
  background: var(--border);
}
.navigation-setting-row {
  display: flex;
  min-height: 64px;
  gap: 16px;
  align-items: center;
  padding: 8px 0;
  flex-wrap: wrap;
}
.navigation-setting-row > div {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.navigation-setting-row h3 {
  font-size: 12px;
  font-weight: 500;
  line-height: 18px;
}
.navigation-setting-row p {
  font-size: 11px;
  color: var(--muted-foreground);
  line-height: 18px;
}
.navigation-setting-row :deep([data-slot='select-value']) {
  justify-content: flex-end;
}
</style>
