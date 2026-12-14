<script setup lang="ts">
/** testing-action 插槽提供当前终端的测试任务入口。Agent 私有 PTY。打开与恢复使用同一身份，标签隐藏时保留连接和缓冲。
 * Go 确认结构化消息已保存后发出 history 摘要。关闭由标签栏处理。
 */
import { readAgentSession, type AgentSession } from '@/services/agent'
import { nextTick, onMounted, onUnmounted, ref, useTemplateRef, watch } from 'vue'
import { Terminal as Emulator } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { Folder, Terminal } from '@lucide/vue'
import '@xterm/xterm/css/xterm.css'
import { Button } from '@/components/ui/button'
import {
  NativeTerminalAction,
  NativeTerminalHistory,
  NativeTerminalInput,
  NativeTerminalState,
  sendTerminal,
  terminal
} from '@/services/ai-native-terminal'
import { LocalRequestError } from '@/services/local-request'
import { readWorkspaceConflict, type WorkspaceConflict } from '@/services/task-worktrees'

/** 界面连接态区分网络中断和已确认的原生终态。 */
enum ConnectionState {
  /** 初次分配原生进程。 */ Starting = 'starting',
  /** 已经可发送原生按键。 */ Connected = 'connected',
  /** 原有进程可能仍在，等待用同一身份连接。 */ Disconnected = 'disconnected',
  /** PTY 已经退出。 */ Exited = 'exited',
  /** 服务确认终端不可用。 */ Failed = 'failed'
}

/** 原生工作台的固定身份，在父组件以 UUID 作 key。 */
const props = defineProps<{
  /** 命名连接 ID。 */ connection: string
  /** 浏览器分配且 Go 核对的进程标识。 */ id: string
  /** 恢复时引用既有归档，进程已由 Agent 服务启动。 */ archiveId?: string
  /** 重开时通过既有 UUID 读取，终端缺失时保留失败状态。 */ attachOnly?: boolean
  /** 名称或品牌。 */ label: string
  /** 当前终端属于已登记项目或临时目录。 */ workspace: string
  /** Go 已登记的展示路径。 */ path: string
  /** 此终端标签当前可见。 */ active: boolean
}>()
/** 终端已退出或启动失败时，外层分配新的终端 ID。 */
const emit = defineEmits<{
  /** 在相同项目和连接下新建终端。 */ restart: []
  /** 同一终端最近提交到 Agent 历史的目录记录。 */ history: [session: AgentSession]
  /** Go 拒绝启动时让页面确认独立工作区。 */ occupied: [conflict: WorkspaceConflict]
}>()
/** 已连接、网络中断或 Go 已确认终态。 */ const state = ref(ConnectionState.Starting)
/** 公开的进程错误。 */ const error = ref('')
/** 服务已知时才显示原生退出码。 */ const exitCode = ref<number>()
/** 持有 xterm 的视图，在切标签时保持挂载。 */ const host = useTemplateRef('host')
/** 浏览器与该进程连接的生命周期。 */ const life = new AbortController()
/** 已写入视图的 Go 输出字节游标。 */ let cursor = 0
/** 后端确认的归档阶段，旧服务省略时显示来源不可用。 */
const historyStatus = ref<NativeTerminalHistory>()
/** 当前视图已通知页面的最后一次归档修订。 */ let historyRevision = 0
/** 当前视图已通知页面的最后一次实时活动修订。 */ let activityRevision = 0
/** 目录摘要读取状态，失败时下一次终端快照继续尝试。 */ const historyError = ref('')
/** 单个浏览器读取循环。 */ let reading = false
/** 浏览器输入顺序及待发量上限。 */ let pending = 0
/** xterm 输入按键队列。 */ let queue = Promise.resolve()
/** 当前标签的实际终端显示。 */ let display: Emulator | undefined
/** 终端 resize 由浏览器观察尺寸变化。 */ let observer: ResizeObserver | undefined
/** xterm 的尺寸计算扩展。 */ let addon: FitAddon | undefined
/** 最近已发送的列行组合，尺寸不变时不重复输出。 */
let lastSize = ''
/** 保存一帧待处理的布局刷新，窗口缩放动作合并。 */
let layoutFrame: number | undefined
/** 主题根节点的亮暗变化立即更新现有 xterm。 */ let theme: MutationObserver | undefined

/** 同步终端主题色，不清除现有画面。 */
function applyTheme(): void {
  if (!host.value || !display) return
  const css = getComputedStyle(host.value)
  const get = css.getPropertyValue.bind(css)
  display.options.theme = {
    background: get('--background').trim(),
    foreground: get('--foreground').trim(),
    cursor: get('--primary').trim(),
    selectionBackground: get('--sidebar-item-selected').trim()
  }
}

