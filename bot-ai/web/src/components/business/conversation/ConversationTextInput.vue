<script setup lang="ts">
/** 工作台与 Skill 创建共用的正文输入。v-model 受控，发送快捷键由调用方配置，文本框原生事件继续向外透传。
 * 调用方处理 send、附件与领域动作，可用 focus() 恢复输入位置；组件不持久化草稿或提交请求。
 * @example
 * import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
 * // <ConversationTextInput v-model="draft" aria-label="消息" @send="send" />
 */
import { useTemplateRef } from 'vue'
import { InputGroupTextarea } from '@/components/ui/input-group'

/** 父级管理的正文。 */
const text = defineModel<string>({ required: true })
/** 由所在输入区选择适合的提交习惯。 */
const props = withDefaults(
  defineProps<{
    /** 默认 Enter 请求发送；关闭时 Enter 换行，Ctrl/Cmd+Enter 请求发送。 */
    sendOnEnter?: boolean
  }>(),
  { sendOnEnter: true }
)
/** 父级根据当前轮次或可用连接决定是否发送。 */
const emit = defineEmits<{ /** 当前快捷键已请求发送正文。 */ send: [] }>()
/** 原生文本域的组件引用。 */
const field = useTemplateRef('field')

/** 处理发送快捷键，保留输入法、换行与调用方已处理的补全键。
 * @param event 原生键盘事件。
 */
function enter(event: KeyboardEvent): void {
  if (event.defaultPrevented || event.isComposing || event.keyCode === 229 || event.shiftKey) return
  if (!props.sendOnEnter && !event.ctrlKey && !event.metaKey) return
  event.preventDefault()
  emit('send')
}

/** 将焦点定位到实际输入元素。
 * @param options 原生焦点选项，供调用方保留当前滚动位置。
 */
function focus(options?: FocusOptions): void {
  const element = field.value?.$el
  if (element instanceof HTMLTextAreaElement) element.focus(options)
}

defineExpose({ focus })
</script>

<template>
  <InputGroupTextarea ref="field" v-model="text" @keydown.enter="enter" />
</template>
