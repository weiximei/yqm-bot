/** 调用 MyGo 主工作台预加载提供的桌面更新桥接。浏览器无法安装更新，检查可用 AbortSignal 取消。
 * @example
 * import { readDesktopUpdate, DesktopUpdateAction } from '@/services/desktop-updates'
 * const state = await readDesktopUpdate(DesktopUpdateAction.Status)
 */
import { desktopDataId } from '@/services/desktop-workbench'

/** Desktop 更新桥接允许的动作，对应 Go DesktopUpdates 的导出方法。 */
export enum DesktopUpdateAction {
  /** 读取一次更新快照。 */ Status = 'Status',
  /** 请求一次可取消的更新检查。 */ Check = 'Check',
  /** 申请安装命中的版本，并等待桌面原生确认。 */ Install = 'Install'
}

/** Desktop 更新阶段，与 Go 的 updatePhase 协议值一致。 */
export enum DesktopUpdatePhase {
  /** 尚未检查或升级完毕。 */ Idle = 'idle',
  /** 正在查找可用版本。 */ Checking = 'checking',
  /** 当前版本为最新版。 */ Current = 'current',
  /** 有可安装版本。 */ Available = 'available',
  /** 等待原生确认。 */ Confirming = 'confirming',
  /** 正在关闭本机服务。 */ Stopping = 'stopping',
  /** 正在下载、验证或安装。 */ Installing = 'installing',
  /** 正在重启。 */ Restarting = 'restarting',
  /** 上次操作失败。 */ Failed = 'failed',
  /** 当前安装方式无法应用内更新。 */ Unavailable = 'unavailable'
}

/** 从 Desktop 读取的更新快照，空字符串表示当前阶段没有该数据。 */
export interface DesktopUpdateState {
  /** 当前阶段。 */ phase: DesktopUpdatePhase
  /** 已检查的候选版本。 */ version: string
  /** 候选版本的 Markdown 说明。 */ notes: string
  /** RFC3339 日期。 */ date: string
  /** 下载百分比，0 到 100。 */ percent: number
  /** 失败或成功反馈。 */ message: string
}

/** 关于页与更新页共用的包元数据。 */
interface DesktopApplication {
  /** MyGo 包版本，源码运行时可为空。 */ version: string
  /** 配置的产品作者，允许为空。 */ author: string
}

/** 识别支持软件更新的新桌面壳。
 * @returns 当前包元数据，普通浏览器或旧壳返回 undefined。
 * @example
 * const visible = desktopApplication() !== undefined
 */
export function desktopApplication(): DesktopApplication | undefined {
  if (desktopDataId() === undefined) return
  const version: unknown = Reflect.get(window, 'yqmDesktopVersion')
  const author: unknown = Reflect.get(window, 'yqmDesktopAuthor')
  if (typeof version === 'string' && typeof author === 'string') return { version, author }
}

/** 发起固定的 Desktop 更新调用并校验返回值。
 * @param action 允许的原生方法。
 * @param signal 取消本次等待及可取消的检查。
 * @param version Install 动作使用的已检查候选版本。
 * @returns 验证过的当前快照。
 * @throws 桌面桥接缺失、调用失败或收到未知协议时拒绝。
 */
export async function readDesktopUpdate(
  action: DesktopUpdateAction,
  signal?: AbortSignal,
  version?: string
): Promise<DesktopUpdateState> {
  const runtime: unknown = Reflect.get(window, 'mygo')
  if (
    !desktopApplication() ||
    !runtime ||
    typeof runtime !== 'object' ||
    !('callWith' in runtime) ||
    typeof runtime.callWith !== 'function'
  )
    throw new Error('桌面软件更新不可用')
  const result: unknown = await runtime.callWith(
    `DesktopUpdates.${action}`,
    action === DesktopUpdateAction.Install ? [version] : [],
    { signal }
  )
  if (
    !result ||
    typeof result !== 'object' ||
    !('phase' in result) ||
    !('percent' in result) ||
    typeof result.percent !== 'number' ||
    !Number.isInteger(result.percent) ||
    result.percent < 0 ||
    result.percent > 100
  )
    throw new Error('桌面软件更新状态无效')
  const phase = Object.values(DesktopUpdatePhase).find((value) => value === result.phase)
  if (phase === undefined) throw new Error('桌面软件更新阶段未知')
  return {
    phase,
    version: 'version' in result && typeof result.version === 'string' ? result.version : '',
    notes: 'notes' in result && typeof result.notes === 'string' ? result.notes : '',
    date: 'date' in result && typeof result.date === 'string' ? result.date : '',
    percent: result.percent,
    message: 'message' in result && typeof result.message === 'string' ? result.message : ''
  }
}
