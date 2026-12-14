<script setup lang="ts">
/** Bot、Agent 和需求对话共用的项目文件选择器，放在定位到输入框轮廓的容器内。
 * 默认插槽提供文本域位置和 aria 信息。搜索、读取和焦点由本组件协调，成功时由 accept 更新父级附件。
 * 从正文打开时只替换已确认的触发片段，工具栏选择保留原文。关闭或切换会话后取消在途 I/O。
 * @example
 * <WorkspaceFilePicker v-model="draft" :scope="scope" :files="files" :accept="addFile" @browse="input.click()">
 *   <ConversationTextInput v-model="draft" aria-label="消息内容" />
 * </WorkspaceFilePicker>
 */
import {
  computed,
  nextTick,
  onScopeDispose,
  ref,
  shallowRef,
  useId,
  useTemplateRef,
  watch
} from 'vue'
import { Button } from '@/components/ui/button'
import {
  readWorkspaceFile,
  searchWorkspaceFiles,
  workspaceAttachment,
  type WorkspaceFileEntry,
  type WorkspaceFileResult,
  type WorkspaceFileScope
} from '@/services/workspace-files'
import ConversationFileIcon from './ConversationFileIcon.vue'
import type { ConversationTextRange } from './conversation-actions'

/** 搜索入口决定用哪一个输入框以及如何处置正文触发片段。 */
enum EntryPoint {
  /** 正文中键入 @file，继续在正文内输入查询。 */ Inline = 'inline',
  /** 从扩展菜单、斜杠命令、群成员菜单或失效卡片进入。 */ Panel = 'panel'
}

/** 系统对话框打开前暂存的面板，以便取消时恢复查询与焦点。 */
interface BrowserSelection {
  /** 附件面板与正文查询使用不同焦点。 */ entry: EntryPoint
  /** 用户仍在查找的文件名或相对路径。 */ query: string
  /** 从命令打开时的正文范围。 */ range?: ConversationTextRange
  /** 从加号等外部按钮打开时的焦点恢复动作。 */ restore?: () => void
}

/** 受控正文。 */
const draft = defineModel<string>({ required: true })
/** 输入区提供当前归属、编辑状态和附件接收能力。 */
const props = defineProps<{
  /** 服务按该身份重新解析工作区。 */ scope: WorkspaceFileScope
  /** 额外的草稿身份或设置修订，变化时丢弃旧搜索。 */ context?: string
  /** 已附加的文件，用于去重与重新选择。 */ files: readonly File[]
  /** 父级应用本领域容量限制，接受时返回 true。 */ accept: (file: File, replace?: File) => boolean
  /** 输入区不可编辑时关闭搜索。 */ disabled?: boolean
}>()
/** 父级拥有现有浏览器文件选择器。 */
const emit = defineEmits<{
  /** 打开浏览器多文件选择器。 */ browse: []
}>()
/** 父级沿用现有输入框并协调 CLI 或群成员弹层。 */
defineSlots<{
  /** 输入框插槽提供搜索是否展开及当前高亮的无障碍关联。 */
  default: (props: {
    /** 搜索已被打开。 */ open: boolean
    /** 搜索列表 ID，关闭时无值。 */ controls?: string
    /** 高亮选项 ID，暂无结果时无值。 */ activeOption?: string
  }) => unknown
}>()

