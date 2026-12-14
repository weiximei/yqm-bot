/** 固定浏览器适配器。 stdin 接收冻结计划与取消消息，stdout 仅返回逐行结果。 */
const { createInterface } = require('node:readline')
const { spawn } = require('node:child_process')
const { randomUUID } = require('node:crypto')
const { readFile, rm, stat, unlink } = require('node:fs/promises')
const { join } = require('node:path')
const { createRequire } = require('node:module')
const { setTimeout: wait } = require('node:timers/promises')

/** Go 传入的模块、证据、可选渠道，以及外部脚本继续使用的部署缓存。 */
const [, , playwrightPath, directory, configuredBrowserChannel = '', originalBrowserCache = ''] = process.argv
/** 每个动作最多等待 5 秒，允许正常回收浏览器。 */
const timeout = 5000
/** 浏览器驱动中与 Go 契约对应的动作，未知值不执行。 */
const Action = Object.freeze({
  Open: 'open', Click: 'click', Fill: 'fill', SelectOption: 'select_option', ManualInput: 'manual_input', Read: 'read', Reload: 'reload',
  Visible: 'visible', Actionable: 'actionable', TextEquals: 'text_equals',
  Screenshot: 'screenshot', HTTPStatus: 'http_status', URLEquals: 'url_equals',
  Press: 'press', Hover: 'hover', DoubleClick: 'double_click', RightClick: 'right_click', Drag: 'drag', Scroll: 'scroll',
  Check: 'check', Uncheck: 'uncheck', Upload: 'upload', Download: 'download', Hidden: 'hidden', ValueEquals: 'value_equals', AttributeEquals: 'attribute_equals',
  CountEquals: 'count_equals', Checked: 'checked', Unchecked: 'unchecked', Disabled: 'disabled', HTTPRequest: 'http_request', If: 'if', Repeat: 'repeat'
})
/** 下拉选项属性，缺省按原生 option.value 匹配。 */
const OptionMatch = Object.freeze({ Value: 'value', Label: 'label' })
/** 运行阶段用于辨别应继续的收尾。 */
const Phase = Object.freeze({ Cleanup: 'cleanup' })
/** 浏览器步骤的协议结论。 */
const Outcome = Object.freeze({ Passed: 'passed', Failed: 'failed', Blocked: 'blocked' })
/** 手机为唯一非桌面预设。 */
const Viewport = Object.freeze({ Mobile: 'mobile' })
/** 仅显式有界面模式开启窗口，旧快照沿用后台运行。 */
const BrowserMode = Object.freeze({ Headed: 'headed' })
/** 点击前展示目标的时长，单位毫秒。步骤之后仍采用本轮配置的慢速节奏。 */
const clickMarkerMillis = 1000
/** 用户取消后不再启动业务步骤。 */
let canceled = false
/** 取消运行时立即释放正在等待的慢速演示停留。 */
const observationCancel = new AbortController()
/** 当前脚本执行器的停止信号。 */
let stopScript
/** 一次只等待当前用例步骤的输入。 */
let pendingManual
/** 等待 Go 持久确认首个业务步骤的回执，非等待时为空。 */
let acknowledgeBusiness
/** 当前浏览器适配器的控制通道，结束时关闭。 */
const control = createInterface({ input: process.stdin })
/** 实时画面最多每 100 毫秒采一帧，只在有订阅时启动计时器。 */
const frameIntervalMillis = 100
/** 将私有管道的采集通知交给当前正式运行处理。 */
let setObservation

/** 把参数绑定到本轮数据；路径里的动态值只允许作为转义路径段。
 * @param {string} value 用例输入或定位模板。
 * @param {Map<string,string>} inputs 本轮之前已登记的输入和输出。
 * @param {boolean} [path] 是否转义替换值。
 * @returns {string} 可交给操作策略的参数。
 * @throws {Error} 参数缺失时阻塞此步。
 */
function bind(value, inputs, path = false) {
  return value.replace(/\{\{([A-Za-z_][\w.-]*)\}\}/g, (_, key) => {
    if (!inputs.has(key)) throw new Error(`缺少本轮输入：${key}`)
    const result = inputs.get(key)
    return path ? encodeURIComponent(result) : result
  })
}

