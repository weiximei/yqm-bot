import { execFile, spawn } from 'node:child_process'
import { copyFile, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'
import { expect, test as base } from '@playwright/test'

/** 构建后的 Web 资源，由 Go 同源提供。 */
const webDist = fileURLToPath(new URL('../dist/', import.meta.url))
/** 项目自带的本机文本 ACP 夹具，在各系统上均由 Node 启动。 */
const adapter = fileURLToPath(new URL('./fixtures/acp.cjs', import.meta.url))

/** 建立一个只供当前用例访问的 Go 工作台，可在原临时库上重启。 */
class Workbench {
  /** 用例拥有的隔离数据根目录。 */
  directory
  /** 最近启动的本机服务地址。 */
  url
  /** 只保存少量诊断输出，用例失败时附在报告中。 */
  logs = ''
  /** 只跟踪测试启动的进程。 */
  process
  /** 进程退出时完成，即使退出发生于启动期间。 */
  finished
  /** ACP 夹具仅记录协议方法及虚构品牌。 */
  eventsPath
  /** 只在目录用例中覆盖 HOME，验证 PATH 找不到时的安装目录补查。 */
  catalogHome
  /** 授权用例的虚构成功标记文件。 */
  catalogAuthFile
  /** 终端用例专用的本机 Claude 程序，默认使用无效路径避免启动真实工具。 */
  claudeTerminalProgram
  /** 终端用例专用的 Codex 进程，默认使用无效路径。 */
  codexTerminalProgram
  /** 测试安装确认时覆盖 Codex 适配器路径，默认使用共用 ACP 夹具。 */
  codexAdapterProgram
  /** 终端用例专用的 Antigravity 进程，默认使用无效路径。 */
  antigravityTerminalProgram
  /** 当前用例独占的脚本与测试凭据清单。 */
  testingLocalConfig
  /** 可替换当前 Go 实例的 Playwright 浏览器缓存，便于验证缺少安装。 */
  testingBrowsersPath
  /** 可给浏览器修复用例注入隔离 Playwright 入口，避免在自动化中下载外部文件。 */
  testingPlaywright
  /** 仅在 Antigravity 用例中启用本机 ACP 夹具。 */
  antigravityFixture = false

  /** 使用临时目录组装工作台夹具。
   * @param {string} directory 当前用例独占的数据路径。
   */
  constructor(directory) {
    this.directory = directory
    this.eventsPath = join(directory, 'acp-events.jsonl')
  }

  /** 启动已构建的 Go 服务，等待随机端口和真实健康检查。
   * @returns {Promise<void>} 页面和业务 API 已就绪时完成。
   * @throws 本机服务退出、超时或未找到构建时向测试报告。
   */
  async start() {
    const claudeConfig = join(this.directory, 'isolated-claude')
    const unavailable = join(this.directory, 'unconfigured-adapter')
    await mkdir(claudeConfig, { recursive: true })
    this.url = undefined
    const child = spawn(
      process.env.YQM_E2E_BINARY,
      ['-port', '0', '-data-dir', this.directory, '-web-dir', webDist],
      {
        windowsHide: true,
        stdio: ['ignore', 'pipe', 'pipe'],
        env: {
          ...process.env,
          ...(this.catalogHome && { HOME: this.catalogHome, USERPROFILE: this.catalogHome }),
          ...(this.catalogAuthFile && { YQM_E2E_CATALOG_AUTH_FILE: this.catalogAuthFile }),
          YQM_TESTING_LOCAL_CONFIG: this.testingLocalConfig ?? '',
          ...(this.testingBrowsersPath && { PLAYWRIGHT_BROWSERS_PATH: this.testingBrowsersPath }),
          ...(this.testingPlaywright && { YQM_TESTING_PLAYWRIGHT: this.testingPlaywright }),
          YQM_CODEX_MODE: 'acp',
          YQM_CODEX_MODEL: '',
          YQM_CLAUDE_MODEL: '',
          YQM_CODEX_ACP_BIN: this.codexAdapterProgram ?? adapter,
          YQM_CLAUDE_ACP_BIN: adapter,
          YQM_CODEX_BIN: this.codexTerminalProgram ?? unavailable,
          YQM_CLAUDE_BIN: this.claudeTerminalProgram ?? unavailable,
          YQM_ANTIGRAVITY_ACP_BIN: this.antigravityFixture ? adapter : unavailable,
          YQM_ANTIGRAVITY_BIN: this.antigravityTerminalProgram ?? unavailable,
          YQM_EXTERNAL_ACP_BIN: unavailable,
          YQM_NODE_PTY_MODULE: '',
          YQM_E2E_ACP_EVENTS: this.eventsPath,
          CLAUDE_CONFIG_DIR: claudeConfig,
          CODEX_HOME: join(this.directory, 'isolated-codex'),
          YQM_E2E_CLAUDE_CONFIG: claudeConfig
        }
      }
    )
    this.process = child
    this.finished = new Promise((resolve) => child.once('close', resolve))
    let startup = ''
    let failure = ''
    child.on('error', (error) => {
      failure = error.message
      this.logs += failure + '\n'
    })
    for (const output of [child.stdout, child.stderr]) {
      output.setEncoding('utf8')
      output.on('data', (chunk) => {
        this.logs = (this.logs + chunk).slice(-32_768)
        startup = (startup + chunk).slice(-8192)
        this.url ??= startup.match(/已就绪 (http:\/\/127\.0\.0\.1:\d+)/)?.[1]
      })
    }

    const deadline = Date.now() + 15_000
    while (
      !failure &&
      child.exitCode === null &&
      child.signalCode === null &&
      Date.now() < deadline
    ) {
      if (this.url) {
        const ready = await fetch(this.url + '/api/v1/health', {
          signal: AbortSignal.timeout(750)
        }).catch(() => undefined)
        if (ready?.ok) return
      }
      await delay(50)
    }
    throw new Error('Go 测试服务未就绪\n' + this.logs)
  }

  /** 停止当前用例拥有的 Go 进程，等待退出后再清理临时库。
   * @returns {Promise<void>} 进程释放完成时返回。
   */
  async stop() {
    const child = this.process
    if (child?.pid && child.exitCode === null && child.signalCode === null) {
      if (process.platform === 'win32') {
        try {
          await promisify(execFile)('taskkill', ['/PID', String(child.pid), '/T', '/F'], {
            timeout: 6000,
            windowsHide: true
          })
        } catch (error) {
          if (child.exitCode === null) {
            this.logs += `Windows 测试进程树回收失败：${error.message}\n`
            child.kill('SIGKILL')
          }
        }
      } else {
        child.kill('SIGTERM')
      }
      if (
        !(await Promise.race([this.finished.then(() => true), delay(7000, false, { ref: false })]))
      ) {
        child.kill('SIGKILL')
      }
    }
    await this.finished
    this.process = undefined
    this.finished = undefined
  }

  /** 将 Kimi npm 夹具放入 PATH 之外的标准目录，用 Go 识别包结构。
   * @param {boolean} requiresLogin 为 true 时，夹具拒绝未经终端授权的 ACP 会话。
   * @returns {Promise<void>} Go 已在隔离 HOME 中启动。
   */
  async prepareInstalledCatalogTool(requiresLogin = false) {
    this.catalogHome = join(this.directory, 'catalog-home')
    if (requiresLogin) this.catalogAuthFile = join(this.directory, 'catalog-authorized')
    const bin = join(this.catalogHome, '.local', 'bin')
    const pkg = join(bin, 'node_modules', '@moonshot-ai', 'kimi-code')
    await mkdir(pkg, { recursive: true })
    await copyFile(adapter, join(pkg, 'cli.cjs'))
    await writeFile(
      join(pkg, 'package.json'),
      JSON.stringify({
        name: '@moonshot-ai/kimi-code',
        version: '2.9.1',
        bin: { kimi: 'cli.cjs' }
      })
    )
    await writeFile(join(bin, process.platform === 'win32' ? 'kimi.cmd' : 'kimi'), '', {
      mode: 0o700
    })
    await this.restart()
  }

  /** 关闭并启动同一临时目录，验证历史从 SQLite 恢复。
   * @returns {Promise<void>} 重启后的服务已就绪。
   */
  async restart() {
    await this.stop()
    await this.start()
  }

  /** 用确定的业务数据准备 Bot，实际对话仍从用户界面发起。
   * @param {string} name 独立测试助手名称。
   * @param {string} provider 固定测试品牌。
   * @param {string} purpose 可选的公开用途，默认为空。
   * @returns {Promise<string>} Go 分配的稳定 Bot ID。
   */
  async createBot(name, provider, purpose = '') {
    const created = await fetch(this.url + '/api/v1/bots', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        kind: 'assistant',
        name,
        purpose,
        instructions: '仅返回虚构的文本回复。',
        provider,
        avatar: 'general',
        directory: ''
      }),
      signal: AbortSignal.timeout(5000)
    })
    expect(created.status, await created.text()).toBe(204)
    const view = await this.get('/api/v1/bots')
    return view.catalog.find((item) => item.name === name).id
  }

  /** 从当前 Go 进程读取已确认的 JSON 视图。
   * @param {string} path 以斜杠开头的项目 API 路径。
   * @returns {Promise<unknown>} 后端返回的 JSON，用例验证关键字段。
   */
  async get(path) {
    const response = await fetch(this.url + path, { signal: AbortSignal.timeout(5000) })
    const body = await response.text()
    expect(response.status, body).toBe(200)
    return JSON.parse(body)
  }

  /** 读取只含公开测试方法名的 ACP 调用记录。
   * @returns {Promise<string>} 每行一条协议事件。
   */
  async acpEvents() {
    return readFile(this.eventsPath, 'utf8').catch((error) => {
      if (error.code === 'ENOENT') return ''
      throw error
    })
  }
}

