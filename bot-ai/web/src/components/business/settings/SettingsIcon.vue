<script setup lang="ts">
/** 设置共用素材组件：name 受控选择 Figma 原始 SVG，以原始宽高居中并继承主题前景；无事件、插槽、公开方法或存储。品牌 Claude 保持原色。SettingsActionIcon 动作素材原生 16px，调用方传 size=16；主按钮继承按钮前景，其余 Foreground 槽位由调用方传 text-foreground。
 * @example
 * import SettingsIcon from '@/components/business/settings/SettingsIcon.vue'
 * // <SettingsIcon name="navigationTesting" :size="16" />
 */
import codex from '@/assets/settings/codex.svg'
import gemini from '@/assets/settings/gemini.svg'
import copilot from '@/assets/settings/copilot.svg'
import qwen from '@/assets/settings/qwen.svg'
import kimi from '@/assets/settings/kimi.svg'
import pi from '@/assets/settings/pi.svg'
import antigravity from '@/assets/bot/antigravity.svg'
import claude from '@/assets/settings/claude.svg'
import opencode from '@/assets/settings/opencode.svg'
import actionInstall from '@/assets/settings/action-install.svg'
import actionUpdate from '@/assets/settings/action-update.svg'
import chevron from '@/assets/settings/chevron.svg'
import folder from '@/assets/settings/folder.svg'
import shield from '@/assets/settings/shield.svg'

import navigationTesting from '@/assets/settings/navigation-testing.svg'
import navigationMcp from '@/assets/settings/mcp/plug.svg'
import navigationSkills from '@/assets/settings/skills/nav-book.svg'
import navigationAi from '@/assets/settings/navigation-ai.svg'
import navigationWorkspace from '@/assets/settings/navigation-workspace.svg'
import navigationAppearance from '@/assets/settings/navigation-appearance.svg'
import navigationPreferences from '@/assets/settings/navigation-preferences.svg'
import closeDense from '@/assets/settings/close-dense.svg'
import { SettingsActionIcon } from '@/pages/settings/types'
import actionCheck from '@/assets/settings/action-check.svg'
import actionSave from '@/assets/settings/action-save.svg'
import actionCancel from '@/assets/settings/action-cancel.svg'
import actionSettings from '@/assets/settings/action-settings.svg'
import actionCollapse from '@/assets/settings/action-collapse.svg'
import actionPlus from '@/assets/settings/action-plus.svg'
import actionRefresh from '@/assets/settings/action-refresh.svg'
import actionLogin from '@/assets/settings/action-login.svg'
import actionFolder from '@/assets/settings/action-folder.svg'
import actionSun from '@/assets/settings/action-sun.svg'
import actionMoon from '@/assets/settings/action-moon.svg'
import actionMonitor from '@/assets/settings/action-monitor.svg'
import actionSend from '@/assets/settings/action-send.svg'
import actionSquare from '@/assets/settings/action-square.svg'
import actionLayers from '@/assets/settings/action-layers.svg'

