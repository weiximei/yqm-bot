import { TestOutcome } from '@/services/testing-types'

/** 测试工作台报告和原对话卡片共用的运行状态文案。状态色由各调用组件按主题选择。
 * @example
 * import { outcomeLabel } from '@/components/business/testing/outcomes'
 * import { TestOutcome } from '@/services/testing-types'
 * const label = outcomeLabel[TestOutcome.Passed]
 */
export const outcomeLabel: Record<TestOutcome, string> = {
  [TestOutcome.Queued]: '等待运行',
  [TestOutcome.Running]: '正在运行',
  [TestOutcome.Stopping]: '正在停止',
  [TestOutcome.Passed]: '通过',
  [TestOutcome.Failed]: '未通过',
  [TestOutcome.Blocked]: '受阻',
  [TestOutcome.Canceled]: '已取消',
  [TestOutcome.Interrupted]: '已中断'
}
