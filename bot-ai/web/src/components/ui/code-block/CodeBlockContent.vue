<script setup lang="ts">
/** 公共预格式化代码内容。默认插槽支持纯文本及高亮行，原生 pre 元素可由键盘滚动。 */
import type { HTMLAttributes, VNode } from 'vue'
import { cn } from '@/lib/utils'
import { Primitive } from 'reka-ui'
import { Comment, Fragment, isVNode, Text, useSlots } from 'vue'
import CodeBlockLine from './CodeBlockLine.vue'

/** 调用方传入的公开属性及布局配置。 */
const props = withDefaults(
  defineProps<{
    /** 是否长行换行，默认允许横向滚动。 */
    wrap?: boolean
    /** 是否为代码显示行号，默认关闭。 */
    lineNumbers?: boolean
    /** 首行行号，默认 1。 */
    startLine?: number
    /** 附加类名，与根主题样式合并。 */
    class?: HTMLAttributes['class']
  }>(),
  {
    wrap: false,
    lineNumbers: false,
    startLine: 1
  }
)

/** 读取默认插槽以自动为纯文本拆行。 */
const slots = useSlots()

/** 读取纯文本插槽，保留换行。
 * @param nodes 默认插槽返回的节点。
 * @returns 纯文本；存在自定义元素时返回 null。
 */
function getText(nodes: VNode[]): string | null {
  let text = ''
  for (const node of nodes) {
    if (node.type === Comment) continue
    if (node.type === Text) {
      if (typeof node.children === 'string') text += node.children
    } else if (node.type === Fragment && Array.isArray(node.children)) {
      const nested = getText(node.children.filter(isVNode))
      if (nested === null) return null
      text += nested
    } else {
      return null
    }
  }
  return text
}

/** 为纯文本生成行；已由调用方拆行时保留原插槽。
 * @returns 供行号渲染的代码行，关闭或存在自定义节点时返回 null。
 */
function getLines() {
  if (!props.lineNumbers) return null
  const text = getText(slots.default?.() ?? [])
  return text === null ? null : text.replace(/\n$/, '').split('\n')
}
</script>

<template>
  <Primitive
    as="pre"
    data-slot="code-block-content"
    :data-wrap="wrap || undefined"
    :data-numbered="lineNumbers || undefined"
    dir="ltr"
    tabindex="0"
    :style="{ counterReset: `line ${startLine - 1}` }"
    :class="
      cn(
        'px-3 py-3 leading-relaxed group-has-data-[slot=code-block-header]/code-block:pt-2 group-has-data-[slot=code-block-footer]/code-block:pb-2 group-data-[size=sm]/code-block:px-2.5 group-data-[size=sm]/code-block:py-2.5 group-data-[size=sm]/code-block:group-has-data-[slot=code-block-header]/code-block:pt-1.5 min-h-0 min-w-0 scrollbar-thin overflow-auto text-start font-mono outline-none data-wrap:wrap-break-word data-wrap:whitespace-pre-wrap',
        props.class
      )
    "
  >
    <Primitive
      as="code"
      data-slot="code-block-code"
      class="grid min-h-lh min-w-max content-start in-data-numbered:grid-cols-[auto_1fr] in-data-wrap:min-w-0"
    >
      <template v-for="(lines, i) in [getLines()]" :key="i">
        <template v-if="lines">
          <CodeBlockLine v-for="(line, index) in lines" :key="index">
            {{ line }}
          </CodeBlockLine>
        </template>
        <slot v-else />
      </template>
    </Primitive>
  </Primitive>
</template>
