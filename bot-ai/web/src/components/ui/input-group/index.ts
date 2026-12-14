/**
 * Input Group 来自 shadcn-vue new-york-v4 注册表，复用项目的 Textarea 和根主题。
 * 通过默认插槽组合正文与操作栏。浏览器管理文本框的焦点与输入，本模块无需初始化或释放。
 * @example
 * import { InputGroup, InputGroupAddon, InputGroupTextarea } from '@/components/ui/input-group'
 * // 模板：<InputGroup><InputGroupTextarea v-model="draft" /><InputGroupAddon align="block-end">提示</InputGroupAddon></InputGroup>
 */
import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as InputGroup } from './InputGroup.vue'
export { default as InputGroupAddon } from './InputGroupAddon.vue'
export { default as InputGroupTextarea } from './InputGroupTextarea.vue'

/** 对齐位置对应的附属区样式，由 InputGroupAddon 使用。 */
export const inputGroupAddonVariants = cva(
  "text-muted-foreground flex h-auto cursor-text items-center justify-center gap-2 py-1.5 text-sm font-medium select-none [&>svg:not([class*='size-'])]:size-4 [&>kbd]:rounded-[calc(var(--radius)-5px)] group-data-[disabled=true]/input-group:opacity-50",
  {
    variants: {
      align: {
        'inline-start': 'order-first pl-3 has-[>button]:ml-[-0.45rem] has-[>kbd]:ml-[-0.35rem]',
        'inline-end': 'order-last pr-3 has-[>button]:mr-[-0.45rem] has-[>kbd]:mr-[-0.35rem]',
        'block-start':
          'order-first w-full justify-start px-3 pt-3 [.border-b]:pb-3 group-has-[>input]/input-group:pt-2.5',
        'block-end':
          'order-last w-full justify-start px-3 pb-3 [.border-t]:pt-3 group-has-[>input]/input-group:pb-2.5'
      }
    },
    defaultVariants: {
      align: 'inline-start'
    }
  }
)

/** 输入组附属区支持的布局位置。 */
export type InputGroupVariants = VariantProps<typeof inputGroupAddonVariants>
