import { computed, onScopeDispose, ref } from 'vue'
import { defineStore } from 'pinia'

/**
 * 主题领域 Pinia store：每个 Pinia 实例独立持有主题、模式、错误和唯一媒体监听。
 * 依赖浏览器 DOM / matchMedia / localStorage，应用挂载前 initialize，退出时调用清理函数。
 * Web 使用独立 origin 下的持久化键，保留既有偏好语义；所有 ref 均返回给 Pinia，组件通过 useTheme 只读适配层消费。
 * 新预设同时扩展本模块注册表与 styles.css；不使用通用持久化插件重复写入或保存资源句柄。
 * @example
 * import { createPinia } from 'pinia'
 * import { ColorMode, useThemeStore } from '@/stores/theme'
 * const pinia = createPinia() // 实际应用在 app.use(pinia) 后使用同一个实例。
 * const store = useThemeStore(pinia)
 * const dispose = store.initialize()
 * store.setColorMode(ColorMode.System)
 * // 展示 store.storageError；应用退出时 dispose()，store.$dispose() 也会释放监听。
 */
/** 可持久化的主题色，与亮暗模式独立。 */
export enum ThemeId {
  /** 默认鸢尾紫。 */
  Violet = 'violet',
  /** 雾霭蓝。 */
  Blue = 'blue',
  /** 松石绿。 */
  Green = 'green',
  /** 暖琥珀。 */
  Amber = 'amber'
}

/** 主题选项契约；稳定 ID 用于持久化，显示名称与 Figma 外观设置一致。 */
interface ThemeOption {
  /** 跨版本稳定 ID；四个预设的稳定标识；保留已有 blue / violet 偏好。 */
  readonly id: ThemeId
  /** 设置入口中展示的中文名称。 */
  readonly label: string
}

/** 可操作的主题色注册表；色值仅在 styles.css 定义。 */
export const themes = [
  { id: ThemeId.Violet, label: '鸢尾紫' },
  { id: ThemeId.Blue, label: '雾霭蓝' },
  { id: ThemeId.Green, label: '松石绿' },
  { id: ThemeId.Amber, label: '暖琥珀' }
] as const satisfies readonly ThemeOption[]

/** 用户的亮暗偏好，独立于主题色保存。 */
export enum ColorMode {
  /** 固定亮色。 */
  Light = 'light',
  /** 默认固定暗色。 */
  Dark = 'dark',
  /** 实时跟随系统设置。 */
  System = 'system'
}

/** 公共浮层和侧栏的界面材质。 */
export enum SurfaceMaterial {
  /** 使用实心主题表面。 */ Solid = 'solid',
  /** 使用带背后虚化的主题表面。 */ Glass = 'glass'
}

/** Web 材质及磨砂强度的联合存储键。 */
const materialStorageKey = 'yqm-bot.web.material'

/** 实际应用的亮暗模式，解析后只包含固定模式。 */
type ResolvedColorMode = Exclude<ColorMode, ColorMode.System>

/** 模式选项，用于设置入口；ID 保存偏好，label 仅用于展示。 */
interface ColorModeOption {
  /** 固定亮、固定暗或跟随系统的持久化标识。 */
  readonly id: ColorMode
  /** 用户可见的模式名称。 */
  readonly label: string
}

/** 亮暗模式注册表，不与主题色混用。 */
export const colorModes = [
  { id: ColorMode.Light, label: '亮色' },
  { id: ColorMode.Dark, label: '暗色' },
  { id: ColorMode.System, label: '跟随系统' }
] as const satisfies readonly ColorModeOption[]

/** 无偏好或偏好无效时使用 Figma 的鸢尾紫。 */
export const defaultTheme: ThemeId = ThemeId.Violet
/** 首次启动使用设计默认暗色；用户可单独改为跟随系统。 */
export const defaultColorMode: ColorMode = ColorMode.Dark
/** Web 的主题色存储键，保留当前浏览器来源下的选择。 */
const themeStorageKey = 'yqm-bot.web.theme'
/** 独立存储亮暗模式，缺失或非法值不影响主题色。 */
const modeStorageKey = 'yqm-bot.web.color-mode'
/** 创建或获取当前应用的主题 store；具体初始化、失败和释放步骤见模块使用示例。
 * @param pinia 可选 Pinia 实例；组件外初始化应显式传入已注册的实例。
 * @returns 同一 Pinia 内共享的主题状态和操作；不同 Pinia 实例互相隔离。
 * @throws 未提供实例且未安装 Pinia 时，由 Pinia 抛出初始化错误。
 */
