<script setup lang="ts">
/** Bot 对话私有的用户消息气泡。已保存和发送中的消息共用布局，引用定位由对话区执行。 */
import { Bubble, BubbleContent } from '@/components/ui/bubble'
import type { BotImage } from '@/services/bot-images'
import type { BotMessageQuote, BotMessageSource } from '../../types'
import BotMessageImages from './BotMessageImages.vue'
import BotMessageSourceBar from './BotMessageSource.vue'

/** 对话区持有的公开消息、图片和来源。 */
defineProps<{
  /** 图片预览与下载的 Bot 归属。纯文本消息可以省略。 */ botId?: string
  /** 用户原文，允许空正文的纯图片消息。 */ body: string
  /** 本消息的公开来源，旧记录可省略。 */ source?: BotMessageSource
  /** 用户主动附带的旧消息。 */ quote?: BotMessageQuote
  /** 当前消息的图片，顺序由 Go 或发送草稿提供。 */ images?: readonly BotImage[]
  /** 历史读取中暂时禁止来源定位，缺省可点击。 */ locatingDisabled?: boolean
}>()

/** 点击引用时交由对话区定位，气泡不读取或更改历史。 */
const emit = defineEmits<{
  /** 当前点击的来源或引用。 */ locate: [source: BotMessageSource]
}>()
</script>

<template>
  <Bubble align="end" variant="muted" class="max-w-full">
    <BubbleContent class="overflow-visible">
      <BotMessageSourceBar
        v-if="source"
        :source="source"
        :disabled="locatingDisabled"
        @locate="emit('locate', source)"
      />
      <BotMessageSourceBar
        v-if="quote"
        :source="quote"
        :author="quote.author"
        :disabled="locatingDisabled"
        @locate="emit('locate', quote)"
      />
      <p v-if="body" class="whitespace-pre-wrap wrap-anywhere">{{ body }}</p>
      <BotMessageImages v-if="botId && images?.length" :bot-id="botId" :images="images" />
    </BubbleContent>
  </Bubble>
</template>
