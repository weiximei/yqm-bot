<script setup lang="ts">
/** Bot 和 Agent 对话中的独立任务卡。审查、合并和目录交接使用相同的登记身份。
 * @example
 * <TaskWorktreeCard :source="workspace" :workspaces="workspaces" />
 */
import { computed, onScopeDispose, ref, watch } from 'vue'
import { Terminal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import type { Workspace } from '@/services/workbench-settings'
import { revealTaskWorkspace } from '@/services/task-worktrees'
import {
  readWorktreeReview,
  WorktreeReviewState,
  type WorktreeReview
} from '@/services/worktree-review'
import WorktreeReviewDialog from './WorktreeReviewDialog.vue'
import WorktreeGlyph from './WorktreeGlyph.vue'
import type { ReviewReceipt, ReviewRecipient } from '@/services/worktree-comments'

/** 当前任务的显示与候选目标。 */
const props = defineProps<{
  /** 已创建的任务工作区。 */ source: Workspace
  /** 已登记项目和检出目录。 */ workspaces: readonly Workspace[]
  /** 任务模型仍在执行。 */ running?: boolean
  /** Agent 入口显示验证终端动作。 */ agent?: boolean
  /** 当前任务卡绑定的原会话来源。 */ recipient?: ReviewRecipient
}>()
/** Agent 按本任务原目录启动验证终端。 */
const emit = defineEmits<{
  /** 打开同任务的验证终端。 */ terminal: []
  /** 查看批注实际送回的新轮次。 */ receipt: [value: ReviewReceipt]
}>()
/** 最近一次从 Git 读回的审查状态。 */ const view = ref<WorktreeReview>()
/** 当前卡片摘要查询，人工检查后及时作废。 */ let summaryRead: AbortController | undefined
/** 本机目录打开失败说明。 */ const error = ref('')
/** 避免连续打开同一目录。 */ const opening = ref(false)
/** 随卡片离开取消浏览器等待。 */ const lifetime = new AbortController()
onScopeDispose(() => lifetime.abort())
/** 用户可直接理解的当前任务状态。 */
const status = computed(() => {
  if (props.running) return '执行中'
  switch (view.value?.state) {
    case WorktreeReviewState.Merged:
      return view.value.source.commit === props.source.worktree?.base ? '暂无改动' : '已合并'
    case WorktreeReviewState.InUse:
      return '工作区使用中'
    case WorktreeReviewState.Conflict:
      return '有冲突'
    default:
      return '待审查'
  }
})

watch(
  () => [props.source.id, props.source.worktree?.projectId, props.running] as const,
  async ([source, target, running], _old, onCleanup) => {
    view.value = undefined
    if (!target || running) return
    const controller = new AbortController()
    summaryRead = controller
    onCleanup(() => controller.abort())
    try {
      const summary = await readWorktreeReview(source, target, controller.signal, true)
      if (!controller.signal.aborted) view.value = summary
    } catch {
      // 使用者仍可打开抽屉重新核验，状态以完整审查为准。
    }
  },
  { immediate: true }
)

/** 接受用户实际检查的结果，避免后台摘要覆盖。
 * @param result 审查抽屉确认的结果。
 */
function recordReview(result: WorktreeReview): void {
  summaryRead?.abort()
  view.value = result
}

/** 请求系统打开当前登记任务的目录。
 * @returns 交接完成，失败时显示可读说明。
 */
async function openFolder(): Promise<void> {
  if (opening.value) return
  opening.value = true
  error.value = ''
  try {
    await revealTaskWorkspace(props.source.id, lifetime.signal)
  } catch (failure) {
    if (!lifetime.signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法打开工作区'
  } finally {
    if (!lifetime.signal.aborted) opening.value = false
  }
}
</script>

<template>
  <section class="grid gap-2 rounded-[8px] border bg-surface p-[10px]" aria-label="独立工作区">
    <div class="flex items-center gap-2">
      <WorktreeGlyph name="layers" class="text-muted-foreground" />
      <strong class="flex-1 text-[13px]">独立工作区</strong>
      <span
        class="rounded-[5px] px-2 py-0.5 text-[11px]"
        :class="
          view?.state === WorktreeReviewState.Merged
            ? 'bg-success-bg text-success'
            : 'bg-warning-bg text-warning'
        "
        >{{ status }}</span
      >
    </div>
    <p class="break-all font-mono text-[11px] text-muted-foreground">
      {{ source.worktree?.branch
      }}<template v-if="view"> · {{ view.source.commit.slice(0, 7) }}</template>
    </p>
    <div class="flex flex-wrap items-center gap-2">
      <WorktreeReviewDialog
        :source="source"
        :workspaces="workspaces"
        :recipient="recipient"
        @reviewed="recordReview"
        @receipt="emit('receipt', $event)"
      >
        <template #trigger
          ><Button type="button" size="sm" variant="outline" class="h-7"
            ><WorktreeGlyph name="code" />查看改动</Button
          ></template
        >
      </WorktreeReviewDialog>
      <Button
        v-if="agent"
        type="button"
        size="sm"
        variant="ghost"
        class="h-7 text-muted-foreground"
        @click="emit('terminal')"
        ><Terminal />打开验证终端</Button
      >
      <Button
        v-else
        type="button"
        size="sm"
        variant="ghost"
        class="h-7 text-muted-foreground"
        :disabled="opening"
        @click="openFolder"
        ><WorktreeGlyph name="folder" />打开工作区</Button
      >
    </div>
    <p v-if="error" role="alert" class="text-xs text-danger">{{ error }}</p>
  </section>
</template>
