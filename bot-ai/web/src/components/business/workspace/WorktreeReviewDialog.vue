<script setup lang="ts">
/** 公共 worktree 审查入口。按登记身份检查源项目，在用户确认后才调用合并。
 * 宽屏审查抽屉停靠在导航下方，窄屏审查和最终合并确认使用模态对话框。
 * 源项目切换与卸载取消浏览器请求。确认后的 Git 结果可重新打开查询。
 * @example
 * <WorktreeReviewDialog :source="selectedWorkspace" :workspaces="workspaces" />
 */
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { Copy, Terminal } from '@lucide/vue'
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
import { readGit } from '@/services/git'
import type { Workspace } from '@/services/workbench-settings'
import { revealTaskWorkspace } from '@/services/task-worktrees'
import WorktreeDiffPanel from './WorktreeDiffPanel.vue'
import WorktreeGlyph from './WorktreeGlyph.vue'
import WorktreeLineNotes from './WorktreeLineNotes.vue'
import WorktreeCommentList from './WorktreeCommentList.vue'
import WorktreeCommentPreview from './WorktreeCommentPreview.vue'
import {
  clipboardRecipient,
  ReviewFilter,
  ReviewView,
  useWorktreeComments
} from './useWorktreeComments'
import {
  ReviewCommentAction,
  ReviewRecipientKind,
  reviewLineKey,
  type ReviewComment,
  type ReviewReceipt,
  type ReviewRecipient,
  type ReviewVersion
} from '@/services/worktree-comments'
import {
  confirmWorktreeMerge,
  readWorktreeReview,
  readWorktreeTargets,
  WorktreeReviewState,
  type WorktreeReview,
  type WorktreeTarget
} from '@/services/worktree-review'

/** 源与候选目标均使用真实登记信息。 */
const props = defineProps<{
  /** 当前 Agent 任务使用的已登记目录。 */ source: Workspace
  /** 工作区列表，同仓库归属由 Go 校验。 */ workspaces: readonly Workspace[]
  /** 实际打开入口，缺省支持复制。 */ recipient?: ReviewRecipient
  /** 用户显式点开原终端时，由 Agent 工作台恢复或聚焦。 */ openTerminal?: (
    recipient: ReviewRecipient
  ) => Promise<void>
}>()
/** 调用卡片可显示最新 Git 状态。 */
const emit = defineEmits<{
  /** 用户完成一次 Git 检查或合并。 */ reviewed: [value: WorktreeReview]
  /** 用户点击查看已受理轮次。 */ receipt: [value: ReviewReceipt]
}>()

/** 当前源允许显示审查入口。 */ const available = ref(false)
/** 当前窗口是否打开。 */ const open = ref(false)
/** 760 CSS px 及以下使用全屏审查。 */ const fullScreenReview = useMediaQuery('(max-width: 760px)')
/** 用户选择的目标身份。 */ const targetId = ref('')
/** 已读回的审查或合并快照。 */ const review = ref<WorktreeReview>()
/** 是否正在显示最终确认。 */ const confirming = ref(false)
/** 当前读写请求互斥控制。 */ const busy = ref(false)
/** HTTP 错误的公开说明。 */ const error = ref('')
/** 当前源的生命周期，切换源时取消旧请求。 */ let controller: AbortController