/** 合并浏览器布局事件并只在列行改变时同步 PTY。 */
function fit(): void {
  if (
    state.value !== ConnectionState.Connected ||
    !props.active ||
    !host.value?.clientWidth ||
    !display ||
    !addon
  )
    return
  if (layoutFrame !== undefined) return
  layoutFrame = requestAnimationFrame(() => {
    layoutFrame = undefined
    if (!props.active || state.value !== ConnectionState.Connected || !display || !addon) return
    addon.fit()
    const cols = Math.max(20, Math.min(400, display.cols))
    const rows = Math.max(5, Math.min(200, display.rows))
    const size = cols + 'x' + rows
    if (size === lastSize) return
    lastSize = size
    write({ kind: NativeTerminalInput.Resize, cols, rows })
  })
}

/** 将用户原生输入和 resize 确定性地发送到当前终端。
 * @param input 浏览器实际键盘或窗口事件。
 */
function write(input: Parameters<typeof sendTerminal>[2]): void {
  if (
    state.value !== ConnectionState.Connected ||
    pending >= 32 ||
    (input.kind === NativeTerminalInput.Input &&
      (!input.text || new TextEncoder().encode(input.text).length > 8192))
  )
    return
  pending++
  queue = queue
    .then(async () => {
      if (life.signal.aborted || state.value !== ConnectionState.Connected) return
      try {
        await sendTerminal(props.connection, props.id, input, life.signal)
      } catch (failure) {
        if (!life.signal.aborted)
          error.value = failure instanceof Error ? failure.message : '原生输入未确认'
      }
    })
    .finally(() => pending--)
}

/** 启动明确授权的新进程，或仅以字节游标恢复原进程。
 * @param start 首次挂载为 true，恢复只读原 UUID。
 * @returns 终态确认或订阅中断。
 */
async function connect(start: boolean): Promise<void> {
  if (reading || life.signal.aborted) return
  reading = true
  error.value = ''
  let action = start ? NativeTerminalAction.Open : NativeTerminalAction.Read
  try {
    while (!life.signal.aborted) {
      const value = await terminal(
        props.connection,
        props.id,
        action,
        life.signal,
        cursor,
        props.workspace,
        true
      )
      action = NativeTerminalAction.Read
      cursor = value.cursor
      if (value.reset) display?.reset()
      if (value.text) display?.write(value.text)
      historyStatus.value = value.historyStatus ?? NativeTerminalHistory.Unavailable
      const ended =
        value.state === NativeTerminalState.Exited || value.state === NativeTerminalState.Failed
      if (
        value.historyRevision > 0 &&
        (value.historyRevision > historyRevision ||
          value.activityRevision > activityRevision ||
          ended)
      )
        await publishHistory(value.historyRevision, value.activityRevision)
      if (life.signal.aborted) return
      if (ended) {
        state.value =
          value.state === NativeTerminalState.Exited
            ? ConnectionState.Exited
            : ConnectionState.Failed
        exitCode.value = value.exitCode
        return
      }
      const ready =
        state.value !== ConnectionState.Connected && value.state === NativeTerminalState.Running
      state.value =
        value.state === NativeTerminalState.Running
          ? ConnectionState.Connected
          : ConnectionState.Starting
      if (ready) {
        lastSize = ''
        fit()
        if (props.active) display?.focus()
      }
    }
  } catch (failure) {
    if (!life.signal.aborted) {
      const conflict = action === NativeTerminalAction.Open && readWorkspaceConflict(failure)
      if (conflict) {
        emit('occupied', conflict)
        return
      }
      state.value =
        failure instanceof LocalRequestError &&
        (action === NativeTerminalAction.Open || failure.status === 404)
          ? ConnectionState.Failed
          : ConnectionState.Disconnected
      error.value = failure instanceof Error ? failure.message : '终端连接中断'
    }
  } finally {
    reading = false
  }
}

/** 从 Agent 服务读取已提交的目录行及当前实时状态，失败时保留修订供重试。
 * @param revision 从终端快照确认的持久化修订。
 * @param revisionActivity 从终端快照确认的实时活动修订。
 * @returns 已通知页面、已删除或保留重试状态。
 */
