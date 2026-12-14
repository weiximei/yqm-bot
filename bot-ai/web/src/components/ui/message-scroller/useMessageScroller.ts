/**
 * 官方 Message Scroller 的 DOM 滚动状态机。每个 Provider 单独持有视口、消息注册及观察者，卸载时自动清理。
 * 需要先提供上下文，并使用 MessageScrollerViewport、MessageScrollerContent 和消息项注册对应元素。
 * @example
 * import { provideMessageScroller } from '@/components/ui/message-scroller'
 * const { context } = provideMessageScroller({ autoScroll: true })
 * // 挂载视口和已注册消息后可调用 context.scrollToMessage(messageId)。
 */
import type { ComputedRef, InjectionKey, Ref, ShallowRef } from 'vue'
import {
  computed,
  getCurrentScope,
  inject,
  onMounted,
  onScopeDispose,
  provide,
  shallowRef,
  watch
} from 'vue'

// -----------------------------------------------------------------------------
// Public types
// -----------------------------------------------------------------------------

/** 首次挂载时的页首、页尾或最后一个锚点。 */
export type MessageScrollerDefaultScrollPosition = 'start' | 'end' | 'last-anchor'
/** 控制按钮可滚动的目标方向。 */
export type MessageScrollerButtonDirection = 'start' | 'end'
/** 将目标消息放置在视口中的原生对齐方式。 */
export type MessageScrollerScrollAlign = 'start' | 'center' | 'end' | 'nearest'

/** 消息跳转的对齐和原生行为配置。 */
export interface MessageScrollerScrollOptions {
  /** 消息对齐，缺省为视口首端。 */
  align?: MessageScrollerScrollAlign
  /** 滚动行为，缺省使用 auto。 */
  behavior?: ScrollBehavior
  /** 额外 CSS px 边距。 */
  scrollMargin?: number
}

/** 视口是否仍能向对应边界滚动。 */
export interface MessageScrollerScrollable {
  /** 是否仍可向页首滚动。 */
  start: boolean
  /** 是否仍可向页尾滚动。 */
  end: boolean
}

/** 依据视口度量得到的当前内容快照。 */
export interface MessageScrollerVisibilityState {
  /** 当前锚点身份，无命中时为 null。 */
  currentAnchorId: string | null
  /** 当前与视口相交的消息 ID。 */
  visibleMessageIds: string[]
}

/** 每个独立消息视口的业务无关滚动偏好。 */
export interface MessageScrollerProviderProps {
  /** 是否在阅读末尾时跟随内容，缺省为 false。 */
  autoScroll?: boolean
  /** 首次呈现时的位置，缺省为 end。 */
  defaultScrollPosition?: MessageScrollerDefaultScrollPosition
  /** 判断在边缘的 CSS px 阈值。 */
  scrollEdgeThreshold?: number
  /** 锚点上方保留的 CSS px 高度。 */
  scrollPreviousItemPeek?: number
  /** 跳转时额外预留的 CSS px 距离，缺省为 0。 */
  scrollMargin?: number
}

/** 可跨挂载恢复的阅读位置。锚点缺失时使用历史像素值。 */
export interface MessageScrollerReadingPosition {
  /** 视口的 scrollTop，单位 CSS px。 */
  top: number
  /** 是否停在本页末尾。 */
  atEnd: boolean
  /** 最先可见的已注册消息及其相对视口顶部的像素差，可为负。 */
  anchor?: {
    /** 当前会话内的稳定消息 ID。 */ id: string
    /** 相对视口顶边的偏移，单位 CSS px。 */ offset: number
  }
}

// -----------------------------------------------------------------------------
// Constants
// -----------------------------------------------------------------------------

/** 页首、页尾的判定阈值（CSS px）。 */
const DEFAULT_SCROLL_EDGE_THRESHOLD = 8
/** 锚点上方保留的默认高度（CSS px）。 */
const DEFAULT_SCROLL_PREVIOUS_ITEM_PEEK = 64
/** 主动跳转的额外默认边距（CSS px）。 */
const DEFAULT_SCROLL_MARGIN = 0
/** 忽略浏览器亚像素误差的阈值。 */
const SCROLL_EPSILON = 0.5
/** 自动滚动反馈最长保留的毫秒数。 */
const AUTOSCROLLING_TIMEOUT = 180

/** 会驱动浏览器滚动视口的键盘键名。 */
const SCROLL_KEYS = new Set(['ArrowDown', 'ArrowUp', 'End', 'Home', 'PageDown', 'PageUp', ' '])

/** 初次绑定前，两个方向均不可滚动。 */
const EMPTY_SCROLLABLE: MessageScrollerScrollable = { start: false, end: false }
/** 无可见消息时复用的空列表。 */
const EMPTY_VISIBLE_IDS: string[] = []
/** 无可见消息时的初始快照。 */
const EMPTY_VISIBILITY: MessageScrollerVisibilityState = {
  currentAnchorId: null,
  visibleMessageIds: EMPTY_VISIBLE_IDS
}

/** 显式滚动模式，跟随末尾、自由阅读、锚点跟随以及手动跳转稳定阶段。 */
type Mode = 'following-bottom' | 'free-scrolling' | 'anchored-to-message' | 'settling-jump'

/** 前插或跳转处理时保存的实际消息位置。 */
interface PrependRestore {
  /** 已挂载的消息元素。 */
  element: HTMLElement
  /** 元素相对视口顶部的 CSS px 偏移。 */
  viewportTop: number
}

/** 目标尚未挂载时延迟的消息跳转。 */
interface PendingScrollToMessage {
  /** 已注册的消息身份。 */
  messageId: string
  /** 选配的跳转参数。 */
  options?: MessageScrollerScrollOptions
}

/** 比较两个方向的滚动标志。
 * @param a 左侧标志。
 * @param b 右侧标志。
 * @returns 是否相同。
 */
function scrollableEqual(a: MessageScrollerScrollable, b: MessageScrollerScrollable) {
  return a.start === b.start && a.end === b.end
}

/** 比较消息锚点和可见消息顺序。
 * @param a 旧快照。
 * @param b 新快照。
 * @returns 是否相同。
 */
