<script setup lang="ts">
/** 录制／修订私有候选列表。选中、验证与保存操作由录制页统一协调。 */
import type { TestRecordingTarget } from '@/services/testing-recording'
import { TestLocator } from '@/services/testing-types'
import { locatorLabel, matchLabel } from './locatorPresentation'

/** 当前浏览器返回的候选和待选择位置。 */
defineProps<{
  /** 真实命中目标。 */ targets: TestRecordingTarget[]
  /** 选中的候选下标。 */ selected: number
}>()
/** 人员选择用于验证的候选。 */
const emit = defineEmits<{ /** 选择候选下标。 */ select: [index: number] }>()
</script>

<template>
  <div class="grid max-h-64 gap-2 overflow-y-auto" aria-label="候选定位">
    <p v-if="!targets.length" class="testing-muted">在浏览器画面点选目标。</p>
    <button
      v-for="(item, index) in targets"
      :key="index"
      type="button"
      :aria-pressed="selected === index"
      class="grid gap-1 rounded-md border p-2 text-left text-sm focus-visible:outline-2 focus-visible:outline-ring"
      :class="selected === index ? 'border-primary bg-accent' : 'bg-background'"
      @click="emit('select', index)"
    >
      <strong
        >{{ locatorLabel[item.step.locator ?? TestLocator.TestID] }} ·
        {{ item.step.target }}</strong
      >
      <span class="testing-muted"
        >{{ item.step.scope || '整个页面' }} · {{ item.step.pagePath || '当前标签页' }} ·
        {{ item.step.frames?.join(' → ') || '主文档' }}</span
      >
      <span :class="item.diagnostic.actionable ? 'text-success' : 'text-warning'">{{
        matchLabel(item.diagnostic)
      }}</span>
    </button>
  </div>
</template>
