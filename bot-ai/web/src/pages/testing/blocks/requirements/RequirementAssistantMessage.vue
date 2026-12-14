<script setup lang="ts">
/** 需求对话的私有助手消息。复用共享消息布局，默认插槽展示进度、问题或结果。 */
import { Message, MessageAvatar, MessageContent } from '@/components/ui/message'
import RequirementIcon from './RequirementIcon.vue'
</script>

<template>
  <Message class="items-start gap-3">
    <MessageAvatar class="requirement-symbol self-start">
      <RequirementIcon name="sparkles" />
    </MessageAvatar>
    <MessageContent class="gap-2 text-[13px] leading-[21px]">
      <p class="font-medium">测试助手</p>
      <slot />
    </MessageContent>
  </Message>
</template>
