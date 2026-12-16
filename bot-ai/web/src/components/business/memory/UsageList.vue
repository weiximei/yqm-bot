<script setup lang="ts">
/** 公共逐次使用明细。只呈现已确认发送的项目版本，评价由调用方提交。 */
import { Action, Rating, type Mutation, type Use } from '@/services/insights'
import { Reason } from '@/services/memory'
import { Button } from '@/components/ui/button'
/** 只读当前页。 */
defineProps<{ /** 去重提供明细。 */ uses: Use[]; /** 正在写入。 */ busy: boolean }>()
/** 选择反馈不改变原记忆。 */
const emit = defineEmits<{ /** 当前评价与预期修订。 */ save: [change: Mutation] }>()
</script>
<template>
  <article
    v-for="u in uses"
    :key="u.id"
    class="grid min-w-0 gap-2 rounded-lg border p-3 text-sm wrap-anywhere"
  >
    <strong>{{ u.title }} · v{{ u.revision }}</strong>
    <div class="text-xs text-muted-foreground">
      {{ new Date(u.at).toLocaleString() }} ·
      {{ u.reason === Reason.Pinned ? '固定记忆' : '关键词命中' }}
    </div>
    <p>{{ u.text }}</p>
    <details>
      <summary class="cursor-pointer">当时提供的内容</summary>
      <p class="whitespace-pre-wrap">{{ u.statement }}</p>
      <small>原任务 · {{ u.origin }}</small>
    </details>
    <div class="flex flex-wrap gap-1">
      <Button
        v-for="rating in [Rating.Helpful, Rating.Negative]"
        :key="rating"
        type="button"
        size="sm"
        :variant="u.rating === rating ? 'default' : 'outline'"
        :aria-pressed="u.rating === rating"
        :disabled="busy"
        @click="emit('save', { action: Action.Rate, id: u.id, version: u.version, rating })"
        >{{ rating === Rating.Helpful ? '有帮助' : '不适用' }}</Button
      >
      <Button
        v-if="u.rating"
        size="sm"
        variant="ghost"
        :disabled="busy"
        @click="emit('save', { action: Action.Clear, id: u.id, version: u.version })"
        >撤销评价</Button
      >
    </div>
  </article>
</template>
