<script setup lang="ts">
/** 公共项目提醒列表。设置内管理开关，聊天只显示当前项目符合条件的提醒。详情重验后可处理。 */
import { ref, watch, computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription
} from '@/components/ui/dialog'
import { Action, Kind, type InsightSession } from '@/services/insights'
import { useInsights } from './useInsights'
import { Action as MemoryAction, type Change } from '@/services/memory'
import type { LearningCommand } from '@/services/learning'
import MemoryEditor from './MemoryEditor.vue'
import LearningReview from './LearningReview.vue'
/** 范围和会话互斥，通过父级刷新标识更新。 */
const props = defineProps<{
  /** 当前设置范围。 */ scope?: string
  /** 对话身份。 */ session?: string
  /** 对话类型。 */ kind?: InsightSession
  /** 终态或复盘修订。 */ revision?: number | string
}>()
/** 通知设置页重读发生变更的记忆及复盘。 */
const emit = defineEmits<{ /** 已提交。 */ changed: [] }>()
/** 对话列表默认折叠。 */
const all = ref(false)
/** 纠正时保留当前编辑器。 */
const editing = ref(false)
/** 遗忘要求再次确认。 */
const forgetting = ref(false)
/** 当前打开的事项。 */
const selected = ref('')
/** 对话只传会话引用，服务端核定实际范围。
 * @returns 仅传当前入口的范围参数。
 */
function query(): Record<string, string> {
  return props.session && props.kind
    ? { sessionId: props.session, sessionKind: props.kind, all: String(all.value) }
    : { scope: props.scope ?? '' }
}
/** 摘要与开关状态。 */
const { data, error, busy, save, refresh, load } = useInsights(() => ({ path: '', query: query() }))
/** 详情独立读取，关闭时清除。 */
const detail = useInsights(() =>
  selected.value ? { path: '/items/' + selected.value, query: query() } : undefined
)
/** 只允许修改当前详情返回的同版本记忆。 */
const entry = computed(() => detail.data.value?.items[0]?.entry)
/** 处理当前记忆，保存失败保留原表单。
 * @param change 记忆操作。
 * @returns 提交成功通知父页。
 */
async function changeEntry(change: Change) {
  if (
    !entry.value ||
    change.entry?.version !== entry.value.version ||
    change.entry.id !== entry.value.id
  )
    return
  if (await detail.save({ ...change, entry: entry.value })) {
    emit('changed')
    selected.value = ''
  }
}
/** 提交复盘审核并刷新所属范围。
 * @param change 版本化复盘动作。
 * @returns 提交结束，错误由详情展示。
 */
async function reviewItem(change: LearningCommand) {
  if (await detail.save(change)) emit('changed')
}
watch(selected, () => {
  editing.value = false
  forgetting.value = false
})
watch(() => props.revision, refresh)
watch(data, (v) => {
  if (v && !v.items.some((i) => i.id === selected.value)) selected.value = ''
})
</script>
<template>
  <section
    v-if="scope || data?.items.length || error"
    :class="scope ? 'settings-card memory-box' : 'mx-3 rounded-lg bg-muted px-3 py-1'"
    aria-label="项目待核对"
  >
    <div v-if="scope" class="flex flex-wrap items-center justify-between gap-2">
      <h3>项目待核对</h3>
      <label v-if="data" class="flex items-center gap-2"
        >在项目对话中提醒我<Switch
          aria-label="在项目对话中提醒我"
          :disabled="busy"
          :model-value="data.enabled"
          @update:model-value="
            save({ action: Action.Configure, version: data.version, enabled: $event })
          "
      /></label>
      <Button size="sm" variant="ghost" @click="refresh">刷新待办</Button>
    </div>
    <p v-if="error" role="alert" class="text-sm text-danger">
      {{ error }} <Button size="sm" variant="ghost" @click="refresh">重试</Button>
    </p>
    <p v-else-if="scope && !data?.items.length" class="text-xs text-muted-foreground">
      暂无待核对项。手动整理或自动整理完成后更新。
    </p>
    <div
      v-for="item in data?.items"
      :key="item.id"
      class="flex min-w-0 flex-wrap items-center gap-1 text-sm"
    >
      <span class="mr-auto truncate">{{ item.title }}{{ item.hidden ? ' · 已隐藏' : '' }}</span>
      <Button
        v-if="session && item === data?.items[0]"
        size="sm"
        variant="ghost"
        @click="all = !all"
        >{{ all ? '收起' : '查看全部' }}</Button
      ><Button size="sm" variant="outline" @click="selected = item.id">查看依据</Button>
      <Button
        v-if="item.hidden"
        size="sm"
        variant="ghost"
        :disabled="busy"
        @click="
          save({
            action: Action.Reset,
            id: item.id,
            evidence: item.evidence,
            version: item.version
          })
        "
        >撤销隐藏</Button
      >
      <template v-else
        ><Button
          v-for="act in [Action.Snooze, Action.Dismiss]"
          :key="act"
          size="sm"
          variant="ghost"
          :disabled="busy"
          @click="
            save({ action: act, id: item.id, evidence: item.evidence, version: item.version })
          "
          >{{ act === Action.Snooze ? '明天再看' : '忽略本次' }}</Button
        ></template
      >
    </div>
    <Button v-if="data?.next" variant="ghost" size="sm" @click="load(data.next)">下一页待办</Button>
    <Dialog :open="!!selected" @update:open="!$event && (selected = '')">
      <DialogContent class="memory-grid max-h-[85dvh] overflow-y-auto text-sm wrap-anywhere"
        ><DialogHeader
          ><DialogTitle>核对项目经验</DialogTitle
          ><DialogDescription>{{
            detail.data.value?.items[0]?.title || '正在核验当前证据'
          }}</DialogDescription></DialogHeader
        >
        <p v-if="detail.error.value" class="text-danger">
          {{ detail.error.value }} <Button size="sm" @click="detail.refresh">刷新</Button>
        </p>
        <template v-if="detail.data.value"
          ><p v-if="detail.data.value.items[0]?.kind === Kind.Dispute">
            核对原始证据，排除反例后仍需手动恢复。纠正后转为手动维护。
          </p>
          <div v-if="entry" class="grid gap-2 rounded-lg bg-muted p-3">
            <p>{{ entry.title }} v{{ entry.version }} · {{ entry.statement }}</p>
            <MemoryEditor
              v-if="editing"
              :key="entry.id + entry.version"
              :entry="entry"
              :scope="entry.scope"
              :busy="detail.busy.value"
              @cancel="editing = false"
              @save="changeEntry"
            />
            <div v-else-if="forgetting">
              <p>永久删除这条记忆的全部版本、关联和评价，原对话仍保留。</p>
              <Button size="sm" variant="ghost" @click="forgetting = false">取消</Button
              ><Button
                size="sm"
                :disabled="detail.busy.value"
                @click="changeEntry({ entry, action: MemoryAction.Forget })"
                >确认遗忘</Button
              >
            </div>
            <div v-else class="flex gap-2">
              <Button size="sm" variant="outline" @click="editing = true">纠正</Button
              ><Button size="sm" variant="ghost" @click="forgetting = true">遗忘</Button>
            </div>
          </div>
          <LearningReview
            v-for="review in detail.data.value.items[0]?.reviews"
            :key="review.id + review.version"
            :entry="review"
            :scope="detail.data.value.scope"
            :busy="detail.busy.value"
            @submit="reviewItem"
        /></template> </DialogContent
    ></Dialog>
  </section>
</template>