/** 校验页面只能导航到已配置的测试站点。
 * @param {string} value 测试站点上的相对路径。
 * @param {URL} base 本轮运行的测试站点。
 * @returns {URL} 已验证的导航目标。
 * @throws {Error} 跳转跨来源或路径无效。
 */
function targetURL(value, base) {
  if (!value.startsWith('/') || value.startsWith('//')) throw new Error('仅可访问已配置的同源测试路径')
  const result = new URL(value, base)
  if (result.origin !== base.origin) throw new Error('不允许离开本轮测试环境')
  return result
}

/** 输出一条固定事件。证据成功落盘后才允许登记。
 * @param {object} value 步骤或执行器错误。
 */
function send(value) {
  process.stdout.write(JSON.stringify(value) + '\n')
}

/** 尝试保存失败现场或显式截图。
 * @param {object} page 当前页面。
 * @param {string} name 本轮产物名称。
 * @param {object} [region] 需要截图的唯一目标。
 * @returns {Promise<string>} 产物身份，取证失败为空。
 */
async function capture(page, name, region, masked = false) {
  if (page.url() === 'about:blank') return ''
  try {
    await (region || page).screenshot({ path: join(directory, name), timeout: 3000, animations: 'disabled', mask: masked ? editableMasks(page) : [], maskColor: '#c5cbd5' })
    return name
  } catch {
    return ''
  }
}

/** 在点击前短暂标记已定位的控件，标记不接收输入，也不参与点击定位。
 * @param {import('playwright').Locator} target 实际接收脚本点击的唯一控件。
 * @returns {Promise<import('playwright').JSHandle|undefined>} 本轮标记句柄，绘制失败时继续原点击。
 */
async function showClickMarker(target) {
  try {
    // 先让 Playwright 滚动到实际控件，再在控件所属的同源文档绘制标记。
    await target.scrollIntoViewIfNeeded({ timeout: 500 })
    return await target.evaluateHandle((element) => {
      const document = element.ownerDocument
      const rect = element.getBoundingClientRect()
      const marker = document.createElement('div')
      marker.setAttribute('aria-hidden', 'true')
      marker.setAttribute('data-yqm-click-indicator', '')
      Object.assign(marker.style, {
        position: 'fixed', left: rect.left + rect.width / 2 + 'px',
        top: rect.top + rect.height / 2 + 'px', width: '22px', height: '22px',
        transform: 'translate(-50%, -50%)', boxSizing: 'border-box',
        border: '3px solid #e11d48', borderRadius: '50%',
        background: '#ffffffaa', boxShadow: '0 0 0 5px #e11d484d', zIndex: '2147483647'
      })
      marker.style.setProperty('pointer-events', 'none', 'important')
      document.body.appendChild(marker)
      return marker
    }, undefined, { timeout: 500 })
  } catch {
    return undefined
  }
}

/** 固定浏览器步骤策略。不存在的动作直接拒绝。
 * @param {object} page 当前 Playwright 页面。
 * @param {object} step 从 Go 冻结报告读出的步骤。
 * @param {URL} base 选定测试环境。
 * @param {Map<string,string>} inputs 本轮参数和输出。
 * @param {string} name 可用的证据文件名。
 * @param {object} [credential] 当前同源的秘密绑定，仅登录输入动作可读取。
 * @param {boolean} authenticated 本轮是否复用已建立的登录会话。
 * @param {boolean} showClicks 是否在本机窗口标记实际自动点击的目标。
 * @param {Record<string,string>} [uploads] Go 根据项目范围预读的夹具，使用 Base64。
 * @returns {Promise<{actual:string, artifact?:string, download?:object}>} 实际结果和证据索引。
 * @throws {Error} 目标、操作或断言不满足。
 */
