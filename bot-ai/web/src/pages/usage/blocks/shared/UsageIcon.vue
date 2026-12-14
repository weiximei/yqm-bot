<script setup lang="ts">
/** 用量页私有操作图标。按原稿 16px 槽位绘制，颜色由所在控件的语义前景提供。 */
import calendar from '@/assets/usage/calendar.svg'
import calendarDays from '@/assets/usage/calendar-days.svg'
import chevron from '@/assets/usage/chevron.svg'
import coins from '@/assets/usage/coins.svg'
import grid from '@/assets/usage/grid.svg'
import message from '@/assets/usage/message.svg'
import refresh from '@/assets/usage/refresh.svg'
import terminal from '@/assets/usage/terminal.svg'
import terminalMuted from '@/assets/usage/terminal-muted.svg'

/** 原始 SVG 按实际用量位置映射。 */
const icons = {
  calendar,
  calendarDays,
  chevron,
  coins,
  grid,
  message,
  refresh,
  terminal,
  terminalMuted
}

/** 用量用到的原始操作图标名称。 */
export type UsageIconName = keyof typeof icons

defineProps<{
  /** 对应 Figma 操作图形。 */ name: UsageIconName
}>()
</script>

<template>
  <span
    class="inline-block size-4 shrink-0 bg-current [mask-position:center] [mask-size:contain] [mask-repeat:no-repeat]"
    aria-hidden="true"
    :style="{ maskImage: 'url(' + JSON.stringify(icons[name]) + ')' }"
  />
</template>
