<script setup lang="ts">
/** 公共代码高亮标记。文本按 Vue 转义渲染，样式取自本地高亮器提供的亮暗主题。 */
import type { HighlightedToken } from './highlighter'

defineProps<{
  /** 带有代码片段和可选主题样式的标记。 */
  token: HighlightedToken
}>()
</script>

<template>
  <span :style="token.htmlStyle" class="text-(--shiki-light) dark:text-(--shiki-dark)">{{
    token.content
  }}</span>
</template>
