import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

/** 合并条件类名，并按 Tailwind 规则处理冲突，供 shadcn-vue 组件使用。
 * @param inputs 条件字符串、数组或类名对象。
 * @returns 去除相互冲突项后的类名字符串。
 */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}
