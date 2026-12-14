<script setup lang="ts">
/** Skills 私有弹窗骨架。父级控制显示及保存期间能否关闭；默认、header、footer 插槽独立于阶段。 */
import { DialogClose } from 'reka-ui'
import { watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import SkillIcon from './SkillIcon.vue'

/** 当前浮层的标题、设计尺寸及明确的写入关闭限制。 */
defineProps<{
  /** 标题文本。 */ title: string
  /** 标题下方说明。 */ description: string
  /** 动作对应的原稿标题素材。 */ icon:
    | 'title-book'
    | 'title-import'
    | 'title-edit'
    | 'title-delete'
  /** Figma 原生宽度，像素。 */ width: number
  /** Figma 原生高度，像素。 */ height: number
  /** 用户明确保存后等待 Go 确认，暂时阻止关闭。 */ locked?: boolean
}>()
/** 由父级确认当前打开状态。 */
const open = defineModel<boolean>({ required: true })
/** 打开浮层前的动作按钮，键盘关闭时返还焦点。 */
let previousFocus: HTMLElement | undefined
watch(
  open,
  (value) => {
    if (value && document.activeElement instanceof HTMLElement)
      previousFocus = document.activeElement
  },
  { immediate: true, flush: 'sync' }
)

/** Reka 没有内置 Trigger 时，恢复真实触发按钮的键盘焦点。
 * @param event Reka 的自动聚焦事件。
 */
function restoreFocus(event: Event): void {
  const target = previousFocus
  previousFocus = undefined
  if (!target?.isConnected || target.getClientRects().length === 0) return
  event.preventDefault()
  target.focus({ preventScroll: true })
}
</script>

<template>
  <Dialog :open="open" @update:open="!locked && (open = $event)">
    <DialogContent
      :show-close-button="false"
      @close-auto-focus="restoreFocus"
      class="skill-dialog grid-rows-[auto_minmax(0,1fr)_auto] gap-3.5 rounded-xl p-4"
      :style="{ '--skill-dialog-width': width + 'px', '--skill-dialog-height': height + 'px' }"
    >
      <header class="flex min-w-0 items-center gap-2.5">
        <SkillIcon :name="icon" />
        <div class="min-w-0 flex-1">
          <DialogTitle class="skill-section-title">{{ title }}</DialogTitle>
          <DialogDescription class="mt-[3px] text-xs leading-[18px]">{{
            description
          }}</DialogDescription>
        </div>
        <slot name="header" />
        <DialogClose as-child>
          <Button type="button" variant="ghost" size="icon" aria-label="关闭" :disabled="locked">
            <SkillIcon name="close" />
          </Button>
        </DialogClose>
      </header>
      <slot />
      <footer class="flex flex-wrap items-center justify-between gap-2">
        <slot name="footer" />
      </footer>
    </DialogContent>
  </Dialog>
</template>
