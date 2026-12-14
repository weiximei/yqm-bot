<script setup lang="ts">
/** 设置页私有外观区：唯一主题状态由 useTheme 持有，选项即时生效并保存；无 Props、事件、公开方法或插槽，切换不卸载其他设置表单。 */
import { Button } from '@/components/ui/button'
import { Slider } from '@/components/ui/slider'
import { ColorMode, SurfaceMaterial, useTheme } from '@/composables/useTheme'
import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
import { SettingsActionIcon } from '@/pages/settings/types'
import AppearancePreview from './AppearancePreview.vue'
import violet from '@/assets/settings/swatch-violet.svg'
import blue from '@/assets/settings/swatch-blue.svg'
import green from '@/assets/settings/swatch-green.svg'
import amber from '@/assets/settings/swatch-amber.svg'

/** 共用主题注册表及操作，错误在本区展示，不建立存储副本。 */
const {
  themes,
  currentTheme,
  currentLabel,
  colorMode,
  resolvedMode,
  material,
  blurStrength,
  storageError,
  setTheme,
  setColorMode,
  setMaterial,
  setBlurStrength
} = useTheme()
/** 原稿四个原生 12×12 px 色样；选中态使用根主题焦点环，不把 SVG 当控件。 */
const swatches = { violet, blue, green, amber }
/** 与既有持久化 ID 对应的文案及动作图标；图标仅展示，模式状态仍由共享主题管理。 */
const modes = [
  { id: ColorMode.Light, label: '浅色', icon: SettingsActionIcon.Sun },
  { id: ColorMode.Dark, label: '深色', icon: SettingsActionIcon.Moon },
  { id: ColorMode.System, label: '跟随系统', icon: SettingsActionIcon.Monitor }
] as const

/** 将 Reka 的单滑块值交给共享主题校验；空数组不修改现值。
 * @param values 滑块数值数组，本区只使用首个值，单位 px。
 */
function updateBlur(values: number[] | undefined): void {
  if (values?.[0] !== undefined) setBlurStrength(values[0])
}
</script>

<template>
  <div class="appearance-settings">
    <div class="appearance-row settings-card appearance-mode">
      <div class="setting-copy">
        <h3>主题模式</h3>
        <p>主题模式与主题色可独立组合。</p>
      </div>
      <div class="mode-options" role="group" aria-label="主题模式">
        <Button
          v-for="mode in modes"
          :key="mode.id"
          variant="ghost"
          :aria-pressed="colorMode === mode.id"
          :class="['mode-option', { active: colorMode === mode.id }]"
          @click="setColorMode(mode.id)"
          ><SettingsIcon :name="mode.icon" :size="16" class="text-foreground" />{{
            mode.label
          }}</Button
        >
      </div>
    </div>
    <p v-if="colorMode === ColorMode.System" class="settings-caption" aria-live="polite">
      当前系统外观：{{ resolvedMode === ColorMode.Dark ? '深色' : '浅色' }}
    </p>
    <section class="preview-section settings-card">
      <div class="preview-heading">
        <h3>效果预览</h3>
        <span
          >{{ resolvedMode === ColorMode.Light ? '浅色' : '深色' }} ·
          {{ material === SurfaceMaterial.Glass ? '毛玻璃' : '纯色' }} · {{ currentLabel }}</span
        >
      </div>
      <AppearancePreview />
    </section>
    <div class="material-settings settings-card">
      <div class="appearance-row">
        <div class="setting-copy">
          <h3>界面材质</h3>
          <p>用于侧栏、悬浮栏和弹窗，聊天内容保持纯色。</p>
        </div>
        <div class="flex gap-1" role="group" aria-label="界面材质">
          <Button
            variant="ghost"
            :class="['material-option', { active: material === SurfaceMaterial.Solid }]"
            :aria-pressed="material === SurfaceMaterial.Solid"
            @click="setMaterial(SurfaceMaterial.Solid)"
            ><SettingsIcon
              :name="SettingsActionIcon.Square"
              :size="16"
              class="text-foreground"
            />纯色</Button
          >
          <Button
            variant="ghost"
            :class="['material-option', { active: material === SurfaceMaterial.Glass }]"
            :aria-pressed="material === SurfaceMaterial.Glass"
            @click="setMaterial(SurfaceMaterial.Glass)"
            ><SettingsIcon
              :name="SettingsActionIcon.Layers"
              :size="16"
              class="text-foreground"
            />毛玻璃</Button
          >
        </div>
      </div>
      <div class="blur-row">
        <div class="setting-copy">
          <h3>磨砂强度</h3>
          <p>8–40 px，步长 4 px。</p>
        </div>
        <div class="blur-control">
          <Slider
            thumb-label="磨砂强度"
            :model-value="[blurStrength]"
            :min="8"
            :max="40"
            :step="4"
            :disabled="material === SurfaceMaterial.Solid"
            @update:model-value="updateBlur"
          /><output class="settings-caption">{{ blurStrength }} px</output>
        </div>
      </div>
    </div>
    <section class="theme-section settings-card" aria-label="主题色">
      <div class="preview-heading">
        <h3>主题色</h3>
        <span>切换色板即可预览，主题色即时应用。</span>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button
          v-for="theme in themes"
          :key="theme.id"
          :data-theme-id="theme.id"
          variant="ghost"
          :aria-pressed="currentTheme === theme.id"
          :class="['theme-option', { 'theme-active': currentTheme === theme.id }]"
          @click="setTheme(theme.id)"
        >
          <img :src="swatches[theme.id]" width="12" height="12" alt="" /><span>{{
            theme.label
          }}</span>
        </Button>
      </div>
    </section>
    <p v-if="storageError" role="status" class="settings-error">{{ storageError }}</p>
  </div>