async function publishHistory(revision: number, revisionActivity: number): Promise<void> {
  try {
    const item = await readAgentSession(props.archiveId ?? props.id, life.signal)
    if (life.signal.aborted) return
    emit('history', item)
    historyRevision = revision
    activityRevision = revisionActivity
    historyError.value = ''
  } catch (failure) {
    if (life.signal.aborted) return
    if (failure instanceof LocalRequestError && failure.status === 404) {
      historyRevision = revision
      activityRevision = revisionActivity
      return
    }
    historyError.value = '未能刷新项目对话'
  }
}

onMounted(async () => {
  if (!host.value) return
  display = new Emulator({
    screenReaderMode: true,
    scrollback: 2000,
    fontSize: 13,
    lineHeight: 1.35
  })
  addon = new FitAddon()
  display.loadAddon(addon)
  display.open(host.value)
  display.onData((text) => write({ kind: NativeTerminalInput.Input, text }))
  observer = new ResizeObserver(fit)
  observer.observe(host.value)
  theme = new MutationObserver(applyTheme)
  theme.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['data-mode', 'data-theme']
  })
  applyTheme()
  await connect(!props.archiveId && !props.attachOnly)
})
onUnmounted(() => {
  life.abort()
  if (layoutFrame !== undefined) cancelAnimationFrame(layoutFrame)
  observer?.disconnect()
  theme?.disconnect()
  display?.dispose()
})
watch(
  () => props.active,
  async (active) => {
    if (!active) return
    await nextTick()
    fit()
  }
)

/** 当前连接状态的展示文案。 */
const labels: Record<ConnectionState, string> = {
  [ConnectionState.Starting]: '正在启动终端，首次打开可能需要准备组件',
  [ConnectionState.Connected]: '已连接',
  [ConnectionState.Disconnected]: '连接中断',
  [ConnectionState.Exited]: '已退出',
  [ConnectionState.Failed]: '未能连接'
}
/** 归档状态与终端连接各自反映真实结果。 */
const historyLabels: Record<NativeTerminalHistory, string> = {
  [NativeTerminalHistory.Pending]: '首条消息提交后保存',
  [NativeTerminalHistory.Saved]: '已保存到代理历史',
  [NativeTerminalHistory.Unavailable]: '未能获取终端会话来源',
  [NativeTerminalHistory.Failed]: '终端历史同步失败'
}
</script>

<template>
  <section
    class="agent-terminal grid min-h-0 min-w-0 flex-1 grid-rows-[auto_minmax(0,1fr)_auto] overflow-hidden rounded-lg border"
    aria-label="Agent 原生 CLI 终端"
  >
    <header class="flex min-w-0 items-center gap-2 border-b px-3 py-2 text-xs">
      <Terminal class="size-4 shrink-0" /><strong class="shrink-0">{{ label }} 终端</strong>
      <span
        class="ml-auto flex min-w-0 items-center gap-1 truncate text-muted-foreground"
        :title="path"
        ><Folder class="size-4 shrink-0" /><span class="truncate">{{
          path || '临时目录'
        }}</span></span
      >
      <slot name="testing-action" />
      <Button
        v-if="state === ConnectionState.Disconnected"
        variant="outline"
        size="sm"
        @click="connect(false)"
        >重新连接</Button
      >
      <Button
        v-else-if="state === ConnectionState.Exited || state === ConnectionState.Failed"
        variant="outline"
        size="sm"
        @click="emit('restart')"
        >新建终端</Button
      >
    </header>
    <div
      ref="host"
      class="agent-terminal-output min-h-0 min-w-0 bg-background p-4"
      aria-label="原生 CLI 输出"
    />
    <footer
      class="flex flex-wrap items-center gap-2 border-t bg-surface px-3 py-2 text-[11px] text-muted-foreground"
      role="status"
    >
      <span :class="state === ConnectionState.Connected ? 'text-success' : 'text-warning'"
        >● {{ labels[state] }}</span
      >
      <span>· 本地 CLI</span>
      <span v-if="historyStatus">· {{ historyError || historyLabels[historyStatus] }}</span>
      <span v-if="error">{{ error }}</span>
      <span class="ml-auto">{{
        exitCode !== undefined
          ? '退出码 ' + exitCode
          : state === ConnectionState.Connected
            ? 'Ctrl+C 中断'
            : '输入暂停'
      }}</span>
    </footer>
  </section>
</template>

<style scoped>
.agent-terminal-output {
  contain: size layout;
  overflow: hidden;
}

.agent-terminal {
  grid-template-columns: minmax(0, 1fr);
  margin: 12px max(24px, var(--workspace-navigation-clearance)) 20px 20px;
}
@media (max-width: 640px) {
  .agent-terminal {
    margin-inline: 8px;
  }
}
</style>
