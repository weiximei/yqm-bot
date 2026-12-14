<script setup lang="ts">
/** Bot 和 Agent 共用的纯文本代码展示，按需高亮已知语言。
 * @example <ReplyCodeBlock :code="log" label="命令日志" wrap follow-output />
 */
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import {
  CodeBlock,
  CodeBlockActions,
  CodeBlockContent,
  CodeBlockCopyButton,
  CodeBlockHeader,
  CodeBlockLine,
  CodeBlockTitle,
  CodeBlockToken,
  type HighlightedToken
} from '@/components/ui/code-block'

/** 单个代码片段或工具输出，由调用方完整提供。 */
const props = defineProps<{
  /** 已从回复中提取的纯文本，包含原始换行。 */ code: string
  /** 可选围栏语言，只用于标题和选择本地高亮器。 */ language?: string
  /** 自定义标题，省略时使用语言或「代码」。 */ label?: string
  /** 工具输出使用紧凑换行布局，Markdown 代码默认可横向滚动。 */ wrap?: boolean
  /** 实时日志在用户停留于末尾时维持滚动位置，默认关闭。 */ followOutput?: boolean
}>()

/** 包含可滚动预格式化区域的 Code Block 组件。 */
const block = useTemplateRef('block')
/** 已匹配当前正文的高亮结果，无结果时直接显示纯文本。 */
const highlighted = shallowRef<HighlightedToken[][] | null>(null)
/** 长输出直接用原生预格式化文本，避免为大量行挂载单独节点。 */
const lineNumbers = computed(() => !props.wrap && props.code.split('\n', 151).length <= 150)

/** 读取已挂载的内容滚动区域，组件销毁时返回空值。
 * @returns 可滚动的内容元素。
 */
function outputArea(): HTMLElement | null {
  const root: unknown = block.value?.$el
  return root instanceof HTMLElement ? root.querySelector('pre') : null
}

watch(
  [() => props.code, () => props.followOutput],
  async ([, follow], _, onCleanup) => {
    if (!follow) return
    const previous = outputArea()
    if (previous && previous.scrollHeight - previous.scrollTop - previous.clientHeight > 16) return
    let current = true
    onCleanup(() => (current = false))
    await nextTick()
    const output = current ? outputArea() : null
    if (output) output.scrollTop = output.scrollHeight
  },
  { immediate: true }
)

watch(
  [() => props.code, () => props.language],
  async ([code, language], _, onCleanup) => {
    highlighted.value = null
    if (!language) return
    let current = true
    onCleanup(() => (current = false))
    try {
      const { highlightCode } = await import('@/components/ui/code-block/highlighter')
      if (!current) return
      const lines = await highlightCode(code.replace(/\n$/, ''), language)
      if (current) highlighted.value = lines
    } catch {
      // 语法文件不可用时，正文与复制均可通过纯文本路径继续使用。
      if (current) highlighted.value = null
    }
  },
  { immediate: true }
)
</script>

<template>
  <CodeBlock ref="block" :size="wrap ? 'sm' : 'default'">
    <CodeBlockHeader>
      <CodeBlockTitle>{{ label || language || '代码' }}</CodeBlockTitle>
      <CodeBlockActions><CodeBlockCopyButton :value="code" /></CodeBlockActions>
    </CodeBlockHeader>
    <CodeBlockContent
      :wrap="wrap"
      :line-numbers="lineNumbers"
      :class="wrap ? 'max-h-64' : undefined"
    >
      <template v-if="highlighted">
        <CodeBlockLine v-for="(line, index) in highlighted" :key="index">
          <CodeBlockToken v-for="(token, position) in line" :key="position" :token="token" />
        </CodeBlockLine>
      </template>
      <template v-else>{{ code }}</template>
    </CodeBlockContent>
  </CodeBlock>
</template>
