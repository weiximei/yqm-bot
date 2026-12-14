<script setup lang="ts">
/** 审查抽屉私有预览。正文以已冻结批次为准，原始会话受理后可跳转。 */
import { Info, Terminal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  ReviewRecipientKind,
  ReviewSide,
  type ReviewBatch,
  type ReviewComment,
  type ReviewReceipt
} from '@/services/worktree-comments'
import WorktreeGlyph from './WorktreeGlyph.vue'

/** 内容全部由抽屉提供。 */
defineProps<{
  /** 已冻结的原会话交接预览。 */ batch: ReviewBatch
  /** 本批提交包含的原始片段和意见。 */ items: readonly ReviewComment[]
  /** 聊天已实际受理时为真。 */ receipt?: ReviewReceipt
}>()
/** 受理后由工作台处理路由。 */
const emit = defineEmits<{ /** 原会话和轮次身份。 */ receipt: [value: ReviewReceipt] }>()
</script>

<template>
  <div class="space-y-3">
    <div class="flex items-center gap-2 rounded-md border bg-surface p-2.5">
      <Terminal
        v-if="batch.recipient.kind === ReviewRecipientKind.Terminal"
        class="size-4 text-muted-foreground"
      />
      <WorktreeGlyph v-else name="message" class="text-muted-foreground" />
      <div class="min-w-0">
        <p class="truncate text-xs font-semibold">
          {{ (batch.groupName ? '@' : '') + batch.name
          }}<template v-if="batch.recipient.kind === ReviewRecipientKind.Terminal">
            · 原终端</template
          >
        </p>
        <p class="text-[11px] text-muted-foreground">
          {{
            batch.recipient.kind === ReviewRecipientKind.Clipboard
              ? '复制本批批注'
              : batch.recipient.kind === ReviewRecipientKind.Terminal
                ? '原标签与独立工作区'
                : batch.groupName
                  ? batch.groupName + ' · 原回复成员'
                  : '沿用原对话、连接和工作区'
          }}
        </p>
      </div>
    </div>
    <p class="break-all font-mono text-[11px] text-muted-foreground">
      {{ batch.branch }} · {{ batch.version.sourceCommit.slice(0, 7) }}
    </p>
    <article
      v-for="item in items"
      :key="item.id"
      class="grid gap-1.5 rounded-md border bg-surface p-2.5"
    >
      <div class="flex flex-wrap items-center justify-between gap-1">
        <p class="flex items-center gap-1.5 break-all font-mono text-[11px]">
          <WorktreeGlyph name="file" class="!size-3" />{{ item.anchor.path }}
        </p>
        <span
          class="rounded px-1.5 py-0.5 text-[11px]"
          :class="
            item.anchor.side === ReviewSide.Before
              ? 'bg-danger-bg text-danger'
              : 'bg-success-bg text-success'
          "
        >
          {{ item.anchor.side === ReviewSide.Before ? '修改前' : '修改后' }}第
          {{ item.anchor.line }} 行
        </span>
      </div>
      <code class="whitespace-pre-wrap break-all font-mono text-[11px] text-muted-foreground">{{
        item.snippet
      }}</code>
      <p class="whitespace-pre-wrap break-words text-xs">{{ item.text }}</p>
    </article>
    <div
      v-if="receipt"
      class="flex flex-wrap items-center gap-2 rounded-md bg-success-bg p-2.5 text-xs text-success"
      role="status"
    >
      <WorktreeGlyph name="check" class="!size-3.5" />已发送 · 原会话已受理
      {{ batch.entries.length }} 条批注
      <Button variant="ghost" size="xs" class="ml-auto" @click="emit('receipt', receipt)"
        ><WorktreeGlyph name="arrow" class="!size-3.5" />查看会话</Button
      >
    </div>
    <div
      v-else-if="batch.recipient.kind === ReviewRecipientKind.Terminal"
      class="rounded-md bg-warning-bg p-2.5 text-xs text-warning"
    >
      <p class="flex items-center gap-1.5 font-semibold">
        <Info class="size-3.5" />原终端输入状态未确认
      </p>
      <p class="mt-1">可以先复制批注，打开原终端后检查输入框，再手动粘贴并提交。</p>
    </div>
    <div
      v-else-if="batch.recipient.kind !== ReviewRecipientKind.Clipboard"
      class="rounded-md bg-info-bg p-2.5 text-xs text-info"
    >
      <p class="flex items-center gap-1.5 font-semibold">
        <Info class="size-3.5" />发送为原会话的新一轮
      </p>
      <p class="mt-1">原输入框里的草稿会保留。收到受理回执后，可从批注跳转到新消息。</p>
    </div>
  </div>
</template>
