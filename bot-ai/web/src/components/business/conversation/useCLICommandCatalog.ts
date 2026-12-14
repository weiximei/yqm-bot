/** 聊天输入框只订阅按品牌预读的 CLI 目录，显示启动或设置触发的加载状态。
 * @example
 * import { useCLICommandCatalog } from './useCLICommandCatalog'
 * const { catalog, loading, failure } = useCLICommandCatalog(connection)
 */
import { computed, type Ref } from 'vue'
import type { NativeCommandConnection } from '@/services/native-conversation'
import { cliCommandKey, useCLICommandsStore } from '@/stores/cli-commands'

/** 从全局目录读取当前品牌及预读状态。
 * @param connection 当前对话的实际连接，群聊未选择回复者时为空。
 * @returns 品牌目录及首次读取的等待或错误状态。
 */
export function useCLICommandCatalog(
  connection: Readonly<Ref<NativeCommandConnection | undefined>>
) {
  /** 同窗口的 Bot 与 Agent 只维护一份品牌连接目录。 */
  const commands = useCLICommandsStore()
  /** 实际连接的目录身份，群聊未选择回复者时为空。 */
  const key = computed(() => (connection.value ? cliCommandKey(connection.value) : undefined))
  /** 最近一次成功预读的同品牌命令。 */
  const catalog = computed(() => (key.value ? commands.catalogs.get(key.value) : undefined))
  /** 只有当前还没有目录时才展示首次加载状态。 */
  const loading = computed(() => !catalog.value && !!key.value && commands.loading(key.value))
  /** 有旧目录时静默保留，首次读取失败时提供公开提示。 */
  const failure = computed(() =>
    !catalog.value && key.value ? (commands.failures.get(key.value) ?? '') : ''
  )

  return { catalog, loading, failure }
}
