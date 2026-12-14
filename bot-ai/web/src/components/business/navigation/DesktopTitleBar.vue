<script setup lang="ts">
/** 工作台外壳专用标题区。仅由 App 在 MyGo 中挂载，窗口按钮和拖拽由原生壳处理。
 * 无事件、插槽或暴露方法。随共享主题发布标题区底色，卸载时 Vue 一并移除头部元数据。
 */
import { ref, watch } from 'vue'
import { useTheme } from '@/composables/useTheme'

defineProps<{
  /** 应用显示名称，旧桌面壳由 App 提供启动页的产品名称。 */
  title: string
  /** true 时由工作台工具栏承接原生按钮，只发布底色。默认显示独立标题区。 */
  inContent?: boolean
}>()

/** 当前应用的主题色和实际亮暗模式，包括跟随系统后的变化。 */
const { currentTheme, resolvedMode } = useTheme()
/** 供 MyGo 读取的实际背景色，空值时沿用原生系统外观。 */
const background = ref('')

/** 在应用同步更新主题属性后读取已生效的语义色。 */
function syncBackground(): void {
  background.value = getComputedStyle(document.documentElement)
    .getPropertyValue('--background')
    .trim()
}

watch([currentTheme, resolvedMode], syncBackground, { immediate: true, flush: 'post' })
</script>

<template>
  <Teleport to="head">
    <meta v-if="background" name="theme-color" :content="background" />
  </Teleport>
  <header v-if="!inContent" class="desktop-titlebar">
    <span class="desktop-titlebar-name">{{ title }}</span>
  </header>
</template>

<style scoped>
.desktop-titlebar {
  --app-region: drag;
  --titlebar-inset: max(
    var(--mygo-titlebar-inset-left, 0px),
    var(--mygo-titlebar-inset-right, 0px)
  );
  display: grid;
  flex: none;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  height: max(var(--mygo-titlebar-height, 36px), var(--mygo-titlebar-controls-bottom, 0px));
  padding-inline: var(--titlebar-inset);
  overflow: hidden;
  background: var(--background);
  color: var(--foreground);
  font-size: 0.75rem;
  user-select: none;
}

.desktop-titlebar-name {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
