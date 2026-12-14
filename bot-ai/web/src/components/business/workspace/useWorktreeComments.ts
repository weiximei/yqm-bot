/** 审查抽屉的批注状态与异步协调。每个实例独立，源或目标切换时取消旧请求。
 * @example
 * const notes = useWorktreeComments({ pair, version, lines, recipient })
 * await notes.prepare()
 */
import { computed, ref, watch, type Ref } from 'vue'
import {
  changeReviewComment,
  previewReviewComments,
  readReviewComments,
  reviewLineKey,
  sameReviewVersion,
  sendReviewComments,
  ReviewCommentAction,
  ReviewRecipientKind,
  ReviewSide,
  type ReviewBatch,
  type ReviewComment,
  type ReviewLine,
  type ReviewPair,
  type ReviewReceipt,
  type ReviewRecipient,
  type ReviewVersion
} from '@/services/worktree-comments'

/** 抽屉内独立的批注面板。 */
export enum ReviewView {
  /** 当前 Git diff。 */ Diff = 'diff',
  /** 已保存的批注列表。 */ List = 'list',
  /** 已冻结的交接预览。 */ Preview = 'preview'
}

/** 列表标签按当前版本和处理状态分组。 */
export enum ReviewFilter {
  /** 可交接的当前批注。 */ Pending = 'pending',
  /** 已交接或已解决的当前批注。 */ Handed = 'handed',
  /** Git 变化后保留的原始意见。 */ Old = 'old'
}

/** 组件提供的各项响应式依赖。 */
interface CommentSource {
  /** 抽屉开启且已选目标时有效。 */ pair: Readonly<Ref<ReviewPair | undefined>>
  /** 当前 Git 比较版本。 */ version: Readonly<Ref<ReviewVersion | undefined>>
  /** 当前 patch 的权威行。 */ lines: Readonly<Ref<readonly ReviewLine[]>>
  /** 打开审查时记录的原工作台入口。 */ recipient: Readonly<Ref<ReviewRecipient>>
}

/** 同一时刻编辑一条意见。重试保留 ID、修订及正文。 */
interface Editor {
  /** 新增或原批注身份。 */ id: string
  /** 0 表示新增，其余表示待编辑修订。 */ revision: number
  /** 对应的 Git 快照。 */ version: ReviewVersion
  /** 编辑器出现的已提交差异行。 */ line: ReviewLine
  /** 未保存的用户文本。 */ text: string
}

/** 保存最近一个选择的幂等批次，刷新后同一份选择可重新取得原受理结果。
 * @param pair 比较检出身份。
 * @param selection 当前版本、收件人及选择签名。
 * @returns 恢复的或新生成的批次身份。
 */
function selectionId(pair: ReviewPair, selection: string): string {
  const key = `worktree-review-batch:${pair.sourceId}:${pair.targetId}`
  const next = crypto.randomUUID()
  try {
    const prior = sessionStorage.getItem(key)?.split('\n', 2)
    if (prior?.[1] === selection && prior[0]) return prior[0]
    sessionStorage.setItem(key, next + '\n' + selection)
  } catch {
    // 当前抽屉仍保留已生成的批次，可在同一次打开中重试。
  }
  return next
}

/** 管理当前批注、可编辑文本、预览选择和真实新轮次。
 * @param source 当前审查上下文。
 * @returns 可直接绑定到共用审查抽屉的状态和动作。
 */
