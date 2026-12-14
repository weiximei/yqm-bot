import { TestCaseDraftField, type TestCaseDraftGap } from '@/services/testing-types'

/** 单用例补填表单的字段文案，与 Go 缺项枚举一一对应。 */
export const caseDraftFieldLabel: Record<TestCaseDraftField, string> = {
  [TestCaseDraftField.Steps]: '操作与预期结果',
  [TestCaseDraftField.Name]: '步骤名称',
  [TestCaseDraftField.Path]: '页面路径',
  [TestCaseDraftField.Target]: '定位目标',
  [TestCaseDraftField.Expected]: '预期文本',
  [TestCaseDraftField.Output]: '输出变量',
  [TestCaseDraftField.Fixture]: '项目夹具文件名'
}

/** 为同一草稿修订内的已知缺项生成表单键。
 * @param gap 服务标出的步骤和字段。
 * @returns 区分同一步多项输入的稳定键。
 */
export function caseDraftGapKey(gap: TestCaseDraftGap): string {
  return gap.step + ':' + gap.field
}