function visibilityEqual(a: MessageScrollerVisibilityState, b: MessageScrollerVisibilityState) {
  if (
    a.currentAnchorId !== b.currentAnchorId ||
    a.visibleMessageIds.length !== b.visibleMessageIds.length
  ) {
    return false
  }
  return a.visibleMessageIds.every((id, index) => id === b.visibleMessageIds[index])
}

// -----------------------------------------------------------------------------
// DOM measurement helpers
// -----------------------------------------------------------------------------

/** 读取 CSS 或数据属性中的数值。
 * @param value 待解析的文本。
 * @returns 可用数值，缺失或非法时为 0。
 */
function parseNumber(value: string | null | undefined): number {
  if (!value) return 0
  const parsed = Number.parseFloat(value)
  return Number.isFinite(parsed) ? parsed : 0
}

/** 读取元素块方向内边距。
 * @param element 待测量的元素。
 * @returns 起止边距，单位 CSS px。
 */
function getPadding(element: HTMLElement): { start: number; end: number } {
  const style = window.getComputedStyle(element)
  return {
    end: parseNumber(style.paddingBlockEnd || style.paddingBottom),
    start: parseNumber(style.paddingBlockStart || style.paddingTop)
  }
}

/** 从占位元素读取正文内边距。
 * @param spacer 已挂载的尾部占位。
 * @returns 正文起止边距，无正文为 0。
 */
function getContentPadding(spacer: HTMLElement | null): { start: number; end: number } {
  const parent = spacer?.parentElement
  return parent ? getPadding(parent) : { end: 0, start: 0 }
}

/** 读取容器相邻行间距。
 * @param element 正文容器。
 * @returns CSS px，缺失时为 0。
 */
function getRowGap(element: HTMLElement | null): number {
  if (!element) return 0
  const style = window.getComputedStyle(element)
  const gap = style.rowGap === 'normal' ? style.gap : style.rowGap
  return parseNumber(gap)
}

/** 取得用于测量的直系元素列表。
 * @param content 正文容器。
 * @param spacer 尾部占位。
 * @returns 正文行和业务提示元素，不含内部占位。
 */
function getMessageChildren(content: HTMLElement, spacer: HTMLElement | null): HTMLElement[] {
  return Array.from(content.children).filter(
    (child): child is HTMLElement => child instanceof HTMLElement && child !== spacer
  )
}

/** 换算元素在滚动内容中的绝对纵坐标。
 * @param element 待测量的行。
 * @param viewport 原生视口。
 * @returns CSS px。
 */
function getElementOffsetTop(element: HTMLElement, viewport: HTMLElement): number {
  const elementRect = element.getBoundingClientRect()
  const viewportRect = viewport.getBoundingClientRect()
  return elementRect.top - viewportRect.top + viewport.scrollTop
}

/** 读取元素相对视口顶边的位置。
 * @param element 待测量的行。
 * @param viewport 原生视口。
 * @returns CSS px，可为负。
 */
function getRelativeTop(element: HTMLElement, viewport: HTMLElement): number {
  return element.getBoundingClientRect().top - viewport.getBoundingClientRect().top
}

/** 测量不含内部占位的正文总高。
 * @param layout 正文、占位和视口元素。
 * @returns 内容实际高度，单位 CSS px。
 */
function measureContentHeight({
  content,
  spacer,
  viewport
}: {
  content: HTMLElement
  spacer: HTMLElement | null
  viewport: HTMLElement
}): number {
  const children = getMessageChildren(content, spacer)
  const padding = getPadding(content)
  const viewportRect = viewport.getBoundingClientRect()
  const scrollTop = viewport.scrollTop
  let height = padding.start + padding.end
  for (const child of children) {
    const rect = child.getBoundingClientRect()
    height = Math.max(height, rect.bottom - viewportRect.top + scrollTop + padding.end)
  }
  return height
}

/** 计算浏览器可用的最大纵向滚动量。
 * @param element 原生视口。
 * @returns 非负 CSS px。
 */
function maxScrollTop(element: HTMLElement): number {
  return Math.max(0, element.scrollHeight - element.clientHeight)
}

/** 计算将锚点移动到目标位置所需的尾部留白。
 * @param layout 正文、目标纵坐标、占位与视口。
 * @returns CSS px，实际应用时钳制为非负。
 */
function computeSpacerHeight({
  content,
  scrollTop,
  spacer,
  viewport
}: {
  content: HTMLElement
  scrollTop: number
  spacer: HTMLElement | null
  viewport: HTMLElement
}): number {
  const contentHeight = measureContentHeight({ content, spacer, viewport })
  return scrollTop + viewport.clientHeight - contentHeight
}

/** 计算指定对齐方式的目标位置。
 * @param layout 对齐方式、目标元素、边距及视口。
 * @returns 目标 scrollTop，单位 CSS px。
 */
function computeScrollTopForElement({
  align,
  element,
  scrollMargin,
  spacer,
  viewport
}: {
  align: MessageScrollerScrollAlign
  element: HTMLElement
  scrollMargin: number
  spacer: HTMLElement | null
  viewport: HTMLElement
}): number {
  const offsetTop = getElementOffsetTop(element, viewport)
  const height = element.getBoundingClientRect().height
  const padding = getContentPadding(spacer)

  if (align === 'center') {
    const available = Math.max(0, viewport.clientHeight - padding.start - padding.end)
    return offsetTop - padding.start - (available - height) / 2 - scrollMargin
  }
  if (align === 'end')
    return offsetTop - viewport.clientHeight + height + padding.end + scrollMargin
  if (align === 'nearest') {
    const bottom = offsetTop + height
    const visibleTop = viewport.scrollTop + padding.start
    const visibleBottom = viewport.scrollTop + viewport.clientHeight - padding.end
    if (offsetTop >= visibleTop && bottom <= visibleBottom) return viewport.scrollTop
    return offsetTop < visibleTop
      ? offsetTop - padding.start - scrollMargin
      : bottom - viewport.clientHeight + padding.end + scrollMargin
  }
  return offsetTop - padding.start - scrollMargin
}

/** 按当前内容和阈值判断能否继续滚动。
 * @param layout 正文、占位、视口及边界阈值。
 * @returns 页首和页尾方向标志。
 */
