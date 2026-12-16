<script setup lang="ts">
/** 聊天工作台命令的共用行内容，控制图标、说明和可选的快捷命令。
 * 调用方提供菜单语义、选中状态及实际回调。组件没有公开方法或事件。
 * @example
 * <ConversationActionLabel :action="actions[0]" show-shortcut />
 */
import { computed } from 'vue'
import { BookOpen, Plug, Save } from '@lucide/vue'
import ConversationFileIcon from './ConversationFileIcon.vue'
import { ConversationActionId, type ConversationAction } from './conversation-actions'

/** 当前行的完整定义和快捷键显示场景。 */
const props = defineProps<{
  /** 当前工作台操作。 */ action: ConversationAction
  /** 斜杠补全中展示可输入的快捷命令。 */ showShortcut?: boolean
}>()

/** 使用与设计一致的附件、工作区和结果图标。 */
const glyph = computed(() => {
  switch (props.action.id) {
    case ConversationActionId.Attachment:
      return 'action-paperclip'
    case ConversationActionId.FinishTask:
      return 'action-target'
    case ConversationActionId.Mcp:
    case ConversationActionId.Teach:
    case ConversationActionId.SaveDraft:
      return undefined
    default:
      return 'action-layers'
  }
})
</script>

<template>
  <ConversationFileIcon v-if="glyph" :name="glyph" class="text-muted-foreground" />
  <Plug
    v-else-if="action.id === ConversationActionId.Mcp"
    class="size-4 shrink-0 text-muted-foreground"
    aria-hidden="true"
  />
  <Save
    v-else-if="action.id === ConversationActionId.SaveDraft"
    class="size-4 shrink-0 text-muted-foreground"
    aria-hidden="true"
  />
  <BookOpen v-else class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
  <span class="shrink-0 text-[13px] font-medium text-foreground">{{ action.label }}</span>
  <span
    class="min-w-0 flex-1 truncate text-[11px] text-muted-foreground"
    :title="action.description"
    aria-hidden="true"
    >{{ action.description }}</span
  >
  <kbd
    v-if="showShortcut && action.shortcut"
    aria-hidden="true"
    class="shrink-0 rounded bg-muted px-1 py-0.5 text-[11px] leading-4 text-muted-foreground"
    >{{ action.shortcut }}</kbd
  >
  <ConversationFileIcon v-if="action.submenu" name="action-next" class="text-muted-foreground" />
</template>