/** 用户点击入口时固定的真实执行来源。 */ const activeRecipient = ref(clipboardRecipient)
/** 按当前打开的配对限定列表读取和写入。 */
const pair = computed(() =>
  open.value && targetId.value ? { sourceId: props.source.id, targetId: targetId.value } : undefined
)
/** 当前 diff 有明确 merge base 才允许新批注。 */
const version = computed<ReviewVersion | undefined>(() => {
  const item = review.value
  if (!item?.baseCommit) return undefined
  return {
    key: item.key,
    sourceCommit: item.source.commit,
    targetCommit: item.target.commit,
    baseCommit: item.baseCommit
  }
})
/** 当前权威 Git 行；摘要和不可用范围内为空。 */
const lines = computed(() => review.value?.lines ?? [])
/** 当前差异组件用于定位代码行和焦点。 */ const diffPanel = useTemplateRef('diffPanel')
/** 独立于 Git 合并状态的批注显示和交接。 */
const {
  view,
  filter,
  omitted,
  carried,
  editor,
  batch,
  receipt,
  failure,
  notice,
  busy: noteBusy,
  loading: notesLoading,
  grouped,
  counts,
  byLine,
  unresolved,
  selected,
  previewItems,
  refresh: refreshNotes,
  change,
  start,
  prepare,
  send,
  copy
} = useWorktreeComments({ pair, version, lines, recipient: activeRecipient })
/** 终端跳转期间避免重复执行原生恢复。 */ const openingTerminal = ref(false)
/** 是否有操作需要留在抽屉等待结果。 */ const locked = computed(
  () => busy.value || noteBusy.value || openingTerminal.value
)
/** 抽屉焦点变化时的标题。 */
const title = computed(() => {
  if (view.value === ReviewView.Diff) return '变更审查'
  if (view.value === ReviewView.List) return `查看批注（${unresolved.value}）`
  switch (batch.value?.recipient.kind) {
    case ReviewRecipientKind.Agent:
      return '预览交接 · Agent 聊天'
    case ReviewRecipientKind.Bot:
      return batch.value.groupName ? '预览交接 · Bot 群聊' : '预览交接 · Bot 会话'
    case ReviewRecipientKind.Terminal:
      return '带到原终端'
    default:
      return '预览交接'
  }
})

/** 打开批注列表，优先待交接，无当前批注时直接展示历史。
 * @returns 已请求刷新持久化意见。
 */
async function showNotes(): Promise<void> {
  view.value = ReviewView.List
  await refreshNotes()
  filter.value = grouped.value[ReviewFilter.Pending].length
    ? ReviewFilter.Pending
    : grouped.value[ReviewFilter.Handed].length
      ? ReviewFilter.Handed
      : grouped.value[ReviewFilter.Old].length
        ? ReviewFilter.Old
        : ReviewFilter.Pending
}

/** 设置某条待交接意见是否选中。
 * @param id 用户明确勾选的批注。
 * @param checked 是否加入预览。
 */
function selectNote(id: string, checked: boolean): void {
  if (checked) omitted.value.delete(id)
  else omitted.value.add(id)
}

/** 确认批注当前仍有原行并恢复键盘焦点。
 * @param item 已保存的批注。
 * @returns 跳到能核验的差异行，找不到时保留历史。
 */
async function locateNote(item: ReviewComment): Promise<void> {
  view.value = ReviewView.Diff
  await nextTick()
  if (!(await diffPanel.value?.locate(item.anchor))) {
    view.value = ReviewView.List
    filter.value = ReviewFilter.Old
    failure.value = '当前差异里找不到该行，可查看原始批注片段。'
  }
}

/** 收起编辑器后将焦点还给用户打开的行。
 * @param save 是否保存正文。
 * @returns 保存成功或取消后完成焦点切换。
 */
async function finishEditor(save: boolean): Promise<void> {
  const anchor = editor.value?.line
  if (!anchor) return
  if (save) await change(ReviewCommentAction.Save)
  else {
    editor.value = undefined
    failure.value = ''
  }
  if (!editor.value) await diffPanel.value?.locate(anchor)
}

/** 旧意见带回当前版本，由用户定位后显式保存。
 * @param item 保持原位置的历史批注。
 */
function reanchor(item: ReviewComment): void {
  if (editor.value) {
    failure.value = '请先保存或取消正在编辑的批注。'
    return
  }
  carried.value = item.text
  view.value = ReviewView.Diff
}

/** 打开已接受批注的精确对话轮次。
 * @param result 服务端返回的实际轮次。
 */
function visitReceipt(result: ReviewReceipt): void {
  toggle(false)
  emit('receipt', result)
}

/** 打开或恢复原 PTY；身份由服务和工作台共同核验。
 * @returns 成功时关闭预览，失败继续显示原文。
 */
async function visitTerminal(): Promise<void> {
  const current = batch.value?.recipient
  if (!current || !props.openTerminal || locked.value) return
  openingTerminal.value = true
  try {
    await props.openTerminal(current)
    openingTerminal.value = false
    toggle(false)
  } catch (error) {
    failure.value = error instanceof Error ? error.message : '无法打开原终端'
  } finally {
    openingTerminal.value = false
  }
}

