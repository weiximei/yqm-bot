<script setup lang="ts">
/** 渲染助手的流式和历史回复。普通片段沿用安全 Markdown，产物由隔离卡片展示。
 * @example <ChatReplyBody :text="turn.reply" />
 */
import { computed, defineAsyncComponent } from 'vue'
import { chatReplyParts, ReplyPartKind } from '@/services/chat-visualizations'
import BotReplyMarkdown from '@/components/business/bot/BotReplyMarkdown.vue'

/** 只有实际存在交互图时才加载渲染器。 */
const ChatVisualizationCard = defineAsyncComponent(() => import('./ChatVisualizationCard.vue'))
/** 持久化正文与实时正文复用同一公开文本格式。 */
const props = defineProps<{
  /** 当前助手回复的完整文本或已经交付的前缀。 */ text: string
  /** 临时实时回复即将替换成历史节点时，先显示归档状态，避免交互中途重置。 */ deferVisualizations?: boolean
}>()
/** 原顺序保留 Markdown 和已经归档的可视化引用。 */
const parts = computed(() => chatReplyParts(props.text))
</script>

<template>
  <template v-for="part in parts" :key="part.offset">
    <BotReplyMarkdown
      v-if="part.kind === ReplyPartKind.Text && part.text.trim()"
      :text="part.text"
    />
    <p
      v-else-if="part.kind === ReplyPartKind.Visualization && deferVisualizations"
      role="status"
      class="my-3 text-sm text-muted-foreground"
    >
      可视化将在回复保存后显示。
    </p>
    <ChatVisualizationCard
      v-else-if="part.kind === ReplyPartKind.Visualization"
      :key="part.artifact.id"
      :artifact="part.artifact"
    />
  </template>
</template>
