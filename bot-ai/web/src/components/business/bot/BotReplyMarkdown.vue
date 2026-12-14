<script setup lang="ts">
/** Bot 与 Agent 共用的模型回复。先清理 Markdown，再渲染语义标签及官方 Code Block。 */
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import { createTextVNode, h, onBeforeUnmount, shallowRef, watch, type VNode } from 'vue'
import ReplyCodeBlock from './ReplyCodeBlock.vue'

/** 调用方提供历史或增量正文。 */
const props = defineProps<{
  /** Go 返回的历史正文或流式回复，始终视为不可信输入。 */ text: string
}>()

/** 浏览器可呈现的 Markdown 标记，排除图片、表单、嵌入及其他可加载资源的标记。 */
const markdownTags = [
  'a',
  'b',
  'blockquote',
  'br',
  'code',
  'dd',
  'del',
  'details',
  'div',
  'dl',
  'dt',
  'em',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'hr',
  'i',
  'kbd',
  'li',
  'mark',
  'ol',
  'p',
  'pre',
  's',
  'span',
  'strong',
  'sub',
  'summary',
  'sup',
  'table',
  'tbody',
  'td',
  'th',
  'thead',
  'tr',
  'u',
  'ul'
]
/** 原有 Markdown 属性及清理后补充的链接行为，其他属性不进入 Vue。 */
const renderedAttributes = new Set([
  'href',
  'title',
  'start',
  'colspan',
  'rowspan',
  'target',
  'rel'
])
/** 尚未渲染为 undefined，失败为 null，成功为已清理的 Vue 节点。 */
const content = shallowRef<VNode[] | null>()
/** 每个回复最多一个节流任务，流式更新只重算变更的回复。 */
let timer: ReturnType<typeof setTimeout> | undefined

/** 将已净化的 DOM 节点转换成 Vue 节点，保留列表或引用内的代码块位置。
 * @param node 来自 DOMPurify 的文字或元素。
 * @param key 当前同级节点的位置，用于流式更新同一段落。
 * @returns 对应该位置的 Vue 节点；注释等非可见节点省略。
 */
function renderNode(node: ChildNode, key: number): VNode | null {
  if (node instanceof Text) return createTextVNode(node.data)
  if (!(node instanceof HTMLElement)) return null

  const code = node.firstElementChild
  if (node.localName === 'pre' && node.childNodes.length === 1 && code?.localName === 'code') {
    // class 只用于读取语言，模型提供的类名从不传入实际 DOM。
    const language = /^language-([\w.+#-]{1,32})(?:\s|$)/.exec(code.className)?.[1]
    return h(ReplyCodeBlock, { key, code: code.textContent ?? '', language })
  }

  const attributes = Object.fromEntries(
    Array.from(node.attributes)
      .filter(({ name }) => renderedAttributes.has(name))
      .map(({ name, value }) => [name, value])
  )
  return h(node.localName, { ...attributes, key }, renderNodes(node.childNodes))
}

/** 将一组已净化节点按原有次序转换为可渲染内容。
 * @param children 已清理的根片段或元素的子节点。
 * @returns 保留可见文本、标签和代码组件的 Vue 节点。
 */
function renderNodes(children: NodeListOf<ChildNode>): VNode[] {
  return Array.from(children, renderNode).filter((node) => node !== null)
}

/** 把转换后的节点渲染进 Markdown 容器，加载和降级由外层模板处理。
 * @returns 包含清理后正文的 Vue 容器。
 */
function MarkdownBody(): VNode {
  return h('div', { class: 'bot-runtime-markdown' }, content.value ?? [])
}

/** 解析回复并约束网页链接，失败时由 Vue 以纯文本显示。 */
function renderReply(): void {
  timer = undefined
  try {
    const fragment = DOMPurify.sanitize(marked.parse(props.text, { async: false }), {
      ALLOWED_TAGS: markdownTags,
      ALLOWED_ATTR: ['href', 'title', 'start', 'colspan', 'rowspan', 'class'],
      ALLOW_DATA_ATTR: false,
      ALLOW_ARIA_ATTR: false,
      ALLOWED_URI_REGEXP: /^https?:\/\//i,
      RETURN_DOM_FRAGMENT: true
    })
    if (!fragment) {
      content.value = null
      return
    }
    for (const anchor of fragment.querySelectorAll<HTMLAnchorElement>('a[href]')) {
      const href = anchor.getAttribute('href') ?? ''
      const url = URL.canParse(href) ? new URL(href) : undefined
      if (!url || (url.protocol !== 'http:' && url.protocol !== 'https:')) {
        anchor.removeAttribute('href')
        continue
      }
      anchor.href = url.href
      anchor.target = '_blank'
      anchor.rel = 'noopener noreferrer'
    }
    content.value = renderNodes(fragment.childNodes)
  } catch {
    content.value = null
  }
}

watch(
  () => props.text,
  () => {
    timer ??= setTimeout(renderReply, 150)
  },
  { immediate: true }
)
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <MarkdownBody v-if="content" />
  <p v-else-if="content === null" class="whitespace-pre-wrap break-words text-sm leading-6">
    {{ text }}
  </p>
</template>

<style>
.bot-runtime-markdown {
  overflow-wrap: anywhere;
  font-size: 14px;
  line-height: 1.75;
  user-select: text;
}
.bot-runtime-markdown > * + * {
  margin-top: 12px;
}
.bot-runtime-markdown h1,
.bot-runtime-markdown h2,
.bot-runtime-markdown h3,
.bot-runtime-markdown h4,
.bot-runtime-markdown h5,
.bot-runtime-markdown h6 {
  font-weight: 600;
  line-height: 1.5;
}
.bot-runtime-markdown h1 {
  font-size: 22px;
}
.bot-runtime-markdown h2 {
  font-size: 18px;
}
.bot-runtime-markdown h3 {
  font-size: 16px;
}
.bot-runtime-markdown ul,
.bot-runtime-markdown ol {
  padding-left: 24px;
}
.bot-runtime-markdown ul {
  list-style: disc;
}
.bot-runtime-markdown ol {
  list-style: decimal;
}
.bot-runtime-markdown pre:not([data-slot='code-block-content']) {
  max-width: 100%;
  overflow: auto;
  padding: 16px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--muted);
}
.bot-runtime-markdown code:not([data-slot='code-block-code']) {
  font-family: ui-monospace, monospace;
  font-size: 12px;
}
.bot-runtime-markdown :not(pre) > code {
  border-radius: 4px;
  padding: 2px 4px;
  background: var(--muted);
}
.bot-runtime-markdown a[href] {
  color: var(--primary);
  text-decoration: underline;
}
.bot-runtime-markdown blockquote {
  border-left: 2px solid var(--border);
  padding-left: 12px;
  color: var(--muted-foreground);
}
.bot-runtime-markdown table {
  display: block;
  max-width: 100%;
  overflow-x: auto;
  border-collapse: collapse;
}
.bot-runtime-markdown th,
.bot-runtime-markdown td {
  border: 1px solid var(--border);
  padding: 6px 10px;
}
</style>
