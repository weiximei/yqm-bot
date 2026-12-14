<script setup lang="ts">
/** 外观设置私有预览：消费根主题、材质、强度和控件尺寸，展示固定设计示例，无 Props、事件、公开方法或真实发送动作。 */
import { computed } from 'vue'
import { NavigationItem } from '@/stores/navigation'
import NavigationIcon from '@/components/business/navigation/NavigationIcon.vue'
import { ColorMode, ThemeId, useTheme } from '@/composables/useTheme'
import glowBlue from '@/assets/settings/glow-blue-dense.svg'
import glowLight from '@/assets/settings/glow-light-dense.svg'
import glow from '@/assets/settings/glow-dense.svg'
/** 全局主题色和解析后的亮暗模式，不创建监听或偏好副本。 */
const { currentTheme, resolvedMode } = useTheme()
/** 雾霭蓝使用 Web 原稿的蓝色光晕，浅色模式沿用该素材。其他主题保留既有亮暗素材。 */
const previewGlow = computed(() => {
  if (currentTheme.value === ThemeId.Blue) return glowBlue
  return resolvedMode.value === ColorMode.Light ? glowLight : glow
})
</script>

<template>
  <div class="appearance-preview" aria-label="材质效果预览">
    <img class="desktop-glow" :src="previewGlow" alt="" />
    <div class="preview-window">
      <div class="preview-sidebar">
        <p class="preview-heading">我的 Bot</p>
        <span class="preview-bot preview-selected"
          ><NavigationIcon :name="NavigationItem.Bot" />研究助手</span
        >
        <span class="preview-bot"><NavigationIcon :name="NavigationItem.Bot" />写作助手</span>
      </div>
      <div class="preview-content">
        <p class="preview-heading">研究助手</p>
        <p class="preview-message">我已整理出两条关键结论。</p>
        <div class="preview-composer">
          <span class="preview-placeholder">给研究助手发消息…</span>
          <span class="preview-send"
            ><span class="preview-send-icon" aria-hidden="true" />发送</span
          >
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.appearance-preview {
  position: relative;
  height: 146px;
  flex-shrink: 0;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--background);
  font-size: 12px;
  line-height: 18px;
}
.desktop-glow {
  position: absolute;
  left: -140px;
  top: -170px;
  max-width: none;
}
.preview-window {
  position: absolute;
  inset: 0;
  display: flex;
}
.preview-sidebar {
  display: flex;
  flex-direction: column;
  align-items: start;
  gap: 4px;
  width: clamp(0px, calc(100% - 155px), 172px);
  flex-shrink: 0;
  padding: 10px;
  overflow: hidden;
  background: var(--material-sidebar);
  backdrop-filter: var(--surface-backdrop);
}
.preview-bot {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 4px;
  border-radius: 6px;
  padding: 4px 8px;
  white-space: nowrap;
}
.preview-bot :deep(.navigation-icon) {
  color: var(--muted-foreground);
}
.preview-selected {
  background: var(--accent);
  color: var(--primary);
}
.preview-heading {
  font-size: 13px;
  font-weight: 500;
  line-height: 20px;
  white-space: nowrap;
}
.preview-content {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  justify-content: center;
  gap: 8px;
  background: var(--background);
  padding: 12px 14px;
}
.preview-message {
  padding: 8px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface);
}
.preview-message,
.preview-placeholder {
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.preview-composer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
}
.preview-send {
  display: inline-flex;
  flex-shrink: 0;
  height: var(--control-height);
  padding-inline: 9px;
  align-items: center;
  justify-content: center;
  gap: 4px;
  border-radius: 6px;
  background: var(--primary);
  color: var(--primary-foreground);
  white-space: nowrap;
}
.preview-send-icon {
  width: 14px;
  height: 14px;
  background: currentColor;
  mask: url('@/assets/settings/preview-send.svg') no-repeat center;
}
@media (max-width: 520px) {
  .preview-sidebar {
    display: none;
  }
}
</style>
