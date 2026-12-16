<script setup lang="ts">
/** 主 Bot 私有发言偏好弹窗。编辑期间固定原修订，保存成功后通知页面。 */
import { ref, onScopeDispose } from 'vue'
import { SlidersHorizontal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import { Frequency, Tone, savePreferences, type Preferences } from '@/services/main-bot'
/** 当前会话已保存的偏好。 */
const props = defineProps<{ /** 来自事件或快照的版本。 */ value: Preferences }>()
/** 仅发布已确认的响应。 */
const emit = defineEmits<{ /** 新偏好版本。 */ saved: [value: Preferences] }>()
/** 弹窗开关。 */
const open = ref(false)
/** 打开时复制的草稿。 */
const draft = ref({ ...props.value })
/** 正在提交时禁止重复操作。 */
const busy = ref(false)
/** 保存冲突或网络错误。 */
const error = ref('')
/** 卸载取消网络请求。 */
const lifetime = new AbortController()
/** 当前可选表达风格。 */
const tones: Record<Tone, string> = {
  [Tone.Natural]: '自然',
  [Tone.Concise]: '简洁',
  [Tone.Professional]: '专业',
  [Tone.Lively]: '活泼'
}
/** 当前可选进度频率。 */
const frequencies: Record<Frequency, string> = {
  [Frequency.Normal]: '关键进展',
  [Frequency.Focused]: '只看必要消息',
  [Frequency.Detailed]: '每个阶段'
}
/** 打开时使用当前最新偏好。 */
function edit(): void {
  draft.value = { ...props.value }
  error.value = ''
  open.value = true
}
/** 提交当前编辑版本。
 * @returns 成功后关闭，失败保留输入和提示。
 */
async function save(): Promise<void> {
  if (busy.value) return
  busy.value = true
  try {
    const result = await savePreferences(draft.value, lifetime.signal)
    if (lifetime.signal.aborted) return
    emit('saved', result)
    open.value = false
  } catch (failure) {
    if (!lifetime.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '保存失败'
  } finally {
    if (!lifetime.signal.aborted) busy.value = false
  }
}
onScopeDispose(() => lifetime.abort())
</script>
<template>
  <Button size="sm" variant="ghost" aria-label="回复偏好" title="回复偏好" @click="edit"
    ><SlidersHorizontal :size="16"
  /></Button>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-sm">
      <DialogHeader
        ><DialogTitle>回复偏好</DialogTitle
        ><DialogDescription>设置这段对话中的语气和进度提醒。</DialogDescription></DialogHeader
      >
      <form class="grid gap-4 text-sm" @submit.prevent="save">
        <fieldset>
          <legend class="mb-2">语气</legend>
          <div class="flex flex-wrap gap-2">
            <Button
              v-for="(label, tone) in tones"
              :key="tone"
              type="button"
              size="sm"
              :aria-pressed="tone === draft.tone"
              :variant="tone === draft.tone ? 'default' : 'outline'"
              @click="draft.tone = tone"
              >{{ label }}</Button
            >
          </div>
        </fieldset>
        <fieldset>
          <legend class="mb-2">进度提醒</legend>
          <div class="flex flex-wrap gap-2">
            <Button
              v-for="(label, frequency) in frequencies"
              :key="frequency"
              size="sm"
              type="button"
              :aria-pressed="frequency === draft.frequency"
              :variant="frequency === draft.frequency ? 'default' : 'outline'"
              @click="draft.frequency = frequency"
              >{{ label }}</Button
            >
          </div>
        </fieldset>
        <label class="flex items-center justify-between"
          >允许表情符号<Switch v-model="draft.emoji"
        /></label>
        <p v-if="error" role="alert" class="text-danger">{{ error }}</p>
        <Button type="submit" :disabled="busy">保存偏好</Button>
      </form>
    </DialogContent>
  </Dialog>
</template>
