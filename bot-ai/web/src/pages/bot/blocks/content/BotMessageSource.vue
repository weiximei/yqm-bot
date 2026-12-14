<script setup lang="ts">
/** Bot 对话私有的来源引用栏。父级传入公开摘要并负责同会话定位及失败提示。 */
import { ArrowLeft } from '@lucide/vue'
import type { BotMessageSource } from '../../types'

/** 只读来源与当前定位状态。 */
defineProps<{
  /** 原消息摘要；空 ID 表示原消息不可用。 */ source: BotMessageSource
  /** 旧消息的作者，Bot 回复的原始用户消息默认显示「你」。 */ author?: string
  /** 正在切换历史页期间暂时禁止重复定位，默认可点击。 */ disabled?: boolean
}>()

/** 定位动作由对话区按消息 ID 和序号执行。 */
const emit = defineEmits<{
  /** 用户要求定位此栏引用的来源；不发送新消息。 */ locate: []
}>()
</script>

<template>
  <button
    type="button"
    class="mb-2 flex w-full items-center gap-2 rounded-sm bg-surface p-2 text-left text-xs leading-[18px] text-muted-foreground hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-70"
    :disabled="disabled"
    @click="emit('locate')"
  >
    <ArrowLeft :size="16" :stroke-width="1.5" aria-hidden="true" class="shrink-0 text-foreground" />
    <span class="shrink-0">回复{{ author || '你' }}：</span>
    <span class="line-clamp-2 min-w-0 break-words">{{ source.summary || '原消息不可用' }}</span>
  </button>
</template>
