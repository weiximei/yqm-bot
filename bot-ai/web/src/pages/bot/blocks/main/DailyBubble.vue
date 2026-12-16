<script setup lang="ts">
/** 主对话独立助手气泡。只有真正可见时确认已读，交由父级处理引用及话题动作。 */
import { ref, watch, onScopeDispose } from 'vue'
import { Action, type DailyNote } from '@/services/proactive'
import { Button } from '@/components/ui/button'
/** 已提交的每日消息，来自服务端消息序列。 */
const props = defineProps<{
  /** 主对话位于前台。 */ visible: boolean
  /** 真实气泡身份。 */ id: string
  /** 已核验的公开依据。 */ note: DailyNote
  /** 消息时间，毫秒。 */ at: number
  /** 仅以纯文本展示订阅片段。 */ text: string
}>()
/** 页面处理写入和输入框。 */
const emit = defineEmits<{
  /** 操作及其来源。 */ act: [action: Action, id: string]
  /** 显式引用。 */ reply: []
}>()
/** 用于判断气泡是否进入视口。 */
const box = ref<HTMLElement>()
/** 记录观察器当前的可见结论。 */
let inside = false
/** 只在主页面可见时上报阅读。 */
function mark() {
  if (inside && props.visible && !document.hidden) emit('act', Action.Seen, props.id)
}
watch([box, () => props.visible], ([el, visible], _, cleanup) => {
  inside = false
  if (!visible || !el) return
  const observer = new IntersectionObserver((entries) => {
    inside = entries.some((e) => e.isIntersecting)
    mark()
  })
  observer.observe(el)
  cleanup(() => observer.disconnect())
})
document.addEventListener('visibilitychange', mark)
onScopeDispose(() => document.removeEventListener('visibilitychange', mark))
</script>
<template>
  <section ref="box" aria-label="每日消息" class="grid min-w-0 gap-2">
    <div class="text-xs text-muted-foreground">{{ new Date(at).toLocaleString() }} · 主动消息</div>
    <p class="whitespace-pre-wrap break-words leading-7">{{ text }}</p>
    <a
      v-if="note.url"
      class="text-primary underline"
      :href="note.url"
      target="_blank"
      rel="noopener noreferrer"
      >查看公开来源</a
    >
    <details class="text-xs text-muted-foreground">
      <summary class="cursor-pointer">为什么发给我</summary>
      {{ note.why }}
    </details>
    <div class="flex flex-wrap items-center gap-1">
      <Button size="sm" variant="outline" @click="emit('reply')">回复</Button>
      <template v-if="note.source">
        <Button size="sm" variant="ghost" @click="emit('act', Action.Resolve, note.source)"
          >已解决</Button
        >
        <Button size="sm" variant="ghost" @click="emit('act', Action.Mute, note.source)"
          >不再跟进</Button
        >
      </template>
      <Button size="sm" variant="ghost" @click="emit('act', Action.Pause, '')">暂停每日消息</Button>
    </div>
  </section>
</template>
