/** Agent 工作台仅保存窗口最后选中的终端身份，存活的 PTY 目录来自 Go Server。 */
import { desktopDataId } from '@/services/desktop-workbench'

/** 读取和保存当前浏览器或桌面数据目录中的终端选择，不发起网络请求。
 * @returns 只读回选中身份及保存选择的能力，存储不可用时允许继续显示真实终端。
 * @example
 * const selection = useTerminalSelection()
 * const selected = selection.read()
 * selection.save(selected)
 */
export function useTerminalSelection() {
  const id = desktopDataId()
  const key = id ? `yqm-bot.desktop.terminals.${id}` : 'yqm-bot.web.agent-terminal'

  /** 读取选择，兼容旧桌面曾同时保存终端目录的记录。
   * @returns 浏览器上次选中的终端，数据缺失时为空字符串。
   */
  function read(): string {
    try {
      const saved: unknown = JSON.parse(localStorage.getItem(key) ?? 'null')
      if (
        saved &&
        typeof saved === 'object' &&
        'selected' in saved &&
        typeof saved.selected === 'string'
      )
        return saved.selected
    } catch {
      // 工作台仍可根据服务器提供的活动终端选择默认项。
    }
    return ''
  }

  /** 保存显示选择，真正的进程由服务端保管。
   * @param selected 终端 UUID，空值表示当前正在查看聊天。
   */
  function save(selected: string): void {
    try {
      localStorage.setItem(key, JSON.stringify({ selected }))
    } catch {
      // 存储不可用只影响默认选中项，重新进入仍可读取真实 PTY。
    }
  }

  return { read, save }
}
