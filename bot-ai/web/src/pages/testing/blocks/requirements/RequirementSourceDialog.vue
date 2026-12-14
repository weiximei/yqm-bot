<script setup lang="ts">
/** 需求原文的项目内只读浮层。使用原件与原文行号，长文仅挂载当前片段。 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import {
  RequirementSourceKind,
  type RequirementSection,
  type RequirementSource
} from '@/services/requirement-chat'

/** 查看引用时的真实地址、原件、章节和行号。 */
const props = defineProps<{
  /** 已校验归属的同源原件地址。 */ url: string
  /** 当前原件。 */ source?: RequirementSource
  /** 此原件的真实章节。 */ sections: RequirementSection[]
  /** 引用行，从一开始。 */ line: number
}>()
/** 关闭后由父层恢复原触发位置。 */
const emit = defineEmits<{
  /** 关闭原文。 */ close: []
  /** 浮层释放焦点，由会话恢复触发按钮。 */ closeAutoFocus: [event: Event]
}>()
/** 原文文件按 UTF-8 原样读取，暂不渲染 HTML。 */
const lines = ref<string[]>([])
/** 当前显示第一行，从一开始计数。 */
const start = ref(1)
/** 单片段最多挂载的行数。 */
const windowSize = 24
/** 文本请求状态。 */
const loading = ref(false)
/** 原件读取错误。 */
const error = ref('')
/** 当前展示行。 */
const excerpt = computed(() => lines.value.slice(start.value - 1, start.value - 1 + windowSize))

watch(
  [() => props.url, () => props.source?.kind, () => props.line],
  ([url, kind, line], _before, cleanup) => {
    lines.value = []
    start.value = Math.max(1, line - 4)
    error.value = ''
    if (!url || kind !== RequirementSourceKind.Text) {
      loading.value = false
      return
    }
    const controller = new AbortController()
    cleanup(() => controller.abort())
    loading.value = true
    return fetch(url, {
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]),
      cache: 'no-store'
    })
      .then(async (response) => {
        if (!response.ok) throw new Error('无法读取需求原文。')
        const body = await response.text()
        if (!controller.signal.aborted) lines.value = body.split(/\r?\n/u)
      })
      .catch((reason: unknown) => {
        if (!controller.signal.aborted)
          error.value = reason instanceof Error ? reason.message : '无法读取需求原文。'
      })
      .finally(() => {
        if (!controller.signal.aborted) loading.value = false
      })
  }
)
</script>

<template>
  <Dialog
    :open="!!source"
    @update:open="
      (value) => {
        if (!value) emit('close')
      }
    "
  >
    <DialogContent
      class="inset-y-0 top-0 right-0 left-auto flex h-dvh max-w-[min(100%,480px)] translate-x-0 translate-y-0 flex-col gap-2 overflow-y-auto rounded-none p-5 sm:max-w-[480px]"
      @close-auto-focus="emit('closeAutoFocus', $event)"
    >
      <DialogTitle>需求原文</DialogTitle>
      <DialogDescription
        >{{ source?.name }}{{ line > 0 ? ` · 第 ${line} 行` : '' }}</DialogDescription
      >
      <p v-if="loading" role="status" class="text-xs text-muted-foreground">正在读取原文…</p>
      <p v-else-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
      <img
        v-else-if="source?.kind === RequirementSourceKind.Image"
        :src="url"
        :alt="source.name"
        class="mt-3 h-auto max-w-full rounded border object-contain"
      />
      <template v-else-if="source && lines.length">
        <div class="flex flex-wrap gap-1.5" aria-label="原文章节">
          <Button
            v-for="part in sections"
            :key="part.id"
            size="xs"
            variant="outline"
            @click="start = Math.max(1, part.line)"
          >
            {{ part.title }}
          </Button>
        </div>
        <pre
          class="mt-2 min-h-0 flex-1 overflow-auto rounded-md border bg-card p-2 text-xs"
        ><code v-for="(text, index) in excerpt" :key="index + start" class="block whitespace-pre-wrap break-words px-2 py-0.5" :class="{ 'bg-accent text-accent-foreground': index + start === line }"><span class="inline-block w-10 select-none text-muted-foreground" aria-hidden="true">{{ index + start }}</span>{{ text }}</code></pre>
        <div class="flex items-center justify-between gap-2 text-xs">
          <Button
            size="xs"
            variant="outline"
            :disabled="start === 1"
            @click="start = Math.max(1, start - windowSize)"
            >上一段</Button
          >
          <span>第 {{ start }}–{{ Math.min(lines.length, start + windowSize - 1) }} 行</span>
          <Button
            size="xs"
            variant="outline"
            :disabled="start + windowSize > lines.length"
            @click="start += windowSize"
            >下一段</Button
          >
        </div>
      </template>
      <div v-if="source" class="mt-2 flex items-center justify-between">
        <Button as-child size="xs" variant="outline"
          ><a :href="url" :download="source.name">下载完整原文</a></Button
        >
        <Button size="xs" variant="ghost" @click="emit('close')">返回会话</Button>
      </div>
    </DialogContent>
  </Dialog>
</template>