export const useThemeStore = defineStore('theme', () => {
  /** 全应用共享的主题色，默认鸢尾紫。 */
  const currentTheme = ref<ThemeId>(defaultTheme)
  /** 用户选择的亮暗策略，默认固定暗色。 */
  const colorMode = ref<ColorMode>(defaultColorMode)
  /** 浮层材质，默认毛玻璃。 */
  const material = ref(SurfaceMaterial.Glass)
  /** 毛玻璃强度，单位 CSS px，默认 24。 */
  const blurStrength = ref(24)
  /** 材质读取或写入失败时显示。 */
  const materialError = ref('')
  /** 系统是否偏好暗色，只在 system 策略下影响实际外观。 */
  const systemDark = ref(false)
  /** 两类偏好的最近读写错误各自保留，避免一次成功掩盖另一项失败。 */
  const preferenceErrors = ref({
    /** 主题色最近一次读取或保存的失败提示；空串表示无错误。 */
    theme: '',
    /** 亮暗模式最近一次读取或保存的失败提示；空串表示无错误。 */
    mode: ''
  })
  /** 当前实际模式；系统变化不修改用户的 system 偏好。 */
  const resolvedMode = computed<ResolvedColorMode>(() =>
    colorMode.value === ColorMode.System
      ? systemDark.value
        ? ColorMode.Dark
        : ColorMode.Light
      : colorMode.value
  )
  /** 设置入口展示的当前主题名称。 */
  const currentLabel = computed(
    () => themes.find((theme) => theme.id === currentTheme.value)?.label ?? themes[0].label
  )
  /** 当前窗口需要展示的存储错误；空串表示最近读写无错误。 */
  const storageError = computed(() =>
    [preferenceErrors.value.theme, preferenceErrors.value.mode, materialError.value]
      .filter(Boolean)
      .join(' ')
  )
  /** 当前初始化持有的监听清理函数，重复初始化前先释放，避免 HMR 累积。 */
  let stopListening: (() => void) | undefined

  /** 校验不可信主题 ID。
   * @param value 来自存储或运行时调用的未知值。
   * @returns 是否为已注册的主题色。
   */
  function isTheme(value: unknown): value is ThemeId {
    return themes.some((theme) => theme.id === value)
  }

  /** 校验不可信模式 ID。
   * @param value 来自存储或运行时调用的未知值。
   * @returns 是否为 light、dark 或 system。
   */
  function isColorMode(value: unknown): value is ColorMode {
    return colorModes.some((mode) => mode.id === value)
  }

  /** 将共享状态应用于 html，使页面、原生控件与 body 内的 Teleport 同步换肤。 */
  function applyTheme(): void {
    const root = document.documentElement
    root.dataset.material = material.value
    root.style.setProperty('--material-blur', `${blurStrength.value}px`)
    root.dataset.theme = currentTheme.value
    root.dataset.mode = resolvedMode.value
    root.classList.toggle('dark', resolvedMode.value === ColorMode.Dark)
  }

  /** 独立读取主题色和亮暗模式偏好；缺失或无效值回退，读取异常不会阻断启动。 */
  function restorePreferences(): void {
    try {
      const saved = localStorage.getItem(themeStorageKey)
      currentTheme.value = isTheme(saved) ? saved : defaultTheme
      preferenceErrors.value.theme = ''
    } catch {
      currentTheme.value = defaultTheme
      preferenceErrors.value.theme = '无法读取主题色偏好，已使用默认主题色。'
    }
    try {
      const saved = localStorage.getItem(modeStorageKey)
      colorMode.value = isColorMode(saved) ? saved : defaultColorMode
      preferenceErrors.value.mode = ''
    } catch {
      colorMode.value = defaultColorMode
      preferenceErrors.value.mode = '无法读取亮暗偏好，已使用默认暗色。'
    }
  }

  /** 读取材质选项，未知值采用初始主题设置。 */
  function restoreMaterial(): void {
    try {
      const saved: unknown = JSON.parse(localStorage.getItem(materialStorageKey) ?? 'null')
      if (saved && typeof saved === 'object') {
        material.value =
          'material' in saved && saved.material === SurfaceMaterial.Solid
            ? SurfaceMaterial.Solid
            : SurfaceMaterial.Glass
        if ('blur' in saved && typeof saved.blur === 'number' && Number.isFinite(saved.blur))
          blurStrength.value = Math.max(8, Math.min(40, Math.round(saved.blur / 4) * 4))
      }
    } catch {
      materialError.value = '无法读取界面材质偏好，已使用默认设置。'
    }
  }

  /** 应用材质并尝试保存，写入失败反馈给外观设置。 */
  function persistMaterial(): void {
    applyTheme()
    try {
      localStorage.setItem(
        materialStorageKey,
        JSON.stringify({ material: material.value, blur: blurStrength.value })
      )
      materialError.value = ''
    } catch {
      materialError.value = '界面材质已切换，但偏好未能保存。'
    }
  }

  /** 设置公共表面的材质。
   * @param value 纯色或毛玻璃。
   */
  function setMaterial(value: SurfaceMaterial): void {
    if (value !== SurfaceMaterial.Glass && value !== SurfaceMaterial.Solid) return
    material.value = value
    persistMaterial()
  }

  /** 更新磨砂强度，仅在毛玻璃材质下使用。
   * @param value CSS px，约束为 8 至 40 且按 4 递增。
   */
  function setBlurStrength(value: number): void {
    if (!Number.isFinite(value)) return
    blurStrength.value = Math.max(8, Math.min(40, Math.round(value / 4) * 4))
    persistMaterial()
  }

  /** 在 Vue 挂载前恢复偏好并监听系统模式；重复调用释放旧监听。
   * @returns 应用卸载或热替换时调用的清理函数，重复清理安全，不删除偏好。
   */
  function initialize(): () => void {
    stopListening?.()
    restorePreferences()
    restoreMaterial()
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    systemDark.value = media.matches
    applyTheme()

    /** 仅更新系统信息，固定亮暗模式不被系统切换覆盖。 */
    function handleSystemChange(): void {
      systemDark.value = media.matches
      if (colorMode.value === ColorMode.System) applyTheme()
    }

    media.addEventListener('change', handleSystemChange)

    /** 释放本次初始化的唯一系统监听，不影响较新的初始化实例。 */
    function dispose(): void {
      media.removeEventListener('change', handleSystemChange)
      if (stopListening === dispose) stopListening = undefined
    }

    stopListening = dispose
    return dispose
  }

  /** 即时切换主题色并单独保存；非法 ID 被忽略，存储失败通过 storageError 报告。
   * @param theme 已注册的主题 ID，不影响当前亮暗偏好或页面状态。
   */
  function setTheme(theme: ThemeId): void {
    if (!isTheme(theme)) return
    currentTheme.value = theme
    applyTheme()
    try {
      localStorage.setItem(themeStorageKey, theme)
      preferenceErrors.value.theme = ''
    } catch {
      preferenceErrors.value.theme = '主题色已切换，但无法保存；重启后可能恢复原选择。'
    }
  }

  /** 即时切换亮暗策略并保存；选择 system 时采用当前系统值，失败仍保留本次外观。
   * @param mode 固定亮色、固定暗色或跟随系统，不影响主题色和页面状态。
   */
  function setColorMode(mode: ColorMode): void {
    if (!isColorMode(mode)) return
    colorMode.value = mode
    applyTheme()
    try {
      localStorage.setItem(modeStorageKey, mode)
      preferenceErrors.value.mode = ''
    } catch {
      preferenceErrors.value.mode = '亮暗模式已切换，但无法保存；重启后可能恢复原选择。'
    }
  }

  /** 恢复鸢尾紫及固定暗色；两项独立保存，任何失败均保留提示，不伪报保存成功。 */
  function resetTheme(): void {
    setTheme(defaultTheme)
    setColorMode(defaultColorMode)
  }

  onScopeDispose(() => stopListening?.())
  return {
    currentTheme,
    material,
    blurStrength,
    setMaterial,
    setBlurStrength,
    colorMode,
    systemDark,
    preferenceErrors,
    resolvedMode,
    currentLabel,
    storageError,
    initialize,
    setTheme,
    setColorMode,
    resetTheme
  }
})
