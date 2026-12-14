<script setup lang="ts">
/** MCP 私有静态素材槽。name 选择 Figma SVG，按原尺寸显示并继承语义前景。无事件或公开方法。 */
import arrowLeft from '@/assets/settings/mcp/arrow-left.svg'
import arrowUp from '@/assets/settings/mcp/arrow-up.svg'
import bot from '@/assets/settings/mcp/bot.svg'
import chevronRight from '@/assets/settings/mcp/chevron-right.svg'
import code from '@/assets/settings/mcp/code.svg'
import external from '@/assets/settings/mcp/external.svg'
import fileText from '@/assets/settings/mcp/file-text.svg'
import filterFile from '@/assets/settings/mcp/filter-file.svg'
import filterSliders from '@/assets/settings/mcp/filter-sliders.svg'
import filterUp from '@/assets/settings/mcp/filter-up.svg'
import importInfo from '@/assets/settings/mcp/import-info.svg'
import info from '@/assets/settings/mcp/info.svg'
import layers from '@/assets/settings/mcp/layers.svg'
import localFile from '@/assets/settings/mcp/local-file.svg'
import login from '@/assets/settings/mcp/login.svg'
import panelCode from '@/assets/settings/mcp/panel-code.svg'
import panelLink from '@/assets/settings/mcp/panel-link.svg'
import panelSettings from '@/assets/settings/mcp/panel-settings.svg'
import search from '@/assets/settings/mcp/search.svg'
import sentry from '@/assets/settings/mcp/sentry.svg'
import settings from '@/assets/settings/mcp/settings.svg'
import shieldCheck from '@/assets/settings/mcp/shield-check.svg'
import sliders from '@/assets/settings/mcp/sliders.svg'
import tabCode from '@/assets/settings/mcp/tab-code.svg'
import terminal from '@/assets/settings/mcp/terminal.svg'
import toolCode from '@/assets/settings/mcp/tool-code.svg'
import trash from '@/assets/settings/mcp/trash.svg'

/** 原稿轮廓的本地位置及导出根尺寸，尺寸单位为 CSS px。 */
const assets = {
  arrowLeft: [arrowLeft, 14, 14],
  arrowUp: [arrowUp, 18, 18],
  bot: [bot, 14.6667, 12],
  chevronRight: [chevronRight, 14, 14],
  code: [code, 18, 18],
  external: [external, 14, 14],
  fileText: [fileText, 13.5, 16.5],
  filterFile: [filterFile, 10.5, 12.8333],
  filterSliders: [filterSliders, 14, 14],
  filterUp: [filterUp, 14, 14],
  importInfo: [importInfo, 12.8333, 12.8333],
  info: [info, 12.8333, 12.8333],
  layers: [layers, 14, 14],
  localFile: [localFile, 10.5, 12.8353],
  login: [login, 14, 14],
  panelCode: [panelCode, 19, 19],
  panelLink: [panelLink, 17.4167, 17.4167],
  panelSettings: [panelSettings, 15.7642, 17.3883],
  search: [search, 14, 14],
  sentry: [sentry, 16.5, 16.5],
  settings: [settings, 11.6158, 12.8124],
  shieldCheck: [shieldCheck, 14.6667, 12],
  sliders: [sliders, 18, 18],
  tabCode: [tabCode, 14, 14],
  terminal: [terminal, 18, 18],
  toolCode: [toolCode, 13, 13],
  trash: [trash, 14, 14]
} as const

/** MCP 区块接受的 Figma 素材身份。 */
export type McpIconName = keyof typeof assets

/** 素材在其原始尺寸渲染，父容器控制留白和对齐。 */
defineProps<{ /** 已落地的原稿素材。 */ name: McpIconName }>()
</script>

<template>
  <span
    aria-hidden="true"
    :data-mcp-icon="name"
    class="mcp-icon"
    :style="{
      maskImage: `url(${JSON.stringify(assets[name][0])})`,
      width: `${assets[name][1]}px`,
      height: `${assets[name][2]}px`
    }"
  />
</template>

<style scoped>
.mcp-icon {
  display: inline-block;
  flex: none;
  background: currentColor;
  mask-repeat: no-repeat;
  mask-position: center;
}
</style>
