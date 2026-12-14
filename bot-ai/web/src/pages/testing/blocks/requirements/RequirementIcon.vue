<script setup lang="ts">
/** 需求转测试私有图标。沿用 Figma 导出的原形状，由所在按钮继承当前主题前景色。 */
import arrow from '@/assets/testing/requirements/arrow.svg'
import file from '@/assets/testing/requirements/file.svg'
import history from '@/assets/testing/requirements/history.svg'
import layers from '@/assets/testing/requirements/layers.svg'
import panel from '@/assets/testing/requirements/panel.svg'
import paperclip from '@/assets/testing/requirements/paperclip.svg'
import plus from '@/assets/testing/requirements/plus.svg'
import sparkles from '@/assets/testing/requirements/sparkles.svg'
import target from '@/assets/testing/requirements/target.svg'

/** 对应画板中的原素材。 */
const icons = { arrow, file, history, layers, panel, paperclip, plus, sparkles, target }
defineProps<{ /** 需求页面中用到的图标。 */ name: keyof typeof icons }>()
</script>

<template>
  <span
    class="requirement-glyph"
    :style="{ maskImage: 'url(' + JSON.stringify(icons[name]) + ')' }"
    aria-hidden="true"
  />
</template>

<style scoped>
.requirement-glyph {
  display: inline-block;
  flex: none;
  inline-size: 16px;
  block-size: 16px;
  background-color: currentColor;
  mask-position: center;
  mask-repeat: no-repeat;
  mask-size: contain;
}
</style>