function computeScrollable({
  content,
  scrollEdgeThreshold,
  spacer,
  viewport
}: {
  content: HTMLElement | null
  scrollEdgeThreshold: number
  spacer: HTMLElement | null
  viewport: HTMLElement | null
}): MessageScrollerScrollable {
  if (!viewport || !content) return EMPTY_SCROLLABLE
  const contentHeight = measureContentHeight({ content, spacer, viewport })
  return {
    start: viewport.scrollTop > scrollEdgeThreshold,
    end: contentHeight - viewport.scrollTop - viewport.clientHeight > scrollEdgeThreshold
  }
}

/** 汇总当前锚点和可见消息。
 * @param layout 正文、视口、边距和已观察的消息。
 * @returns 按可见顺序排列的快照。
 */
function computeVisibility({
  content,
  scrollMargin,
  scrollPreviousItemPeek,
  spacer,
  viewport,
  visibleMessageIds
}: {
  content: HTMLElement | null
  scrollMargin: number
  scrollPreviousItemPeek: number
  spacer: HTMLElement | null
  viewport: HTMLElement | null
  visibleMessageIds: Set<string>
}): MessageScrollerVisibilityState {
  if (!content || !viewport) return EMPTY_VISIBILITY
  const viewportRect = viewport.getBoundingClientRect()
  const anchorLine = viewportRect.top + scrollMargin + scrollPreviousItemPeek
  const noIntersectionObserver = typeof IntersectionObserver === 'undefined'
  const visible: string[] = []
  let currentAnchorId: string | null = null

  for (const child of getMessageChildren(content, spacer)) {
    const messageId = child.dataset.messageId
    if (!messageId) continue
    const isAnchor = child.dataset.scrollAnchor === 'true'
    const rect = isAnchor || noIntersectionObserver ? child.getBoundingClientRect() : null
    const isVisible =
      noIntersectionObserver && rect
        ? rect.bottom > anchorLine && rect.top < viewportRect.bottom
        : visibleMessageIds.has(messageId)
    if (isVisible) visible.push(messageId)
    if (isAnchor && rect && rect.top <= anchorLine + SCROLL_EPSILON) currentAnchorId = messageId
  }

  return visible.length === 0 && currentAnchorId === null
    ? EMPTY_VISIBILITY
    : { currentAnchorId, visibleMessageIds: visible }
}

/** 在给定位置之后查找首个滚动锚点。
 * @param elements 正文直系元素。
 * @param startIndex 起查索引。
 * @returns 命中的元素或 null。
 */
function findFirstAnchorFrom(elements: HTMLElement[], startIndex: number): HTMLElement | null {
  for (let i = startIndex; i < elements.length; i++) {
    const element = elements[i]
    if (element?.dataset.scrollAnchor === 'true') return element
  }
  return null
}

/** 查找尚未被处理的自动滚动锚点。
 * @param elements 正文直系元素。
 * @param handled 已处理的元素引用。
 * @returns 命中的元素或 null。
 */
function findFirstUnhandledAnchor(
  elements: HTMLElement[],
  handled: WeakSet<HTMLElement>
): HTMLElement | null {
  for (const element of elements) {
    if (element.dataset.scrollAnchor === 'true' && !handled.has(element)) return element
  }
  return null
}

/** 判断新增区间是否有多个锚点。
 * @param elements 正文直系元素。
 * @param startIndex 起查索引。
 * @returns 有两个以上锚点为 true。
 */
function hasMultipleAnchorsFrom(elements: HTMLElement[], startIndex: number): boolean {
  let count = 0
  for (let i = startIndex; i < elements.length; i++) {
    if (elements[i]?.dataset.scrollAnchor === 'true') {
      count += 1
      if (count > 1) return true
    }
  }
  return false
}

/** 查找最后一个滚动锚点。
 * @param elements 正文直系元素。
 * @returns 命中的元素或 null。
 */
function findLastAnchor(elements: HTMLElement[]): HTMLElement | null {
  for (let i = elements.length - 1; i >= 0; i--) {
    const element = elements[i]
    if (element?.dataset.scrollAnchor === 'true') return element
  }
  return null
}

/** 查找与视口相交的第一个已注册消息。
 * @param layout 正文、占位和视口元素。
 * @returns 命中的元素或 null。
 */
function findFirstVisibleMessage({
  content,
  spacer,
  viewport
}: {
  content: HTMLElement
  spacer: HTMLElement | null
  viewport: HTMLElement
}): HTMLElement | null {
  const viewportRect = viewport.getBoundingClientRect()
  for (const child of getMessageChildren(content, spacer)) {
    if (!child.dataset.messageId) continue
    const rect = child.getBoundingClientRect()
    if (rect.bottom > viewportRect.top && rect.top < viewportRect.bottom) return child
  }
  return null
}

// -----------------------------------------------------------------------------
// Engine
// -----------------------------------------------------------------------------

/** 供组件共享的方向状态、元素挂载和滚动操作。 */
export interface MessageScrollerContext {
  /** 正在执行程序滚动时使用的视觉反馈。 */
  autoscrolling: Readonly<ShallowRef<boolean>>
  /** 视口可继续滚动的方向。 */
  scrollable: Readonly<ShallowRef<MessageScrollerScrollable>>
  /** 根据方向派生的 DOM 数据属性，无可滚动方向时省略。 */
  scrollableAttr: ComputedRef<string | undefined>
  /** 当前可见消息与锚点的快照。 */
  visibility: Readonly<ShallowRef<MessageScrollerVisibilityState>>
  /** 注册一个可见快照消费者。 */
  acquireVisibility: () => void
  /** 注销一个消费者。 */
  releaseVisibility: () => void
  /** 响应正文结构变化。 */
  handleContentChange: () => void
  /** 响应正文或视口尺寸变化。 */
  handleResize: () => void
  /** 回到正文末尾。 */
  scrollToEnd: (options?: { behavior?: ScrollBehavior }) => boolean
  /** 按 ID 跳到已注册的消息。 */
  scrollToMessage: (messageId: string, options?: MessageScrollerScrollOptions) => boolean
  /** 回到正文开头。 */
  scrollToStart: (options?: { behavior?: ScrollBehavior }) => boolean
  /** 读取供调用方保存的阅读位置。 */
  readPosition: () => MessageScrollerReadingPosition | undefined
  /** 将视口恢复到调用方提供的位置。 */
  restorePosition: (position: MessageScrollerReadingPosition) => void
  /** 返回仍挂载的原生消息节点，供页面保留键盘焦点。 */
  getMessageElement: (messageId: string) => HTMLElement | undefined
  /** 注册或释放正文容器。 */
  setContentElement: (element: HTMLElement | null) => void
  /** 注册或释放尾部占位。 */
  setSpacerElement: (element: HTMLElement | null) => void
  /** 注册或释放真实视口。 */
  setViewportElement: (element: HTMLElement | null) => void
  /** 设置是否在前插内容时校准锚点。 */
  setPreserveScrollOnPrepend: (value: boolean) => void
  /** 将原生滚动同步给按钮和观察者。 */
  syncAfterScroll: () => void
  /** 停止自动锚定，交还用户控制。 */
  userScrollIntent: () => void
}

