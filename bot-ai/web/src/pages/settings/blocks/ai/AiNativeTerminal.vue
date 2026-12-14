<script setup lang="ts">
/** 设置页私有原生 CLI 终端。只显示、输入和调整尺寸，进程归 Go 所有。
 * 父级传入已保存的命名连接，关闭或卸载会回收浏览器订阅和 Go 会话。
 */
import { nextTick, onMounted, onUnmounted, ref, useTemplateRef } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import {
  NativeTerminalAction,
  NativeTerminalInput,
  NativeTerminalState,
  sendTerminal,
  stopNativeTerminalOnExit,
  terminal as requestTerminal
} from '@/services/ai-native-terminal'

/** 当前面板的输入契约，连接 ID 在父级以 key 固定。 */
const props = defineProps<{
  /** 已保存的连接 UUID。 */ connectionId: string
  /** 当前连接的显示名称。 */ name: string
  /** 目录工具的授权说明，非空时使用登录终端入口。 */ loginHint?: string
}>()
/** 原生终端的模态框状态。 */
const open = ref(false)
/** 控件挂载之后的真实 xterm 容器。 */
const host = useTemplateRef('host')
/** 当前 Go 进程的公开状态。 */
const state = ref(NativeTerminalState.Starting)
/** 请求与用户输入失败时的提示。 */
const error = ref('')
/** 当前操作的生命周期，包括终端输出和浏览器输入。 */
let life: AbortController | undefined
/** 本次 Go 进程的专用身份。 */
let id = ''
/** 终端数据展示、键盘监听和 CSS 资源。 */
let display: Terminal | undefined
/** 终端尺寸变化被归并在一次布局后处理。 */
let resize: ResizeObserver | undefined
/** 入队的用户按键必须按事件顺序发出。 */
let send = Promise.resolve()
/** 最多保留短时间尚未写入 Go 的少量按键，防止后端阻塞时无限排队。 */
let pending = 0

onMounted(() => window.addEventListener('pagehide', stopOnExit))
onUnmounted(() => {
  window.removeEventListener('pagehide', stopOnExit)
  dispose()
})

/** 通知 Go 关闭即将离开页面的终端，同时取消浏览器订阅。 */
function stopOnExit(): void {
  const session = id
  id = ''
  dispose()
  if (session) stopNativeTerminalOnExit(props.connectionId, session).catch(() => undefined)
}

/** 关闭 Dialog 并回收 browser 与 Go 所属资源。 */
function dispose(): void {
  const session = id
  const active = !!life
  life?.abort()
  life = undefined
  id = ''
  resize?.disconnect()
  resize = undefined
  display?.dispose()
  display = undefined
  if (active && session) {
    requestTerminal(
      props.connectionId,
      session,
      NativeTerminalAction.Stop,
      new AbortController().signal
    ).catch(() => undefined)
  }
  open.value = false
}

/** 由用户输入一个短操作，始终保留明确的事件顺序。
 * @param input 实际按键或尺寸变化。
 */
function queue(input: Parameters<typeof sendTerminal>[2]): void {
  const controller = life
  const session = id
  if (!controller || state.value !== NativeTerminalState.Running) return
  if (pending >= 48) {
    error.value = '终端输入积压，请等待后再试。'
    return
  }
  if (
    input.kind === NativeTerminalInput.Input &&
    new TextEncoder().encode(input.text).length > 8192
  ) {
    error.value = '粘贴内容过长，请分段输入。'
    return
  }
  pending++
  send = send
    .then(async () => {
      if (controller.signal.aborted) return
      try {
        await sendTerminal(props.connectionId, session, input, controller.signal)
      } catch (failure) {
        if (!controller.signal.aborted)
          error.value = failure instanceof Error ? failure.message : '无法写入原生 CLI'
      }
    })
    .finally(() => pending--)
}

/** 同步终端容器大小，避免窗口滚动尺寸造成循环调整。
 * @param addon 当前实例的尺寸计算扩展。
 */
