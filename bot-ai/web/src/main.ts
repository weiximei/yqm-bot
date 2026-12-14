import { createPinia, disposePinia } from 'pinia'
import { createApp } from 'vue'
import { initializeTheme } from '@/composables/useTheme'
import { useNavigationStore } from '@/stores/navigation'
import App from './App.vue'
import './styles.css'

/** Web 应用实例，负责挂载工作台与释放应用级监听。 */
const app = createApp(App)
/** 只由本应用消费的全局状态容器。 */
const pinia = createPinia()
app.use(pinia)
/** 挂载前恢复少量外观偏好，释放根节点主题监听。 */
const stopTheme = initializeTheme(pinia)
useNavigationStore(pinia).initialize()

app.onUnmount(() => {
  stopTheme()
  disposePinia(pinia)
})
app.mount('#app')
import.meta.hot?.dispose(() => app.unmount())
