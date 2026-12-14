<script setup lang="ts">
/** 共用的 worktree 文件清单与可批注 diff。支持行内、并排以及逐文件键盘选择。
 * @example
 * <WorktreeDiffPanel :diff="review.diff" :anchors="review.lines" @add="startComment" />
 */
import { computed, nextTick, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import WorktreeGlyph from './WorktreeGlyph.vue'
import {
  ReviewSide,
  reviewLineKey,
  type ReviewAnchor,
  type ReviewLine
} from '@/services/worktree-comments'

/** Git 差异中有限的文件类型。 */
enum FileChange {
  /** 修改。 */ Modified = 'M',
  /** 新增。 */ Added = 'A',
  /** 删除。 */ Deleted = 'D',
  /** 重命名。 */ Renamed = 'R'
}
/** 当前 diff 查看模式。 */
enum DiffMode {
  /** 旧行和新行交错展示。 */ Inline = 'inline',
  /** 分别展示源和结果。 */ Split = 'split'
}
/** 汇总一个文件在 Git 差异中的信息。 */
interface DiffFile {
  /** 稳定文件路径。 */ path: string
  /** 状态。 */ change: FileChange
  /** 新增行数。 */ inserts: number
  /** 删除行数。 */ deletes: number
  /** hunk 标题和正文。 */ lines: DiffLine[]
}
/** 可定位到修改前或修改后的差异行。 */
interface DiffLine {
  /** 带 Git 标记的原文。 */ text: string
  /** Go 核验过的变更行坐标，上下文行为空。 */ anchor?: ReviewLine
  /** 原文件行号，新增或元数据时为空。 */ before?: number
  /** 新文件行号，删除或元数据时为空。 */ after?: number
}
/** 并排视图同一位置的前后文件行。 */
interface DiffPair {
  /** 修改前的行。 */ before?: DiffLine
  /** 修改后的行。 */ after?: DiffLine
}
/** 有界差异文本。 */
const props = defineProps<{
  /** 受 Go 限制的 git diff 输出。 */ diff: string
  /** 与同一份 patch 绑定的权威 Git 行。 */ anchors: readonly ReviewLine[]
  /** 每个已定位到当前版本的行所附的条数。 */ counts?: ReadonlyMap<string, number>
}>()
/** 请求在实际代码行打开编辑器。 */
const emit = defineEmits<{ add: [anchor: ReviewLine] }>()
/** 根节点限定定位范围，忽略其他同时挂载的抽屉。 */
const root = ref<HTMLElement>()
/** 当前文件的列表位置。 */ const selected = ref(0)
/** 默认行内查看。 */ const mode = ref(DiffMode.Inline)

/** 解析标准 Git patch，状态标题和原始正文同源。 */
const files = computed(() => {
  const result: DiffFile[] = []
  let file: DiffFile | undefined
  let hunk = false
  let before = 0
  let after = 0
  const known = new Map(props.anchors.map((anchor) => [anchor.patchIndex, anchor]))
  for (const [index, line] of props.diff.split('\n').entries()) {
    if (line.startsWith('diff --git ')) {
      const separator = line.lastIndexOf(' b/')
      file = {
        path: separator >= 0 ? line.slice(separator + 3) : line.slice(11),
        change: FileChange.Modified,
        inserts: 0,
        deletes: 0,
        lines: []
      }
      result.push(file)
      hunk = false
    } else if (file) {
      if (!hunk) {
        if (line.startsWith('new file mode ')) file.change = FileChange.Added
        if (line.startsWith('deleted file mode ')) file.change = FileChange.Deleted
        if (line.startsWith('rename to ')) {
          file.change = FileChange.Renamed
          file.path = line.slice(10)
        }
        if (line.startsWith('--- a/')) file.path = line.slice(6).replace(/\t$/, '')
        if (line.startsWith('+++ b/')) file.path = line.slice(6).replace(/\t$/, '')
        if (line.startsWith('Binary files ')) file.lines.push({ text: '二进制文件有改动' })
      }
      const anchor = known.get(index)
      if (anchor) file.path = anchor.displayPath
      const range = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(line)
      if (range) {
        hunk = true
        before = Number(range[1])
        after = Number(range[2])
        file.lines.push({ text: line })
      } else if (hunk) {
        if (line.startsWith('+')) {
          file.inserts++
          file.lines.push({ text: line, after: after++, anchor })
        } else if (line.startsWith('-')) {
          file.deletes++
          file.lines.push({ text: line, before: before++, anchor })
        } else if (line.startsWith(' ')) {
          file.lines.push({ text: line, before: before++, after: after++ })
        } else if (line.startsWith('\\')) {
          file.lines.push({ text: line })
        }
      }
    }
  }
  return result
})
/** 当前明确选择的文件。 */ const active = computed(() => files.value[selected.value])
/** 相邻新增和删除按位置配对，后续上下文行保持对齐。 */
const pairs = computed(() => {
  const rows: DiffPair[] = []
  let removed: DiffLine[] = []
  let added: DiffLine[] = []
  /** 写出一个改动块中对应的前后行。 */
  function flush(): void {
    for (let index = 0; index < Math.max(removed.length, added.length); index++)
      rows.push({ before: removed[index], after: added[index] })
    removed = []
    added = []
  }
  for (const line of active.value?.lines ?? []) {
    if (line.text.startsWith('-')) removed.push(line)
    else if (line.text.startsWith('+')) added.push(line)
    else {
      flush()
      rows.push({ before: line, after: line })
    }
  }
  flush()
  return rows
})
/** 新增与删除的总行数。 */ const totals = computed(() =>
  files.value.reduce(
    (value, file) => ({
      inserts: value.inserts + file.inserts,
      deletes: value.deletes + file.deletes
    }),
    { inserts: 0, deletes: 0 }
  )
)
watch(
  () => props.diff,
  () => {
    selected.value = 0
  }
)

/** 读取单行保存条数，用于悬停动作和文件汇总。
 * @param line Go 返回的已定位差异行。
 * @returns 未保存时为零。
 */
function numberOfNotes(line?: ReviewLine): number {
  return line ? (props.counts?.get(reviewLineKey(line)) ?? 0) : 0
}

/** 选中文件并定位到正确的修改前或修改后侧。
 * @param anchor 批注的原始路径、侧和行号。
 * @returns 当前 diff 实际存在并可定位时为 true。
 */
async function locate(anchor: ReviewAnchor): Promise<boolean> {
  const key = reviewLineKey(anchor)
  const index = files.value.findIndex((file) =>
    file.lines.some((line) => line.anchor && reviewLineKey(line.anchor) === key)
  )
  if (index < 0) return false
  selected.value = index
  await nextTick()
  const node = root.value?.querySelector<HTMLButtonElement>(
    `[data-review-line="${CSS.escape(key)}"]`
  )
  node?.focus({ preventScroll: true })
  node?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  return !!node
}

defineExpose({ locate })

/** 为代码行选择现有主题色，普通行使用代码区域背景。
 * @param line Git patch 原始行。
 * @returns 与行类型匹配的语义 CSS。
 */
function lineClass(line: string): string {
  if (line.startsWith('+')) return 'bg-success-bg text-success'
  if (line.startsWith('-')) return 'bg-danger-bg text-danger'
  if (line.startsWith('@@')) return 'bg-accent text-accent-foreground'
  return 'bg-background text-foreground'
}
</script>

<template>
  <section v-if="files.length" ref="root" class="grid min-w-0 gap-3">
    <div class="grid gap-1">
      <div class="flex items-center gap-2 text-[13px] font-semibold">
        改动文件
        <span class="rounded bg-muted px-1.5 text-[11px] text-muted-foreground">{{
          files.length
        }}</span>
        <span class="ml-auto text-[11px] font-normal text-success">+{{ totals.inserts }}</span>
        <span class="text-[11px] font-normal text-danger">−{{ totals.deletes }}</span>
      </div>
      <div class="scrollbar-visible max-h-48 space-y-1 overflow-y-auto" aria-label="改动文件">
        <Button
          v-for="(file, index) in files"
          :key="file.path"
          size="sm"
          variant="ghost"
          class="h-[29px] w-full justify-start gap-2 px-2 font-mono text-[11px] font-normal"
          :class="selected === index ? 'bg-accent' : ''"
          :aria-pressed="selected === index"
          @click="selected = index"
        >
          <WorktreeGlyph name="file" class="!size-3 text-muted-foreground" />
          <span class="min-w-0 flex-1 truncate text-left">{{ file.path }}</span>
          <span
            v-if="file.lines.some((line) => numberOfNotes(line.anchor))"
            class="flex items-center gap-1 text-primary"
          >
            <WorktreeGlyph name="message" class="!size-3" />
            {{ file.lines.reduce((count, line) => count + numberOfNotes(line.anchor), 0) }}
          </span>
          <span v-if="file.inserts" class="text-success">+{{ file.inserts }}</span>
          <span v-if="file.deletes" class="text-danger">−{{ file.deletes }}</span>
          <span class="text-warning">{{ file.change }}</span>
          <WorktreeGlyph name="next" class="!size-3 text-muted-foreground" />
        </Button>
      </div>
    </div>
    <div v-if="active" class="min-w-0 overflow-hidden rounded-[8px] border bg-surface text-xs">
      <div class="flex h-[34px] items-center gap-2 border-b px-2.5">
        <WorktreeGlyph name="code" class="!size-3.5 text-muted-foreground" />
        <span class="min-w-0 flex-1 truncate font-mono">{{ active.path.split('/').at(-1) }}</span>
        <Button
          size="xs"
          variant="ghost"
          class="h-5 px-1.5 text-[11px]"
          :class="mode === DiffMode.Inline ? 'bg-accent' : 'text-muted-foreground'"
          :aria-pressed="mode === DiffMode.Inline"
          @click="mode = DiffMode.Inline"
          >行内</Button
        >
        <Button
          size="xs"
          variant="ghost"
          class="h-5 px-1.5 text-[11px]"
          :class="mode === DiffMode.Split ? 'bg-accent' : 'text-muted-foreground'"
          :aria-pressed="mode === DiffMode.Split"
          @click="mode = DiffMode.Split"
          >并排</Button
        >
      </div>
      <div
        v-if="mode === DiffMode.Inline"
        class="scrollbar-visible max-h-96 overflow-auto font-mono"
        aria-label="已提交的 Git 差异"
        tabindex="0"
      >
        <div v-for="(line, index) in active.lines" :key="index">
          <div
            class="group grid min-w-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-2 px-2 leading-5"
            :class="lineClass(line.text)"
          >
            <span aria-hidden="true" class="grid w-14 grid-cols-2 text-muted-foreground">
              <span>{{ line.before }}</span><span>{{ line.after }}</span>
            </span>
            <span class="overflow-x-auto whitespace-pre">{{ line.text }}</span>
            <button
              v-if="line.anchor"
              type="button"
              class="diff-comment-button"
              :class="{ 'diff-comment-present': numberOfNotes(line.anchor) }"
              :data-review-line="reviewLineKey(line.anchor)"
              :aria-label="`添加批注 · ${line.anchor.path} · ${line.anchor.side === ReviewSide.After ? '修改后' : '修改前'}第 ${line.anchor.line} 行`"
              @click="emit('add', line.anchor)"
            >
              <WorktreeGlyph
                :name="numberOfNotes(line.anchor) ? 'message' : 'plus'"
                class="!size-3.5"
              />
            </button>
          </div>
          <slot v-if="line.anchor" name="note" :line="line.anchor" />
        </div>
      </div>
      <div
        v-else
        class="scrollbar-visible max-h-96 overflow-auto font-mono"
        aria-label="并排 Git 差异"
        tabindex="0"
      >
        <div class="grid grid-cols-2 divide-x bg-background">
          <div
            v-for="(side, sideIndex) in [ReviewSide.Before, ReviewSide.After]"
            :key="side"
            class="grid min-w-0 grid-rows-subgrid"
            :style="{ gridRow: `1 / span ${pairs.length + 1}` }"
            :aria-label="sideIndex ? '修改后' : '修改前'"
          >
            <div class="border-b bg-surface px-2 py-1 text-[11px] text-muted-foreground">
              {{ sideIndex ? '修改后' : '修改前' }}
            </div>
            <div v-for="(pair, index) in pairs" :key="index" class="min-w-0">
              <template v-for="line in [pair[side]]" :key="side">
                <div
                  class="group grid min-h-5 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-1 px-2 leading-5"
                  :class="lineClass(line?.text ?? '')"
                >
                  <span aria-hidden="true" class="w-6 text-muted-foreground">{{
                    sideIndex ? line?.after : line?.before
                  }}</span>
                  <span class="overflow-x-auto whitespace-pre">{{ line?.text }}</span>
                  <button
                    v-if="line?.anchor"
                    type="button"
                    class="diff-comment-button"
                    :class="{ 'diff-comment-present': numberOfNotes(line.anchor) }"
                    :data-review-line="reviewLineKey(line.anchor)"
                    :aria-label="`添加批注 · ${line.anchor.path} · ${sideIndex ? '修改后' : '修改前'}第 ${line.anchor.line} 行`"
                    @click="emit('add', line.anchor)"
                  >
                    <WorktreeGlyph
                      :name="numberOfNotes(line.anchor) ? 'message' : 'plus'"
                      class="!size-3.5"
                    />
                  </button>
                </div>
                <slot v-if="line?.anchor" name="note" :line="line.anchor" />
              </template>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.diff-comment-button {
  display: grid;
  place-items: center;
  width: 24px;
  min-height: 20px;
  border-radius: 4px;
  opacity: 0;
}
.group:hover .diff-comment-button,
.diff-comment-button:focus-visible,
.diff-comment-present {
  opacity: 1;
}
.diff-comment-button:focus-visible {
  outline: 2px solid var(--ring);
  outline-offset: -2px;
}
@media (hover: none) {
  .diff-comment-button {
    opacity: 1;
    min-height: 26px;
    min-width: 26px;
  }
}
</style>
