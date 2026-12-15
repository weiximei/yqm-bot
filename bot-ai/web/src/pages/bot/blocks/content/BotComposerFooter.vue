<script setup lang="ts">
/** Bot 对话输入区共用操作行。默认插槽放辅助工具，beforeSend 放发送前的会话动作。 */
import { Button } from '@/components/ui/button'
import { InputGroupAddon } from '@/components/ui/input-group'
import ConversationFileIcon from '@/components/business/conversation/ConversationFileIcon.vue'

/** 发送按钮交给外层表单提交，组件不读取草稿。 */
withDefaults(
  defineProps<{
    /** 草稿可以发送时为 true。 */ canSend: boolean
    /** 对辅助技术说明本次提交的用途，默认发送消息。 */ sendLabel?: string
  }>(),
  { sendLabel: '发送消息' }
)
/** 调用方只传入所属对话支持的附加动作。 */
defineSlots<{
  /** 输入辅助工具。 */ default?(): unknown
  /** 发送按钮前方的会话动作。 */ beforeSend?(): unknown
}>()
</script>

<template>
  <InputGroupAddon align="block-end" class="justify-between gap-3 p-0">
    <div class="flex min-w-0 flex-wrap items-center gap-1"><slot /></div>
    <div class="flex shrink-0 items-center gap-1">
      <slot name="beforeSend" />
      <Button
        size="sm"
        type="submit"
        :disabled="!canSend"
        class="rounded-md disabled:bg-hover disabled:text-muted-foreground disabled:opacity-100"
        :aria-label="sendLabel"
      >
        <ConversationFileIcon name="send" />发送
      </Button>
    </div>
  </InputGroupAddon>
</template>
