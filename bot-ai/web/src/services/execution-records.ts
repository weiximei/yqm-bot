/** Go 原生工具归档的公开状态和投影校验，供 Bot 历史与原生事件共用。
 * @example if (isExecutionRecord(value)) console.log(value.title, value.state)
 */
import { object } from './local-request'

/** 执行记录区分工具动作和用户授权。 */
export enum ExecutionKind {
  /** 适配器确认的工具动作。 */ Tool = 'tool',
  /** 当前用户的一次性授权决定。 */ Permission = 'permission'
}

/** 连接明确声明的公开工具动作分类。 */
export enum ExecutionOperation {
  /** 读取文件或数据。 */ Read = 'read',
  /** 修改文件内容。 */ Edit = 'edit',
  /** 删除文件或数据。 */ Delete = 'delete',
  /** 移动或重命名。 */ Move = 'move',
  /** 搜索资料。 */ Search = 'search',
  /** 运行命令或代码。 */ Run = 'execute',
  /** 获取外部资料。 */ Fetch = 'fetch'
}

/** 支持展示的动作和授权结果，由 Go 负责状态确认。 */
export enum ExecutionState {
  /** 工具等待领取。 */ Pending = 'pending',
  /** 工具确实开始。 */ Running = 'running',
  /** 工具已成功。 */ Completed = 'completed',
  /** 工具报告失败。 */ Failed = 'failed',
  /** 用户已允许此次操作。 */ Allowed = 'allowed',
  /** 用户已拒绝此次操作。 */ Denied = 'denied',
  /** 问答或操作被取消。 */ Cancelled = 'cancelled',
  /** 等待用户授权超时。 */ Expired = 'expired'
}

/** CLI 公布的文件变更。只有路径时展示位置，由实际协议决定是否有内容。 */
export interface ExecutionFileChange {
  /** 公布的文件路径，仅用于展示。 */ path: string
  /** 变更前的有限文本，新增文件或只有位置时省略。 */ before?: string
  /** 变更后的有限文本，空字符串是已知的空内容，缺省表示 CLI 未给出正文。 */ after?: string
  /** 任一侧超出预览限制时为真。 */ truncated?: boolean
}

/** SQLite 保存的一次公开执行动作或授权决定。 */
export interface ExecutionRecord {
  /** 回复内唯一的事件标识。 */ id: string
  /** 区分执行与授权。 */ kind: ExecutionKind
  /** 此类事件的受控状态。 */ state: ExecutionState
  /** 工具声明的动作分类，旧记录、授权或未分类的工具省略。 */ operation?: ExecutionOperation
  /** 操作标题。 */ title: string
  /** 公开参数、工具名称或授权范围。 */ detail?: string
  /** 工具明确公开的结果摘要。 */ output?: string
  /** 命令最近的公开输出，保留换行。 */ log?: string
  /** 较早的输出超出保留上限时为真。 */ logTruncated?: boolean
  /** CLI 报告的退出码，缺省表示未知。 */ exitCode?: number
  /** CLI 报告的退出信号，缺省表示未知。 */ exitSignal?: string
  /** CLI 报告的文件变更，旧记录或无文件变更时省略。 */ fileChanges?: ExecutionFileChange[]
  /** 授权处理人，自动结算省略。 */ actor?: string
  /** 开始时间，Unix 毫秒。 */ startedAt: number
  /** 最近确认时间，Unix 毫秒。 */ updatedAt: number
  /** 首次收到动作前的正文长度，单位为 UTF-16 码元。旧记录可省略。 */ textOffset?: number
}

/** 校验单条文件变更，历史和实时流使用相同边界。
 * @param raw 协议中的未知变更记录。
 * @returns 路径和可选预览均可呈现时为真。
 */
function isExecutionFileChange(raw: unknown): raw is ExecutionFileChange {
  const item = object(raw)
  return (
    typeof item?.path === 'string' &&
    item.path.length > 0 &&
    item.path.length <= 512 &&
    (item.before === undefined ||
      (typeof item.before === 'string' && item.before.length <= 2048)) &&
    (item.after === undefined || (typeof item.after === 'string' && item.after.length <= 2048)) &&
    (item.truncated === undefined || typeof item.truncated === 'boolean')
  )
}

/** 校验远程记录的状态、文本与纪元时间。
 * @param raw 接口或原生流返回的未知对象。
 * @returns 是否是可独立渲染的记录。
 */
export function isExecutionRecord(raw: unknown): raw is ExecutionRecord {
  const item = object(raw)
  if (!item || typeof item.id !== 'string' || !item.id || typeof item.title !== 'string')
    return false
  const states =
    item.kind === ExecutionKind.Tool
      ? [
          ExecutionState.Pending,
          ExecutionState.Running,
          ExecutionState.Completed,
          ExecutionState.Failed
        ]
      : item.kind === ExecutionKind.Permission
        ? [
            ExecutionState.Allowed,
            ExecutionState.Denied,
            ExecutionState.Cancelled,
            ExecutionState.Expired
          ]
        : []
  return (
    states.some((state) => item.state === state) &&
    (item.operation === undefined ||
      (item.kind === ExecutionKind.Tool &&
        Object.values(ExecutionOperation).some((operation) => operation === item.operation))) &&
    (item.detail === undefined || typeof item.detail === 'string') &&
    (item.output === undefined || typeof item.output === 'string') &&
    (item.log === undefined || (typeof item.log === 'string' && item.log.length <= 8192)) &&
    (item.logTruncated === undefined || typeof item.logTruncated === 'boolean') &&
    (item.exitCode === undefined ||
      (typeof item.exitCode === 'number' && Number.isSafeInteger(item.exitCode))) &&
    (item.exitSignal === undefined ||
      (typeof item.exitSignal === 'string' && item.exitSignal.length <= 48)) &&
    (item.fileChanges === undefined ||
      (Array.isArray(item.fileChanges) &&
        item.fileChanges.length <= 4 &&
        item.fileChanges.every(isExecutionFileChange))) &&
    (item.actor === undefined || typeof item.actor === 'string') &&
    (item.textOffset === undefined ||
      (typeof item.textOffset === 'number' &&
        Number.isSafeInteger(item.textOffset) &&
        item.textOffset >= 0)) &&
    typeof item.startedAt === 'number' &&
    Number.isSafeInteger(item.startedAt) &&
    item.startedAt > 0 &&
    typeof item.updatedAt === 'number' &&
    Number.isSafeInteger(item.updatedAt) &&
    item.updatedAt > 0
  )
}
