/**
 * Item 来自 shadcn-vue new-york-v4 注册表。组件通过默认插槽组合，无需初始化或释放。
 * @example
 * import { Item, ItemContent, ItemTitle } from '@/components/ui/item'
 * // 模板：<Item variant="outline"><ItemContent><ItemTitle>需要确认</ItemTitle></ItemContent></Item>
 */
import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Item } from './Item.vue'
export { default as ItemActions } from './ItemActions.vue'
export { default as ItemContent } from './ItemContent.vue'
export { default as ItemDescription } from './ItemDescription.vue'
export { default as ItemMedia } from './ItemMedia.vue'
export { default as ItemTitle } from './ItemTitle.vue'

/** 条目的表面与尺寸样式，供 Item 按属性选择。 */
export const itemVariants = cva(
  'group/item flex items-center border border-transparent text-sm rounded-md transition-colors [a]:hover:bg-accent/50 [a]:transition-colors duration-100 flex-wrap outline-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-3',
  {
    variants: {
      variant: {
        default: 'bg-transparent',
        outline: 'border-border',
        muted: 'bg-muted/50'
      },
      size: {
        default: 'p-4 gap-4 ',
        sm: 'py-3 px-4 gap-2.5'
      }
    },
    defaultVariants: {
      variant: 'default',
      size: 'default'
    }
  }
)

/** 按图标、图片或默认媒体选择视觉样式。 */
export const itemMediaVariants = cva(
  'flex shrink-0 items-center justify-center gap-2 group-has-[[data-slot=item-description]]/item:self-start [&_svg]:pointer-events-none group-has-[[data-slot=item-description]]/item:translate-y-0.5',
  {
    variants: {
      variant: {
        default: 'bg-transparent',
        icon: "size-8 border rounded-sm bg-muted [&_svg:not([class*='size-'])]:size-4",
        image: 'size-10 rounded-sm overflow-hidden [&_img]:size-full [&_img]:object-cover'
      }
    },
    defaultVariants: {
      variant: 'default'
    }
  }
)

/** 条目支持的表面和尺寸。 */
export type ItemVariants = VariantProps<typeof itemVariants>
/** 条目媒体支持的样式。 */
export type ItemMediaVariants = VariantProps<typeof itemMediaVariants>
