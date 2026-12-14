<script setup lang="ts">
/** 聊天草稿文件卡，显示来源路径或单文件复核问题，聚焦用于定位重复选择。
 * 文件数据由父级持有，移除与重新选择通过事件通知；图片上传状态可继续由调用方展示。
 * @example
 * <ConversationFileCard :file="file" @remove="remove(file)" @reselect="picker.openSearch()" />
 */
import { computed } from 'vue'
import { workspaceAttachment, WorkspaceAttachmentIssue } from '@/services/workspace-files'
import { Button } from '@/components/ui/button'
import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle
} from '@/components/ui/attachment'
import ConversationFileIcon from './ConversationFileIcon.vue'

/** 父级负责附件的读入、校验与发送。 */
const props = defineProps<{
  /** 当前卡片关联的浏览器 File。 */ file: File
  /** 禁止当前草稿编辑时限制卡片操作。 */ disabled?: boolean
}>()
/** 卡片本身不变更父级附件列表。 */
const emit = defineEmits<{
  /** 只移除当前附件，保留正文文件名。 */ remove: []
  /** 打开选择器重新确认此文件。 */ reselect: [path: string]
}>()
/** 项目文件的会话内元数据。 */
const reference = computed(() => workspaceAttachment(props.file))
/** 单文件复核失败文案，普通本机文件不经过工作区复核。 */
const failure = computed(() => {
  switch (reference.value?.issue) {
    case WorkspaceAttachmentIssue.Changed:
      return '文件或工作区已更新，请重新选择'
    case WorkspaceAttachmentIssue.Unavailable:
      return '文件不可用，请重新选择'
    default:
      return ''
  }
})
</script>

<template>
  <div class="min-w-0 max-w-full max-[480px]:w-full">
    <Attachment
      :id="reference?.cardId"
      size="sm"
      tabindex="-1"
      :state="failure ? 'error' : 'done'"
      class="min-h-[46px] w-60 max-w-full flex-nowrap gap-2 rounded-lg border border-border bg-surface px-[7px] py-1 outline-none focus:border-primary max-[480px]:w-full"
    >
      <AttachmentMedia
        class="size-6 shrink-0 rounded-[5px]"
        :class="failure ? 'bg-danger-bg text-danger' : 'bg-accent text-primary'"
      >
        <ConversationFileIcon :name="failure ? 'alert' : 'attachment'" />
      </AttachmentMedia>
      <AttachmentContent class="min-w-0">
        <AttachmentTitle class="text-xs leading-[17px]" :title="file.name">{{
          file.name
        }}</AttachmentTitle>
        <AttachmentDescription class="truncate text-[11px] leading-4" :title="reference?.path">
          {{ failure || reference?.path || '本机文件' }}
        </AttachmentDescription>
      </AttachmentContent>
      <AttachmentActions>
        <AttachmentAction
          :disabled="disabled"
          :aria-label="'移除 ' + file.name"
          @click="emit('remove')"
        >
          <ConversationFileIcon name="remove" />
        </AttachmentAction>
      </AttachmentActions>
    </Attachment>
    <Button
      v-if="reference && failure"
      type="button"
      size="sm"
      variant="ghost"
      class="text-primary"
      :disabled="disabled"
      @click="emit('reselect', reference.path)"
      >重新选择</Button
    >
  </div>
</template>
