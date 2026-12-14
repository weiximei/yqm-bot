<script setup lang="ts">
/** 已清理工作区的历史批注入口，沿用原片段、复制和解决操作。
 * @example
 * <WorktreeCommentHistory :source-id="message.worktreeId" @receipt="openReviewReceipt" />
 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@/components/ui/select'
import {
  readCommentTargets,
  ReviewCommentAction,
  type ReviewReceipt
} from '@/services/worktree-comments'
import { clipboardRecipient, ReviewFilter, useWorktreeComments } from './useWorktreeComments'
import WorktreeCommentList from './WorktreeCommentList.vue'
import WorktreeGlyph from './WorktreeGlyph.vue'

/** 历史只使用原登记身份，无需本地路径。 */
const props = defineProps<{ /** 已清理的源工作区 UUID。 */ sourceId: string }>()
/** 上游工作台接收已受理轮次的定位。 */
const emit = defineEmits<{ /** 当前持久回执。 */ receipt: [value: ReviewReceipt] }>()
/** 弹窗打开后读取历史。 */ const open = ref(false)
/** 已记录的历史比较目标。 */ const targets = ref<string[]>([])
/** 当前展示的比较目标。 */ const targetId = ref('')
/** 历史读取失败文案。 */ const error = ref('')
/** 是否仍在读取比较目标。 */ const fetching = ref(false)
/** 历史配对读取和写入的范围。 */
const pair = computed(() =>
  open.value && targetId.value ? { sourceId: props.sourceId, targetId: targetId.value } : undefined
)
/** 清理后的批注全部按旧版本展示。 */
const { grouped, omitted, busy, failure, notice, loading, change, copy } = useWorktreeComments({
  pair,
  version: computed(() => undefined),
  lines: computed(() => []),
  recipient: computed(() => clipboardRecipient)
})
watch([open, () => props.sourceId], async ([visible, sourceId], _, onCleanup) => {
  const operation = new AbortController()
  onCleanup(() => operation.abort())
  targetId.value = ''
  targets.value = []
  error.value = ''
  fetching.value = visible
  if (!visible) return
  try {
    const result = await readCommentTargets(sourceId, operation.signal)
    if (operation.signal.aborted) return
    targets.value = result
    targetId.value = result[0] ?? ''
  } catch (failure) {
    if (!operation.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法读取历史批注'
  } finally {
    if (!operation.signal.aborted) fetching.value = false
  }
})

/** 单独导航实际回执，关闭历史浮层。
 * @param value 持久原轮次回执。
 */
function visit(value: ReviewReceipt): void {
  open.value = false
  emit('receipt', value)
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogTrigger as-child>
      <Button size="xs" variant="outline" class="mt-2"
        ><WorktreeGlyph name="message" />查看历史批注</Button
      >
    </DialogTrigger>
    <DialogContent class="max-h-[85dvh] overflow-y-auto bg-sidebar">
      <DialogTitle>历史批注</DialogTitle>
      <DialogDescription>工作区已清理或不可用，仍可查看原始代码片段和复核批注。</DialogDescription>
      <Select v-if="targets.length > 1" v-model="targetId" :disabled="busy">
        <SelectTrigger aria-label="历史比较目标"><SelectValue /></SelectTrigger>
        <SelectContent>
          <SelectItem v-for="(target, index) in targets" :key="target" :value="target">
            比较 {{ index + 1 }} · {{ target.slice(0, 7) }}
          </SelectItem>
        </SelectContent>
      </Select>
      <p v-if="fetching || loading" class="text-xs text-muted-foreground" role="status">
        正在读取历史批注…
      </p>
      <p v-else-if="error || failure" class="text-xs text-danger" role="alert">
        {{ error || failure }}
      </p>
      <p v-if="notice" class="text-xs text-success" role="status">{{ notice }}</p>
      <WorktreeCommentList
        v-if="!fetching && !loading && !error"
        archive
        commits=""
        :filter="ReviewFilter.Old"
        :grouped="grouped"
        :omitted="omitted"
        :busy="busy"
        @receipt="visit"
        @copy="
          copy(
            $event.anchor.path +
              ' · ' +
              $event.anchor.line +
              '\n' +
              $event.snippet +
              '\n' +
              $event.text
          )
        "
        @resolve="
          change($event.resolved ? ReviewCommentAction.Reopen : ReviewCommentAction.Resolve, $event)
        "
      />
    </DialogContent>
  </Dialog>
</template>