export function useWorktreeComments(source: CommentSource) {
  /** 当前抽屉面板。 */ const view = ref(ReviewView.Diff)
  /** 当前批注分类。 */ const filter = ref(ReviewFilter.Pending)
  /** 已保存的可见批注。 */ const items = ref<ReviewComment[]>([])
  /** 用户取消选中的条目标识。 */ const omitted = ref(new Set<string>())
  /** 旧意见用于明确选择新行后带入编辑框。 */ const carried = ref('')
  /** 当前行编辑器的未保存数据。 */ const editor = ref<Editor>()
  /** 预览保存的不可变批次。 */ const batch = ref<ReviewBatch>()
  /** 新轮次真实回执。 */ const receipt = ref<ReviewReceipt>()
  /** 当前请求展示的失败原因。 */ const failure = ref('')
  /** 剪贴板或其他成功结果。 */ const notice = ref('')
  /** 写入操作串行，关闭或切换工区时作废视图更新。 */ const busy = ref(false)
  /** 批注历史请求与持久写入分开显示。 */ const loading = ref(false)
  /** 离开本次配对时取消请求。 */ let lifetime = new AbortController()

  /** 当前 patch 中有效的 Git 行键。 */
  const available = computed(() => new Set(source.lines.value.map(reviewLineKey)))
  /** 按审查版本和处理状态归类批注。 */
  const grouped = computed(() => {
    const result: Record<ReviewFilter, ReviewComment[]> = {
      [ReviewFilter.Pending]: [],
      [ReviewFilter.Handed]: [],
      [ReviewFilter.Old]: []
    }
    for (const item of items.value) {
      const current =
        sameReviewVersion(item.version, source.version.value) &&
        available.value.has(reviewLineKey(item.anchor))
      const key = !current
        ? ReviewFilter.Old
        : item.receipt || item.resolved
          ? ReviewFilter.Handed
          : ReviewFilter.Pending
      result[key].push(item)
    }
    return result
  })
  /** 当前版本尚未手动标记解决的意见数。 */
  const unresolved = computed(
    () =>
      grouped.value[ReviewFilter.Pending].length +
      grouped.value[ReviewFilter.Handed].filter((item) => !item.resolved).length
  )
  /** 行内显示的原位意见。 */
  const byLine = computed(() => {
    const rows = new Map<string, ReviewComment[]>()
    for (const item of [
      ...grouped.value[ReviewFilter.Pending],
      ...grouped.value[ReviewFilter.Handed]
    ]) {
      const key = reviewLineKey(item.anchor)
      const group = rows.get(key) ?? []
      group.push(item)
      rows.set(key, group)
    }
    return rows
  })
  /** 用于 diff 行按钮和文件计数的当前未解决意见数。 */
  const counts = computed(
    () =>
      new Map(
        [...byLine.value].map(([key, rows]) => [key, rows.filter((item) => !item.resolved).length])
      )
  )
  /** 排除用户主动取消选中的待交接意见。 */
  const selected = computed(() =>
    grouped.value[ReviewFilter.Pending].filter((item) => !omitted.value.has(item.id))
  )
  /** 服务端批次内原始位置和内容，用于预览卡片。 */
  const previewItems = computed(() => {
    const rows =
      batch.value?.entries.flatMap((entry) =>
        items.value.filter(
          (item) => item.id === entry.id && (receipt.value || item.revision === entry.revision)
        )
      ) ?? []
    return rows.sort(({ anchor: a }, { anchor: b }) => {
      if (a.path !== b.path) return a.path < b.path ? -1 : 1
      if (a.side !== b.side) return a.side === ReviewSide.Before ? -1 : 1
      return a.line - b.line
    })
  })

  /** 统一展示本机失败原因。
   * @param error 捕获的请求或剪贴板异常。
   */
  function report(error: unknown): void {
    failure.value = error instanceof Error ? error.message : '本机批注操作失败'
  }

  /** 按有界服务页读取当前和旧批注。
   * @returns 当前配对的全部可读批注加载结束。
   */
  async function refresh(): Promise<void> {
    const pair = source.pair.value
    const signal = lifetime.signal
    if (!pair) return
    loading.value = true
    try {
      const loaded: ReviewComment[] = []
      let before: number | undefined
      do {
        const page = await readReviewComments(pair, signal, before)
        loaded.push(...page.items)
        before = page.before
      } while (before && !signal.aborted)
      if (!signal.aborted) items.value = loaded
    } catch (error) {
      if (!signal.aborted) report(error)
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }

  watch(
    source.pair,
    (_pair, _old, onCleanup) => {
      lifetime.abort()
      lifetime = new AbortController()
      const current = lifetime
      onCleanup(() => current.abort())
      items.value = []
      omitted.value = new Set()
      batch.value = undefined
      receipt.value = undefined
      editor.value = undefined
      carried.value = ''
      failure.value = ''
      notice.value = ''
      busy.value = false
      loading.value = false
      filter.value = ReviewFilter.Pending
      view.value = ReviewView.Diff
      return refresh()
    },
    { immediate: true }
  )

  watch(source.version, (value, old) => {
    if (!old || !value || sameReviewVersion(old, value)) return
    if (editor.value) carried.value = editor.value.text
    editor.value = undefined
    if (!receipt.value) batch.value = undefined
    if (view.value === ReviewView.Preview && !receipt.value) view.value = ReviewView.List
    if (grouped.value[ReviewFilter.Old].length) filter.value = ReviewFilter.Old
  })

  /** 把实际 Git 行交给编辑器，旧意见只有明确定位后才能再保存。
   * @param line 新增或删除行。
   * @param item 编辑中已有的同侧意见，新建时省略。
   */
  function start(line: ReviewLine, item?: ReviewComment): void {
    const version = source.version.value
    if (!version || busy.value) return
    if (editor.value && editor.value.text.trim() && editor.value.id !== item?.id) {
      failure.value = '请先保存或取消正在编辑的批注。'
      return
    }
    editor.value = {
      id: item?.id ?? crypto.randomUUID(),
      revision: item?.revision ?? 0,
      version,
      line,
      text: item?.text ?? carried.value
    }
    carried.value = ''
    failure.value = ''
    notice.value = ''
  }

  /** 串行执行和结算批注操作。
   * @param operation 仅可针对当前配对修改批注。
   * @returns 此次操作已结算，失败时保留原状态。
   */
  async function run(
    operation: (pair: ReviewPair, signal: AbortSignal) => Promise<void>
  ): Promise<void> {
    const pair = source.pair.value
    const signal = lifetime.signal
    if (busy.value || !pair) return
    busy.value = true
    failure.value = ''
    notice.value = ''
    try {
      await operation(pair, signal)
    } catch (error) {
      if (!signal.aborted) report(error)
    } finally {
      if (!signal.aborted) busy.value = false
    }
  }

  /** 保存编辑框或修改一条已有批注，服务失败时保留输入。
   * @param action 用户点击的显式动作。
   * @param item 已保存操作的目标，创建时省略。
   * @returns 写入操作结算。
   */
  async function change(action: ReviewCommentAction, item?: ReviewComment): Promise<void> {
    const draft = editor.value
    const id = item?.id ?? draft?.id
    if (!id) return
    if (action === ReviewCommentAction.Save && !draft?.text.trim()) {
      failure.value = '请填写批注正文。'
      return
    }
    await run(async (pair, signal) => {
      const next = await changeReviewComment(
        pair,
        {
          action,
          id,
          revision: item?.revision ?? draft?.revision ?? 0,
          ...(action === ReviewCommentAction.Save &&
            draft && {
              version: draft.version,
              anchor: { path: draft.line.path, side: draft.line.side, line: draft.line.line },
              text: draft.text
            })
        },
        signal
      )
      if (signal.aborted) return
      items.value = [next, ...items.value.filter((prior) => prior.id !== id)].filter(
        (prior) => action !== ReviewCommentAction.Remove || prior.id !== id
      )
      if (action === ReviewCommentAction.Save || editor.value?.id === id) editor.value = undefined
    })
  }

  /** 冻结明确选中的当前意见与原入口。
   * @param copyOnly 原入口不可用时，用户可显式选择只复制。
   * @returns 预览已切换，失败时保留选择。
   */
  async function prepare(copyOnly = false): Promise<void> {
    const version = source.version.value
    const entries = selected.value
      .map(({ id, revision }) => ({ id, revision }))
      .sort((a, b) => a.id.localeCompare(b.id))
    if (!version || !entries.length) return
    await run(async (pair, signal) => {
      const recipient = copyOnly ? clipboardRecipient : source.recipient.value
      const id = selectionId(pair, JSON.stringify({ version, entries, recipient }))
      const next = await previewReviewComments(pair, { id, version, entries, recipient }, signal)
      if (signal.aborted) return
      batch.value = next
      receipt.value = undefined
      view.value = ReviewView.Preview
    })
  }

  /** 把当前预览交给原会话，按原批次重试。
   * @returns 原回执可展示；模型轮次自行运行。
   */
  async function send(): Promise<void> {
    const current = batch.value
    if (!current || receipt.value) return
    await run(async (pair, signal) => {
      const accepted = await sendReviewComments(pair, current.id, signal)
      if (signal.aborted) return
      receipt.value = accepted
      for (const item of items.value) {
        if (current.entries.some((entry) => entry.id === item.id)) item.receipt = accepted
      }
    })
  }

  /** 复制显示的原文或单条历史意见。
   * @param text 用户明确选择复制的正文。
   * @returns 写入剪贴板已结算。
   */
  async function copy(text: string): Promise<void> {
    const signal = lifetime.signal
    try {
      await navigator.clipboard.writeText(text)
      if (signal.aborted) return
      notice.value = '已复制批注'
      failure.value = ''
    } catch (error) {
      if (!signal.aborted) report(error)
    }
  }

  return {
    view,
    filter,
    items,
    omitted,
    carried,
    editor,
    batch,
    receipt,
    failure,
    notice,
    busy,
    loading,
    grouped,
    counts,
    byLine,
    unresolved,
    selected,
    previewItems,
    refresh,
    change,
    start,
    prepare,
    send,
    copy
  }
}

/** 默认工作区入口支持复制预览。 */
export const clipboardRecipient: ReviewRecipient = { kind: ReviewRecipientKind.Clipboard }