/** Go 已核验的同仓库目标分支。 */ const targets = ref<WorktreeTarget[]>([])
/** 用户当前选择的目标，即使尚未检查也显示实际分支和路径。 */
const target = computed(
  () => review.value?.target ?? targets.value.find((item) => item.id === targetId.value)
)
/** 当前结果的界面状态与可采取的下一步。 */
const labels: Record<WorktreeReviewState, string> = {
  [WorktreeReviewState.Pending]: '待审查',
  [WorktreeReviewState.SourceDirty]: '源工作区有未提交改动或在途 Git 操作，请处理后重新检查',
  [WorktreeReviewState.TargetDirty]: '目标目录有未提交改动或在途 Git 操作，请处理后重新检查',
  [WorktreeReviewState.InUse]: '源或目标仍有运行中的任务或终端，请结束使用后重新检查',
  [WorktreeReviewState.Merged]: '已合并 · 目标已包含源提交',
  [WorktreeReviewState.Conflict]: '有合并冲突'
}

/** 重置弹窗状态，确认提交期间禁止误关闭。
 * @param value 用户请求的弹窗开关。
 */
function toggle(value: boolean): void {
  if (!value && locked.value) return
  if (value) activeRecipient.value = { ...(props.recipient ?? clipboardRecipient) }
  open.value = value
  confirming.value = false
  error.value = ''
  review.value = undefined
}

/** 重读本地目标分支，受管任务默认审查其原项目检出。
 * @returns 本轮目标读取与默认审查结束。
 */
async function refreshTargets(): Promise<void> {
  const signal = controller.signal
  targets.value = []
  busy.value = true
  error.value = ''
  try {
    const items = await readWorktreeTargets(props.source.id, signal)
    if (signal.aborted) return
    targets.value = items
    const preferred = props.source.worktree?.projectId || targetId.value
    targetId.value = items.find((item) => item.id === preferred)?.id ?? ''
    if (!items.length) error.value = '当前仓库没有其他已登记并检出的本地目标分支。'
  } catch (failure) {
    if (!signal.aborted)
      error.value = failure instanceof Error ? failure.message : '无法读取目标分支'
  } finally {
    if (!signal.aborted) busy.value = false
  }
  if (!signal.aborted && targetId.value) await execute()
}

watch(open, (value) => {
  if (value) return refreshTargets()
})

/** 切换已登记目标，使此前审查结果失效。
 * @param value 选择控件返回的登记 ID。
 */
function chooseTarget(value: unknown): void {
  if (typeof value !== 'string' || value === targetId.value || locked.value) return
  if (editor.value?.text.trim()) {
    failure.value = '请先保存或取消正在编辑的批注，再切换目标分支。'
    return
  }
  targetId.value = value
  review.value = undefined
  error.value = ''
}

/** 读回审查或提交确认，失败时重新检查后才可发起合并。
 * @param merge 只有最终确认按钮传入 true。
 * @returns 当前请求结算。
 */
async function execute(merge = false): Promise<void> {
  const signal = controller.signal
  const snapshot = review.value
  if (!targetId.value || busy.value || signal.aborted) return
  if (merge && (!snapshot || snapshot.state !== WorktreeReviewState.Pending || !confirming.value))
    return
  busy.value = true
  error.value = ''
  try {
    const next =
      merge && snapshot
        ? await confirmWorktreeMerge(props.source.id, targetId.value, snapshot, signal)
        : await readWorktreeReview(props.source.id, targetId.value, signal)
    if (!signal.aborted) {
      review.value = next
      emit('reviewed', next)
    }
  } catch (failure) {
    if (signal.aborted) return
    review.value = undefined
    error.value = failure instanceof Error ? failure.message : '无法确认本次 Git 操作'
  } finally {
    if (!signal.aborted) {
      confirming.value = false
      busy.value = false
    }
  }
}

/** 打开已登记的源或目标路径。
 * @param id 原始登记身份。
 * @returns 本机目录交接结束。
 */