/** 正文、搜索面板与工具栏查询框共用的焦点边界。 */
const host = useTemplateRef('host')
/** 工具栏打开时专用的搜索字段。 */
const queryInput = useTemplateRef('queryInput')
/** 当前入口，空值表示关闭。 */
const entryPoint = ref<EntryPoint>()
/** 工作区检索词，输入中的大小写和相对路径交给本机服务匹配。 */
const query = ref('')
/** 来自正文的 @file 或斜杠命令，成功选中时才更新对应片段。 */
const inline = shallowRef<ConversationTextRange>()
/** 从外部操作进入时恢复原入口。 */
let restoreFocus: (() => void) | undefined
/** 系统文件选择器打开期间保留搜索来源与查询。 */
let browserSelection: BrowserSelection | undefined
/** 重复附加时的短暂反馈。 */
const alreadyAdded = ref(false)
/** 新一轮反馈覆盖旧计时，离开对话时清理。 */
let feedbackTimer: ReturnType<typeof setTimeout> | undefined
/** 最新请求的结果，未返回、取消或切换查询时为空。 */
const result = shallowRef<WorkspaceFileResult>()
/** 查询错误与选择失败分开显示。 */
const failed = ref(false)
/** 位于浮层底部的单文件错误。 */
const attachmentError = ref('')
/** 正在打开项目文件的取消信号，同时作为 pending 标记。 */
const selection = shallowRef<AbortController>()
/** 重新请求同一搜索词时递增。 */
const attempt = ref(0)
/** 搜索结果当前高亮位置，从零开始。 */
const highlighted = ref(0)
/** 输入法组合期间不拦截候选键。 */
let composing = false
/** 公共列表的无障碍身份。 */
const listId = 'workspace-files-' + useId()
/** 供输入框和外层动作判断是否有补全弹层。 */
const open = computed(() => !!entryPoint.value)
/** 面板入口使用独立搜索框，正文入口用光标前的查询。 */
const usesQueryInput = computed(() => entryPoint.value === EntryPoint.Panel)
/** 只在实际匹配时屏蔽原发送快捷键。 */
const activeOption = computed(() =>
  result.value?.files[highlighted.value] ? listId + '-' + highlighted.value : undefined
)
/** 会话以及已确认设置的变化必须取消搜索或选择。 */
const scopeKey = computed(() =>
  JSON.stringify([
    props.scope.owner,
    props.scope.id,
    props.scope.conversationId,
    props.scope.worktreeId,
    props.context
  ])
)

/** 查找真实输入元素，以保留选区和输入法原生行为。
 * @returns 挂载时的正文输入框。
 */
function textarea(): HTMLTextAreaElement | null | undefined {
  return host.value?.querySelector('textarea')
}

/** 停止当前选择并收起弹层，原正文保持原样。 */
function dismiss(): void {
  selection.value?.abort()
  selection.value = undefined
  entryPoint.value = undefined
  inline.value = undefined
  restoreFocus = undefined
  attachmentError.value = ''
}

/** 关闭并将焦点还给进入附件面板的入口。
 * @returns 渲染更新并恢复焦点后完成。
 */
async function cancel(): Promise<void> {
  const restore = restoreFocus
  dismiss()
  await nextTick()
  if (restore) restore()
  else textarea()?.focus({ preventScroll: true })
}

/** 从工作台操作、命令或失效文件卡进入附件面板。
 * @param initial 可选的预填文件名或相对路径。
 * @param range 正文中的触发片段，工具栏打开时省略。
 * @param restore 从外部按钮进入时用于取消后恢复焦点。
 * @returns 搜索框获得焦点后完成。
 */
async function openSearch(
  initial = '',
  range?: ConversationTextRange,
  restore?: () => void
): Promise<void> {
  if (props.disabled) return
  dismiss()
  alreadyAdded.value = false
  query.value = initial
  inline.value = range
  restoreFocus = restore
  entryPoint.value = EntryPoint.Panel
  await nextTick()
  queryInput.value?.focus({ preventScroll: true })
}

/** 群成员菜单确认「附件」后进入同一个搜索面板。
 * @param range 群成员菜单当前的临时片段，通过按钮打开时可空。
 * @returns 附件搜索框获得焦点后完成。
 */
async function openMention(
  range?: { start: number; end: number; query: string } | null
): Promise<void> {
  const initial = range && /^file[ \u3000]+(.*)$/i.exec(range.query.normalize('NFKC'))?.[1]
  await openSearch(
    initial || '',
    range ? { body: draft.value, start: range.start, end: range.end } : undefined
  )
}

/** 识别真实键入的 @file，避免影响邮箱、整段粘贴、CLI 命令和群成员。
 * @param event 输入法确认或文本变化事件。
 */
