<script setup lang="ts">
/** Agent 对话与 Skill 创建共用的正文输入。v-model 受控，Enter 请求发送，Shift+Enter 和输入法组合键保留原行为。继承文本框属性并公开 focus()。
 * @example
 * import ConversationTextInput from '@/components/business/conversation/ConversationTextInput.vue'
 * // <ConversationTextInput v-model="draft" aria-label="消息" @send="send" />
 */
import { useTemplateRef } from 'vue'
import { InputGroupTextarea } from '@/components/ui/input-group'

/** 父级管理的正文。 */
const text = defineModel<string>({ required: true })
/** 父级根据当前轮次或可用连接决定是否发送。 */
const emit = defineEmits<{ /** Enter 已请求发送当前正文。 */ send: [] }>()
/** 原生文本域的组件引用。 */
const field = useTemplateRef('field')

/** 拦截标准发送键，保留输入法与多行输入。
 * @param event 原生键盘事件。
 */
function enter(event: KeyboardEvent): void {
  if (event.isComposing || event.shiftKey) return
  event.preventDefault()
  emit('send')
}

/** 将焦点定位到实际输入元素。 */
function focus(): void {
  const element = field.value?.$el
  if (element instanceof HTMLTextAreaElement) element.focus()
}

defineExpose({ focus })
</script>

<template>
  <InputGroupTextarea ref="field" v-model="text" @keydown.enter="enter" />
</template>