/** 原始素材及导出根尺寸，单位 CSS px；不拉伸 SVG 内容。 */
const assets = {
  /** 原稿 ActionIcon16：保留完整导出几何，颜色由所在按钮的语义前景提供。 */
  [SettingsActionIcon.Check]: { url: actionCheck, width: 16, height: 16 },
  [SettingsActionIcon.Save]: { url: actionSave, width: 16, height: 16 },
  [SettingsActionIcon.Cancel]: { url: actionCancel, width: 16, height: 16 },
  [SettingsActionIcon.Settings]: { url: actionSettings, width: 16, height: 16 },
  [SettingsActionIcon.Collapse]: { url: actionCollapse, width: 16, height: 16 },
  [SettingsActionIcon.Plus]: { url: actionPlus, width: 16, height: 16 },
  [SettingsActionIcon.Install]: { url: actionInstall, width: 16, height: 16 },
  [SettingsActionIcon.Update]: { url: actionUpdate, width: 16, height: 16 },
  [SettingsActionIcon.Refresh]: { url: actionRefresh, width: 16, height: 16 },
  [SettingsActionIcon.Login]: { url: actionLogin, width: 16, height: 16 },
  [SettingsActionIcon.Folder]: { url: actionFolder, width: 16, height: 16 },
  [SettingsActionIcon.Sun]: { url: actionSun, width: 16, height: 16 },
  [SettingsActionIcon.Moon]: { url: actionMoon, width: 16, height: 16 },
  [SettingsActionIcon.Monitor]: { url: actionMonitor, width: 16, height: 16 },
  [SettingsActionIcon.Send]: { url: actionSend, width: 16, height: 16 },
  [SettingsActionIcon.Square]: { url: actionSquare, width: 16, height: 16 },
  [SettingsActionIcon.Layers]: { url: actionLayers, width: 16, height: 16 },
  /** Figma 紧凑导航原生 16 px / 1.5 px 描边；不缩放旧的 20 px 素材。 */
  navigationTesting: { url: navigationTesting, width: 16, height: 16 },
  /** MCP 原稿插头，状态颜色由导航前景提供。 */
  navigationMcp: { url: navigationMcp, width: 16, height: 16 },
  /** 我的 Skills 导航的 16px Figma 原素材。 */
  navigationSkills: { url: navigationSkills, width: 16, height: 16 },
  navigationAi: { url: navigationAi, width: 16, height: 16 },
  navigationWorkspace: { url: navigationWorkspace, width: 16, height: 16 },
  navigationAppearance: { url: navigationAppearance, width: 16, height: 16 },
  navigationPreferences: { url: navigationPreferences, width: 16, height: 16 },
  closeDense: { url: closeDense, width: 16, height: 16 },
  codex: { url: codex, width: 24, height: 24 },
  claude: { url: claude, width: 24, height: 24 },
  /** Antigravity 工作台共用品牌标识，保留官方颜色。 */
  antigravity: { url: antigravity, width: 180, height: 180 },
  /** OpenCode 目录行使用原始 20 px 品牌轮廓。 */
  opencode: { url: opencode, width: 20, height: 20 },
  /** Figma Agent 目录中的 gemini 品牌，保留原色。 */
  gemini: { url: gemini, width: 20, height: 20 },
  /** Copilot 原始单色轮廓，随主题前景适配亮暗。 */
  copilot: { url: copilot, width: 20, height: 20 },
  /** Figma Agent 目录中的 qwen 品牌，保留原色。 */
  qwen: { url: qwen, width: 20, height: 20 },
  /** Kimi 原始单色轮廓，随主题前景适配亮暗。 */
  kimi: { url: kimi, width: 20, height: 20 },
  /** Pi 原始单色轮廓，随主题前景适配亮暗。 */
  pi: { url: pi, width: 20, height: 20 },
  chevron: { url: chevron, width: 20, height: 20 },
  folder: { url: folder, width: 20, height: 20 },
  shield: { url: shield, width: 15, height: 18.3361 }
} as const
/** 公共设置支持的原始图标标识。 */
export type SettingsIconName = keyof typeof assets
/** 图标配置；视觉缩小通过比例变换保留完整几何，容器由 size 控制。 */
const props = withDefaults(
  defineProps<{
    /** 设计图标身份。 */
    name: SettingsIconName
    /** 逻辑容器尺寸，默认 20 px；品牌原始尺寸为 24 px。 */
    size?: number
  }>(),
  { size: 20 }
)
</script>

<template>
  <span
    class="settings-icon"
    aria-hidden="true"
    :style="{ width: `${size}px`, height: `${size}px` }"
  >
    <img
      v-if="name === 'claude' || name === 'antigravity' || name === 'gemini' || name === 'qwen'"
      :src="assets[name].url"
      alt=""
      :style="{ width: `${size}px`, height: `${size}px` }"
    />
    <span
      v-else
      :data-settings-icon="name"
      :style="{
        width: `${assets[name].width}px`,
        height: `${assets[name].height}px`,
        maskImage: `url(${JSON.stringify(assets[name].url)})`,
        transform: `scale(${size / (name === 'codex' ? 24 : name.startsWith('navigation') || name.startsWith('action') || name === 'closeDense' ? 16 : 20)})`
      }"
    />
  </span>
</template>

<style scoped>
.settings-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.settings-icon > span {
  display: block;
  flex-shrink: 0;
  background: currentColor;
  mask-position: center;
  mask-repeat: no-repeat;
  mask-size: contain;
}
.settings-icon img {
  flex-shrink: 0;
  max-width: none;
}
</style>