function track(event: Event): void {
  const field = event.target
  if (!(field instanceof HTMLTextAreaElement) || props.disabled || composing) return
  if (
    event instanceof InputEvent &&
    (event.isComposing || event.inputType.startsWith('insertFrom'))
  ) {
    if (!event.isComposing) dismiss()
    return
  }
  if (entryPoint.value === EntryPoint.Panel) return
  const end = field.selectionStart
  const before = field.value.slice(0, end)
  const match =
    /(?:^|[\s(（「“，。！？：；、])([@＠][a-zA-ZＡ-Ｚａ-ｚ]{1,4})(?:[ \u3000]+([^\r\n@＠]{0,120}))?$/u.exec(
      before
    )
  if (
    !match ||
    match[1]?.normalize('NFKC').toLowerCase() !== '@file' ||
    field.selectionEnd !== end
  ) {
    if (entryPoint.value === EntryPoint.Inline) dismiss()
    return
  }
  const start = match.index + match[0].search(/[@＠]/u)
  inline.value = { body: field.value, start, end }
  query.value = match[2] ?? ''
  entryPoint.value = EntryPoint.Inline
}

/** 暂停补全直到输入法确认。 */
function startComposition(): void {
  composing = true
}

/** 按输入法已确认的文字重新检查文件命令。
 * @param event 输入法完成事件。
 */
function finishComposition(event: CompositionEvent): void {
  composing = false
  track(event)
}

/** 替换仍属于当前草稿的触发片段，保留正文其余部分。
 * @param range 用户确认的片段。
 * @param value 插入的文件名或空值。
 * @returns 更新后的光标位置，无片段时为空。
 */
function replaceInline(
  range: ConversationTextRange | undefined,
  value: string
): number | undefined {
  if (!range || range.body !== draft.value) return
  const next = draft.value.slice(0, range.start) + value + draft.value.slice(range.end)
  const maximum = textarea()?.maxLength ?? -1
  if (maximum >= 0 && next.length > maximum) return
  draft.value = next
  return range.start + value.length
}

/** 浏览器已接收附件后清除旧命令片段并回到正文。
 * @returns 焦点和光标恢复后完成。
 */
async function finishBrowse(): Promise<void> {
  const caret = replaceInline(browserSelection?.range, '')
  browserSelection = undefined
  await nextTick()
  const field = textarea()
  field?.focus({ preventScroll: true })
  if (caret !== undefined) field?.setSelectionRange(caret, caret)
}

/** 打开系统文件选择器并暂存当前搜索，等待浏览器确认或取消。 */
function browse(): void {
  if (entryPoint.value) {
    browserSelection = {
      entry: entryPoint.value,
      range: inline.value,
      query: query.value,
      restore: restoreFocus
    }
  }
  dismiss()
  emit('browse')
}

/** 取消系统对话框时恢复附件搜索的来源、正文与查询。
 * @returns 原附件面板或正文重新获得焦点后完成。
 */
async function cancelBrowse(): Promise<void> {
  const previous = browserSelection
  browserSelection = undefined
  if (!previous || props.disabled || (previous.range && previous.range.body !== draft.value)) {
    await cancel()
    return
  }
  if (previous.entry === EntryPoint.Panel) {
    await openSearch(previous.query, previous.range, previous.restore)
    return
  }
  query.value = previous.query
  inline.value = previous.range
  entryPoint.value = EntryPoint.Inline
  await nextTick()
  textarea()?.focus({ preventScroll: true })
}

/** 显示同一份项目文件已经加入草稿的反馈。 */
function announceAdded(): void {
  clearTimeout(feedbackTimer)
  alreadyAdded.value = true
  feedbackTimer = setTimeout(() => (alreadyAdded.value = false), 2000)
}

/** 检索结果被明确选中时准备文件并追加，或者定位已附加的同一文件。
 * @param entry 用户确认的文件。
 * @returns 文件被接收、取消或给出错误后完成。
 */
async function choose(entry: WorkspaceFileEntry): Promise<void> {
  const token = result.value?.scope
  if (!token || selection.value || props.disabled) return
  const range = inline.value
  const session = scopeKey.value
  const existing = props.files.find((file) => workspaceAttachment(file)?.path === entry.path)
  const reference = existing && workspaceAttachment(existing)
  if (reference?.token === token && !reference.issue) {
    replaceInline(range, '')
    dismiss()
    await nextTick()
    document.getElementById(reference.cardId)?.focus({ preventScroll: true })
    announceAdded()
    return
  }
  const controller = new AbortController()
  selection.value = controller
  attachmentError.value = ''
  try {
    const file = await readWorkspaceFile(props.scope, token, entry, controller.signal)
    if (
      controller.signal.aborted ||
      session !== scopeKey.value ||
      (range && range.body !== draft.value)
    )
      return
    if (!props.accept(file, existing)) {
      attachmentError.value = '超出本轮附件限制，请先移除其他文件。'
      return
    }
    const caret = replaceInline(range, entry.name)
    dismiss()
    await nextTick()
    const field = textarea()
    field?.focus({ preventScroll: true })
    if (caret !== undefined) field?.setSelectionRange(caret, caret)
  } catch (error) {
    if (!controller.signal.aborted)
      attachmentError.value = error instanceof Error ? error.message : '无法准备该项目文件'
  } finally {
    if (selection.value === controller) selection.value = undefined
  }
}

/** 补全打开时优先处理方向键、确认与取消；Tab 可进入本机按钮。
 * @param event 组件边界捕获的键盘事件。
 * @returns 焦点或选项响应结束。
 */
async function keydown(event: KeyboardEvent): Promise<void> {
  if (
    !open.value ||
    composing ||
    event.isComposing ||
    event.keyCode === 229 ||
    event.defaultPrevented
  )
    return
  const entries = result.value?.files ?? []
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    await cancel()
  } else if (event.target === textarea() || event.target === queryInput.value) {
    if (event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault()
      event.stopPropagation()
      const entry = entries[highlighted.value]
      if (entry) await choose(entry)
    } else if (entries.length && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
      event.preventDefault()
      event.stopPropagation()
      highlighted.value =
        (highlighted.value + (event.key === 'ArrowDown' ? 1 : entries.length - 1)) % entries.length
      await nextTick()
      if (activeOption.value)
        document.getElementById(activeOption.value)?.scrollIntoView({ block: 'nearest' })
    }
  }
}

