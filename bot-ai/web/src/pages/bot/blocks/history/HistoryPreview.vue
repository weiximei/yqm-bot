<script setup lang="ts">
/** 原对话的只读预览，复用助手回复的安全 Markdown。 */
import { defineAsyncComponent, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Bubble, BubbleContent } from '@/components/ui/bubble'
import { Message, MessageContent } from '@/components/ui/message'
import type { HistoryPreview } from '@/services/conversation-history'
import { BotHistoryRole } from '../../types'
import HistoryIcon from './HistoryIcon.vue'
import HistoryPageControls from '@/components/business/conversation/HistoryPageControls.vue'

/** 首次展示助手回复时才加载 Marked 与清理组件。 */
const Reply = defineAsyncComponent(
  () => import('@/components/business/conversation/ChatReplyBody.vue')
)
const props = defineProps<{
  /** Go 按精确会话地址返回的预览。 */ detail: HistoryPreview
  /** 等待原会话切换时禁用按钮。 */ locating: boolean
  /** 分页正在请求中。 */ loading: boolean
  /** 当前页存在已访问的较新一页。 */ newer: boolean
}>()
const emit = defineEmits<{
  /** 保持筛选并返回列表。 */ back: []
  /** 切回原工作台。 */ locate: []
  /** 复制原会话 ID。 */ copy: []
  /** 编辑本次交接内容。 */ handoff: []
  /** 加载更早一页。 */ older: []
  /** 返回较新一页。 */ newer: []
}>()
/** 当前页可滚动区域，换页后从本页第一条消息开始。 */
const scroll = useTemplateRef('scroll')
watch(
  () => props.detail.messages[0]?.id,
  () => {
    if (scroll.value) scroll.value.scrollTop = 0
  },
  { flush: 'post' }
)
/** 无显式发言者时展示的角色名称。 */
const labels: Record<BotHistoryRole, string> = {
  [BotHistoryRole.User]: '你',
  [BotHistoryRole.Assistant]: '助手',
  [BotHistoryRole.Tool]: '工具'
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-4 px-5 pb-4" aria-label="已保存正文">
    <div class="flex flex-wrap items-center gap-2">
      <Button variant="ghost" size="sm" class="text-xs text-muted-foreground" @click="emit('back')">
        <HistoryIcon name="back" />返回历史
      </Button>
      <Button
        v-if="detail.entry.canLocate"
        variant="ghost"
        size="sm"
        class="text-xs"
        :disabled="locating"
        @click="emit('locate')"
        >切回对话</Button
      >
      <Button v-if="detail.messages.length" size="sm" class="text-xs" @click="emit('handoff')">
        <HistoryIcon name="handoff" />交接给其他 Agent
      </Button>
      <Button variant="ghost" size="icon-sm" aria-label="复制会话 ID" @click="emit('copy')">
        <HistoryIcon name="copy" />
      </Button>
    </div>
    <h3 class="wrap-anywhere text-base font-medium">{{ detail.entry.title }}</h3>
    <HistoryPageControls
      :older="!!detail.nextBefore"
      :newer="newer"
      :loading="loading"
      @older="emit('older')"
      @newer="emit('newer')"
    />
    <div ref="scroll" class="scrollbar-visible min-h-0 flex-1 space-y-4 overflow-y-auto">
      <p v-if="!detail.messages.length" class="text-[13px] text-muted-foreground">
        这条记录没有可预览的正文。
      </p>
      <Message
        v-for="message in detail.messages"
        :key="message.id"
        as="article"
        :align="message.role === BotHistoryRole.User ? 'end' : 'start'"
      >
        <MessageContent class="gap-1 py-2 leading-6">
          <p
            class="text-xs text-muted-foreground"
            :class="message.role === BotHistoryRole.User ? 'self-end' : ''"
          >
            {{ message.speaker || labels[message.role] }}
          </p>
          <Bubble v-if="message.role === BotHistoryRole.User" align="end" variant="muted">
            <BubbleContent as="p" class="whitespace-pre-wrap wrap-anywhere">
              {{ message.body }}
            </BubbleContent>
          </Bubble>
          <Reply v-else-if="message.role === BotHistoryRole.Assistant" :text="message.body" />
          <p v-else class="whitespace-pre-wrap wrap-anywhere">{{ message.body }}</p>
          <p
            v-if="message.truncated"
            class="text-xs text-muted-foreground"
            :class="message.role === BotHistoryRole.User ? 'self-end' : ''"
          >
            此处仅显示正文预览。
          </p>
        </MessageContent>
      </Message>
    </div>
  </div>
</template>