/** 以稳定消息 ID 注册实际 DOM，释放时校验元素归属。 */
export type RegisterMessage = (
  messageId: string,
  element: HTMLElement | null,
  previousElement: HTMLElement | null
) => void

/** 仅当前组件树可访问的滚动上下文注入键。 */
const CONTEXT_KEY: InjectionKey<MessageScrollerContext> = Symbol('MessageScrollerContext')
/** 当前正文使用的消息项注册键。 */
const REGISTER_KEY: InjectionKey<RegisterMessage> = Symbol('MessageScrollerRegister')

/** 建立不跨视口共享的滚动状态机。
 * @param props Provider 的实时偏好。
 * @returns 上下文、注册入口及生命周期控制。
 */
function createEngine(props: MessageScrollerProviderProps) {
  /** 读取当前是否跟随末尾。
   * @returns 开启时为 true。
   */
  const autoScroll = () => props.autoScroll ?? false
  /** 读取首次显示正文的默认位置。
   * @returns 配置值，缺省跟随末尾。
   */
  const defaultScrollPosition = () => props.defaultScrollPosition ?? 'end'
  /** 读取滚动边缘判定阈值。
   * @returns CSS px。
   */
  const scrollEdgeThreshold = () => props.scrollEdgeThreshold ?? DEFAULT_SCROLL_EDGE_THRESHOLD
  /** 读取锚点上方保留的阅读高度。
   * @returns CSS px。
   */
  const scrollPreviousItemPeek = () =>
    props.scrollPreviousItemPeek ?? DEFAULT_SCROLL_PREVIOUS_ITEM_PEEK
  /** 读取跳转使用的额外边距。
   * @returns CSS px。
   */
  const scrollMargin = () => props.scrollMargin ?? DEFAULT_SCROLL_MARGIN

  /** 已挂载的原生滚动区域。 */
  let viewport: HTMLElement | null = null
  /** 持有直系消息项的正文容器。 */
  let content: HTMLElement | null = null
  /** 锚点需要时显示的尾部占位。 */
  let spacer: HTMLElement | null = null
  /** 尾部占位前的行间距（CSS px）。 */
  let spacerGap = 0
  /** 当前尾部占位高度（CSS px）。 */
  let spacerHeight = 0
  /** 滚动状态机的当前模式。 */
  let mode: Mode = autoScroll() ? 'following-bottom' : 'free-scrolling'
  /** 持续跟随的流式消息元素。 */
  let streamingTurn: HTMLElement | null = null
  /** 上轮测量的首个正文元素。 */
  let firstItem: HTMLElement | null = null
  /** 上轮测量的直系节点数量。 */
  let itemCount = 0
  /** 上次提交时的纵向坐标（CSS px）。 */
  let lastScrollTop = 0
  /** 默认位置是否已应用。 */
  let defaultScrollPositionApplied = false
  /** 是否保持前插前的阅读锚点。 */
  let preserveScrollOnPrepend = true
  /** 前插前的参考消息及其偏移。 */
  let prependRestore: PrependRestore | null = null
  /** 等待目标挂载后处理的跳转。 */
  let pendingScrollToMessage: PendingScrollToMessage | null = null
  /** 正文逐步挂载时沿用原阅读锚点，直到用户主动滚动。 */
  let readingRestore: MessageScrollerReadingPosition | null = null
  /** 滚动方向同步占用的动画帧。 */
  let stateFrame: number | null = null
  /** 可见性同步占用的动画帧。 */
  let visibilityFrame: number | null = null
  /** 延迟跳转占用的动画帧。 */
  let pendingScrollFrame: number | null = null
  /** 自动滚动反馈的计时器。 */
  let autoscrollingTimeout: number | null = null
  /** 有消费者时才启用的可见性观察者。 */
  let visibilityObserver: IntersectionObserver | null = null
  /** 当前可见性订阅数。 */
  let visibilityConsumers = 0
  /** 按稳定消息 ID 保存当前已挂载的元素。 */
  const messageElements = new Map<string, HTMLElement>()
  /** 已与视口相交的消息 ID。 */
  const visibleMessageIds = new Set<string>()
  /** 已按新增消息处理过的锚点元素。 */
  const handledScrollAnchors = new WeakSet<HTMLElement>()

  /** 当前是否在自动滚动反馈期间。 */
  const autoscrolling = shallowRef(false)
  /** 供滚动按钮消费的可滚动方向。 */
  const scrollable = shallowRef<MessageScrollerScrollable>(EMPTY_SCROLLABLE)
  /** 供调用方消费的可见消息快照。 */
  const visibility = shallowRef<MessageScrollerVisibilityState>(EMPTY_VISIBILITY)
  /** 用于视觉状态的可滚动方向属性。 */
  const scrollableAttr = computed(() => {
    const attr = [scrollable.value.start && 'start', scrollable.value.end && 'end']
      .filter(Boolean)
      .join(' ')
    return attr || undefined
  })

  // --- scroll-state commit / visibility scheduling ---------------------------

  /** 根据真实滚动方向与页尾状态更新跟随模式。
   * @param next 当前可滚动方向。
   */
  function updateModeFromScroll(next: MessageScrollerScrollable) {
    const scrollTop = viewport?.scrollTop ?? 0
    const scrolledUp = scrollTop < lastScrollTop - SCROLL_EPSILON
    lastScrollTop = scrollTop
    if (autoScroll() && !next.end && mode !== 'settling-jump' && mode !== 'anchored-to-message') {
      mode = 'following-bottom'
    } else if (mode === 'following-bottom' && next.end && scrolledUp && !autoscrolling.value) {
      mode = 'free-scrolling'
    }
  }

  /** 测量视口并在方向实际变化时更新响应式状态。 */
  function commitScrollState() {
    const measured = computeScrollable({
      content,
      scrollEdgeThreshold: scrollEdgeThreshold(),
      spacer,
      viewport
    })
    updateModeFromScroll(measured)
    const next = mode === 'following-bottom' ? { ...measured, end: false } : measured
    if (!scrollableEqual(scrollable.value, next)) scrollable.value = next
  }

  /** 每帧最多提交一次方向状态。 */
  function scheduleStateCommit() {
    if (stateFrame === null) {
      stateFrame = window.requestAnimationFrame(() => {
        stateFrame = null
        commitScrollState()
      })
    }
  }

  /** 有使用方时合并每帧可见性计算。 */
  function scheduleVisibilitySync() {
    if (visibilityConsumers === 0) return
    if (visibilityFrame === null) {
      visibilityFrame = window.requestAnimationFrame(() => {
        visibilityFrame = null
        if (visibilityConsumers > 0) {
          const next = computeVisibility({
            content,
            scrollMargin: scrollMargin(),
            scrollPreviousItemPeek: scrollPreviousItemPeek(),
            spacer,
            viewport,
            visibleMessageIds
          })
          if (!visibilityEqual(visibility.value, next)) visibility.value = next
        }
      })
    }
  }

  // --- imperative scroll primitives ------------------------------------------

  /** 切换自动滚动反馈并在短暂空闲后复位。
   * @param active 是否显示自动滚动状态。
   */
  function setAutoscrolling(active: boolean) {
    if (autoscrollingTimeout !== null) {
      window.clearTimeout(autoscrollingTimeout)
      autoscrollingTimeout = null
    }
    if (autoscrolling.value !== active) {
      autoscrolling.value = active
      commitScrollState()
    }
    if (active) {
      autoscrollingTimeout = window.setTimeout(() => {
        autoscrollingTimeout = null
        autoscrolling.value = false
        commitScrollState()
      }, AUTOSCROLLING_TIMEOUT)
    }
  }

  /** 更新尾部占位并在高度为零时隐藏。
   * @param height 内容需要的额外 CSS px。
   */
  function setSpacerHeight(height: number) {
    if (!spacer) return
    const next = Math.max(0, Math.ceil(height))
    if (spacerHeight !== next) {
      spacerHeight = next
      spacer.hidden = next === 0
      spacer.style.height = `${next}px`
      spacer.style.marginTop = next > 0 ? `${-spacerGap}px` : ''
    }
  }

  /** 使用原生 API 滚动并安排状态同步。
   * @param top 目标 CSS px。
   * @param options 滚动行为与是否显示自动滚动反馈。
   */
  function scrollTo(
    top: number,
    {
      behavior = 'auto',
      autoscrolling: isAutoscrolling = false
    }: { behavior?: ScrollBehavior; autoscrolling?: boolean } = {}
  ) {
    if (!viewport) return
    const target = Math.max(0, top)
    if (Math.abs(viewport.scrollTop - target) <= SCROLL_EPSILON) {
      viewport.scrollTop = target
      commitScrollState()
      return
    }
    if (isAutoscrolling) setAutoscrolling(true)
    viewport.scrollTo({ top: target, behavior })
    scheduleStateCommit()
  }

  /** 回到当前正文开头并解除原锚点。
   * @param options 可选的原生滚动行为。
   * @returns 视口已挂载并完成发起时为 true。
   */
  function scrollToStart({ behavior = 'auto' }: { behavior?: ScrollBehavior } = {}): boolean {
    if (!viewport) return false
    readingRestore = null
    setSpacerHeight(0)
    streamingTurn = null
    mode = 'free-scrolling'
    scrollTo(0, { behavior })
    scheduleVisibilitySync()
    return true
  }

  /** 回到当前正文末尾并恢复适用的跟随模式。
   * @param options 可选的原生滚动行为。
   * @returns 视口已挂载并完成发起时为 true。
   */
  function scrollToEnd({ behavior = 'auto' }: { behavior?: ScrollBehavior } = {}): boolean {
    if (!viewport) return false
    readingRestore = null
    setSpacerHeight(0)
    streamingTurn = null
    mode = autoScroll() ? 'following-bottom' : 'free-scrolling'
    scrollTo(maxScrollTop(viewport), { autoscrolling: true, behavior })
    scheduleVisibilitySync()
    return true
  }

  /** 将指定正文元素按选定方式放入视口。
   * @param element 已挂载的目标消息。
   * @param options 对齐、滚动方式和边距。
   * @param anchor 是否为上方保留阅读空间。
   * @returns 元素属于当前正文时为 true。
   */
  function scrollToElement(
    element: HTMLElement,
    {
      align = 'start',
      behavior = 'auto',
      scrollMargin: margin = scrollMargin()
    }: MessageScrollerScrollOptions = {},
    { keepPreviousPeek = false }: { keepPreviousPeek?: boolean } = {}
  ): boolean {
    if (!content || !viewport || !content.contains(element)) return false
    const targetScrollTop = computeScrollTopForElement({
      align,
      element,
      scrollMargin: keepPreviousPeek ? margin + scrollPreviousItemPeek() : margin,
      spacer,
      viewport
    })
    setSpacerHeight(
      computeSpacerHeight({
        content,
        scrollTop: targetScrollTop,
        spacer,
        viewport
      })
    )
    prependRestore = { element, viewportTop: getRelativeTop(element, viewport) }
    mode = keepPreviousPeek ? 'anchored-to-message' : 'settling-jump'
    streamingTurn = keepPreviousPeek ? element : null
    scrollTo(targetScrollTop, { behavior })
    scheduleVisibilitySync()
    return true
  }

  /** 重新对齐正在流式呈现的锚点。
   * @returns 成功对齐时为 true。
   */
  function reanchorToAnchoredMessage(): boolean {
    if (!streamingTurn || !streamingTurn.isConnected || mode !== 'anchored-to-message') return false
    return scrollToElement(streamingTurn, { align: 'start' }, { keepPreviousPeek: true })
  }

  /** 定位已注册的消息，初次挂载期间可暂存请求。
   * @param messageId 稳定消息 ID。
   * @param options 对齐、边距和滚动行为。
   * @returns 当前已处理或正在等待注册时为 true。
   */
  function scrollToMessage(messageId: string, options?: MessageScrollerScrollOptions): boolean {
    readingRestore = null
    const element = messageElements.get(messageId)
    if (element) {
      defaultScrollPositionApplied = true
      if (scrollToElement(element, options)) {
        pendingScrollToMessage = null
        return true
      }
      pendingScrollToMessage = { messageId, options }
      return true
    }
    if (itemCount === 0) {
      pendingScrollToMessage = { messageId, options }
      defaultScrollPositionApplied = true
      return true
    }
    return false
  }

  /** 读取当前视口位置，用于隐藏、切换会话或重新读取同一页。
   * @returns 可恢复的消息锚点及像素偏移；尚未挂载时为 undefined。
   */
  function readPosition(): MessageScrollerReadingPosition | undefined {
    if (readingRestore) return readingRestore
    if (!content || !viewport) return undefined
    const first = findFirstVisibleMessage({ content, spacer, viewport })
    const id = first?.dataset.messageId
    return {
      top: viewport.scrollTop,
      atEnd: !computeScrollable({
        content,
        viewport,
        spacer,
        scrollEdgeThreshold: scrollEdgeThreshold()
      }).end,
      anchor: first && id ? { id, offset: getRelativeTop(first, viewport) } : undefined
    }
  }

  /** 正文进入和尺寸改变后重新校准，补偿延迟渲染的 Markdown 或图片。
   * @returns 已有阅读位置需要保持时为 true。
   */
  function applyReadingRestore(): boolean {
    if (!readingRestore || !viewport) return false
    const { anchor, top } = readingRestore
    const element = anchor ? messageElements.get(anchor.id) : undefined
    const target =
      element && anchor && content?.contains(element)
        ? getElementOffsetTop(element, viewport) - anchor.offset
        : top
    scrollTo(Math.min(target, maxScrollTop(viewport)))
    return true
  }

  /** 恢复已存位置，旧业务页继续处理游标和焦点。
   * @param position 由 readPosition 取得的锚点或调用方指定的页边界。
   */
  function restorePosition(position: MessageScrollerReadingPosition): void {
    defaultScrollPositionApplied = true
    pendingScrollToMessage = null
    prependRestore = null
    if (position.atEnd) {
      scrollToEnd()
      return
    }
    streamingTurn = null
    setSpacerHeight(0)
    mode = 'free-scrolling'
    readingRestore = position
    applyReadingRestore()
  }

  /** 尝试应用等待注册的消息跳转。
   * @returns 成功定位时为 true。
   */
  function flushPendingScrollToMessage(): boolean {
    if (!pendingScrollToMessage) return false
    const element = messageElements.get(pendingScrollToMessage.messageId)
    if (!element || !scrollToElement(element, pendingScrollToMessage.options)) return false
    pendingScrollToMessage = null
    defaultScrollPositionApplied = true
    return true
  }

  // --- prepend preservation --------------------------------------------------

  /** 前插内容后校准旧锚点的原视口位置。
   * @returns 存在且已校准时为 true。
   */
  function applyPrependRestore(): boolean {
    if (!prependRestore || !viewport || !prependRestore.element.isConnected) return false
    const delta = getRelativeTop(prependRestore.element, viewport) - prependRestore.viewportTop
    if (Math.abs(delta) <= SCROLL_EPSILON) return false
    viewport.scrollTop += delta
    prependRestore.viewportTop = getRelativeTop(prependRestore.element, viewport)
    scheduleStateCommit()
    scheduleVisibilitySync()
    return true
  }

  /** 记录当前首个可见消息及其相对位置。 */
  function capturePrependAnchor() {
    if (!content || !viewport) {
      prependRestore = null
      return
    }
    const element = findFirstVisibleMessage({ content, spacer, viewport })
    prependRestore = element ? { element, viewportTop: getRelativeTop(element, viewport) } : null
  }

  /** 在下一帧处理尚未挂载的定位。 */
  function schedulePrependFlush() {
    if (pendingScrollFrame === null) {
      pendingScrollFrame = window.requestAnimationFrame(() => {
        pendingScrollFrame = null
        if (flushPendingScrollToMessage()) capturePrependAnchor()
      })
    }
  }

  // --- default scroll position -----------------------------------------------

  /** 首次挂载时移动到配置的默认位置。
   * @returns 默认位置已应用时为 true。
   */
  function applyDefaultScrollPosition(): boolean {
    if (defaultScrollPositionApplied || itemCount === 0) return false
    const position = defaultScrollPosition()
    let applied = false
    if (position === 'last-anchor') {
      const lastAnchor =
        content && viewport ? findLastAnchor(getMessageChildren(content, spacer)) : null
      if (!content || !viewport || !lastAnchor) {
        applied = scrollToEnd({ behavior: 'auto' })
      } else {
        const anchorOffset = getElementOffsetTop(lastAnchor, viewport)
        const contentHeight = measureContentHeight({ content, spacer, viewport })
        applied =
          contentHeight - anchorOffset <= viewport.clientHeight
            ? scrollToEnd({ behavior: 'auto' })
            : scrollToElement(lastAnchor, { align: 'start' }, { keepPreviousPeek: true })
      }
    } else {
      applied =
        position === 'end' ? scrollToEnd({ behavior: 'auto' }) : scrollToStart({ behavior: 'auto' })
    }
    if (applied) {
      defaultScrollPositionApplied = true
      return true
    }
    return false
  }

  // --- content / resize handling ---------------------------------------------

  /** 协调新消息、原锚点和末尾跟随的优先级。
   * @param children 当前正文直系元素。
   * @param previousCount 变更前的元素数量。
   * @param previousFirst 变更前的首个元素。
   */
  function applyContentChange(
    children: HTMLElement[],
    previousCount: number,
    previousFirst: HTMLElement | null
  ) {
    if (applyReadingRestore()) return
    if (flushPendingScrollToMessage()) return
    if (previousCount === 0) {
      if (
        applyDefaultScrollPosition() ||
        (children.length > 0 && autoScroll() && scrollToEnd({ behavior: 'auto' }))
      ) {
        return
      }
      commitScrollState()
      scheduleVisibilitySync()
      return
    }
    const previousIndex = previousFirst ? children.indexOf(previousFirst) : -1
    if (preserveScrollOnPrepend && previousIndex > 0) {
      applyPrependRestore()
      return
    }
    if (children.length > previousCount) {
      const anchor = findFirstAnchorFrom(children, previousCount)
      if (anchor) {
        if (
          autoScroll() &&
          mode === 'following-bottom' &&
          hasMultipleAnchorsFrom(children, previousCount)
        ) {
          scrollToEnd({ behavior: 'auto' })
          return
        }
        scrollToElement(anchor, { align: 'start' }, { keepPreviousPeek: true })
        handledScrollAnchors.add(anchor)
        return
      }
    }
    if (children.length === previousCount) {
      const anchor = findFirstUnhandledAnchor(children, handledScrollAnchors)
      if (anchor) {
        scrollToElement(anchor, { align: 'start' }, { keepPreviousPeek: true })
        handledScrollAnchors.add(anchor)
        return
      }
    }
    if (mode === 'following-bottom' && autoScroll()) {
      scrollToEnd({ behavior: 'auto' })
    } else {
      commitScrollState()
      scheduleVisibilitySync()
    }
  }

  /** 正文结构变动后测量并应用滚动策略。 */
  function handleContentChange() {
    if (!content) return
    const children = getMessageChildren(content, spacer)
    const previousCount = itemCount
    const previousFirst = firstItem
    itemCount = children.length
    firstItem = children[0] ?? null

    applyContentChange(children, previousCount, previousFirst)
    capturePrependAnchor()
  }

  /** 尺寸变化时优先恢复阅读位置、跟随末尾或重新对齐锚点。 */
  function handleResize() {
    if (applyReadingRestore()) return
    if (mode === 'following-bottom' && autoScroll()) {
      scrollToEnd({ behavior: 'auto' })
      return
    }
    const previousSpacerHeight = spacerHeight
    if (reanchorToAnchoredMessage()) {
      // The reply streaming below the anchor consumes the tail spacer as it
      // grows. Once the last of it is gone the reply has filled the viewport
      // and the reader is genuinely at the live edge, so autoScroll hands off
      // from the anchor hold to following the bottom. Requiring the >0 → 0
      // transition keeps a turn taller than the viewport (placed with no
      // spacer) held instead of yanked to the end.
      if (autoScroll() && previousSpacerHeight > 0 && spacerHeight === 0)
        scrollToEnd({ behavior: 'auto' })
      return
    }
    scheduleStateCommit()
    scheduleVisibilitySync()
  }

  // --- visibility observation ------------------------------------------------

  /** 在有可见性订阅时开启视口观察。 */
  function observeVisibility() {
    if (!viewport || visibilityConsumers === 0) return
    if (typeof IntersectionObserver === 'undefined') {
      scheduleVisibilitySync()
      return
    }
    if (!visibilityObserver) {
      visibilityObserver = new IntersectionObserver(
        (entries) => {
          for (const entry of entries) {
            const messageId = (entry.target as HTMLElement).dataset.messageId
            if (!messageId) continue
            if (entry.isIntersecting) visibleMessageIds.add(messageId)
            else visibleMessageIds.delete(messageId)
          }
          scheduleVisibilitySync()
        },
        {
          root: viewport,
          rootMargin: `${-(scrollMargin() + scrollPreviousItemPeek())}px 0px 0px 0px`,
          threshold: [0, 0.01, 0.5, 1]
        }
      )
    }
    messageElements.forEach((element) => {
      visibilityObserver?.observe(element)
    })
    scheduleVisibilitySync()
  }

  /** 停止可见性观察并清除旧快照。 */
  function unobserveVisibility() {
    if (visibilityFrame !== null) {
      window.cancelAnimationFrame(visibilityFrame)
      visibilityFrame = null
    }
    visibilityObserver?.disconnect()
    visibilityObserver = null
    visibleMessageIds.clear()
    if (!visibilityEqual(visibility.value, EMPTY_VISIBILITY)) visibility.value = EMPTY_VISIBILITY
  }

  /** 增加可见性订阅，首个订阅者启动观察。 */
  function acquireVisibility() {
    visibilityConsumers += 1
    if (visibilityConsumers === 1) observeVisibility()
  }

  /** 移除可见性订阅，最后一个订阅者释放观察。 */
  function releaseVisibility() {
    visibilityConsumers -= 1
    if (visibilityConsumers === 0) unobserveVisibility()
  }

  /** 登记消息元素，并忽略旧元素延迟发出的注销。
   * @param messageId 稳定消息 ID。
   * @param element 新元素，注销时为空。
   * @param previousElement 只有匹配当前注册时才删除。
   */
  const registerMessage: RegisterMessage = (messageId, element, previousElement) => {
    if (element) {
      messageElements.set(messageId, element)
      visibilityObserver?.observe(element)
      scheduleVisibilitySync()
      if (pendingScrollToMessage?.messageId === messageId) schedulePrependFlush()
      return
    }
    if (previousElement && messageElements.get(messageId) === previousElement) {
      messageElements.delete(messageId)
      visibleMessageIds.delete(messageId)
      visibilityObserver?.unobserve(previousElement)
      scheduleVisibilitySync()
    }
  }

  // --- user intent + element setters -----------------------------------------

  /** 收到手动滚动意图时释放阅读锚点及自动跟随。 */
  function userScrollIntent() {
    readingRestore = null
    if (mode === 'following-bottom' || mode === 'anchored-to-message' || mode === 'settling-jump') {
      streamingTurn = null
      mode = 'free-scrolling'
    }
  }

  /** 绑定原生视口并尝试连接可见性观察。
   * @param element 真实元素，卸载时为空。
   */
  function setViewportElement(element: HTMLElement | null) {
    viewport = element
    // A visibility consumer may have subscribed before the viewport mounted,
    // in which case observeVisibility() bailed out. Retry now it exists.
    if (element) observeVisibility()
  }

  /** 绑定正文供滚动引擎度量。
   * @param element 真实正文，卸载时为空。
   */
  function setContentElement(element: HTMLElement | null) {
    content = element
  }

  /** 绑定尾部占位并读取与相邻行的间距。
   * @param element 真实占位，卸载时为空。
   */
  function setSpacerElement(element: HTMLElement | null) {
    spacer = element
    spacerGap = getRowGap(element?.parentElement ?? null)
  }

  /** 配置是否在前插内容时恢复原锚点。
   * @param value 开启时为 true。
   */
  function setPreserveScrollOnPrepend(value: boolean) {
    preserveScrollOnPrepend = value
  }

  /** 读取滚动完成后的方向、可见消息和前插锚点。 */
  function syncAfterScroll() {
    commitScrollState()
    scheduleVisibilitySync()
    capturePrependAnchor()
  }

  /** 跟随偏好改变时更新方向，适用时重新对齐页尾。 */
  function onAutoScrollChange() {
    if (autoScroll() && mode === 'following-bottom' && itemCount > 0) {
      scrollToEnd({ behavior: 'auto' })
      return
    }
    commitScrollState()
  }

  /** 释放动画帧、计时器与可见性观察者。 */
  function destroy() {
    if (stateFrame !== null) {
      window.cancelAnimationFrame(stateFrame)
      stateFrame = null
    }
    if (visibilityFrame !== null) {
      window.cancelAnimationFrame(visibilityFrame)
      visibilityFrame = null
    }
    if (autoscrollingTimeout !== null) {
      window.clearTimeout(autoscrollingTimeout)
      autoscrollingTimeout = null
    }
    if (pendingScrollFrame !== null) {
      window.cancelAnimationFrame(pendingScrollFrame)
      pendingScrollFrame = null
    }
    visibilityObserver?.disconnect()
    visibilityObserver = null
  }

  const context: MessageScrollerContext = {
    autoscrolling,
    scrollable,
    scrollableAttr,
    visibility,
    acquireVisibility,
    releaseVisibility,
    handleContentChange,
    handleResize,
    scrollToEnd,
    scrollToMessage,
    scrollToStart,
    readPosition,
    restorePosition,
    getMessageElement: (messageId) => messageElements.get(messageId),
    setContentElement,
    setSpacerElement,
    setViewportElement,
    setPreserveScrollOnPrepend,
    syncAfterScroll,
    userScrollIntent
  }

  return {
    context,
    registerMessage,
    applyDefaultScrollPosition,
    onAutoScrollChange,
    destroy
  }
}