/** 将焦点移出正文和浮层时取消搜索。
 * @param event 原生焦点离开事件。
 */
function leave(event: FocusEvent): void {
  if (!(event.relatedTarget instanceof Node) || !host.value?.contains(event.relatedTarget))
    dismiss()
}

watch([open, query, attempt, scopeKey], ([visible, term], _, onCleanup) => {
  selection.value?.abort()
  selection.value = undefined
  attachmentError.value = ''
  result.value = undefined
  failed.value = false
  highlighted.value = 0
  if (!visible) return
  const controller = new AbortController()
  const timeout = setTimeout(
    async () => {
      try {
        const response = await searchWorkspaceFiles(props.scope, term, controller.signal)
        if (!controller.signal.aborted) result.value = response
      } catch {
        if (!controller.signal.aborted) failed.value = true
      }
    },
    term.trim() ? 120 : 0
  )
  onCleanup(() => {
    clearTimeout(timeout)
    controller.abort()
  })
})
watch([scopeKey, () => props.disabled], () => {
  browserSelection = undefined
  alreadyAdded.value = false
  dismiss()
})
onScopeDispose(() => {
  dismiss()
  clearTimeout(feedbackTimer)
})
defineExpose({ open, openSearch, openMention, dismiss, finishBrowse, cancelBrowse })
</script>

