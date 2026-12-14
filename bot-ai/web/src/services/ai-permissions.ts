/** 探测已启用连接的原生权限选项，只读取临时会话能力。
 * @example
 * const catalog = await readAIPermissions(connection, controller.signal)
 */
import type { AiProvider } from '@/pages/bot/types'
import { retryCLIInspection } from './cli-inspection'
import { Method, object, request } from './local-request'

/** 可由用户选择并随下一轮提交的一个原生权限值。 */
export interface PermissionSelection {
  /** ACP 设置 ID，旧版会话模式协议使用空串。 */ optionId: string
  /** CLI 声明的非空值。 */ value: string
}

/** 窗口内保留的选择，还包含用于展示的工具标签。 */
export interface PermissionChoice extends PermissionSelection {
  /** CLI 提供的可读名称。 */ label: string
}

/** Bot 请求将用户选择绑定到具体的 CLI 连接。 */
export interface BoundPermission extends PermissionSelection {
  /** 发布此权限选项的品牌。 */ provider: AiProvider
  /** 发布此权限选项的已保存命名连接。 */ connectionId?: string
}

/** 当前工作台要探测的已启用连接。 */
export interface PermissionConnection {
  /** CLI 品牌。 */ provider: AiProvider
  /** 已保存命名连接的 UUID，旧品牌连接省略。 */ connectionId?: string
  /** 显式选择的模型，省略时探测连接默认。 */ model?: string
}

/** 供权限菜单显示的目标会话或群成员。 */
export interface PermissionTarget extends PermissionConnection {
  /** 当前界面中稳定的会话或成员键。 */ id: string
  /** 用户可辨认的会话或成员名称。 */ name: string
}

/** 当前连接公布的一组原生模式。 */
export interface PermissionCatalog {
  /** 适配器公布的设置 ID，缺省代表旧版会话选择器。 */ optionId: string
  /** 原生选项，空数组表示连接沿用工具自身规则。 */ options: PermissionOption[]
}

/** CLI 公布的权限选项及可选的规则说明。 */
interface PermissionOption {
  /** 发送给适配器的选项值。 */ value: string
  /** 供菜单显示的原生名称。 */ label: string
  /** 适配器提供的审批和沙箱说明。 */ description?: string
}

/** 读取一个连接实际公开的模式，服务端只握手和建会话。
 * @param connection 已启用的连接和待探测模型。
 * @param signal 对话离开或连接配置变化时取消当前探测。
 * @returns 经过校验的原生权限目录。
 * @throws 连接不可用、响应格式不正确或操作取消。
 */
export async function readAIPermissions(
  connection: PermissionConnection,
  signal: AbortSignal
): Promise<PermissionCatalog> {
  const response = object(
    await retryCLIInspection(
      () =>
        request(
          '/api/v1/settings/ai/permissions?provider=' + encodeURIComponent(connection.provider),
          Method.Post,
          signal,
          { connectionId: connection.connectionId ?? '', model: connection.model ?? '' },
          50_000
        ),
      signal
    )
  )
  if (typeof response?.optionId !== 'string' || !Array.isArray(response.options))
    throw new Error('权限模式响应无效')
  const options = response.options.map((raw: unknown) => {
    const option = object(raw)
    if (typeof option?.value !== 'string' || !option.value || typeof option.label !== 'string')
      throw new Error('权限选项无效')
    return {
      value: option.value,
      label: option.label,
      description: typeof option.description === 'string' ? option.description : undefined
    }
  })
  return { optionId: response.optionId, options }
}
