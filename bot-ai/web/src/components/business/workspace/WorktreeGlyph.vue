<script setup lang="ts">
/** Figma worktree 原图标，以语义前景着色并沿用原素材比例。
 * @example
 * <WorktreeGlyph name="file" class="size-4" />
 */
import refresh from '@/assets/worktree/SettingsActionIcon16RefreshCwForeground.svg'
import check from '@/assets/worktree/IconCheck.svg'
import code from '@/assets/worktree/IconCode.svg'
import next from '@/assets/worktree/IconChevronRight.svg'
import file from '@/assets/worktree/Group.svg'
import down from '@/assets/worktree/IconChevronDown.svg'
import folder from '@/assets/worktree/IconFolder.svg'
import layers from '@/assets/worktree/Group1.svg'
import close from '@/assets/worktree/IconX.svg'
import arrow from '@/assets/worktree/IconArrowRight.svg'

import message from '@/assets/worktree/ReviewMessage.svg'

import plus from '@/assets/worktree/ReviewPlus.svg'

import edit from '@/assets/worktree/ReviewEdit.svg'

import trash from '@/assets/worktree/ReviewTrash.svg'

import back from '@/assets/worktree/ReviewBack.svg'

import send from '@/assets/worktree/ReviewSend.svg'

/** 官方 Figma 素材与展示用途。 */
const icons = {
  refresh,
  check,
  code,
  next,
  file,
  down,
  folder,
  layers,
  close,
  arrow,
  message,
  plus,
  edit,
  trash,
  back,
  send
} as const
/** 当前动作对应的图标。 */
defineProps<{
  /** 素材键。 */ name: keyof typeof icons
}>()
</script>

<template>
  <span
    aria-hidden="true"
    class="worktree-glyph inline-block size-4 shrink-0"
    :style="{ maskImage: 'url(' + JSON.stringify(icons[name]) + ')' }"
  />
</template>

<style scoped>
.worktree-glyph {
  background: currentColor;
  mask-position: center;
  mask-repeat: no-repeat;
  mask-size: contain;
}
</style>