// -----------------------------------------------------------------------------
// Provider wiring (provide/inject)
// -----------------------------------------------------------------------------

/** 在 Vue 组件作用域创建并提供官方滚动引擎。
 * @param props Provider 的滚动配置。
 * @returns 当前视口的上下文及生命周期入口。
 */
export function provideMessageScroller(props: MessageScrollerProviderProps) {
  const engine = createEngine(props)
  provide(CONTEXT_KEY, engine.context)
  provide(REGISTER_KEY, engine.registerMessage)

  watch(
    () => props.autoScroll ?? false,
    () => engine.onAutoScrollChange()
  )

  onMounted(() => {
    engine.applyDefaultScrollPosition()
    // The viewport element attaches in MessageScrollerViewport's onMounted,
    // after MessageScrollerContent ran its initial handleContentChange without
    // it. Re-sync now that every element is wired up.
    engine.context.syncAfterScroll()
  })

  onScopeDispose(() => engine.destroy())

  return engine
}

/** 读取祖先滚动上下文。
 * @returns 当前视口的控制和状态。
 * @throws 调用方不在消息滚动上下文内。
 */
export function useMessageScrollerContext(): MessageScrollerContext {
  const context = inject(CONTEXT_KEY, null)
  if (!context) throw new Error('useMessageScroller must be used within a MessageScroller.')
  return context
}

