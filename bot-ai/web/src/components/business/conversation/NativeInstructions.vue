<script setup lang="ts">
/** Bot、Agent 的原生追加历史，复用在流式卡片和已保存回复。只使用传入的确认文本，无额外事件。
 * @example
 * <NativeInstructions :items="turn.nativeInputs" />
 */
defineProps<{
  /** 工具确认接收的顺序文本，缺省时不渲染。 */ items?: readonly string[]
}>()
</script>

<template>
  <ul v-if="items?.length" class="grid gap-1 break-words text-sm" aria-label="已确认的追加指令">
    <li v-for="(item, index) in items" :key="index">{{ item }}</li>
  </ul>
</template>
