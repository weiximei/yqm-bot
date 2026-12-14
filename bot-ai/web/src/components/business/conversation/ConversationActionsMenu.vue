<script setup lang="ts">
/** 聊天输入框的「＋」扩展菜单。根据当前会话可用操作渲染，通过 Reka 管理定位、键盘和关闭。
 * 执行动作前归还焦点，随后由附件面板等下一级界面接管。公开 focus() 供附件取消时返回入口。
 * @example
 * <ConversationActionsMenu :actions="[attachmentAction(() => filePicker.openSearch())]" />
 */
import { ref, useTemplateRef } from 'vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from '@/components/ui/dropdown-menu'
import ConversationActionLabel from './ConversationActionLabel.vue'
import ConversationFileIcon from './ConversationFileIcon.vue'
import type { ConversationAction } from './conversation-actions'

/** 操作列表由当前会话声明，菜单保持原有顺序。 */
defineProps<{
  /** 当前可见工作台操作。 */ actions: readonly ConversationAction[]
  /** 正在提交或暂时不能编辑时关闭入口。 */ disabled?: boolean
}>()

/** 回到一级入口时重新聚焦的原生按钮。 */
const trigger = useTemplateRef('trigger')
/** 以 CSS px 为单位，从触发按钮顶边量到输入框上边，再为面板留出间距。 */
const offset = ref(8)
/** 已选操作等一级菜单释放焦点后再执行。 */
let selected: ConversationAction | undefined

/** 打开时量取实际输入框高度，使菜单摆在输入框上方。
 * @param open 扩展菜单即将打开时为 true。
 */
function measureOffset(open: boolean): void {
  const element = trigger.value?.$el
  if (!open || !(element instanceof HTMLElement)) return
  const composer = element.closest('[data-conversation-composer]')
  offset.value = composer
    ? 8 + element.getBoundingClientRect().top - composer.getBoundingClientRect().top
    : 8
}

/** 把焦点恢复到加号按钮。 */
function focus(): void {
  const element = trigger.value?.$el
  if (element instanceof HTMLElement) element.focus({ preventScroll: true })
}

/** 记录确认项，等待组件完成关闭交接。
 * @param action 用户刚选中的工作台操作。
 */
function choose(action: ConversationAction): void {
  selected = action
}

/** 协调一级菜单与下一级面板的焦点交接。
 * @param event Reka 菜单的自动聚焦事件。
 * @returns 一级入口和所选操作的焦点已更新。
 */
async function activate(event: Event): Promise<void> {
  const action = selected
  selected = undefined
  if (!action) return
  event.preventDefault()
  focus()
  await action.select()
}

defineExpose({ focus })
</script>

<template>
  <DropdownMenu @update:open="measureOffset">
    <DropdownMenuTrigger as-child>
      <Button
        ref="trigger"
        type="button"
        variant="outline"
        size="icon-sm"
        class="size-7 shrink-0 rounded-[6px] bg-surface text-muted-foreground data-[state=open]:border-primary data-[state=open]:text-foreground dark:bg-surface"
        data-conversation-actions-trigger
        aria-label="输入功能"
        title="扩展操作"
        :disabled="disabled || !actions.length"
        ><ConversationFileIcon name="action-plus"
      /></Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent
      side="top"
      align="start"
      :side-offset="offset"
      :collision-padding="12"
      class="w-[344px] max-w-(--reka-dropdown-menu-content-available-width) rounded-[10px] border-border bg-surface p-1.5"
      @close-auto-focus="activate"
    >
      <DropdownMenuItem
        v-for="action in actions"
        :key="action.id"
        class="h-8 gap-2 rounded-md px-[7px] focus:bg-hover focus:text-foreground"
        :disabled="action.disabled"
        @select="choose(action)"
        ><ConversationActionLabel :action="action"
      /></DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>

<style>
[data-conversation-composer]:has([data-conversation-actions-trigger][data-state='open']),
[data-conversation-composer]:has([data-conversation-command-menu]),
[data-conversation-composer]:has([data-workspace-file-picker]) {
  border-color: var(--primary);
  box-shadow: none;
}
</style>
