<script setup lang="ts">
/** Agent 私有 Figma 图标，以原始 SVG 作遮罩继承语义前景，无业务事件或存储。 */
import { computed } from 'vue'
import folder from '@/assets/settings/folder.svg'
import check from '@/assets/settings/shield.svg'
import arrow from '@/assets/bot/action-send.svg'
import code from '@/assets/bot/action-code.svg'
import chevron from '@/assets/bot/chevron.svg'
import grid from '@/assets/navigation/history-grid.svg'
import brain from '@/assets/agent/brain.svg'
import search from '@/assets/agent/search.svg'
import collapse from '@/assets/agent/collapse.svg'
import more from '@/assets/agent/more.svg'
import expand from '@/assets/agent/expand.svg'
import tabClose from '@/assets/agent/tab-close.svg'
import tabAdd from '@/assets/agent/tab-add.svg'
import composerAdd from '@/assets/agent/composer-add.svg'
import sort from '@/assets/agent/sort.svg'
import folderAdd from '@/assets/agent/folder-add.svg'
import running from '@/assets/agent/running.svg'
import pending from '@/assets/agent/pending.svg'
import book from '@/assets/agent/book.svg'
import find from '@/assets/agent/find.svg'

/** 已校对的原始图层，色彩通过调用方的语义前景动态应用。 */
const icons = {
  folder,
  check,
  arrow,
  code,
  chevron,
  grid,
  brain,
  search,
  collapse,
  more,
  expand,
  tabClose,
  tabAdd,
  composerAdd,
  sort,
  folderAdd,
  running,
  pending,
  book,
  find
}
/** 子路径按 Figma 同尺寸图层留白，以容器的百分比表示。 */
const insets: Partial<Record<keyof typeof icons, string>> = {
  search: '7.87%',
  collapse: '8.33%',
  more: '41.67% 12.5%',
  check: '4.16% 12.5%'
}
/** 原始素材的逻辑图标槽位。 */
const props = defineProps<{
  /** 页面所用的 Figma 原始资源。 */ name: keyof typeof icons
  /** 槽位大小 CSS px，默认 16。 */ size?: number
}>()
/** 当前图标已交给 Vite 的本地 URL。 */
const mask = computed(() => 'url(' + JSON.stringify(icons[props.name]) + ')')
</script>

<template>
  <span
    class="agent-icon"
    aria-hidden="true"
    :style="{ width: (size ?? 16) + 'px', height: (size ?? 16) + 'px' }"
  >
    <span :style="{ maskImage: mask, inset: insets[name] ?? '0' }" />
  </span>
</template>

<style scoped>
.agent-icon {
  position: relative;
  display: inline-block;
  flex: none;
}
.agent-icon > span {
  position: absolute;
  background: currentColor;
  mask-size: contain;
  mask-repeat: no-repeat;
  mask-position: center;
}
</style>
