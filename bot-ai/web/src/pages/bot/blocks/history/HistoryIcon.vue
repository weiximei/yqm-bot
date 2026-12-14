<script setup lang="ts">
/** 历史抽屉的 Desktop 原始单色素材，色彩从当前主题继承。 */
import { computed } from 'vue'
import history from '@/assets/navigation/history.svg'
import bot from '@/assets/navigation/history-bot.svg'
import clock from '@/assets/navigation/history-clock.svg'
import grid from '@/assets/navigation/history-grid.svg'
import project from '@/assets/navigation/history-project.svg'
import search from '@/assets/navigation/history-search.svg'
import more from '@/assets/navigation/history-more.svg'
import open from '@/assets/navigation/history-open.svg'
import handoff from '@/assets/navigation/history-handoff.svg'
import back from '@/assets/navigation/history-back.svg'
import copy from '@/assets/navigation/history-menu-copy.svg'
import refresh from '@/assets/navigation/history-refresh-button.svg'
import terminal from '@/assets/navigation/terminal.svg'

/** 已导入的历史图标资源表。 */
const assets = {
  history,
  bot,
  clock,
  grid,
  project,
  search,
  more,
  open,
  handoff,
  back,
  copy,
  refresh,
  terminal
}
/** 原始设计里的少量边距，不重绘 SVG。 */
const insets: Partial<Record<keyof typeof assets, string>> = {
  bot: '11.45% 3.12%',
  clock: '4.17%',
  search: '10%',
  more: '41.66% 12.5%',
  copy: '4.167%',
  refresh: '10%'
}
const props = withDefaults(
  defineProps<{
    /** 已注册的原始图标。 */ name: keyof typeof assets
    /** 槽位尺寸，单位 CSS px。 */ size?: number
  }>(),
  { size: 16 }
)
/** 图标图层的 CSS mask 路径与有效边距。 */
const mask = computed(() => ({
  maskImage: 'url("' + assets[props.name] + '")',
  inset: insets[props.name] ?? '0'
}))
</script>

<template>
  <span
    class="history-icon"
    aria-hidden="true"
    :style="{ width: size + 'px', height: size + 'px' }"
  >
    <span :style="mask" />
  </span>
</template>

<style scoped>
.history-icon {
  display: inline-block;
  position: relative;
  flex-shrink: 0;
}
.history-icon > span {
  position: absolute;
  background: currentColor;
  mask-size: 100% 100%;
  mask-repeat: no-repeat;
}
</style>