async function executeStep(page, step, base, inputs, name, credential, authenticated, showClicks, uploads) {
  const value = () => bind(step.value, inputs)
  const locator = () => lookup(page, step, inputs)
  if (page.url() !== 'about:blank' && new URL(page.url()).origin !== base.origin) throw new Error('当前页面已离开测试环境')
  switch (step.action) {
    case Action.Open: {
      const response = await page.goto(targetURL(bind(step.value, inputs, true), base).href, { waitUntil: 'domcontentloaded', timeout })
      if (authenticated && await needsInteractiveLogin(page, response)) throw new LocatorFailure('测试会话已失效，请重新登录', Issue.Login)
      if (!response?.ok() || new URL(page.url()).origin !== base.origin) throw new Error('页面响应失败或跳转到其他站点')
      return { actual: `HTTP ${response.status()}` }
    }
    case Action.Reload:
      await page.reload({ waitUntil: 'domcontentloaded', timeout })
      if (new URL(page.url()).origin !== base.origin) throw new Error('刷新后离开测试环境')
      return { actual: '页面已刷新' }
    case Action.HTTPStatus: {
      const url = targetURL(bind(step.value, inputs, true).trim(), base)
      const response = await page.request.get(url.href, { timeout, maxRedirects: 0 })
      const expected = step.expectedStatus || 200
      const status = response.status()
      await response.dispose()
      if (status !== expected) throw new Error(`预期 HTTP ${expected}，实际 HTTP ${status}`)
      return { actual: `HTTP ${status}` }
    }
    case Action.URLEquals: {
      const expected = targetURL(bind(step.value, inputs, true), base)
      const current = pageForStep(page, step, inputs)
      try {
        await current.waitForURL((url) => url.href === expected.href, { waitUntil: 'domcontentloaded', timeout })
      } catch {
        throw new LocatorFailure('页面地址与预期不一致', Issue.Mismatch)
      }
      return { actual: '页面地址与预期一致' }
    }
    case Action.Click: {
      await requireAction(async () => {
        const target = await locator()
        if (!showClicks) {
          await target.click({ timeout })
          return
        }
        await pageForStep(page, step, inputs).bringToFront().catch(() => {})
        const marker = await showClickMarker(target)
        try {
          if (marker) await wait(clickMarkerMillis, undefined, { signal: observationCancel.signal })
          observationCancel.signal.throwIfAborted()
          await target.click({ timeout })
        } finally {
          if (marker) {
            // 导航后原文档可能已回收。清理失败不影响点击结果。
            await marker.evaluate((node) => node.remove()).catch(() => {})
            await marker.dispose().catch(() => {})
          }
        }
      })
      return { actual: '已点击唯一元素' }
    }
    case Action.Actionable:
      await requireAction(async () => (await locator()).click({ timeout, trial: true }))
      return { actual: '目标可操作，未提交点击' }
    case Action.Fill: {
      const name = /^(?:\{\{credential\.(username|password)\}\})$/.exec(step.value)?.[1]
      if (name && !credential?.[name]) throw new Error('测试凭据不可用')
      await requireAction(async () => (await locator()).fill(name ? credential[name] : value(), { timeout }))
      return { actual: name ? '已填写测试凭据' : '已填写输入' }
    }
    case Action.SelectOption: {
      const match = step.optionBy ?? OptionMatch.Value
      if (match !== OptionMatch.Value && match !== OptionMatch.Label) throw new Error('未知的下拉选项匹配方式')
      const selected = value()
      const target = await locator()
      // 使用显式属性，避免 Playwright 的字符串简写在值和显示文字之间交叉匹配。
      try {
        await target.selectOption({ [match]: selected }, { timeout })
      } catch {
        throw new LocatorFailure('无法选中下拉选项，请核对原生下拉框及对应的选项值或显示文字', Issue.Unusable, 1)
      }
      return { actual: match === OptionMatch.Label ? '已按显示文字选择选项' : '已按值选择选项' }
    }
    case Action.Read: {
      const actual = (await (await locator()).innerText({ timeout })).trim().slice(0, 2000)
      if (!actual) throw new Error('没有读到有效的业务数据')
      if (credential && [credential.username, credential.password].some((secret) => secret && actual.includes(secret))) {
        throw new Error('浏览器输出包含测试凭据')
      }
      inputs.set(step.output, actual)
      return { actual: `已记录输出：${step.output}` }
    }
    case Action.Visible:
      await requireAction(async () => (await locator()).waitFor({ state: 'visible', timeout }))
      return { actual: '目标可见' }
    case Action.TextEquals: {
      const element = await locator()
      const expected = value().trim()
      const deadline = Date.now() + timeout
      let actual
      do {
        actual = (await element.innerText({ timeout: Math.max(1, deadline - Date.now()) })).trim()
        if (actual === expected) return { actual: '文本与预期一致' }
        await new Promise((resolve) => setTimeout(resolve, 100))
      } while (Date.now() < deadline)
      throw new LocatorFailure(`文本与预期不符，实际：${actual.slice(0, 200)}`, Issue.Mismatch, 1)
    }
    case Action.Screenshot: {
      const region = step.target ? await locator() : undefined
      const artifact = await capture(pageForStep(page, step, inputs), name, region, authenticated)
      if (!artifact) throw new Error('未能保存现场截图')
      return { actual: '截图已保存', artifact }
    }
    default:
      return executeExtendedStep({ page, step, base, inputs, name, uploads }, (child) =>
        executeStep(page, child, base, inputs, name, credential, authenticated, showClicks, uploads))
  }
}


