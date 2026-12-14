/** 供 Bot 和 Agent 共用的宿主回执导航，仅在用户点击「查看会话」时使用。
 * @example
 * const navigation = inject(worktreeReceiptNavigation)
 * if (navigation) await navigation.open(receipt)
 */
import type { InjectionKey, Ref } from 'vue'
import type { ReviewReceipt } from '@/services/worktree-comments'

/** 外壳切换工作台，目标页确认后消除一次性定位请求。 */
interface WorktreeReceiptNavigation {
  /** 当前等待目标工作台处理的真实轮次，空值表示没有待定位。 */ pending: Readonly<
    Ref<ReviewReceipt | undefined>
  >
  /** 切到实际接收者，失败由发起页显示。 */ open: (receipt: ReviewReceipt) => Promise<void>
  /** 目标页接过导航后按精确对象清除请求。 */ accept: (receipt: ReviewReceipt) => void
}

/** 应用外壳提供的跨工作台回执路由。 */
export const worktreeReceiptNavigation: InjectionKey<WorktreeReceiptNavigation> =
  Symbol('worktree-receipt')
