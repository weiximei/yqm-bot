<script setup lang="ts">
/**
 * 公共导航原始素材组件：保留 Figma SVG 文件与有效几何，以 mask 继承主题前景。
 * name 选择已下载的精确图标；无事件、插槽或公开方法，不改写原 SVG。
 */
import { NavigationItem } from '@/stores/navigation'
import bot from '@/assets/navigation/bot.svg'
import agent from '@/assets/navigation/agent.svg'
import testing from '@/assets/testing/dock.svg'
import usage from '@/assets/navigation/usage.svg'
import history from '@/assets/navigation/history.svg'
import settings from '@/assets/navigation/settings.svg'

/** 允许的导航图标名称，分别对应原始 SVG 文件。 */
export type NavigationIconName = NavigationItem
/** 精确素材索引；尺寸沿用导出 SVG 根属性，不用统一 100% 拉伸。 */
const assets = { bot, agent, testing, usage, history, settings }
/** 调用方指定图标，仅用于视觉展示，可访问名称由外层按钮提供。 */
const props = defineProps<{ /** 对应已下载素材的稳定名称。 */ name: NavigationIconName }>()
</script>

<template>
  <span class="navigation-icon" aria-hidden="true">
    <span
      :class="`navigation-icon-${props.name}`"
      :style="{ maskImage: `url(${JSON.stringify(assets[props.name])})` }"
    />
  </span>
</template>

<style scoped>
.navigation-icon {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
}
.navigation-icon > span {
  display: block;
  background: currentColor;
  mask-repeat: no-repeat;
  mask-position: center;
  mask-size: contain;
}
.navigation-icon-bot {
  width: 14.6667px;
  height: 12px;
}
.navigation-icon-agent,
.navigation-icon-usage,
.navigation-icon-testing {
  width: 16px;
  height: 16px;
}
.navigation-icon-history {
  width: 13.3333px;
  height: 13.3333px;
}
.navigation-icon-settings {
  width: 13.2751px;
  height: 14.6428px;
}
</style>
