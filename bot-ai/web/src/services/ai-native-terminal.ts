/** Go 所拥有的单个原生 CLI 终端接口。关闭界面时调用 stop。屏幕输出使用有界内存，Agent 终端可启用结构化归档。
 * @example
 * import { NativeTerminalAction, terminal } from '@/services/ai-native-terminal'
 * const id = crypto.randomUUID()
 * await terminal(connectionId, id, NativeTerminalAction.Open, signal, 0, workspaceId, true)
 */
import { Method, object, request } from './local-request'

/** 当前原生终端的实际生命周期。 */
export enum NativeTerminalState {
  /** Go 已分配进程，等待 PTY 确认。 */ Starting = 'starting',
  /** 用户可与原生 CLI 交互。 */ Running = 'running',
  /** 原生进程确认退出。 */ Exited = 'exited',
  /** 启动失败或退出终态无法确认。 */ Failed = 'failed'
}

/** 与专用终端端点对应的页面动作。 */
export enum NativeTerminalAction {
  /** 明确点击打开。 */ Open = 'open',
  /** 读取增量。 */ Read = 'read',
  /** 关闭。 */ Stop = 'stop'
}

/** 浏览器允许传给已运行原生 CLI 的终端操作。 */
export enum NativeTerminalInput {
  /** 用户实际发出的键盘或粘贴输入。 */ Input = 'input',
  /** 显示区域尺寸改变。 */ Resize = 'resize'
}

/** Go 确认的终端会话归档状态。 */
export enum NativeTerminalHistory {
  /** 等待第一条已提交的消息。 */ Pending = 'pending',
  /** 已写入工作台历史。 */ Saved = 'saved',
  /** 当前 CLI 未提供可绑定来源。 */ Unavailable = 'unavailable',
  /** 读写消息失败，终端运行期间继续尝试。 */ Failed = 'failed'
}

/** 当前终端快照和对应的增量。 */
export interface NativeTerminalView {
  /** Go 确认的终端状态。 */ state: NativeTerminalState
  /** 本次响应更新到的 UTF-8 字节位置。 */ cursor: number
  /** 缓冲已滚动时需要重置旧画面。 */ reset: boolean
  /** 包含终端控制符的原生输出。 */ text: string
  /** PTY 确认退出时提供原生退出码。 */ exitCode?: number
  /** 启用归档时 Go 确认的状态。 */ historyStatus?: NativeTerminalHistory
  /** 每次保存成功后递增，尚未保存时为 0。 */ historyRevision: number
  /** 终端活动修订，旧服务或尚无报告时为 0。 */ activityRevision: number
}

/** 同一个 Go 终端必须同时匹配连接与当前会话 UUID。
 * @param connection 固定品牌标识或已保存的连接 UUID。
 * @param id 此次独占的终端 UUID。
 * @returns 本机终端接口前缀。
 */
function terminalPath(connection: string, id: string): string {
  return (
    '/api/v1/settings/ai/profiles/' +
    encodeURIComponent(connection) +
    '/terminal/' +
    encodeURIComponent(id)
  )
}

/** 首次打开最多等待三分钟准备运行时，再预留本机 HTTP 响应时间。 */
const terminalOpenTimeoutMs = 185_000

/** 打开、读取或停止一个由 Go 拥有的原生终端。
 * @param connection 固定品牌标识或已保存的连接 UUID。
 * @param id 此次唯一终端 UUID。
 * @param action 明确指定操作。
 * @param signal 当前调用的取消信号。
 * @param cursor 已收到的 UTF-8 字节位置，读取增量时使用。
 * @param workspaceId 打开进程时使用的已登记项目标识，默认临时目录。
 * @param recordHistory 明确为 Agent 工作台请求会话归档，默认关闭。
 * @returns 已核验的原生活动状态。
 * @throws 请求或响应格式错误。
 */
export async function terminal(
  connection: string,
  id: string,
  action: NativeTerminalAction,
  signal: AbortSignal,
  cursor = 0,
  workspaceId = '',
  recordHistory = false
): Promise<NativeTerminalView> {
  const path = terminalPath(connection, id)
  const response =
    action === NativeTerminalAction.Read
      ? await request(path + '?after=' + cursor, Method.Get, signal)
      : await request(
          path + (action === NativeTerminalAction.Stop ? '/stop' : ''),
          Method.Post,
          signal,
          action === NativeTerminalAction.Open ? { workspaceId, recordHistory } : {},
          action === NativeTerminalAction.Open ? terminalOpenTimeoutMs : undefined
        )
  const value = object(response)
  const state = Object.values(NativeTerminalState).find((item) => item === value?.state)
  const historyStatus = Object.values(NativeTerminalHistory).find(
    (item) => item === value?.historyStatus
  )
  const historyRevision = value?.historyRevision ?? 0
  const activityRevision = value?.activityRevision ?? 0
  if (
    !state ||
    typeof value?.cursor !== 'number' ||
    typeof value.text !== 'string' ||
    typeof value.reset !== 'boolean' ||
    (value.historyStatus !== undefined && !historyStatus) ||
    typeof historyRevision !== 'number' ||
    !Number.isSafeInteger(historyRevision) ||
    historyRevision < 0 ||
    typeof activityRevision !== 'number' ||
    !Number.isSafeInteger(activityRevision) ||
    activityRevision < 0 ||
    (value.exitCode !== undefined && !Number.isSafeInteger(value.exitCode))
  )
    throw new Error('原生 CLI 终端状态无效')
  return {
    state,
    cursor: value.cursor,
    text: value.text,
    reset: value.reset,
    exitCode: typeof value.exitCode === 'number' ? value.exitCode : undefined,
    historyStatus,
    historyRevision,
    activityRevision
  }
}

/** 把按键或视口变化交给当前 Go 终端。
 * @param connection 固定品牌标识或已保存的连接 UUID。
 * @param id 此次唯一终端 UUID。
 * @param input 键盘输入或终端尺寸。
 * @param signal 当前调用的取消信号。
 * @returns Go 收到当前操作时完成。
 * @throws 终端已结束、写入失败或请求超时。
 */
export async function sendTerminal(
  connection: string,
  id: string,
  input:
    | { kind: NativeTerminalInput.Input; text: string }
    | { kind: NativeTerminalInput.Resize; cols: number; rows: number },
  signal: AbortSignal
): Promise<void> {
  await request(terminalPath(connection, id) + '/input', Method.Post, signal, input)
}

/** 在页面退出前交代 Go 释放当前终端，Keepalive 允许短请求跨导航完成。
 * @param connection 固定品牌标识或已保存的连接 UUID。
 * @param id 此次唯一终端 UUID。
 * @returns 异步停止确认请求，退出期间由浏览器接管等待。
 */
export async function stopNativeTerminalOnExit(connection: string, id: string): Promise<void> {
  await fetch(terminalPath(connection, id) + '/stop', {
    method: Method.Post,
    keepalive: true,
    headers: { 'Content-Type': 'application/json' },
    body: '{}'
  })
}