/** 每个用例使用独立 Go 进程和 SQLite 目录，浏览器仍由 Playwright 准备。 */
export const test = base.extend({
  /** 负责本用例后端的启动、证据保存和资源回收。
   * @param {object} fixtures Playwright 提供的浏览器和基础夹具。
   * @param {Function} use 将本机服务交给当前测试。
   * @param {import('@playwright/test').TestInfo} testInfo 当前用例的状态及附件功能。
   * @returns {Promise<void>} 用例和进程清理均已结束。
   */
  async workbench({ page }, use, testInfo) {
    const directory = await mkdtemp(join(process.env.YQM_E2E_DIRECTORY, 'case-'))
    const workbench = new Workbench(directory)
    const errors = []
    page.on('pageerror', (error) => errors.push(error.message))
    try {
      await workbench.start()
      await use(workbench)
      expect(errors).toEqual([])
    } finally {
      try {
        await workbench.stop()
        if (testInfo.status !== testInfo.expectedStatus || errors.length) {
          await testInfo.attach('go-server.log', {
            body: workbench.logs,
            contentType: 'text/plain'
          })
          await testInfo.attach('acp-events.jsonl', {
            body: await workbench.acpEvents(),
            contentType: 'application/x-ndjson'
          })
        }
      } finally {
        await rm(directory, { recursive: true, force: true, maxRetries: 5 })
      }
    }
  }
})

export { expect }
