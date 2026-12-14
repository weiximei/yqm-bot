<script setup lang="ts">
/** 公共工作区 Git 状态面板。按已登记项目读取 Go 探测结果，安装由用户点击发起。
 * 卸载或更换项目会释放浏览器请求，服务端已登记的安装继续结算。
 * @example
 * <GitStatusPanel :workspace-id="registeredSpace?.id" />
 */
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import {
  GitAvailability,
  GitInstallPhase,
  GitRepositoryState,
  type GitView,
  installGit,
  readGit
} from '@/services/git'

/** 项目仅通过已登记的 UUID 传给服务。 */
const props = defineProps<{
  /** 省略时显示本机 Git 能力。 */ workspaceId?: string
  /** 环境检测内定期发现其他页签发起的安装，默认只跟踪在途任务。 */ monitor?: boolean
}>()
/** 最近一次对应当前项目的 Git 结果。 */ const view = ref<GitView>()
/** 单个检查或安装请求正在进行。 */ const busy = ref(false)
/** 请求失败时展示的错误，空串表示当前无错误。 */ const error = ref('')
/** 与当前项目及组件挂载期关联的请求信号。 */ let controller: AbortController
/** 只在已受理安装等待时安排一次复检。 */ let timer: ReturnType<typeof setTimeout> | undefined

/** Git 本机探测状态文案。 */
const statusLabels: Record<GitAvailability, string> = {
  [GitAvailability.Available]: 'Git 已可用',
  [GitAvailability.Missing]: '未检测到可用的 Git',
  [GitAvailability.CheckFailed]: '无法验证 Git'
}
/** 项目状态的可读说明。 */
const repositoryLabels: Record<GitRepositoryState, string> = {
  [GitRepositoryState.Ready]: '当前项目的 worktree 检查通过',
  [GitRepositoryState.DirectoryUnavailable]: '已登记的项目目录不可用',
  [GitRepositoryState.NotRepository]: '当前目录不是 Git 仓库',
  [GitRepositoryState.NoCommit]: '创建独立工作区需要至少一个提交',
  [GitRepositoryState.CheckFailed]: '无法核验此项目的 worktree'
}
/** Git 安装正在由 Go 或操作系统处理。 */
const installing = computed(() => {
  const phase = view.value?.installation?.phase
  return phase === GitInstallPhase.Installing || phase === GitInstallPhase.WaitingSystem
})

/** 读取 Git 状态并在安装期间安排有界的顺序轮询。
 * @param start 用户已明确点击安装时为 true，默认仅检测。
 * @returns 当前操作结算后完成，失败通过状态提示。
 */
async function refresh(start = false): Promise<void> {
  const signal = controller.signal
  const workspaceId = props.workspaceId
  if (signal.aborted || busy.value) return
  clearTimeout(timer)
  busy.value = true
  error.value = ''
  try {
    if (start) await installGit(signal)
    const next = await readGit(signal, workspaceId)
    if (signal.aborted) return
    view.value = next
  } catch (failure) {
    if (!signal.aborted) {
      error.value = failure instanceof Error ? failure.message : '无法检查本机 Git'
    }
  } finally {
    if (!signal.aborted) {
      busy.value = false
      if (installing.value || props.monitor) timer = setTimeout(() => refresh(), 2500)
    }
  }
}

watch(
  [() => props.workspaceId, () => props.monitor],
  (_scope, _previous, onCleanup) => {
    const current = new AbortController()
    controller = current
    view.value = undefined
    busy.value = false
    onCleanup(() => {
      current.abort()
      clearTimeout(timer)
    })
    return refresh()
  },
  { immediate: true }
)
</script>

<template>
  <section class="grid gap-2 rounded-xl border bg-surface p-3" aria-label="本机 Git">
    <h3 class="text-sm font-medium">本机 Git</h3>
    <div class="grid gap-1 text-xs text-muted-foreground" role="status">
      <p v-if="view">
        {{ statusLabels[view.status] }}{{ view.version ? ` · ${view.version}` : '' }}
      </p>
      <p v-else-if="busy">正在检查 Git…</p>
      <p v-if="view?.path" class="break-all">{{ view.path }}</p>
      <p v-if="view?.repository">{{ repositoryLabels[view.repository] }}</p>
      <p v-if="installing">
        {{ view?.installation?.message || '正在安装 Git…' }}
      </p>
    </div>
    <p v-if="error" class="text-xs text-danger" role="alert">{{ error }}</p>
    <p
      v-else-if="
        view?.status !== GitAvailability.Available &&
        view?.installation?.phase === GitInstallPhase.Failed
      "
      class="text-xs text-danger"
      role="alert"
    >
      {{ view.installation.message }}
    </p>
    <div class="flex flex-wrap gap-2">
      <Button size="sm" variant="outline" :disabled="busy" @click="refresh()">重新检查 Git</Button>
      <Button
        v-if="view?.canInstall"
        size="sm"
        :disabled="busy || installing"
        @click="refresh(true)"
        >安装 Git</Button
      >
      <Button
        v-if="view && view.status !== GitAvailability.Available"
        size="sm"
        variant="ghost"
        as-child
      >
        <a href="https://git-scm.com/install/" target="_blank" rel="noreferrer">Git 安装指南</a>
      </Button>
    </div>
  </section>
</template>
