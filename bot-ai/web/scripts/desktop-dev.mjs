/**
 * 从 Web 工程启动桌面 WebView 的 Vite 热更新服务。Go 调用方通过环境变量传入已验证的 API 端口，
 * 等待标准输出报告页面端口。项目的 Vite 配置负责同源 API 代理，父进程关闭标准输入时释放监听。
 *
 * @example
 * // 在仓库根目录运行。关闭桌面应用时，热更新服务会随之退出。
 * // ./bot-ai/desktop/scripts/run-macos.sh
 */
import { createServer } from 'vite'

/** 桌面开发服务优先使用的回环端口。被占用时由 Vite 选择下一个端口。 */
const preferredPort = 5174

/** 本进程租用的开发服务。仅在启动成功后向 Desktop 公布监听端口。 */
const server = await createServer({
  server: {
    host: '127.0.0.1',
    port: preferredPort,
    strictPort: false,
    cors: false,
    fs: { allow: [process.cwd()] }
  }
})

/**
 * 关闭 Vite 监听、文件观察和热更新连接。主动退出与父进程断开共用此入口。
 * @returns {Promise<void>} 等待资源释放，关闭失败时写入标准错误并置非零退出码。
 */
async function close() {
  process.stdin.pause()
  try {
    await server.close()
  } catch (error) {
    console.error(error)
    process.exitCode = 1
  }
}

try {
  await server.listen()
  const address = server.httpServer?.address()
  if (!address || typeof address === 'string') {
    throw new Error('Vite 未返回本机 TCP 监听地址。')
  }
  process.stdin.once('end', close)
  process.stdin.resume()
  process.stdout.write(`YQM_DESKTOP_WEB_PORT=${address.port}\n`)
} catch (error) {
  await close()
  throw error
}
