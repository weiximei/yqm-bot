import { createInterface } from 'node:readline'
import { createRequire } from 'node:module'

/** Go 绑定的原生依赖入口和单个已配置的 CLI。 */
const [moduleFile, executable, ...args] = process.argv.slice(1)
/** 管道接收 Go 已校验的键盘输入、窗口尺寸与退出动作。 */
const input = createInterface({ input: process.stdin, crlfDelay: Infinity })

/** 将原生终端的结果编码为一帧，stdout 不包含其他日志。
 * @param {object} event 已校验的终端事件。
 */
function emit(event) {
  process.stdout.write(JSON.stringify(event) + '\n')
}

try {
  const { spawn } = createRequire(import.meta.url)(moduleFile)
  const terminal = spawn(executable, args, {
    cwd: process.cwd(),
    name: 'xterm-256color',
    cols: 100,
    rows: 24,
    env: process.env,
    encoding: 'utf8'
  })
  /** 原生进程已退出后忽略晚到的浏览器操作。 */
  let ended = false
  /** 避免给同一原生进程重复发送停止。 */
  let stopping = false
  /** 输出背压时暂停原生读取，防止长期遮挡导致缓存耗尽。 */
  let paused = false
  terminal.onData((data) => {
    let offset = 0
    while (offset < data.length) {
      let end = Math.min(offset + 8192, data.length)
      const character = data.charCodeAt(end)
      if (character >= 0xdc00 && character <= 0xdfff) end--
      emit({ kind: 'output', text: data.slice(offset, end) })
      offset = end
    }
    if (!paused && process.stdout.writableLength >= 65536) {
      paused = true
      terminal.pause()
      process.stdout.once('drain', () => {
        paused = false
        if (!ended) terminal.resume()
      })
    }
  })
  terminal.onExit(({ exitCode }) => {
    ended = true
    emit({ kind: 'exit', code: exitCode })
    input.close()
    process.stdin.pause()
  })

  /** 明确请求退出，等待 PTY 返回真实进程终态。 */
  function stop() {
    if (ended || stopping) return
    stopping = true
    terminal.kill()
  }

  input.on('line', (line) => {
    if (ended || stopping) return
    try {
      const command = JSON.parse(line)
      switch (command.kind) {
        case 'input':
          terminal.write(command.text)
          break
        case 'resize':
          terminal.resize(command.cols, command.rows)
          break
        case 'stop':
          stop()
          break
      }
    } catch {
      emit({ kind: 'failed' })
      stop()
    }
  })
  input.on('close', stop)
  process.on('SIGTERM', stop)
  emit({ kind: 'ready', pid: terminal.pid })
} catch {
  emit({ kind: 'failed' })
  input.close()
  process.stdin.pause()
}
