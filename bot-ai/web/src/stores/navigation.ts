import { ref } from 'vue'
import { defineStore } from 'pinia'

/** 工作台的导航入口，Agent 与用量保留原稿位置。 */
export enum NavigationItem {
  /** 当前可用的 Bot 工作台。 */ Bot = 'bot',
  /** Agent 工作台入口。 */ Agent = 'agent',
  /** AI 测试独立工作台入口。 */ Testing = 'testing',
  /** 用量入口。 */ Usage = 'usage',
  /** 历史抽屉入口。 */ History = 'history',
  /** 独立设置页面。 */ Settings = 'settings'
}

/** 当前可切换工作台。 */
export type WorkspacePage =
  | NavigationItem.Bot
  | NavigationItem.Agent
  | NavigationItem.Testing
  | NavigationItem.Usage
  | NavigationItem.Settings

/** 悬浮栏的方向，默认右侧。 */
export enum NavigationDock {
  /** 左侧。 */ Left = 'left',
  /** 右侧。 */ Right = 'right'
}

/** 悬浮栏是否开启，关闭后使用顶部备用导航。 */
export enum NavigationVisibility {
  /** 显示悬浮栏。 */ On = 'on',
  /** 使用备用导航。 */ Off = 'off'
}

/** 当前浏览器的悬浮栏偏好。 */
interface NavigationPreferences {
  /** 是否使用悬浮栏，默认 true。 */ enabled: boolean
  /** 方向，默认右侧。 */ dock: NavigationDock
  /** 下次启动入口，默认 Bot。 */ startup: NavigationItem.Bot | NavigationItem.Agent
}

/** Web 专用偏好键，Desktop 状态独立。 */
const key = 'yqm-bot.web.navigation'

/** 工作台唯一导航偏好存储，挂载前恢复，使用同一个 Pinia。无后台监听。
 * @example
 * import { NavigationDock, useNavigationStore } from '@/stores/navigation'
 * const navigation = useNavigationStore(pinia)
 * navigation.initialize()
 * navigation.setDock(NavigationDock.Left)
 * // 写入失败由 navigation.storageError 展示。
 */
export const useNavigationStore = defineStore('navigation', () => {
  /** 可见和停靠偏好。 */
  const preferences = ref<NavigationPreferences>({
    enabled: true,
    dock: NavigationDock.Right,
    startup: NavigationItem.Bot
  })
  /** 读取或保存失败提示。 */
  const storageError = ref('')

  /** 恢复有效偏好，损坏数据逐项回退。 */
  function initialize(): void {
    try {
      const raw: unknown = JSON.parse(localStorage.getItem(key) ?? 'null')
      if (raw && typeof raw === 'object') {
        preferences.value = {
          enabled: !('enabled' in raw && raw.enabled === false),
          dock:
            'dock' in raw && raw.dock === NavigationDock.Left
              ? NavigationDock.Left
              : NavigationDock.Right,
          startup:
            'startup' in raw && raw.startup === NavigationItem.Agent
              ? NavigationItem.Agent
              : NavigationItem.Bot
        }
      }
    } catch {
      storageError.value = '无法读取悬浮栏偏好，已使用默认设置。'
    }
  }

  /** 保存当前窗口的导航偏好，失败仍保留窗口状态并提示，可从设置页重试。
   * @example
   * const navigation = useNavigationStore()
   * navigation.persist()
   */
  function persist(): void {
    try {
      localStorage.setItem(key, JSON.stringify(preferences.value))
      storageError.value = ''
    } catch {
      storageError.value = '导航已调整，但偏好未能保存。'
    }
  }

  /** 设置悬浮栏开关，隐藏时保留备用入口。
   * @param enabled true 为显示悬浮栏。
   */
  function setEnabled(enabled: boolean): void {
    if (typeof enabled !== 'boolean') return
    preferences.value.enabled = enabled
    persist()
  }

  /** 设置悬浮栏停靠方向。
   * @param dock 已验证的方向。
   */
  function setDock(dock: NavigationDock): void {
    if (dock !== NavigationDock.Left && dock !== NavigationDock.Right) return
    preferences.value.dock = dock
    persist()
  }

  /** 保存下次打开时的工作台。
   * @param value 支持启动的页面身份。
   */
  function setStartup(value: string): void {
    if (value !== NavigationItem.Bot && value !== NavigationItem.Agent) return
    preferences.value.startup = value
    persist()
  }

  return { preferences, storageError, initialize, persist, setEnabled, setDock, setStartup }
})
