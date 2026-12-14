/** Playwright 进程共用的浏览器启动策略。Go 把此文件和执行入口嵌入同一进程，
 * 选择按本轮请求匹配，失败时释放候选进程。成功返回的实例由调用方关闭。
 * @example
 * const runtime = await launchTestBrowser(BrowserSelection.Auto, true)
 * if (runtime) await runtime.browser.close()
 */

/** 与 Go 运行契约对应的渠道；自动策略没有可传给 Playwright 的固定渠道。 */
const BrowserSelection = Object.freeze({
  /** 优先使用 Playwright Chromium，失败时继续尝试 Chrome 和 Edge。 */
  Auto: 'auto',
  /** Playwright 管理的 Chromium。 */
  Chromium: 'chromium',
  /** 本机 Google Chrome。 */
  Chrome: 'chrome',
  /** 本机 Microsoft Edge。 */
  Edge: 'msedge'
})

/** 浏览器进程可返回的稳定故障分类，对应 Go 的 BrowserIssue。 */
const BrowserIssue = Object.freeze({
  /** Node 或 Playwright 执行依赖不可用。 */ Runtime: 'runtime',
  /** 候选无法启动。 */ Launch: 'launch',
  /** 可执行文件缺失。 */ Missing: 'missing',
  /** 系统库缺失。 */ Dependencies: 'dependencies',
  /** 本机权限阻止启动。 */ Permission: 'permission',
  /** 启动或页面探测超时。 */ Timeout: 'timeout',
  /** 已启动的浏览器或测试页面意外退出。 */ Disconnected: 'disconnected'
})

/** 只通过私有管道返回已整理的浏览器错误。
 * @param {string} issue 公开故障分类。
 * @param {string} message 面向用户的短诊断。
 * @param {Array<{kind:string, issue:string}>} [attempts] 已尝试的渠道和分类。
 * @returns {Error} 供执行入口结构化转发的异常。
 */
function browserError(issue, message, attempts = []) {
  return Object.assign(new Error(message), { browserFailure: { issue, attempts } })
}

/** 各渠道在受阻诊断中的公开名称和安装提示。 */
const browserCandidates = new Map([
  [BrowserSelection.Chromium, { name: 'Playwright Chromium', install: '请完成 Playwright Chromium 安装' }],
  [BrowserSelection.Chrome, { name: 'Google Chrome', install: '请安装本机 Google Chrome' }],
  [BrowserSelection.Edge, { name: 'Microsoft Edge', install: '请安装本机 Microsoft Edge' }]
])

/** 将 Playwright 启动异常转换成用户可读的短诊断，避免返回本机路径和启动参数。
 * @param {unknown} error 启动或空白页探测失败的原始异常。
 * @param {{install: string}} candidate 所尝试浏览器的安装提示。
 * @returns {{issue:string, message:string}} 公开分类及短说明。
 */
function launchFailure(error, candidate) {
  const detail = String(error)
  if (/executable doesn.t exist|distribution .* is not found|download new browsers/i.test(detail)) return { issue: BrowserIssue.Missing, message: `未安装，${candidate.install}` }
  if (/missing dependencies|error while loading shared libraries|host system is missing|cannot open shared object/i.test(detail)) return { issue: BrowserIssue.Dependencies, message: '缺少浏览器运行所需的系统依赖' }
  if (/permission denied|EACCES|EPERM/i.test(detail)) return { issue: BrowserIssue.Permission, message: '启动权限不足，请检查系统权限或组织策略' }
  if (/timeout|timed out|超时/i.test(detail)) return { issue: BrowserIssue.Timeout, message: '启动超时，请稍后重试' }
  return { issue: BrowserIssue.Launch, message: '启动失败，请检查浏览器能否在本机正常打开' }
}

/** 启动独立浏览器并打开隔离的空白页确认可用。自动换用发生在读取测试会话和访问目标前。
 * @param {string|undefined} selection 本次选择，缺省时兼容服务进程配置的 Playwright 渠道。
 * @param {boolean} headless 是否后台运行；备选浏览器沿用此模式。
 * @returns {Promise<{browser: import('playwright').Browser, info: {kind: string, version: string}}|undefined>} 成功后的实例和版本，取消时无值。
 * @throws {Error} Playwright 不可加载、选择无效或允许尝试的浏览器均不就绪。
 */
async function launchTestBrowser(selection, headless) {
  const legacyChannel = selection === undefined ? configuredBrowserChannel : ''
  const requested = selection ?? legacyChannel.split('-')[0]
  const automatic = !requested || requested === BrowserSelection.Auto
  const kinds = automatic ? [...browserCandidates.keys()] : [requested]
  let chromium
  try {
    ({ chromium } = require(playwrightPath))
  } catch {
    throw browserError(BrowserIssue.Runtime, '无法加载本机 Playwright 执行依赖，请检查安装')
  }
  const failures = []
  const attempts = []
  for (const kind of kinds) {
    if (canceled) return
    const candidate = browserCandidates.get(kind)
    if (!candidate) throw new Error('未知运行浏览器，请检查浏览器选择或本机渠道配置')
    const channel = legacyChannel || (kind === BrowserSelection.Chromium ? undefined : kind)
    let browser
    // 打开新上下文或页面不提供 Playwright 超时参数，用独立计时器限制探测。
    const check = new AbortController()
    try {
      browser = await chromium.launch({ channel, headless, timeout: automatic ? 5000 : 12000 })
      if (!canceled) {
        await Promise.race([
          browser.newPage().then((page) => page.close()),
          wait(1500, undefined, { signal: AbortSignal.any([check.signal, observationCancel.signal]) }).then(() => {
            throw new Error('打开空白页超时')
          })
        ])
        if (!canceled) return { browser, info: { kind, version: browser.version() } }
      }
    } catch (error) {
      const failure = launchFailure(error, candidate)
      failures.push(`${candidate.name}：${failure.message}`)
      attempts.push({ kind, issue: failure.issue })
    } finally {
      check.abort()
    }
    await browser?.close()
  }
  if (canceled) return
  const desktop = headless ? '' : '；如需打开窗口，请确认本机服务能访问图形桌面'
  throw browserError(BrowserIssue.Launch, `${failures.join('；')}${desktop}。`, attempts)
}
