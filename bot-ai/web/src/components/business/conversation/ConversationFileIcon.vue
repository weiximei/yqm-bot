<script setup lang="ts">
/** 共用聊天文件与扩展操作图标。Figma 原 SVG 以原尺寸作遮罩，前景色继承调用区域的主题 token。
 * 无事件或插槽，调用方为操作入口提供可访问名称。
 * @example
 * import ConversationFileIcon from '@/components/business/conversation/ConversationFileIcon.vue'
 * // <ConversationFileIcon name="search" />
 */

/** Figma 图层与文件动作一一对应。 */
defineProps<{
  /** 基础的搜索、项目、文件及操作图标。 */
  name:
    | 'search'
    | 'workspace'
    | 'result'
    | 'browse'
    | 'attachment'
    | 'remove'
    | 'send'
    | 'members'
    | 'reference'
    | 'next'
    | 'loading'
    | 'alert'
    | 'retry'
    | 'action-plus'
    | 'action-paperclip'
    | 'action-terminal'
    | 'action-target'
    | 'action-layers'
    | 'action-next'
    | 'added'
}>()
</script>

<template>
  <span aria-hidden="true" class="conversation-file-icon" :data-file-icon="name" />
</template>

<style scoped>
.conversation-file-icon {
  display: inline-block;
  flex: none;
  width: var(--icon-width, 14px);
  height: var(--icon-height, 14px);
  background-color: currentColor;
  mask: var(--icon-url) center / auto no-repeat;
}
[data-file-icon='search'] {
  --icon-url: url('@/assets/conversation/files/search.svg');
  --icon-width: 15px;
  --icon-height: 15px;
}
[data-file-icon='workspace'] {
  --icon-url: url('@/assets/conversation/files/workspace.svg');
  --icon-width: 13px;
  --icon-height: 13px;
}
[data-file-icon='result'] {
  --icon-url: url('@/assets/conversation/files/result-file.svg');
  --icon-width: 16px;
  --icon-height: 16px;
}
[data-file-icon='browse'] {
  --icon-url: url('@/assets/conversation/files/browse.svg');
  --icon-width: 15px;
  --icon-height: 15px;
}
[data-file-icon='attachment'] {
  --icon-url: url('@/assets/conversation/files/attachment.svg');
}
[data-file-icon='remove'] {
  --icon-url: url('@/assets/conversation/files/remove.svg');
}
[data-file-icon='send'] {
  --icon-url: url('@/assets/conversation/files/send.svg');
}
[data-file-icon='members'] {
  --icon-url: url('@/assets/conversation/files/members.svg');
  --icon-width: 15px;
  --icon-height: 15px;
}
[data-file-icon='reference'] {
  --icon-url: url('@/assets/conversation/files/reference.svg');
  --icon-width: 16px;
  --icon-height: 16px;
}
[data-file-icon='next'] {
  --icon-url: url('@/assets/conversation/files/next.svg');
  --icon-width: 15px;
  --icon-height: 15px;
}
[data-file-icon='loading'] {
  --icon-url: url('@/assets/conversation/files/loading.svg');
  --icon-width: 16px;
  --icon-height: 16px;
}
[data-file-icon='alert'] {
  --icon-url: url('@/assets/conversation/files/alert.svg');
}
[data-file-icon='retry'] {
  --icon-url: url('@/assets/conversation/files/retry.svg');
}
[data-file-icon='action-plus'] {
  --icon-url: url('@/assets/conversation/actions/plus.svg');
  --icon-width: 20px;
  --icon-height: 20px;
}
[data-file-icon='action-paperclip'] {
  --icon-url: url('@/assets/conversation/actions/paperclip.svg');
  --icon-width: 20px;
  --icon-height: 20px;
}
[data-file-icon='action-terminal'] {
  --icon-url: url('@/assets/conversation/actions/terminal.svg');
  --icon-width: 20px;
  --icon-height: 20px;
}
[data-file-icon='action-target'] {
  --icon-url: url('@/assets/conversation/actions/target.svg');
  --icon-width: 20px;
  --icon-height: 20px;
}
[data-file-icon='action-layers'] {
  --icon-url: url('@/assets/conversation/actions/layers.svg');
  --icon-width: 20px;
  --icon-height: 20px;
}
[data-file-icon='action-next'] {
  --icon-url: url('@/assets/conversation/actions/chevron.svg');
  --icon-width: 20px;
  --icon-height: 20px;
}
[data-file-icon='added'] {
  --icon-url: url('@/assets/conversation/actions/added.svg');
  --icon-width: 14px;
  --icon-height: 14px;
}
</style>