<template>
  <div
    ref="host"
    class="w-full min-w-0"
    @keydown.capture="keydown"
    @input="track"
    @click="track"
    @keyup.left="track"
    @keyup.right="track"
    @compositionstart="startComposition"
    @compositionend="finishComposition"
    @focusout="leave"
  >
    <slot :open="open" :controls="open ? listId : undefined" :active-option="activeOption" />
    <p
      v-if="alreadyAdded"
      class="mt-1 inline-flex items-center gap-1 rounded-md bg-accent px-2 py-1 text-xs text-accent-foreground"
      role="status"
    >
      <ConversationFileIcon name="added" />已添加
    </p>
    <div
      v-if="open"
      data-workspace-file-picker
      class="absolute -inset-x-px bottom-full z-50 mb-2 flex max-h-[min(21rem,54dvh)] flex-col overflow-hidden rounded-[11px] border border-border bg-popover text-popover-foreground shadow-md"
    >
      <div class="flex min-h-[37px] shrink-0 items-center gap-2 border-b border-border px-3">
        <ConversationFileIcon name="search" class="text-muted-foreground" />
        <span class="shrink-0 text-[13px] font-medium">附件</span>
        <input
          v-if="usesQueryInput"
          ref="queryInput"
          v-model="query"
          aria-label="搜索当前项目文件"
          :aria-controls="listId"
          :aria-activedescendant="activeOption"
          autocomplete="off"
          maxlength="120"
          placeholder="搜索当前项目文件"
          class="min-w-0 flex-1 bg-transparent text-[13px] outline-none placeholder:text-muted-foreground"
        />
        <span v-else class="flex-1" aria-hidden="true" />
        <span
          v-if="result?.workspace"
          class="inline-flex h-[22px] min-w-0 max-w-[38%] shrink-0 items-center gap-1.5 rounded-md border border-border bg-muted px-2 text-[11px] text-muted-foreground"
          :title="result.workspace"
        >
          <ConversationFileIcon name="workspace" />
          <span class="truncate">{{ result.workspace }}</span>
        </span>
      </div>
      <div
        :id="listId"
        role="listbox"
        aria-label="项目文件"
        :aria-busy="!result && !failed"
        class="scrollbar-visible scrollbar-slim min-h-0 overflow-y-auto overscroll-contain px-2"
        :class="{ 'py-0.5': result?.files.length }"
      >
        <button
          v-for="(entry, index) in result?.files"
          :id="listId + '-' + index"
          :key="entry.path"
          type="button"
          role="option"
          tabindex="-1"
          :aria-selected="index === highlighted"
          :disabled="!!selection"
          class="mb-0.5 flex h-[43px] w-full min-w-0 items-center gap-[9px] rounded-[7px] border border-transparent px-2 text-left text-muted-foreground last:mb-0 hover:bg-hover aria-selected:border-primary aria-selected:bg-accent aria-selected:text-primary"
          @pointermove="highlighted = index"
          @mousedown.prevent
          @click="choose(entry)"
        >
          <ConversationFileIcon name="result" />
          <span class="min-w-0 flex-1">
            <span class="block truncate text-[13px] leading-5 font-medium text-foreground">{{
              entry.name
            }}</span>
            <span
              class="block truncate text-[11px] leading-4 text-muted-foreground"
              :title="entry.path"
              >{{ entry.path }}</span
            >
          </span>
          <kbd
            v-if="index === highlighted"
            class="grid h-[21px] min-w-6 shrink-0 place-content-center rounded-md border border-border bg-muted text-[11px] text-muted-foreground"
            aria-hidden="true"
            >↵</kbd
          >
        </button>
      </div>
      <div
        v-if="!result?.files.length"
        class="flex min-h-[60px] shrink-0 items-center gap-2 border-b border-border px-3 py-2 text-muted-foreground"
      >
        <ConversationFileIcon
          :name="failed ? 'alert' : !result ? 'loading' : !result.scope ? 'browse' : 'search'"
          :class="failed ? 'text-warning' : !result ? 'motion-safe:animate-spin' : undefined"
        />
        <div class="min-w-0 flex-1" role="status">
          <p class="text-[13px] leading-5" :class="failed ? 'text-warning' : 'text-foreground'">
            {{
              failed
                ? '无法搜索项目文件'
                : !result
                  ? '正在查找项目文件…'
                  : !result.scope
                    ? '当前对话未关联工作区'
                    : !query.trim()
                      ? '输入文件名或相对路径'
                      : '没有匹配的项目文件'
            }}
          </p>
          <p class="text-[11px] leading-4">
            {{
              failed || (result && !result.scope)
                ? '可从本机选择文件'
                : !result
                  ? '可以继续输入搜索词'
                  : !query.trim()
                    ? '仅搜索当前工作区'
                    : '试试其他文件名或相对路径'
            }}
          </p>
        </div>
        <Button
          v-if="failed"
          type="button"
          variant="ghost"
          size="sm"
          class="text-primary"
          @click="attempt++"
          ><ConversationFileIcon name="retry" />重试</Button
        >
      </div>
      <p
        v-if="attachmentError"
        role="alert"
        class="flex items-center gap-2 px-3 py-1 text-xs text-danger"
      >
        <ConversationFileIcon name="alert" />{{ attachmentError }}
      </p>
      <p v-else-if="selection" role="status" class="px-3 py-1 text-xs text-muted-foreground">
        正在准备文件…
      </p>
      <div
        class="flex min-h-[34px] shrink-0 items-center justify-between gap-2 border-border px-2"
        :class="{ 'border-t': result?.files.length }"
      >
        <Button
          type="button"
          size="sm"
          variant="ghost"
          class="justify-start gap-2 px-1 text-xs text-primary"
          @click="browse"
        >
          <ConversationFileIcon name="browse" />浏览本机…
        </Button>
        <span
          class="hidden text-[11px] text-muted-foreground min-[600px]:inline"
          aria-hidden="true"
        >
          {{ result?.files.length ? '↑↓ 选择 · Enter 确认 · Esc 关闭' : 'Esc 关闭' }}
        </span>
      </div>
    </div>
  </div>
</template>
