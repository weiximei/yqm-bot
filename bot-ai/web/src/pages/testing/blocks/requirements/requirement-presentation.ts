import { RequirementResult, type RequirementPoint } from '@/services/requirement-chat'

/** 测试点的结果标签，供侧栏和会话汇总共用。未生成时由调用方展示规则确认状态。 */
export const requirementResultLabel: Record<RequirementResult, string> = {
  [RequirementResult.None]: '',
  [RequirementResult.Generating]: '生成中',
  [RequirementResult.Existing]: '已有用例',
  [RequirementResult.Draft]: '草稿已生成',
  [RequirementResult.Incomplete]: '草稿待补齐',
  [RequirementResult.Failed]: '生成失败'
}

/**
 * 为已关联用例的测试点提供统一的打开动作。
 * @param point 有已有用例、生成草稿或修改草稿的规则。
 * @returns 与当前用例结果一致的按钮文字。
 */
export function requirementResultAction(point: RequirementPoint): string {
  if (point.priorAssetId) return '查看差异'
  if (point.result === RequirementResult.Existing) return '打开用例'
  return point.result === RequirementResult.Incomplete ? '继续补齐' : '查看草稿'
}
