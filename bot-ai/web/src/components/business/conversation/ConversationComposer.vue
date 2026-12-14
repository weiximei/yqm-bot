<script setup lang="ts">
/** Bot、Agent 与需求对话共用的输入卡片。默认插槽放正文、附件和 block-end 操作栏。
 * 外框使用工作台语义主题，正文焦点及展开的共用菜单驱动边框反馈。可追加 class；无受控值、事件或公开方法。
 * 草稿、表单提交和附件生命周期由各会话管理。
 * @example
 * import ConversationComposer from '@/components/business/conversation/ConversationComposer.vue'
 * import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
 * import { InputGroupAddon } from '@/components/ui/input-group'
 * // <ConversationComposer>
 * //   <ConversationTextInput v-model="draft" aria-label="消息内容" @send="send" />
 * //   <InputGroupAddon align="block-end"><button type="submit">发送</button></InputGroupAddon>
 * // </ConversationComposer>
 */
import { InputGroup } from '@/components/ui/input-group'
</script>

<template>
  <InputGroup
    data-conversation-composer
    class="items-stretch gap-2 rounded-xl border-border bg-muted p-2 shadow-none dark:bg-muted"
  >
    <slot />
  </InputGroup>
</template>