/** 读取祖先消息注册器。
 * @returns 当前滚动区的注册与释放入口。
 * @throws 调用方不在消息滚动上下文内。
 */
export function useMessageScrollerRegister(): RegisterMessage {
  const register = inject(REGISTER_KEY, null)
  if (!register) throw new Error('MessageScrollerItem must be used within a MessageScroller.')
  return register
}

// -----------------------------------------------------------------------------
// Public composables
// -----------------------------------------------------------------------------

/** 获取当前视口的跳转及阅读位置操作。
 * @returns 已绑定到当前视口的方法集合。
 * @throws 调用方不在消息滚动上下文内。
 */
export function useMessageScroller() {
  const { scrollToEnd, scrollToMessage, scrollToStart, readPosition, restorePosition } =
    useMessageScrollerContext()
  return { scrollToEnd, scrollToMessage, scrollToStart, readPosition, restorePosition }
}

/** 订阅当前视口的可滚动方向。
 * @returns 首尾方向的只读响应式标志。
 * @throws 调用方不在消息滚动上下文内。
 */
export function useMessageScrollerScrollable(): Ref<MessageScrollerScrollable> {
  const { scrollable } = useMessageScrollerContext()
  return computed(() => scrollable.value)
}

/** 订阅视口可见性，随消费者作用域释放。
 * @returns 当前可见消息及锚点的只读快照。
 * @throws 调用方不在消息滚动上下文内。
 */
export function useMessageScrollerVisibility(): Ref<MessageScrollerVisibilityState> {
  const { acquireVisibility, releaseVisibility, visibility } = useMessageScrollerContext()
  acquireVisibility()
  if (getCurrentScope()) onScopeDispose(releaseVisibility)
  return computed(() => visibility.value)
}

export { SCROLL_KEYS }
