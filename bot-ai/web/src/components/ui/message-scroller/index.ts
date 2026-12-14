/**
 * Message Scroller 来自 shadcn-vue new-york-v4 注册表。先提供上下文，再用视口和消息项组合。
 * @example
 * import { MessageScrollerProvider, MessageScroller, MessageScrollerViewport } from '@/components/ui/message-scroller'
 * // 模板：<MessageScrollerProvider auto-scroll><MessageScroller><MessageScrollerViewport>正文</MessageScrollerViewport></MessageScroller></MessageScrollerProvider>
 */
export { default as MessageScroller } from './MessageScroller.vue'
export { default as MessageScrollerButton } from './MessageScrollerButton.vue'
export { default as MessageScrollerContent } from './MessageScrollerContent.vue'
export { default as MessageScrollerItem } from './MessageScrollerItem.vue'
export { default as MessageScrollerProvider } from './MessageScrollerProvider.vue'
export { default as MessageScrollerViewport } from './MessageScrollerViewport.vue'

export type {
  MessageScrollerButtonDirection,
  MessageScrollerDefaultScrollPosition,
  MessageScrollerProviderProps,
  MessageScrollerReadingPosition,
  MessageScrollerScrollable,
  MessageScrollerScrollAlign,
  MessageScrollerScrollOptions,
  MessageScrollerVisibilityState
} from './useMessageScroller'

export {
  provideMessageScroller,
  useMessageScroller,
  useMessageScrollerScrollable,
  useMessageScrollerVisibility
} from './useMessageScroller'
