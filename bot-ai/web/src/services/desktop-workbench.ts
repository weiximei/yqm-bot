/** MyGo 在已核对的同源页面加载前写入数据目录摘要、应用显示名称和窗口布局能力。
 * 普通浏览器没有这些元数据。摘要用于生命周期和偏好分区，布局能力只影响渲染。
 * @example
 * import { desktopDataId } from '@/services/desktop-workbench'
 * const desktop = desktopDataId() !== undefined
 */

/** 读取只在 MyGo 窗口中可用的偏好分区。
 * @returns 小写十六进制摘要，普通浏览器或无效值返回 undefined。
 */
export function desktopDataId(): string | undefined {
  const value: unknown = Reflect.get(window, 'yqmDesktopDataId')
  return typeof value === 'string' && /^[a-f0-9]{64}$/.test(value) ? value : undefined
}

/** 读取 MyGo 从打包配置注入的标题栏名称。
 * @returns 配置的显示名称，普通浏览器、旧桌面壳或无效值返回 undefined。
 * @example
 * import { desktopAppName } from '@/services/desktop-workbench'
 * const title = desktopAppName() ?? document.title
 */
export function desktopAppName(): string | undefined {
  if (desktopDataId() === undefined) return
  const value: unknown = Reflect.get(window, 'yqmDesktopAppName')
  return typeof value === 'string' && value.trim() !== '' ? value : undefined
}

/** 识别原生壳已将三颗交通灯定位到内容区的 macOS 窗口。
 * @returns 已核验的桌面标记和内嵌能力均存在时为 true，旧壳沿用独立标题区。
 * @example
 * import { desktopUsesInsetTrafficLights } from '@/services/desktop-workbench'
 * const insetTrafficLights = desktopUsesInsetTrafficLights()
 */
export function desktopUsesInsetTrafficLights(): boolean {
  return (
    desktopDataId() !== undefined && Reflect.get(window, 'yqmDesktopInsetTrafficLights') === true
  )
}

/** 识别可将原生 Windows 右侧窗口按钮叠入内容工具栏的桌面壳。
 * @returns 同源桌面标记及对应能力可用时为 true，浏览器及旧壳返回 false。
 * @example
 * import { desktopUsesRightWindowControls } from '@/services/desktop-workbench'
 * const rightWindowControls = desktopUsesRightWindowControls()
 */
export function desktopUsesRightWindowControls(): boolean {
  return (
    desktopDataId() !== undefined && Reflect.get(window, 'yqmDesktopRightWindowControls') === true
  )
}

/** 原生菜单栏允许定位的工作台目标。协议值与 MyGo DestinationKind 一致。 */
export enum DesktopDestinationKind {
  /** 打开全局设置。 */ Settings = 'settings',
  /** 打开实际 Bot 会话。 */ Bot = 'bot',
  /** 打开实际 Agent 会话或原生归档。 */ Agent = 'agent',
  /** 打开指定项目的测试报告。 */ Testing = 'testing'
}

/** 原生面板定位请求。只包含已验证的身份，无执行指令。 */
export interface DesktopDestination {
  /** 由原生白名单允许的页面目标。 */ kind: DesktopDestinationKind
  /** Bot 复合会话键或 Agent、测试 UUID，设置时为空。 */ id: string
  /** Bot 或测试项目 UUID，其余为空。 */ owner: string
}

/** 单页监听的原生入口事件。可在 Web 初始化前写入待处理值。 */
export const desktopDestinationEvent = 'yqm-desktop-destination'

/** 临时保存菜单栏入口的 WebView 属性。读取后删除，避免页面重复处理。 */
const desktopDestinationKey = 'yqmDesktopDestination'

/** Go Server 的标准 UUID v4，其余值无法作为原生定位参数。 */
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i

/** 兼容旧 Desktop 序号与 Web 新建的 UUID 会话键。
 * @param owner 已验证的 Bot UUID。
 * @param id 需要定位的会话键。
 * @returns 会话键格式正确且归属于该 Bot。
 */
function belongsToBot(owner: string, id: string): boolean {
  if (!id.startsWith(owner + ':')) return false
  const suffix = id.slice(owner.length + 1)
  return suffix.startsWith('web:') ? uuid.test(suffix.slice(4)) : /^[0-9]{1,19}$/.test(suffix)
}

/** 在同源 Desktop 页面消费一次菜单栏定位。对未知目标、安全校验失败或普通浏览器返回 undefined。
 * @returns 已校验的定位目标，缺失或无效时返回 undefined。
 * @example
 * import { desktopDestinationEvent, takeDesktopDestination } from '@/services/desktop-workbench'
 * const receive = () => { const target = takeDesktopDestination(); if (target) console.info(target.kind) }
 * window.addEventListener(desktopDestinationEvent, receive)
 * window.removeEventListener(desktopDestinationEvent, receive)
 */
export function takeDesktopDestination(): DesktopDestination | undefined {
  if (desktopDataId() === undefined) return
  const value: unknown = Reflect.get(window, desktopDestinationKey)
  Reflect.deleteProperty(window, desktopDestinationKey)
  if (!value || typeof value !== 'object' || !('kind' in value)) return
  const { kind } = value
  if (kind === DesktopDestinationKind.Settings) return { kind, id: '', owner: '' }
  if (!('id' in value) || typeof value.id !== 'string') return
  if (kind === DesktopDestinationKind.Agent)
    return uuid.test(value.id) ? { kind, id: value.id, owner: '' } : undefined
  if (kind !== DesktopDestinationKind.Bot && kind !== DesktopDestinationKind.Testing) return
  if (!('owner' in value) || typeof value.owner !== 'string' || !uuid.test(value.owner)) return
  if (
    kind === DesktopDestinationKind.Bot
      ? !belongsToBot(value.owner, value.id)
      : !uuid.test(value.id)
  )
    return
  return { kind, id: value.id, owner: value.owner }
}