/** 等用户从工作台提交当前步骤的短文本，停止或超时回收等待。
 * @param {number} batch 环节下标。
 * @param {number} index 当前步骤下标。
 * @returns {Promise<string|undefined>} 用户输入，未提交时为空。
 */
function waitForManual(batch, index) {
  if (canceled) return Promise.resolve(undefined)
  return new Promise((resolve) => {
    const id = randomUUID()
    /** 结束当前等待，输入不会留在执行器的共享状态中。 */
    function settle(value) {
      clearTimeout(timer)
      pendingManual = undefined
      resolve(value)
    }
    const timer = setTimeout(settle, 300000)
    pendingManual = { id, settle }
    send({ manual: { id, batch, index } })
  })
}

/** 采集当前同源页面的一帧，遮挡可编辑字段及被页面直接回显的凭据。
 * @param {import('playwright').Page} page 当前运行实际页面。
 * @param {URL} base 获准测试的站点。
 * @param {{batch:number,index:number}} position 当前步骤快照。
 * @param {object} [credential] 仅用于遮挡回显的测试凭据。
 * @param {() => boolean} allowed 当前订阅或人工提示是否仍有效。
 * @returns {Promise<void>} 发送有界图像，页面切换或背压时放弃该帧。
 */
async function observePage(page, base, position, credential, allowed) {
  if (!position || page.isClosed() || process.stdout.writableNeedDrain) return
  const before = page.url()
  if (new URL(before).origin !== base.origin) return
  const viewport = page.viewportSize()
  if (!viewport) return
  const mask = editableMasks(page)
  if (credential) {
    mask.push(page.getByText(credential.username), page.getByText(credential.password))
  }
  const payload = await page.screenshot({ type: 'jpeg', quality: 42, scale: 'css', mask, maskColor: '#17181b', timeout: 1500 })
  if (!allowed() || before !== page.url() || payload.length > 205 * 1024 || process.stdout.writableNeedDrain) return
  send({ frame: { ...position, ...viewport, jpeg: payload.toString('base64') } })
}

/** 运行受信登记的单个 Playwright 文件，只返回有界计数和静态错误。
 * @param {object} run 当前测试快照。
 * @param {number} batch 本次脚本成员下标。
 * @returns {Promise<void>} 脚本结束后发送步骤结论。
 */
