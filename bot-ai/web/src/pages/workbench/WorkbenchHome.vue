<script setup lang="ts">
/** Web 工作台入口，组装外观与本地连接区块，协调检查和卸载。无外部 Props 或事件。 */
import { onMounted, onUnmounted, ref } from 'vue'
import ThemeSettings from '@/components/business/settings/ThemeSettings.vue'
import { checkLocalService, ConnectionState } from '@/services/health'
import ConnectionPanel from './blocks/connection/ConnectionPanel.vue'

/** 当前连接状态，首次进入立即检查。 */
const state = ref(ConnectionState.Checking)
/** 当前探测的取消控制，防止过期结果覆盖最近一次响应。 */
let pending: AbortController | undefined

/** 请求真实本机服务，失败时反馈可重试状态，取消的请求不更新页面。 */
async function refreshConnection(): Promise<void> {
  pending?.abort()
  const request = new AbortController()
  pending = request
  state.value = ConnectionState.Checking

  try {
    await checkLocalService(request.signal)
    if (!request.signal.aborted) state.value = ConnectionState.Ready
  } catch {
    if (!request.signal.aborted) state.value = ConnectionState.Unavailable
  } finally {
    if (pending === request) pending = undefined
  }
}

onMounted(refreshConnection)
onUnmounted(() => pending?.abort())
</script>

<template>
  <div class="flex min-h-dvh flex-col">
    <header class="border-b bg-sidebar">
      <div class="mx-auto flex max-w-5xl items-center justify-between gap-4 px-5 py-3 sm:px-8">
        <span class="text-sm font-semibold tracking-tight">yqm-bot</span>
        <ThemeSettings />
      </div>
    </header>
    <main class="mx-auto w-full max-w-xl px-5 py-12 sm:px-8 sm:py-20">
      <h1 class="mb-5 text-2xl font-semibold tracking-tight">工作台</h1>
      <ConnectionPanel :state="state" @retry="refreshConnection" />
    </main>
  </div>
</template>
