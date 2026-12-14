/** 已核对工具支持的网关字段映射，名称与 Go 连接环境变量契约一致。
 * @example
 * import { profileGateways } from './profile-gateway'
 * import { AiProvider } from '@/pages/bot/types'
 * const codexURL = profileGateways[AiProvider.Codex]?.url
 */
import { AiProvider } from '@/pages/bot/types'

/** 网关选项对应的进程变量，保留固定传输名称。 */
export enum GatewayVariable {
  /** Anthropic Messages 根地址。 */ AnthropicURL = 'ANTHROPIC_BASE_URL',
  /** Claude Code 的 Bearer Token。 */ AnthropicToken = 'ANTHROPIC_AUTH_TOKEN',
  /** Anthropic 认证 API Key。 */ AnthropicKey = 'ANTHROPIC_API_KEY',
  /** Claude 自定义请求头，每行一项。 */ AnthropicHeaders = 'ANTHROPIC_CUSTOM_HEADERS',
  /** Claude 工具默认使用的模型。 */ Model = 'ANTHROPIC_MODEL',
  /** Sonnet 别名模型。 */ Sonnet = 'ANTHROPIC_DEFAULT_SONNET_MODEL',
  /** Opus 别名模型。 */ Opus = 'ANTHROPIC_DEFAULT_OPUS_MODEL',
  /** Haiku 别名模型。 */ Haiku = 'ANTHROPIC_DEFAULT_HAIKU_MODEL',
  /** Codex 内置 OpenAI provider 的网关地址。 */ OpenAIURL = 'OPENAI_BASE_URL',
  /** Codex 及兼容服务认证 API Key。 */ OpenAIKey = 'OPENAI_API_KEY'
}

/** 已验证可由工具读取的第三方配置。其他 Agent 直接编辑连接变量。 */
export interface ProfileGateway {
  /** 工具读取的网关地址变量。 */ url: GatewayVariable
  /** 可选的客户端请求头变量，省略时不显示请求头编辑器。 */ headers?: GatewayVariable
  /** 认证方式对应的凭据变量。 */ credentials: ReadonlyArray<{
    /** 进程中的变量名。 */ value: GatewayVariable
    /** 用户可识别的认证方式。 */ label: string
  }>
  /** 工具公开的模型映射，可为空。 */ models: ReadonlyArray<{
    /** 模型别名对应的变量。 */ name: GatewayVariable
    /** 表单字段标题。 */ label: string
  }>
}

/** 按品牌选择稳定配置策略，未配置品牌显示通用环境变量编辑器。 */
export const profileGateways: Partial<Record<AiProvider, ProfileGateway>> = {
  [AiProvider.Claude]: {
    url: GatewayVariable.AnthropicURL,
    headers: GatewayVariable.AnthropicHeaders,
    credentials: [
      { value: GatewayVariable.AnthropicToken, label: 'Bearer Token' },
      { value: GatewayVariable.AnthropicKey, label: 'API Key' }
    ],
    models: [
      { name: GatewayVariable.Model, label: '网关默认模型' },
      { name: GatewayVariable.Sonnet, label: 'Sonnet 模型 ID' },
      { name: GatewayVariable.Opus, label: 'Opus 模型 ID' },
      { name: GatewayVariable.Haiku, label: 'Haiku 模型 ID' }
    ]
  },
  [AiProvider.Codex]: {
    url: GatewayVariable.OpenAIURL,
    credentials: [{ value: GatewayVariable.OpenAIKey, label: 'API Key' }],
    models: []
  }
}

/** 避免同一变量重复出现在专用字段和通用变量表单。
 * @param gateway 当前品牌的网关配置，未配置时为空。
 * @returns 专用字段名集合。
 */
export function gatewayFields(gateway?: ProfileGateway): ReadonlySet<string> {
  if (!gateway) return new Set()
  return new Set([
    gateway.url,
    ...gateway.credentials.map(({ value }) => value),
    ...gateway.models.map(({ name }) => name),
    ...(gateway.headers ? [gateway.headers] : [])
  ])
}