async function reveal(id: string): Promise<void> {
  const signal = controller.signal
  try {
    await revealTaskWorkspace(id, signal)
  } catch (failure) {
    if (!signal.aborted) error.value = failure instanceof Error ? failure.message : '无法打开目录'
  }
}

watch(
  () => [props.source.id, props.source.root],
  async (_current, _previous, onCleanup) => {
    const operation = new AbortController()
    controller = operation
    onCleanup(() => operation.abort())
    available.value = false
    busy.value = false
    openingTerminal.value = false
    open.value = false
    targetId.value = ''
    toggle(false)
    if (props.source.worktree) {
      available.value = true
      return
    }
    try {
      const git = await readGit(operation.signal, props.source.id)
      if (!operation.signal.aborted) available.value = git.linkedWorktree
    } catch {
      // 手动登记的目录需要先通过 Git 检测才展示审查入口。
    }
  },
  { immediate: true }
)
</script>

<template>
  <Dialog
    v-if="available"
    :open="open"
    :modal="confirming || fullScreenReview"
    @update:open="toggle"
  >
    <DialogTrigger as-child>
      <slot name="trigger">
        <Button
          size="sm"
          variant="ghost"
          class="shrink-0"
          aria-label="审查与合并"
          title="审查与合并"
        >
          <WorktreeGlyph name="code" /><span class="hidden lg:inline">审查与合并</span>
        </Button>
      </slot>
    </DialogTrigger>
    <DialogContent
      :class="
        confirming
          ? 'max-h-[85dvh] gap-3 overflow-y-auto rounded-[10px] bg-surface p-4 sm:max-w-[454px]'
          : 'worktree-review-drawer grid grid-rows-[50px_minmax(0,1fr)_auto] gap-0 bg-sidebar p-0'
      "
      :overlay-class="confirming ? undefined : 'bg-transparent'"
      :show-close-button="false"
      @escape-key-down="locked && $event.preventDefault()"
      @interact-outside="locked && $event.preventDefault()"
    >
      <template v-if="confirming && review">
        <div class="flex items-center gap-2">
          <WorktreeGlyph name="layers" class="text-muted-foreground" />
          <DialogTitle class="text-base">确认本地合并</DialogTitle>
          <Button
            size="icon-sm"
            class="ml-auto"
            variant="ghost"
            aria-label="返回审查"
            :disabled="busy"
            @click="confirming = false"
            ><WorktreeGlyph name="close"
          /></Button>
        </div>
        <DialogDescription class="text-xs"
          >将这个任务已审查的提交合入本地目标分支。</DialogDescription
        >
        <dl
          class="grid grid-cols-[auto_1fr_auto] gap-x-2 gap-y-2 rounded-md border bg-background p-2.5 text-[11px]"
        >
          <dt class="text-muted-foreground">任务分支</dt>
          <dd class="break-all font-mono">{{ review.source.branch }}</dd>
          <dd class="rounded bg-muted px-1.5 font-mono">{{ review.source.commit.slice(0, 7) }}</dd>
          <dt class="text-muted-foreground">目标分支</dt>
          <dd class="break-all font-mono">{{ review.target.branch }}</dd>
          <dd class="rounded bg-muted px-1.5 font-mono">{{ review.target.commit.slice(0, 7) }}</dd>
          <dt class="text-muted-foreground">目标目录</dt>
          <dd class="col-span-2 break-all font-mono">{{ review.target.directory }}</dd>
        </dl>
        <div class="flex justify-end gap-2">
          <Button variant="outline" size="sm" :disabled="busy" @click="confirming = false"
            >返回审查</Button
          >
          <Button size="sm" :disabled="busy" @click="execute(true)"
            ><WorktreeGlyph name="check" />{{ busy ? '正在合并…' : '确认合并' }}</Button
          >
        </div>
      </template>
      <template v-else>
        <header class="flex min-w-0 items-center gap-2 border-b px-4">
          <WorktreeGlyph
            :name="view === ReviewView.Diff ? 'code' : 'message'"
            class="text-muted-foreground"
          />
          <DialogTitle class="truncate text-base">{{ title }}</DialogTitle>
          <span
            v-if="review && view === ReviewView.Diff"
            class="max-w-52 truncate rounded-[5px] px-[7px] py-0.5 text-[11px]"
            :class="
              review.state === WorktreeReviewState.Merged
                ? 'bg-success-bg text-success'
                : review.state === WorktreeReviewState.Conflict
                  ? 'bg-danger-bg text-danger'
                  : 'bg-warning-bg text-warning'
            "
            >{{
              review.state === WorktreeReviewState.Pending
                ? '待审查'
                : review.state === WorktreeReviewState.Merged
                  ? '已合并'
                  : review.state === WorktreeReviewState.Conflict
                    ? '合并冲突'
                    : '需处理'
            }}</span
          >
          <DialogDescription class="sr-only"
            >查看任务工作区的变更并确认本地合并。</DialogDescription
          >
          <Button
            class="ml-auto"
            variant="ghost"
            size="icon-sm"
            aria-label="关闭变更审查"
            :disabled="locked"
            @click="toggle(false)"
            ><WorktreeGlyph name="close"
          /></Button>
        </header>
        <div class="scrollbar-visible min-h-0 space-y-3.5 overflow-auto px-4 py-4">
          <div v-show="view === ReviewView.Diff" class="space-y-3.5">
            <div>
              <div class="flex items-center gap-2">
                <WorktreeGlyph name="layers" class="text-muted-foreground" />
                <p class="min-w-0 flex-1 truncate text-[13px] font-semibold">{{ source.name }}</p>
                <Button
                  size="sm"
                  variant="ghost"
                  class="h-7 text-muted-foreground"
                  @click="reveal(source.id)"
                  ><WorktreeGlyph name="folder" />打开工作区</Button
                >
              </div>
              <p class="break-all font-mono text-[11px] text-muted-foreground">{{ source.root }}</p>
            </div>
            <div class="grid gap-2 sm:grid-cols-2">
              <div
                class="grid content-start gap-1 rounded-[7px] border bg-surface px-2.5 py-2 text-[11px]"
              >
                <p class="flex items-center gap-1.5 text-muted-foreground">
                  <WorktreeGlyph name="layers" class="!size-3.5" />任务分支
                </p>
                <p class="break-all font-mono">
                  {{ review?.source.branch || source.worktree?.branch || '—' }}
                </p>
                <p class="flex flex-wrap gap-1.5 font-mono text-muted-foreground">
                  <span v-if="review" class="rounded bg-muted px-1">{{
                    review.source.commit.slice(0, 7)
                  }}</span
                  ><span v-if="source.worktree">基准 {{ source.worktree.base.slice(0, 7) }}</span>
                </p>
              </div>
              <div
                class="grid content-start gap-1 rounded-[7px] border bg-surface px-2.5 py-2 text-[11px]"
              >
                <p class="flex items-center gap-1.5 text-muted-foreground">
                  <WorktreeGlyph name="folder" class="!size-3.5" /><label
                    for="worktree-merge-target"
                    >目标分支<span class="sr-only">工作空间</span></label
                  >
                </p>
                <Select :model-value="targetId" :disabled="busy" @update:model-value="chooseTarget">
                  <SelectTrigger
                    id="worktree-merge-target"
                    aria-label="目标工作空间"
                    class="h-7 w-full gap-1 border-0 bg-transparent px-0 font-mono text-[11px]"
                    ><span v-if="target" class="min-w-0 truncate">{{ target.branch }}</span
                    ><SelectValue v-else placeholder="选择目标工作空间" /><span
                      v-if="target"
                      class="ml-auto text-muted-foreground"
                      >{{ target.commit.slice(0, 7) }}</span
                    ></SelectTrigger
                  >
                  <SelectContent
                    ><SelectItem
                      v-for="item in targets"
                      :key="item.id"
                      :value="item.id"
                      :aria-label="
                        workspaces.find((entry) => entry.id === item.id)?.name || item.branch
                      "
                    >
                      <span class="mr-2 font-mono">{{ item.branch }}</span>
                      <span class="break-all font-mono text-[11px] text-muted-foreground">{{
                        item.directory
                      }}</span>
                    </SelectItem></SelectContent
                  >
                </Select>
                <p v-if="target" class="break-all font-mono text-muted-foreground">
                  {{ target.directory }}
                </p>
              </div>
            </div>
            <template v-if="review">
              <div
                v-if="
                  review.state !== WorktreeReviewState.Pending &&
                  review.state !== WorktreeReviewState.Merged
                "
                class="grid gap-2 rounded-lg border bg-surface p-3"
              >
                <p class="text-sm font-semibold" role="status">{{ labels[review.state] }}</p>
                <template v-if="review.state === WorktreeReviewState.Conflict">
                  <ul class="grid gap-1 text-xs text-muted-foreground">
                    <li v-for="file in review.conflicts" :key="file" class="break-all font-mono">
                      {{ file }}
                    </li>
                  </ul>
                  <p class="text-xs text-muted-foreground">
                    请在任务工作区处理冲突、验证并提交，再重新检查。
                  </p>
                  <Button
                    variant="outline"
                    size="sm"
                    class="h-7 justify-self-start"
                    @click="reveal(source.id)"
                    ><WorktreeGlyph name="folder" />打开任务工作区</Button
                  >
                </template>
                <Button
                  v-if="review.state === WorktreeReviewState.TargetDirty"
                  variant="outline"
                  size="sm"
                  class="h-7 justify-self-start"
                  @click="reveal(targetId)"
                  ><WorktreeGlyph name="folder" />打开目标目录</Button
                >
              </div>
              <p v-if="carried" class="rounded-md bg-warning-bg p-2 text-xs text-warning">
                请点击当前差异中对应行的添加批注按钮，确认新位置后保存。
              </p>
              <WorktreeDiffPanel
                v-if="review.diff"
                ref="diffPanel"
                :diff="review.diff"
                :anchors="lines"
                :counts="counts"
                @add="start"
              >
                <template #note="{ line }">
                  <WorktreeLineNotes
                    :line="line"
                    :items="byLine.get(reviewLineKey(line))"
                    :text="
                      editor && reviewLineKey(editor.line) === reviewLineKey(line)
                        ? editor.text
                        : undefined
                    "
                    :error="
                      editor && reviewLineKey(editor.line) === reviewLineKey(line)
                        ? failure
                        : undefined
                    "
                    :busy="noteBusy"
                    @input="editor && (editor.text = $event)"
                    @save="finishEditor(true)"
                    @cancel="finishEditor(false)"
                    @edit="start(line, $event)"
                    @remove="change(ReviewCommentAction.Remove, $event)"
                  />
                </template>
              </WorktreeDiffPanel>
              <p v-if="review.diffLimited" class="text-xs text-muted-foreground">
                差异预览已截断，请在任务目录检查完整差异。
              </p>
              <div
                v-if="review.state === WorktreeReviewState.Pending"
                class="flex h-8 items-center gap-2 rounded-md bg-success-bg px-2.5 text-[11px] text-success"
                role="status"
              >
                <WorktreeGlyph name="check" class="!size-3.5" /><span>预检通过</span>
              </div>
              <div
                v-if="review.state === WorktreeReviewState.Merged"
                class="rounded-md bg-success-bg p-2.5 text-xs text-success"
                role="status"
              >
                {{ labels[review.state] }}
              </div>
            </template>
            <p
              v-if="error"
              class="rounded-md border bg-danger-bg p-2.5 text-xs text-danger"
              role="alert"
            >
              {{ error }}
            </p>
            <p v-if="busy" class="text-xs text-muted-foreground" role="status">正在检查改动…</p>
          </div>
          <WorktreeCommentList
            v-if="view === ReviewView.List"
            :grouped="grouped"
            :filter="filter"
            :omitted="omitted"
            :busy="noteBusy"
            :commits="
              review
                ? review.target.commit.slice(0, 7) + ' → ' + review.source.commit.slice(0, 7)
                : ''
            "
            @back="view = ReviewView.Diff"
            @filter="filter = $event"
            @select="selectNote"
            @locate="locateNote"
            @reanchor="reanchor"
            @receipt="visitReceipt"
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
              change(
                $event.resolved ? ReviewCommentAction.Reopen : ReviewCommentAction.Resolve,
                $event
              )
            "
          />
          <WorktreeCommentPreview
            v-if="view === ReviewView.Preview && batch"
            :batch="batch"
            :items="previewItems"
            :receipt="receipt"
            @receipt="visitReceipt"
          />
          <p
            v-if="notesLoading && view === ReviewView.List"
            class="text-xs text-muted-foreground"
            role="status"
          >
            正在读取批注…
          </p>
          <p
            v-if="failure && (view !== ReviewView.Diff || !editor)"
            class="rounded-md bg-danger-bg p-2.5 text-xs text-danger"
            role="alert"
          >
            {{ failure }}
          </p>
          <p v-if="notice" class="text-xs text-success" role="status">{{ notice }}</p>
        </div>
        <footer
          v-if="view === ReviewView.Preview && batch"
          class="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-3"
        >
          <Button
            variant="ghost"
            size="sm"
            :disabled="locked"
            @click="
              view = ReviewView.List;
              failure = '';
              notice = ''
            "
            ><WorktreeGlyph name="back" />返回列表</Button
          >
          <div class="flex flex-wrap gap-2">
            <Button size="sm" variant="outline" :disabled="locked" @click="copy(batch.text)"
              ><Copy />复制批注</Button
            >
            <Button
              v-if="batch.recipient.kind === ReviewRecipientKind.Terminal && openTerminal"
              size="sm"
              :disabled="locked"
              @click="visitTerminal"
            >
              <Terminal />{{ batch.recipient.id ? '查看原终端' : '恢复原终端' }}
            </Button>
            <Button
              v-else-if="
                batch.recipient.kind !== ReviewRecipientKind.Clipboard &&
                batch.recipient.kind !== ReviewRecipientKind.Terminal &&
                !receipt
              "
              size="sm"
              :disabled="locked"
              @click="send"
            >
              <WorktreeGlyph name="send" />{{
                noteBusy
                  ? '正在发送…'
                  : batch.recipient.kind === ReviewRecipientKind.Agent
                    ? '发送给原 Agent'
                    : '发送给原 Bot'
              }}
            </Button>
          </div>
        </footer>
        <footer v-else class="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-3">
          <Button
            v-if="view === ReviewView.Diff"
            variant="outline"
            size="sm"
            class="h-7"
            :disabled="!targetId || locked"
            @click="showNotes"
            ><WorktreeGlyph name="message" />查看批注（{{ unresolved }}）</Button
          >
          <Button
            v-else
            size="sm"
            class="h-7"
            :disabled="locked || !selected.length"
            @click="prepare()"
            ><WorktreeGlyph name="arrow" />预览交接（{{ selected.length }}）</Button
          >
          <div class="flex flex-wrap gap-2">
            <Button
              v-if="view === ReviewView.List && failure && selected.length"
              variant="ghost"
              size="sm"
              class="h-7"
              :disabled="locked"
              @click="prepare(true)"
              ><Copy />仅复制所选批注</Button
            >
            <Button
              v-if="view === ReviewView.Diff"
              variant="outline"
              size="sm"
              class="h-7"
              :disabled="locked || (!targetId && targets.length > 0)"
              @click="targetId ? execute() : refreshTargets()"
              ><WorktreeGlyph name="refresh" />{{
                review || error ? '重新检查' : '检查改动'
              }}</Button
            >
            <Button
              v-if="review?.state === WorktreeReviewState.Merged"
              size="sm"
              class="h-7"
              @click="toggle(false)"
              >完成</Button
            >
            <Button
              v-else
              size="sm"
              class="h-7"
              :disabled="locked || review?.state !== WorktreeReviewState.Pending"
              @click="confirming = true"
              ><WorktreeGlyph name="arrow" />合并到目标分支</Button
            >
          </div>
        </footer>
      </template>
    </DialogContent>
  </Dialog>
</template>

<style>
:root {
  --worktree-review-width: 588px;
}
.worktree-review-drawer {
  inset: 52px 0 48px auto;
  z-index: 20;
  translate: 0 0 !important;
  animation: none;
  width: var(--worktree-review-width);
  max-width: none;
  border-radius: 0;
  grid-template-columns: minmax(0, 1fr);
}
@media (max-width: 760px) {
  .worktree-review-drawer {
    inset: 0;
    z-index: 50;
    width: 100%;
  }
}
</style>