async function executeScript(run, batch) {
  const script = run.localScripts?.[batch]
  if (!script) {
    send({ step: { batch, index: 0, status: Outcome.Blocked, actual: '脚本版本已变化或未获准在该环境运行', artifact: '' } })
    return
  }
  const report = join(directory, 'playwright-' + batch + '.json')
  const outputDirectory = join(directory, 'script-' + batch)
  const childEnv = {}
  for (const key of ['PATH','Path','HOME','USERPROFILE','SystemRoot','ComSpec','TMP','TEMP','TMPDIR','LANG','LC_ALL']) {
    if (process.env[key]) childEnv[key] = process.env[key]
  }
  if (originalBrowserCache) childEnv.PLAYWRIGHT_BROWSERS_PATH = originalBrowserCache
  Object.assign(childEnv, {
    PLAYWRIGHT_JSON_OUTPUT_FILE: report,
    YQM_TEST_BASE_URL: run.environment.url,
    YQM_TEST_VIEWPORT: run.start.viewport
  })
  const controller = new AbortController()
  stopScript = () => controller.abort()
  if (canceled) stopScript()
  try {
    // CLI 将过滤项解释为正则。转义路径后固定为该工作区内的一项测试。
    // Playwright 的匹配路径保留配置中目录的词法身份，例如 macOS 上 /tmp 的别名。
    const specPath = join(script.root, script.spec)
    const filter = '^' + specPath.split(/[/\\]/).map((part) => part.replace(/[.*+?^$(){}|[\]\\]/g, '\\$&')).join('[/\\\\]') + '$'
    let cli = join(playwrightPath, 'cli.js')
    try {
      cli = createRequire(script.config).resolve('@playwright/test/cli')
    } catch {
      // 与应用共用安装的脚本可沿用工作台已有的 Playwright CLI。
    }
    const child = spawn(process.execPath, [cli, 'test', '--config', script.config,
      '--reporter=json', '--workers=1', '--global-timeout=120000', '--output', outputDirectory, filter],
      { cwd: script.root, env: childEnv, stdio: 'ignore', windowsHide: true, signal: controller.signal, killSignal: 'SIGINT' })
    const exit = await new Promise((resolve) => {
      child.on('error', () => {})
      child.once('close', resolve)
    })
    if (canceled) return
    let stats
    if ((await stat(report).catch(() => ({ size: 0 }))).size <= 8 * 1024 * 1024) {
      const body = await readFile(report, 'utf8').catch(() => '')
      if (body) stats = JSON.parse(body).stats
    }
    const count = (key) => Number.isSafeInteger(stats?.[key]) ? stats[key] : 0
    const expected = count('expected')
    const unexpected = count('unexpected')
    const flaky = count('flaky')
    const skipped = count('skipped')
    const status = unexpected || flaky ? Outcome.Failed : exit === 0 && expected ? Outcome.Passed : Outcome.Blocked
    const actual = stats ? `Playwright 通过 ${expected}，失败 ${unexpected}，不稳定 ${flaky}，跳过 ${skipped}`
      : 'Playwright 没有返回有效测试结果，请检查脚本与 Playwright 配置'
    send({ step: { batch, index: 0, status, actual, artifact: '' } })
  } catch {
    if (!canceled) send({ step: { batch, index: 0, status: Outcome.Blocked, actual: '无法启动已登记的 Playwright 脚本或读取结果', artifact: '' } })
  } finally {
    stopScript = undefined
    await Promise.allSettled([unlink(report), rm(outputDirectory, { recursive: true, force: true })])
  }
}

/** 执行冻结计划，最后关闭所有上下文。同一流程的验证环节完成后才收尾。
 * @param {object} run 本轮运行快照。
 * @returns {Promise<void>} 已结束执行并释放 Chromium。
 */
