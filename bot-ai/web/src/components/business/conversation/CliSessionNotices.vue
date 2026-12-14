<script setup lang="ts">
/** Bot 和 Agent 共用的 CLI 即时提示。只渲染适配器公开的文字，无输入或操作。
 * @example <CliSessionNotices :notices="reply.native?.notices" />
 */
import { NativeNoticeLevel, type NativeSessionNotice } from '@/services/native-conversation'

defineProps<{
  /** 当前回复最新收到的有界通知，空值隐藏。 */ notices?: readonly NativeSessionNotice[]
}>()

/** 各等级沿用主题的语义样式。 */
const tones = {
  [NativeNoticeLevel.Info]: 'text-muted-foreground',
  [NativeNoticeLevel.Warning]: 'text-warning',
  [NativeNoticeLevel.Error]: 'text-danger'
} satisfies Record<NativeNoticeLevel, string>
</script>

<template>
  <ul v-if="notices?.length" aria-label="CLI 提示" class="grid gap-1 text-xs">
    <li
      v-for="(notice, index) in notices"
      :key="index"
      :class="tones[notice.level]"
      class="break-words"
      :role="notice.level === NativeNoticeLevel.Error ? 'alert' : undefined"
    >
      <span class="font-medium">{{ notice.title }}</span>
      <span v-if="notice.description" class="ml-2">{{ notice.description }}</span>
    </li>
  </ul>
</template>
