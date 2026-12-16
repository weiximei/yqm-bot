<script setup lang="ts">
/** Bot 首页私有的内置会话入口，复用列表行、悬浮导航笑脸及改名菜单。 */
import { ref } from 'vue'
import ProfileSmile from '@/components/business/navigation/ProfileSmile.vue'
import { DropdownMenuItem } from '@/components/ui/dropdown-menu'
import BotIcon from '../shared/BotIcon.vue'
import BotListRow from './BotListRow.vue'

/** 入口状态来自 Bot 首页。 */
defineProps<{
  /** 主对话显示名称。 */ name: string
  /** 主对话是否选中。 */ selected: boolean
  /** 可编辑的服务配置是否已读取。 */ editable: boolean
  /** 最新消息摘要，空时不显示预览。 */ preview: string
  /** 只在仍有未读主动气泡时出现。 */ unread: boolean
}>()
/** 页面处理选择及名称编辑。 */
const emit = defineEmits<{
  /** 打开主对话。 */ select: []
  /** 打开编辑名称对话框。 */ rename: []
}>()

/** 指针是否悬停在整行，移出时恢复空闲表情。 */
const hovered = ref(false)
/** 当前焦点是否需要显示键盘反馈，失焦时清除。 */
const focused = ref(false)

/** 键盘聚焦列表按钮时激活笑脸，保留列表行自身的焦点控制。
 * @param event 行内元素冒泡的原生焦点事件。
 */
function updateFocus(event: FocusEvent): void {
  focused.value = event.target instanceof HTMLElement && event.target.matches(':focus-visible')
}
</script>

<template>
  <BotListRow
    :name="name"
    :selected="selected"
    :menu-disabled="!editable"
    menu-label="Bot 更多操作"
    @select="emit('select')"
    @pointerenter="hovered = true"
    @pointerleave="hovered = false"
    @focusin="updateFocus"
    @focusout="focused = false"
  >
    <template #avatar>
      <ProfileSmile :size="40" :engaged="hovered || focused" />
      <span
        v-if="unread"
        aria-label="有未读主动消息"
        class="absolute top-0 right-0 size-2.5 rounded-full bg-primary ring-2 ring-background"
      />
    </template>
    <template v-if="preview" #preview>{{ preview }}</template>
    <template #actions>
      <DropdownMenuItem class="bot-list-menu-action" @select="emit('rename')">
        <BotIcon name="list-edit" :size="16" />编辑名称
      </DropdownMenuItem>
    </template>
  </BotListRow>
</template>
