<script setup lang="ts">
/** Bot 私有设计图标：原始 SVG 作为 CSS mask 消费语义前景；Claude 和 Antigravity 保留品牌原色。
 * 不修改 SVG 文件和根属性，只在对应图层容器中还原有效几何，无事件或公开方法。
 */
import { computed } from 'vue'

/** 本页实际用到的图标名，对应同名本地设计资产，不是业务状态。 */
export type BotIconName =
  | 'field-help'
  | 'action-grid'
  | 'action-mail'
  | 'action-send'
  | 'action-image'
  | 'action-cancel'
  | 'action-bot'
  | 'action-save'
  | 'action-code'
  | 'action-flask'
  | 'action-pen'
  | 'action-user'
  | 'action-users'
  | 'action-reset'
  | 'action-trash'
  | 'action-check'
  | 'action-stop'
  | 'action-continue'
  | 'action-plug'
  | 'list-more'
  | 'list-edit'
  | 'list-trash'
  | 'chevron'
  | 'reasoning'
  | 'codex'
  | 'claude'
  | 'antigravity'
  | 'search'
  | 'cpu'
  | 'collapse'
  | 'cpu-ring'
  | 'memory'
  | 'memory-ring'
  | 'add-bot'
  | 'running'
  | 'waiting'
  | 'unread'
  | 'input-plus'
  | 'new-chat'
  | 'more'
  | 'paperclip'
  | 'target'
  | 'teach'
  | 'menu-bot'
  | 'templates'
  | 'group'
  | 'shield'
  | 'arrow-right'
  | 'file'
  | 'check-check'
  | 'book'
/** Vite 按需生成稳定本地资源路径，不引用 Figma 临时 URL。 */
const assets = import.meta.glob<string>('../../../../assets/bot/*.svg', {
  eager: true,
  query: '?url',
  import: 'default'
})
/** 原始图层的图标尺寸映射，Group 子路径保留在 20px 图标槽内的内缩。 */
const insets: Partial<Record<BotIconName, string>> = {
  search: '10%',
  collapse: '10%',
  more: '41.66% 12.5%',
  shield: '4.17% 8.33%',
  file: '4.17% 12.5%',
  'menu-bot': '12.5% 4.17%'
}
/** 受控图标契约；默认 20px，仅使用注册的图标名。 */
const props = withDefaults(
  defineProps<{
    /** 注册名，与对应原始图层一致。 */ name: BotIconName
    /** 外层图标槽尺寸，单位 CSS px，默认 20。 */ size?: number
  }>(),
  { size: 20 }
)
/** 对应的构建资源路径；缺失时不回退为近似图标。 */
const source = computed(() => assets['../../../../assets/bot/' + props.name + '.svg'])
/** CSS URL 加引号以兼容 Vite 的带引号内联 SVG，避免 mask 解析失败而显示方块。 */
const maskStyle = computed(() => ({
  maskImage: 'url("' + source.value + '")',
  WebkitMaskImage: 'url("' + source.value + '")'
}))
</script>

<template>
  <span
    class="bot-icon"
    :data-bot-icon="name"
    :style="{ width: size + 'px', height: size + 'px' }"
    aria-hidden="true"
  >
    <img v-if="name === 'claude' || name === 'antigravity'" :src="source" alt="" />
    <span
      v-else
      :style="{
        inset: insets[name] ?? '0',
        ...maskStyle
      }"
    />
  </span>
</template>

<style scoped>
.bot-icon {
  display: inline-block;
  position: relative;
  flex-shrink: 0;
}
.bot-icon > span {
  position: absolute;
  background: currentColor;
  mask-repeat: no-repeat;
  mask-size: 100% 100%;
}
.bot-icon > img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
</style>
