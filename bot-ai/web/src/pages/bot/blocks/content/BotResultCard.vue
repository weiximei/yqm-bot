<script setup lang="ts">
/** Bot 私有结果确认卡，使用 Go 返回的状态，确认与后续草稿由对话区处理。 */
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { BotResultState } from '../../types'
import BotIcon from '../shared/BotIcon.vue'

/** 结果状态与可导出的正文由归属会话持有。 */
const props = defineProps<{
  /** 当前结果待确认或已接受。 */ state: BotResultState
  /** 助手本次实际保存的 Markdown 正文。 */ body: string
  /** 有会话操作进行时停用确认动作。 */ busy: boolean
}>()
/** 父区块负责持久化和准备草稿。 */
const emit = defineEmits<{
  /** 接受结果。 */ accept: []
  /** 基于同一结果准备后续草稿。 */ continue: []
}>()
/** 按 UTF-8 字节计算正文大小，以 KiB 展示一位小数。 */
const size = computed(() => (new Blob([props.body]).size / 1024).toFixed(1))

/** 下载已保存正文，使用受控文件名和一次性浏览器地址。 */
function download(): void {
  const url = URL.createObjectURL(new Blob([props.body], { type: 'text/markdown;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = 'bot-result.md'
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
</script>

<template>
  <section
    class="bot-result-card grid gap-3 rounded-xl border bg-surface p-5"
    aria-label="结果确认"
  >
    <p class="flex flex-wrap items-center gap-3 font-medium">
      <BotIcon name="check-check" :size="20" class="text-muted-foreground" />
      {{ state === BotResultState.Accepted ? '结果已接受' : '确认本次结果' }}
      <span
        v-if="state === BotResultState.Ready"
        class="rounded-sm bg-info/15 px-2 text-[11px] text-info"
        >结果待确认</span
      >
    </p>
    <p v-if="state === BotResultState.Ready" class="text-sm text-muted-foreground">
      请检查本次结果，或补充要求继续完善。
    </p>
    <Button
      variant="secondary"
      type="button"
      class="h-auto max-w-[520px] justify-start gap-2 rounded-lg p-3 text-left"
      aria-label="下载结果 Markdown"
      @click="download"
    >
      <BotIcon name="file" :size="20" class="text-muted-foreground" />
      <span class="flex flex-1 flex-col text-[13px]"
        >bot-result.md
        <span class="text-[11px] text-muted-foreground">Markdown · {{ size }} KiB</span>
      </span>
      <BotIcon name="arrow-right" :size="16" class="text-muted-foreground" />
    </Button>
    <div v-if="state === BotResultState.Ready" class="flex flex-wrap gap-2">
      <Button type="button" size="sm" class="bot-action" :disabled="busy" @click="emit('accept')">
        <BotIcon name="action-check" :size="16" />接受结果
      </Button>
      <Button
        type="button"
        size="sm"
        variant="outline"
        class="bot-action"
        :disabled="busy"
        @click="emit('continue')"
      >
        <BotIcon name="action-continue" :size="16" />继续处理
      </Button>
    </div>
  </section>
</template>
