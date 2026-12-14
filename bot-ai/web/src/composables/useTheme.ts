import { readonly } from 'vue'
import { storeToRefs, type Pinia } from 'pinia'
import { colorModes, themes, useThemeStore } from '@/stores/theme'

export { ColorMode, SurfaceMaterial, ThemeId } from '@/stores/theme'

/**
 * 主题只读适配层：唯一状态由 Pinia theme store 拥有，保留既有组件调用方式和主题注册表。
 * 应用先注册 Pinia 并 initializeTheme；组件不重复初始化、不自行读写存储或创建监听。
 * @example
 * import { ColorMode, ThemeId, useTheme } from '@/composables/useTheme'
 * const { currentTheme, setTheme, setColorMode, storageError } = useTheme()
 * setTheme(ThemeId.Violet)
 * setColorMode(ColorMode.System)
 * // storageError.value 非空时展示失败提示；组件无额外清理责任。
 */

/** 在挂载前初始化指定应用的主题，保持首屏偏好恢复与监听释放责任明确。
 * @param pinia 已通过 app.use(pinia) 注册的应用实例。
 * @returns 应用卸载 / 热替换时调用的监听清理函数，重复调用安全。
 * @example
 * import { createApp } from 'vue'
 * import { createPinia } from 'pinia'
 * import App from '@/App.vue'
 * import { initializeTheme } from '@/composables/useTheme'
 * const app = createApp(App)
 * const pinia = createPinia()
 * app.use(pinia)
 * const dispose = initializeTheme(pinia)
 * app.onUnmount(dispose)
 * app.mount('#app')
 */
export function initializeTheme(pinia: Pinia): () => void {
  return useThemeStore(pinia).initialize()
}

/** 获取当前应用的共享主题状态，不创建副本或监听。
 * @param pinia 可选的显式 Pinia 实例；组件内由已注册的应用自动注入。
 * @returns 注册表、只读状态、失败提示与主题操作，解构后仍保持响应式。
 * @throws 无可用 Pinia 实例时传播 Pinia 初始化错误。
 */
export function useTheme(pinia?: Pinia) {
  const store = useThemeStore(pinia)
  const {
    currentTheme,
    colorMode,
    resolvedMode,
    currentLabel,
    storageError,
    material,
    blurStrength
  } = storeToRefs(store)
  return {
    themes,
    colorModes,
    currentTheme: readonly(currentTheme),
    currentLabel: readonly(currentLabel),
    colorMode: readonly(colorMode),
    resolvedMode: readonly(resolvedMode),
    storageError: readonly(storageError),
    material: readonly(material),
    blurStrength: readonly(blurStrength),
    setMaterial: store.setMaterial,
    setBlurStrength: store.setBlurStrength,
    setTheme: store.setTheme,
    setColorMode: store.setColorMode,
    resetTheme: store.resetTheme
  }
}
