<script setup lang="ts">
/** 公共代码行。默认插槽接收字符串或高亮标记，行号由祖先代码框控制。 */
import type { HTMLAttributes, VNode } from 'vue'
import type { CodeBlockLineVariants } from '.'
import { cn } from '@/lib/utils'
import { Comment, Fragment, isVNode, Text, useSlots } from 'vue'
import { codeBlockLineVariants } from '.'

/** 调用方传入的公开属性及布局配置。 */
const props = withDefaults(
  defineProps<{
    /** 默认无强调，可标记新增、删除或高亮。 */
    variant?: CodeBlockLineVariants['variant']
    /** 附加类名，与根主题样式合并。 */
    class?: HTMLAttributes['class']
  }>(),
  {
    variant: 'default'
  }
)

/** 读取默认插槽以判断代码行是否为空。 */
const slots = useSlots()

/** 判断插槽是否包含可渲染的内容。
 * @param nodes 当前代码行的插槽节点。
 * @returns 有文本或元素时为 true。
 */
function hasContent(nodes: VNode[]): boolean {
  return nodes.some((node) => {
    if (node.type === Comment) return false
    if (node.type === Text) return node.children !== ''
    if (node.type === Fragment)
      return Array.isArray(node.children) && hasContent(node.children.filter(isVNode))
    return true
  })
}

/** 识别需要保留换行的空代码行。
 * @returns 当前代码行为空时返回 true。
 */
function isEmpty() {
  return !hasContent(slots.default?.() ?? [])
}
</script>

<template>
  <span
    data-slot="code-block-line"
    :data-variant="variant"
    :class="cn(codeBlockLineVariants({ variant }), props.class)"
    ><span data-slot="code-block-line-content" class="min-w-0"
      ><template v-if="isEmpty()">{{ '\n' }}</template><slot v-else /></span
  ></span>
</template>