</template>

<style scoped>
.appearance-settings {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.appearance-settings .settings-card {
  padding: 14px;
}
.appearance-settings .appearance-mode {
  min-height: 89px;
}
.appearance-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.setting-copy {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.setting-copy h3 {
  font-size: 12px;
  font-weight: 500;
  line-height: 20px;
}
.setting-copy p {
  font-size: 11px;
  line-height: 16px;
  color: var(--muted-foreground);
}
.mode-options {
  display: flex;
  flex-shrink: 0;
  gap: 4px;
  flex-wrap: wrap;
}
.mode-option {
  height: var(--control-height);
  flex: none;
  border: 1px solid transparent;
  border-radius: 6px;
  font-size: 12px;
  color: var(--muted-foreground);
  padding: 0 9px;
}
.active {
  background: var(--sidebar-item-selected);
  color: var(--foreground);
}
.preview-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.preview-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 12px;
  font-size: 12px;
  line-height: 18px;
}
.preview-heading span {
  color: var(--muted-foreground);
}
.material-settings {
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.material-settings .appearance-row {
  padding-block: 9px;
}
.material-option {
  height: var(--control-height-sm);
  width: 86px;
  border-radius: 6px;
  border: 1px solid transparent;
  font-size: 12px;
  color: var(--muted-foreground);
}
.material-option.active {
  border-color: var(--border);
  color: var(--foreground);
}
.blur-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 40px;
  border-top: 1px solid var(--border);
  padding-block: 9px;
}
.blur-control {
  width: min(184px, 56%);
  display: flex;
  align-items: center;
  gap: 16px;
}
.blur-control output {
  width: 36px;
  flex-shrink: 0;
  text-align: right;
}
.blur-control :deep([data-slot='slider-track']) {
  height: 4px;
  background: var(--hover);
}
.blur-control :deep([data-slot='slider-thumb']) {
  width: calc(var(--control-slider-thumb) - 2px);
  height: calc(var(--control-slider-thumb) - 2px);
  background: var(--primary);
  border: 0;
}
.theme-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.theme-option {
  justify-content: flex-start;
  width: 88px;
  height: 32px;
  padding: 0 7px;
  gap: 7px;
  border: 1px solid transparent;
  border-radius: 7px;
  font-weight: 400;
  color: var(--foreground);
}
.theme-active {
  border-color: var(--primary);
  background: var(--accent);
}
@media (max-width: 650px) {
  .appearance-row {
    align-items: flex-start;
    flex-direction: column;
    gap: 6px;
  }
  .mode-options {
    max-width: 100%;
  }
  .theme-section > div:last-child {
    flex-wrap: wrap;
  }
}
</style>