function fit(addon: FitAddon): void {
  if (!display || !host.value) return
  addon.fit()
  const cols = Math.max(20, Math.min(400, display.cols))
  const rows = Math.max(5, Math.min(200, display.rows))
  queue({ kind: NativeTerminalInput.Resize, cols, rows })
}

/** 用户主动启动本机工具并持续读取同一终端的输出。
 * @returns 当前终端终态到达、停止或失败后完成。
 */
async function launch(): Promise<void> {
  if (open.value) return
  const controller = new AbortController()
  const session = crypto.randomUUID()
  life = controller
  id = session
  open.value = true
  state.value = NativeTerminalState.Starting
  error.value = ''
  await nextTick()
  if (controller.signal.aborted || !host.value) return
  const palette = getComputedStyle(host.value)
  const background = palette.getPropertyValue('--background').trim()
  const foreground = palette.getPropertyValue('--foreground').trim()
  const emulator = new Terminal({
    allowProposedApi: false,
    screenReaderMode: true,
    scrollback: 2000,
    theme: { background, foreground, cursor: foreground },
    fontSize: 13
  })
  const addon = new FitAddon()
  display = emulator
  emulator.loadAddon(addon)
  emulator.open(host.value)
  emulator.onData((text) => queue({ kind: NativeTerminalInput.Input, text }))
  resize = new ResizeObserver(() => fit(addon))
  resize.observe(host.value)
  fit(addon)
  try {
    let view = await requestTerminal(
      props.connectionId,
      session,
      NativeTerminalAction.Open,
      controller.signal
    )
    while (!controller.signal.aborted) {
      if (view.reset) emulator.reset()
      if (view.text) emulator.write(view.text)
      const firstReady = state.value !== view.state && view.state === NativeTerminalState.Running
      state.value = view.state
      if (firstReady) {
        fit(addon)
        emulator.focus()
      }
      if (view.state === NativeTerminalState.Exited || view.state === NativeTerminalState.Failed)
        return
      if (view.state === NativeTerminalState.Starting)
        await new Promise((resolve) => window.setTimeout(resolve, 150))
      view = await requestTerminal(
        props.connectionId,
        session,
        NativeTerminalAction.Read,
        controller.signal,
        view.cursor
      )
    }
  } catch (failure) {
    if (!controller.signal.aborted) {
      state.value = NativeTerminalState.Failed
      error.value = failure instanceof Error ? failure.message : '无法启动原生 CLI'
    }
  }
}
</script>

<template>
  <div>
    <Button variant="outline" @click="launch">{{
      loginHint ? '打开登录终端' : '打开原生 CLI'
    }}</Button>
    <Dialog :open="open" @update:open="!$event && dispose()">
      <DialogContent
        class="grid w-[min(90vw,900px)] max-w-none gap-3"
        :show-close-button="false"
        @escape-key-down="$event.preventDefault()"
      >
        <DialogTitle>{{ name }} · {{ loginHint ? '登录终端' : 'CLI 终端' }}</DialogTitle>
        <DialogDescription>{{
          loginHint || '在临时目录运行本机工具。退出后本窗口的终端输出会清除。'
        }}</DialogDescription>
        <div
          ref="host"
          class="h-[min(56vh,520px)] min-w-0 bg-background p-2"
          aria-label="原生 CLI 输出"
        ></div>
        <p v-if="error" role="alert" class="settings-caption text-danger">{{ error }}</p>
        <p
          v-else-if="state === NativeTerminalState.Failed"
          role="alert"
          class="settings-caption text-danger"
        >
          原生 CLI 未能确认正常运行。
        </p>
        <p v-else-if="state === NativeTerminalState.Exited" role="status" class="settings-caption">
          原生 CLI 已退出。
        </p>
        <p
          v-else-if="state === NativeTerminalState.Starting"
          role="status"
          class="settings-caption"
        >
          正在启动原生 CLI，首次打开可能需要准备终端组件…
        </p>
        <div class="flex justify-end">
          <Button variant="outline" @click="dispose">关闭原生 CLI</Button>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>
