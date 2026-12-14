import { TestLocator, type TestStep } from '@/services/testing-types'
import {
  TestLocatorIssue,
  type TestLocatorDiagnostic,
  type TestLocatorFields
} from '@/services/testing-recording'

/** 语义策略在编辑、候选区和报告采用同一文案。 */
export const locatorLabel: Record<TestLocator, string> = {
  [TestLocator.TestID]: 'data-testid',
  [TestLocator.Placeholder]: '输入框占位文字',
  [TestLocator.Text]: '完整可见文字',
  [TestLocator.Role]: '角色与名称',
  [TestLocator.Label]: '关联表单标签',
  [TestLocator.CSS]: 'CSS 选择器',
  [TestLocator.XPath]: 'XPath'
}

/** 结构化定位诊断与断言结果文案。 */
export const issueLabel: Record<TestLocatorIssue, string> = {
  [TestLocatorIssue.Missing]: '未找到目标',
  [TestLocatorIssue.Multiple]: '匹配多个目标',
  [TestLocatorIssue.Unusable]: '目标不可操作',
  [TestLocatorIssue.Mismatch]: '业务断言失败',
  [TestLocatorIssue.Login]: '需要重新登录'
}

/** 仅复制定位属性，保持原动作、业务预期和数据参数。
 * @param step 已验证的定位目标。
 * @returns 可覆盖旧步骤定位的公开属性。
 */
export function locatorFields(step: TestStep): TestLocatorFields {
  const { target, scope, locator, role, scopeLocator, scopeRole, pagePath, frames } = step
  return { target, scope, locator, role, scopeLocator, scopeRole, pagePath, frames }
}

/** 生成可读的匹配反馈。
 * @param value 当前真实浏览器诊断。
 * @returns 匹配数与实际可操作性。
 */
export function matchLabel(value: TestLocatorDiagnostic): string {
  return `匹配 ${value.count} 个 · ${value.issue ? issueLabel[value.issue] : '可操作'}`
}
