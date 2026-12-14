<script setup lang="ts">
/** 设置页私有图标，仅显示 Figma 导出的原始内在几何。单色素材通过遮罩继承主题语义色；无事件和插槽。 */
import { computed } from 'vue'

/** 各 Figma 原素材根尺寸，单位 CSS px。 */
const sizes = {
  back: { width: 14, height: 14 },
  cancel: { width: 14, height: 14 },
  close: { width: 16, height: 16 },
  confirm: { width: 14, height: 14 },
  create: { width: 14, height: 14 },
  delete: { width: 14, height: 14 },
  done: { width: 14, height: 14 },
  edit: { width: 11.6158, height: 12.8124 },
  file: { width: 10.5, height: 12.8333 },
  folder: { width: 14, height: 14 },
  'import-code': { width: 13, height: 13 },
  'import-file': { width: 9.75, height: 11.9167 },
  'import-folder': { width: 13, height: 13 },
  import: { width: 14, height: 14 },
  'pick-folder': { width: 27, height: 27 },
  'preview-file': { width: 11.25, height: 13.75 },
  'reply-codex': { width: 20, height: 20 },
  'row-book': { width: 18, height: 18 },
  save: { width: 14, height: 14 },
  search: { width: 14, height: 14 },
  'select-chevron': { width: 13, height: 13 },
  'select-codex': { width: 14, height: 14 },
  send: { width: 14, height: 14 },
  'step-done': { width: 13, height: 13 },
  task: { width: 16, height: 16 },
  'title-book': { width: 19, height: 19 },
  'title-delete': { width: 17.4167, height: 17.4167 },
  'title-edit': { width: 14.25, height: 17.4167 },
  'title-import': { width: 19, height: 19 },
  view: { width: 14, height: 14 }
} as const

/** 图标名称对应原素材导出文件。 */
const props = defineProps<{ /** 单色原稿图标标识。 */ name: keyof typeof sizes }>()
/** 色彩继承调用方，尺寸使用 SVG 本身的原始宽高。 */
const style = computed(() => {
  const { width, height } = sizes[props.name]
  const asset = new URL(`../../../../assets/settings/skills/${props.name}.svg`, import.meta.url)
  return { width: width + 'px', height: height + 'px', maskImage: `url("${asset.href}")` }
})
</script>

<template>
  <span
    class="inline-block shrink-0 bg-current [mask-position:center] [mask-repeat:no-repeat]"
    aria-hidden="true"
    :style="style"
  />
</template>
