/** Go 工作台运行连接目录。每次调用使用调用方的取消信号，按服务端默认顺序返回有权限运行的连接。
 * @example
 * import { AiExecutionAccess, readAIRuntimeChoices } from '@/services/ai-runtime'
 * const [preferred] = await readAIRuntimeChoices(signal, AiExecutionAccess.Restricted)
 */
import type { AiProvider } from '@/pages/bot/types'
import { Method, object, request } from './local-request'
import { isConnectionProvider, isEffort, type AIPreferences } from './workbench-settings'

/** 连接选择器向 Go 查询的执行能力。 */
export enum AiExecutionAccess {
  /** 交互入口沿用已配置的执行策略。 */ Configured = 'configured',
  /** 后台任务只生成文本，禁止模型使用工具。 */ Restricted = 'restricted'
}

/** 已通过 Go 运行策略核对的连接身份。 */
export interface AIConnectionChoice {
  /** 命名连接 UUID，内置品牌为空。 */ id: string
  /** 内置品牌或命名连接所属品牌。 */ provider: AiProvider
  /** 命名连接的显示名，内置品牌为空。 */ name: string
  /** 该连接保存的模型和档位，旧服务可省略。 */ preferences?: AIPreferences
  /** 实际连接的模型名称，空或旧服务缺省时使用工具默认提示。 */ defaultModel?: string
}

/** 将两类连接转换为表单可传给 Go 的稳定键。
 * @param choice Go 返回的连接身份。
 * @returns 命名连接 UUID 或内置品牌。
 */
export function aiConnectionKey(choice: AIConnectionChoice): string {
  return choice.id || choice.provider
}

/** 从公共运行接口读取候选，首项是该执行能力的实际默认连接。
 * @param signal 调用页面或弹窗生命周期。
 * @param access 本入口需要的模型执行能力。
 * @returns 按默认优先级排列的候选，空列表表示没有可用连接。
 * @throws 本机请求失败、已取消或响应格式无效。
 */
export async function readAIRuntimeChoices(
  signal: AbortSignal,
  access: AiExecutionAccess
): Promise<AIConnectionChoice[]> {
  const result = await request(`/api/v1/settings/ai/runtime?access=${access}`, Method.Get, signal)
  if (!Array.isArray(result)) throw new Error('AI 运行连接格式无效')
  return result.map((entry) => {
    const choice = object(entry)
    if (
      !choice ||
      typeof choice.id !== 'string' ||
      typeof choice.name !== 'string' ||
      !isConnectionProvider(choice.provider) ||
      (choice.defaultModel !== undefined && typeof choice.defaultModel !== 'string')
    )
      throw new Error('AI 运行连接格式无效')
    let preferences: AIPreferences | undefined
    if (choice.preferences !== undefined) {
      const values = object(choice.preferences)
      if (!values || typeof values.model !== 'string' || !isEffort(values.effort))
        throw new Error('AI 运行连接偏好格式无效')
      preferences = { model: values.model, effort: values.effort }
    }
    return {
      id: choice.id,
      provider: choice.provider,
      name: choice.name,
      defaultModel: choice.defaultModel,
      preferences
    }
  })
}