async function runPlan(run) {
  const base = new URL(run.environment.url)
  const headed = run.start.browserMode === BrowserMode.Headed
  let browser
  const viewport = run.start.viewport === Viewport.Mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 }
  let context
  let page
  let pageCrashed = false
  let businessStarted = false
  let businessDenied = false
  let inputs
  let blocked = false
  let contextBatch = 0
  let cleanup = []
  /** 最新开始的结构化步骤。独立 Playwright 进程没有共享页面。 */
  let position
  /** 解析当前执行步骤所在的标签页，失败时沿用现有取证边界。 */
  let observedPage
  /** 跨采样周期保持唯一的采集任务。关闭上下文前等待它回收。 */
  let frameTask
  /** 仅在平台有订阅时存在的采样计时器。 */
  let frameTimer
  /** 每次开关改变时更新，用来丢弃上一轮订阅尚在途的画面。 */
  let frameGeneration = 0
  const privateRun = !!run.credential || run.batches.some((item) => item.steps.some((step) => step.action === Action.ManualInput))
  /** 每轮仅检查有限的缺失定位，报告仍记录原失败结果。 */
  let repairBudget = run.observeLocatorRepairs && !privateRun ? 4 : 0
  /** 外部项目每个浏览器成员至多补充一张通过断言的现场。 */
  const successfulEvidence = new Set()

  /** 在首次可能产生业务请求之前等待 Go 持久化开始凭据。取消或回执失败时不会发出第一个业务动作。
   * @returns {Promise<boolean>} 已许可执行；取消时返回 false。此前已获准的收尾仍按原策略执行。
   * @throws {Error} 私有管道未确认开始状态。
   */
  async function allowBusiness() {
    if (businessStarted || businessDenied || canceled) return businessStarted
    const reply = new Promise((resolve) => { acknowledgeBusiness = resolve })
    const deadline = new AbortController()
    try {
      send({ businessStarting: true })
      businessStarted = await Promise.race([reply, wait(5000, false, { signal: deadline.signal })])
      if (!businessStarted && !canceled) {
        businessDenied = true
        throw new Error('无法确认业务步骤的开始状态')
      }
      return businessStarted && !canceled
    } finally {
      acknowledgeBusiness = undefined
      deadline.abort()
    }
  }

  /** 在不积压的前提下安排一帧。人工提示可以单独采一张遮挡过的画面。
   * @param {boolean} [manual] 是否为当前人工提示采静帧。
   */
  function samplePage(manual = false) {
    if ((!frameTimer && !manual) || !page || frameTask || canceled || !run.id || !run.start.projectId) return
    const generation = frameGeneration
    frameTask = observePage(observedPage?.() ?? page, base, position, run.credential,
      () => !canceled && (manual ? !!pendingManual : generation === frameGeneration && !!frameTimer)
    ).catch(() => {
      // 导航及浏览器关闭可能使单次预览不可用，下次采样继续。
    }).finally(() => { frameTask = undefined })
  }
  setObservation = (enabled) => {
    if (enabled === !!frameTimer) return
    frameGeneration++
    clearInterval(frameTimer)
    frameTimer = enabled ? setInterval(samplePage, frameIntervalMillis) : undefined
  }

  /** 在已完成步骤后稍作停留，步骤超时和取消后的收尾不包含这段等待。
   * @returns {Promise<void>} 停留结束或收到停止信号时完成。
   * @throws {Error} 遇到与主动取消无关的计时异常。
   */
  async function holdStepFrame() {
    if (!run.stepDelayMs || canceled) return
    try {
      await wait(run.stepDelayMs, undefined, { signal: observationCancel.signal })
    } catch (error) {
      if (!observationCancel.signal.aborted) throw error
    }
  }

  /** 执行已选步骤，返回是否仍能运行依赖项。
   * @param {number} batch 环节下标。
   * @param {number} index 步骤下标。
   * @param {object} step 冻结步骤。
   * @param {Map<string,string>} parameters 应用于该步骤的值。
   * @returns {Promise<boolean>} 实际操作通过。
   */
  async function runStep(batch, index, step, parameters) {
    if (!await allowBusiness()) return false
    const name = `${batch}-${index}.png`
    position = { batch, index }
    observedPage = () => evidencePage(page, step, parameters)
    try {
      if (step.action === Action.ManualInput) {
        const target = await lookup(page, step, parameters)
        if (new URL(page.url()).origin !== base.origin) throw new Error('当前页面已离开测试环境')
        await target.waitFor({ state: 'visible', timeout })
        const entry = waitForManual(batch, index)
        if (frameTask) await frameTask
        if (pendingManual) samplePage(true)
        const entered = await entry
        if (!entered || canceled) {
          if (!canceled) send({ step: { batch, index, status: Outcome.Blocked, actual: '等待人工输入超时', artifact: '' } })
          return false
        }
        if (new URL(page.url()).origin !== base.origin) throw new Error('当前页面已离开测试环境')
        await target.fill(entered, { timeout })
        send({ step: { batch, index, status: Outcome.Passed, actual: '已完成人工输入', artifact: '' } })
        return true
      }
      if (privateRun && [Action.Screenshot, Action.Download].includes(step.action)) {
        send({ step: { batch, index, status: Outcome.Blocked, actual: '本轮含私密输入，未保存浏览器现场', artifact: '' } })
        return false
      }
      const result = await executeStep(page, step, base, parameters, name, run.credential, !!run.session, headed && !canceled, run.uploads)
      if (run.environment.login && !privateRun && !successfulEvidence.has(batch) && [Action.Visible, Action.TextEquals].includes(step.action)) {
        successfulEvidence.add(batch)
        result.artifact = await capture(evidencePage(page, step, parameters), name, undefined, true)
      }
      const diagnostic = run.environment.login && step.target && ![Action.CountEquals, Action.Hidden, Action.Disabled].includes(step.action)
        ? { count: 1, actionable: true } : undefined
      send({ step: { batch, index, status: Outcome.Passed, artifact: '', diagnostic, ...result } })
      return true
    } catch (err) {
      if (!canceled && (pageCrashed || !browser.isConnected())) {
        throw browserError(BrowserIssue.Disconnected, '运行浏览器已断开，已保留接收到的步骤结果')
      }
      const diagnostic = err.diagnostic
      const redact = privateRun || (run.session && diagnostic?.issue === Issue.Mismatch)
      const actual = redact ? '浏览器步骤未完成，私密现场内容已隐藏' : String(err.message).split('\n')[0].slice(0, 300)
      let candidates
      if (repairBudget > 0 && !canceled && diagnostic?.issue === Issue.Missing &&
          (!step.locator || step.locator === LocatorKind.TestID) &&
          /^[A-Za-z_][A-Za-z0-9_.-]{0,63}$/.test(step.target || '') &&
          new URL(page.url()).origin === base.origin) {
        repairBudget--
        candidates = await repairCandidates(page, step, parameters).catch(() => [])
      }
      send({ repairCandidates: candidates, step: { batch, index, status: Outcome.Failed, actual, diagnostic, artifact: canceled || privateRun || diagnostic?.issue === Issue.Login ? '' : await capture(evidencePage(page, step, parameters), name, undefined, !!run.session) } })
      return false
    }
  }

  /** 回收当前浏览器上下文。依赖失败时仍处理可辨认的本轮资源。 */
  async function finishContext() {
    if (!context) return
    let executed = 0
    try {
      for (const group of cleanup.reverse()) {
        for (const item of group) {
          if (pageCrashed || !browser.isConnected()) break
          if (canceled && executed++ >= 2) {
            send({ step: { batch: item.batch, index: item.index, status: Outcome.Blocked, actual: '取消后的收尾超出时间预算，请核对本轮数据', artifact: '' } })
            continue
          }
          await runStep(item.batch, item.index, item.step, new Map([...inputs, ...item.bound]))
          await holdStepFrame()
        }
      }
      if (run.start.trace && !privateRun && !run.session && browser.isConnected() && !pageCrashed) {
        const name = `trace-${contextBatch}.zip`
        const file = join(directory, name)
        await context.tracing.stop({ path: file })
        if ((await stat(file)).size > 32 * 1024 * 1024) await unlink(file)
        else send({ trace: { batch: contextBatch, name } })
      }
    } finally {
      await context.close()
      page = undefined
      position = undefined
      observedPage = undefined
      await frameTask
      if (run.start.projectId) send({ clearFrame: true })
      context = undefined
      cleanup = []
    }
  }

  try {
    for (const [batchIndex, batch] of run.batches.entries()) {
      if (canceled) break
      if (batch.script) {
        await finishContext()
        if (await allowBusiness() && !canceled) await executeScript(run, batchIndex)
        continue
      }
      if (!context || batch.reset) {
        await finishContext()
        if (canceled) break
        contextBatch = batchIndex
        if (!browser) {
          const runtime = await launchTestBrowser(run.start.browser, !headed)
          if (!runtime) break
          browser = runtime.browser
          send({ browser: runtime.info })
        }
        const nextContext = run.batches.findIndex((item, index) => index > batchIndex && (item.reset || item.script))
        const acceptsDownloads = !privateRun && run.batches.slice(batchIndex, nextContext < 0 ? undefined : nextContext)
          .some((item) => item.steps.some((step) => step.action === Action.Download))
        context = await browser.newContext({ viewport, serviceWorkers: 'block', acceptDownloads: acceptsDownloads, storageState: run.session?.storage })
        if (run.session) await restoreSession(context, base, run.session)
        if (run.environment.login) await restrictOrigin(context, base)
        else await context.route('**/*', async (route) => {
          const target = new URL(route.request().url())
          if (target.origin === base.origin) await route.continue()
          else await route.abort()
        })
        if (run.start.trace && !privateRun && !run.session) await context.tracing.start({ screenshots: false, snapshots: true, sources: false })
        page = await context.newPage()
        pageCrashed = false
        page.once('crash', () => { pageCrashed = true })
        if (headed) await page.bringToFront().catch(() => {})
        blocked = false
        inputs = new Map(Object.entries(run.start.parameters || {}))
      }
      let bound = []
      try {
        bound = Object.entries(batch.bindings || {}).map(([key, value]) => [key, bind(value, inputs)])
        for (const [key, value] of bound) inputs.set(key, value)
      } catch {
        blocked = true
      }
      const pendingCleanup = []
      cleanup.push(pendingCleanup)
      for (const [index, step] of batch.steps.entries()) {
        if (step.phase === Phase.Cleanup) {
          pendingCleanup.push({ batch: batchIndex, index, step, bound })
          continue
        }
        if (canceled) continue
        if (blocked) {
          send({ step: { batch: batchIndex, index, status: Outcome.Blocked, actual: '依赖的前序步骤失败或缺少输入', artifact: '' } })
          continue
        }
        blocked = !await runStep(batchIndex, index, step, inputs)
        await holdStepFrame()
      }
    }
  } catch (error) {
    if (browser && !canceled && (pageCrashed || !browser.isConnected())) {
      throw browserError(BrowserIssue.Disconnected, '运行浏览器已断开，已保留接收到的步骤结果')
    }
    throw error
  } finally {
    try { await finishContext() } finally {
      setObservation(false)
      setObservation = undefined
      await browser?.close()
    }
  }
}

