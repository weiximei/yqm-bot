<script setup lang="ts">
/** Bot 私有字段帮助：组合 shadcn Tooltip，悬浮 300ms／键盘聚焦打开，点击固定。
 * 仅接收字段身份，无表单值、事件或公开方法；关闭与卸载清理 150ms 离开计时器。
 * 独立 Provider 避免公共提示的快速切换策略跳过本字段的 300ms 延迟。
 */
import { computed, onBeforeUnmount, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Tooltip, TooltipTrigger, TooltipContent, TooltipProvider } from '@/components/ui/tooltip'
import type { BotConfigurationField } from '../../types'
import BotIcon from '../shared/BotIcon.vue'
import { configurationHelp } from './configuration-help'

/** 调用方必须传入已有字段枚举；文案集中维护，组件不读取业务状态。 */
const props = defineProps<{
  /** 当前字段身份，未知值由类型检查阻止。 */ field: BotConfigurationField
}>()
/** 当前字段的只读说明，不持有表单副本。 */
const help = computed(() => configurationHelp[props.field])
/** 当前提示可见性，默认关闭，不改变父级 Dialog 开关。 */
const open = ref(false)
/** 点击固定后忽略悬浮离开和焦点移开，直到显式关闭，默认 false。 */
const pinned = ref(false)
/** 唯一的离开关闭计时器，单位 ms，清理后为 undefined。 */
let closeTimer: ReturnType<typeof setTimeout> | undefined

/** 取消未执行的离开关闭；重入触发器或浮层时调用。 */
function cancelClose(): void {
  clearTimeout(closeTimer)
  closeTimer = undefined
}

/** 离开触发器与浮层时等待 150ms，允许跨越间隙或选择说明文字；固定时保持打开。 */
function scheduleClose(): void {
  cancelClose()
  if (!pinned.value) {
    closeTimer = setTimeout(() => {
      open.value = false
      closeTimer = undefined
    }, 150)
  }
}

/** 接收 Reka 的悬浮／键盘请求；打开立即生效，未固定的关闭采用短暂宽限。
 * @param value true 为原语完成延迟或键盘聚焦，false 为离开／失焦等关闭请求。
 */
function requestOpen(value: boolean): void {
  if (value) {
    cancelClose()
    open.value = true
  } else scheduleClose()
}

/** 点击或键盘激活切换固定；关闭后不会自动重开或提交表单。 */
function togglePinned(): void {
  cancelClose()
  pinned.value = !pinned.value
  open.value = pinned.value
}

/** 立即关闭并释放固定状态，用于 Esc 与外部点击，不改变任何字段值。 */
function dismiss(): void {
  cancelClose()
  pinned.value = false
  open.value = false
}

/** Esc 只关闭最上层帮助，保留下方新增／编辑表单与用户输入。
 * @param event Reka 顶层浮层的键盘事件，阻止其继续关闭 Dialog。
 */
function escapeHelp(event: KeyboardEvent): void {
  event.preventDefault()
  dismiss()
}

/** 外部点击解除固定；原语已阻止的触发器自身点击仍交给 togglePinned。
 * @param event Reka 外部指针事件，defaultPrevented 表示点击了当前触发器。
 */
function outsideHelp(event: Event): void {
  if (!event.defaultPrevented) dismiss()
}

onBeforeUnmount(cancelClose)
</script>

<template>
  <TooltipProvider :delay-duration="300" :skip-delay-duration="0">
    <Tooltip
      :open="open"
      disable-closing-trigger
      disable-hoverable-content
      ignore-non-keyboard-focus
      @update:open="requestOpen"
    >
      <TooltipTrigger as-child>
        <Button
          type="button"
          variant="ghost"
          class="bot-field-help-trigger"
          :aria-label="'了解' + help.label + '的填写说明'"
          :aria-pressed="pinned"
          :data-bot-help-field="field"
          @pointerenter="cancelClose"
          @click="togglePinned"
          ><BotIcon name="field-help" :size="16"
        /></Button>
      </TooltipTrigger>
      <TooltipContent
        class="bot-portal bot-field-help-content"
        side="bottom"
        align="start"
        :align-offset="28"
        sticky="always"
        :side-offset="8"
        :collision-padding="16"
        @pointerenter="cancelClose"
        @pointerleave="scheduleClose"
        @escape-key-down="escapeHelp"
        @pointer-down-outside="outsideHelp"
      >
        <p class="font-medium text-foreground">{{ help.title }}</p>
        <p>{{ help.body }}</p>
        <p class="text-foreground">{{ help.example }}</p>
        <p>{{ help.note }}</p>
      </TooltipContent>
    </Tooltip>
  </TooltipProvider>
</template>

<style>
.bot-field-help-trigger {
  width: 20px;
  height: 20px;
  padding: 0;
  border-radius: 4px;
  color: var(--muted-foreground);
  -webkit-app-region: no-drag;
}
.bot-field-help-trigger:hover,
.bot-field-help-trigger[aria-pressed='true'] {
  color: var(--foreground);
}
.bot-field-help-content {
  z-index: 60;
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 344px;
  max-width: calc(100vw - 32px);
  padding: 12px;
  border: 0;
  border-radius: 8px;
  outline: 1px solid var(--border);
  background: var(--muted);
  color: var(--muted-foreground);
  box-shadow: var(--navigation-shadow);
  font-size: 12px;
  font-weight: 400;
  line-height: 20px;
  text-wrap: wrap;
  overflow-wrap: anywhere;
  user-select: text;
  pointer-events: auto;
}
/* 本设计没有提示箭头；仅隐藏本浮层中 TooltipContent 自带的箭头 SVG。 */
.bot-field-help-content > span:has(> svg) {
  display: none;
}
</style>
