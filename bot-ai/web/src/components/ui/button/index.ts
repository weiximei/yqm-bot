import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Button } from './Button.vue'

/**
 * 集中维护按钮的语义样式与尺寸，颜色与密度由根 CSS token 提供，无共享可变状态或资源；显式 size 仍保留相对尺寸。
 * 业务组件优先导入 Button；仅在复用同样外观时调用样式函数，不执行主题初始化。
 * @param props 可选的 variant、size 与 class / className；缺省使用主按钮及默认尺寸。
 * @returns 按语义选项组合后的类名字符串，不修改主题状态。
 * @example
 * import { buttonVariants } from '@/components/ui/button'
 * const className = buttonVariants({ variant: 'secondary', size: 'sm' })
 */
export const buttonVariants = cva(
  "inline-flex items-center justify-center gap-[var(--control-gap)] whitespace-nowrap rounded-md text-[length:var(--control-font-size)] leading-5 font-medium transition-all disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg:not([class*='size-'])]:size-4 shrink-0 [&_svg]:shrink-0 outline-none focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-3 aria-invalid:ring-danger/20 aria-invalid:border-danger",
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground hover:bg-primary-hover',
        destructive:
          'bg-destructive text-destructive-foreground hover:bg-destructive/90 focus-visible:ring-danger/20',
        outline: 'border bg-secondary text-secondary-foreground shadow-xs hover:bg-hover',
        secondary: 'bg-secondary text-secondary-foreground hover:bg-hover',
        ghost: 'hover:bg-hover hover:text-foreground',
        link: 'text-primary underline-offset-4 hover:underline'
      },
      size: {
        default:
          'h-[var(--control-height)] px-[var(--control-padding-x)] py-0 has-[>svg]:px-[calc(var(--control-padding-x)-4px)]',
        xs: "h-[var(--control-height-xs)] gap-1 rounded-md px-[var(--control-padding-x-xs)] text-xs has-[>svg]:px-[calc(var(--control-padding-x-xs)-2px)] [&_svg:not([class*='size-'])]:size-3",
        sm: 'h-[var(--control-height-sm)] rounded-md gap-1.5 px-[var(--control-padding-x-sm)] has-[>svg]:px-[calc(var(--control-padding-x-sm)-2px)]',
        lg: 'h-[var(--control-height-lg)] rounded-md px-[calc(var(--control-padding-x)+8px)] has-[>svg]:px-[var(--control-padding-x)]',
        icon: 'size-[var(--control-height)]',
        'icon-xs':
          "size-[var(--control-height-xs)] rounded-md [&_svg:not([class*='size-'])]:size-3",
        'icon-sm': 'size-[var(--control-height-sm)]',
        'icon-lg': 'size-[var(--control-height-lg)]'
      }
    },
    defaultVariants: {
      variant: 'default',
      size: 'default'
    }
  }
)
/** 与实际按钮样式表保持一致的 variant 与 size 选项。 */
export type ButtonVariants = VariantProps<typeof buttonVariants>