/** 接受本轮取消、采集开关与当前人工步骤的一次输入。
 * @param {string} line Go 私有管道的一行命令。
 */
function receiveControl(line) {
  if (line === 'cancel') {
    canceled = true
    observationCancel.abort()
    stopScript?.()
    pendingManual?.settle()
    acknowledgeBusiness?.(false)
    return
  }
  if (canceled) return
  try {
    const { manual, observe, businessReady } = JSON.parse(line)
    if (businessReady === true) acknowledgeBusiness?.(true)
    if (typeof observe === 'boolean') setObservation?.(observe)
    if (pendingManual && manual?.id === pendingManual.id && typeof manual.value === 'string' && manual.value.length > 0) {
      pendingManual.settle(manual.value)
    }
  } catch {
    // 未识别的标准输入不会替代当前提示或改变运行。
  }
}

/** 从用户指定的同源 QA 页面读取稳定标识，使用无登录会话，禁止跨站、重定向、下载和写入请求。
 * @param {{url:string,path:string}} request Go 校验过的环境和页面路径。
 * @returns {Promise<void>} 只通过进程管道回传有限的标识字符串。
 */
async function inspectPage(request) {
  const base = new URL(request.url)
  const destination = targetURL(request.path, base)
  const runtime = await launchTestBrowser(undefined, true)
  if (!runtime) return
  const { browser } = runtime
  try {
    if (canceled) return
    const context = await browser.newContext({ serviceWorkers: 'block', acceptDownloads: false })
    let requests = 0
    await context.routeWebSocket('**/*', (socket) => socket.close())
    await context.route('**/*', async (route) => {
      const request = route.request()
      if (canceled || ++requests > 160 || new URL(request.url()).origin !== base.origin || !['GET', 'HEAD'].includes(request.method())) {
        await route.abort()
        return
      }
      try {
        const response = await route.fetch({ maxRedirects: 0, maxRetries: 0, timeout })
        try {
          if (response.status() >= 300 && response.status() < 400 && response.headers().location) await route.abort()
          else await route.fulfill({ response })
        } finally {
          await response.dispose()
        }
      } catch {
        await route.abort().catch(() => {})
      }
    })
    const page = await context.newPage()
    const response = await page.goto(destination.href, { waitUntil: 'load', timeout })
    if (!response?.ok() || new URL(page.url()).origin !== base.origin) throw new Error('指定的页面没有在测试环境中成功打开')
    // 单页应用可能在加载后才渲染标识，空页面仍可继续用文字起草。
    await page.locator('[data-testid]').first().waitFor({ state: 'attached', timeout: 1500 }).catch(() => {})
    const identifiers = await page.locator('[data-testid]').evaluateAll((elements) => {
      const results = new Set()
      for (const element of elements.slice(0, 300)) {
        const id = element.getAttribute('data-testid')
        if (id && /^[A-Za-z_][A-Za-z0-9_.-]{0,63}$/.test(id)) results.add(id)
        if (results.size === 80) break
      }
      return [...results]
    })
    if (!canceled) send({ identifiers })
  } finally {
    await browser.close()
  }
}

control.once('line', async (line) => {
  try {
    const input = JSON.parse(line)
    control.on('line', receiveControl)
    if (input.detect) {
      const runtime = await launchTestBrowser(input.browser, input.browserMode !== BrowserMode.Headed)
      if (runtime) {
        await runtime.browser.close()
        send({ browser: runtime.info })
      }
    } else if (input.recording) await recordBrowser(input)
    else if (input.inspect) await inspectPage(input.inspect)
    else await runPlan(input)
  } catch (err) {
    send({ error: String(err.message).split('\n')[0].slice(0, 300), failure: err.browserFailure })
  } finally {
    control.close()
    process.stdin.destroy()
  }
})
