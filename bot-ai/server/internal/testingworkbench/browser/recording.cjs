/** 平台浏览器的固定控制与观测，接收工作台正常操作，不接收用户脚本。 */
const RecordingState = Object.freeze({ Login: 'awaiting_login', Active: 'recording', Paused: 'paused', Complete: 'completed', Failed: 'failed' })
const RecordingAction = Object.freeze({ Navigate: 'navigate', Click: 'click', Input: 'input', Scroll: 'scroll', Scan: 'scan', Pick: 'pick', Inspect: 'inspect', Assert: 'assert', Pause: 'pause', Resume: 'resume', Credential: 'credential', Login: 'confirm_login', Finish: 'finish' })
const editables = 'input, textarea, select, [contenteditable=true]'
const passwords = 'input[type=password], input[autocomplete=current-password], input[autocomplete=one-time-code]'

/** 遮挡可编辑内容，包含同源子文档的控件。 */
function editableMasks(page, all = true) {
  const fields = all ? editables : `${passwords}, input[name*=captcha i], input[name*=otp i], input[name*=password i], input[name*=token i]`
  return page.frames().map((frame) => frame.locator(fields))
}

/** 在送回页面前校验重定向，避免测试会话和页面操作离开获准环境。 */
async function restrictOrigin(context, base, readOnly = false) {
  await context.routeWebSocket('**/*', (socket) => socket.close())
  await context.route('**/*', async (route) => {
    const request = route.request()
    if (new URL(request.url()).origin !== base.origin || (readOnly && !['GET', 'HEAD'].includes(request.method()))) {
      await route.abort()
      return
    }
    try {
      const response = await route.fetch({ maxRedirects: 0, maxRetries: 0, timeout: 12000 })
      try {
        const location = response.headers().location
        if (response.status() >= 300 && response.status() < 400 && location && new URL(location, response.url()).origin !== base.origin) await route.abort()
        else await route.fulfill({ response })
      } finally { await response.dispose() }
    } catch { await route.abort().catch(() => {}) }
  })
}

/** 识别可核验的登录阻塞信号，不根据 HTTP 200 推断登录成功。 */
async function needsInteractiveLogin(page, response) {
  if (response && [401, 403].includes(response.status())) return true
  return (await Promise.all(page.frames().map((frame) => frame.locator(passwords).first().isVisible().catch(() => false)))).some(Boolean)
}

/** 只从同源新页面恢复已确认的 sessionStorage。 */
async function restoreSession(context, base, session) {
  if (!session.tab?.length) return
  await context.addInitScript(({ origin, tab }) => {
    if (location.origin !== origin) return
    for (const [key, value] of tab) {
      if (sessionStorage.getItem(key) === null) sessionStorage.setItem(key, value)
    }
  }, { origin: base.origin, tab: session.tab })
}

/** 读取命中点的语义描述和附近的命名区域。永不读取控件输入值。 */
async function inspectPoint(page, x, y, pickText) {
  let frame = page.mainFrame()
  let local = { x, y }
  while (true) {
    const hit = await frame.evaluate(({ x, y, pickText }) => {
      const element = document.elementFromPoint(x, y)
      if (!element) return null
      if (element.tagName === 'IFRAME' || element.tagName === 'FRAME') return { iframe: true }
      const interactive = element.closest('input, textarea, select, button, a[href], summary, [contenteditable=true], [role=button], [role=link], [role=tab], [role=checkbox], [role=menuitem]') || element.closest('label')?.control
      const target = pickText ? element : interactive || element
      const roles = { BUTTON: 'button', SUMMARY: 'button', A: 'link', TEXTAREA: 'textbox', SELECT: 'combobox', FORM: 'form', SECTION: 'region', NAV: 'navigation', MAIN: 'main', TR: 'row', TD: 'cell', TABLE: 'table', LI: 'listitem', UL: 'list', OL: 'list', DIALOG: 'dialog', H1: 'heading', H2: 'heading', H3: 'heading', H4: 'heading', FIELDSET: 'group' }
      const short = (text) => {
        const value = (text || '').trim().replace(/\s+/g, ' ')
        return value.length <= 140 ? value : ''
      }
      const describe = (node) => {
        const tag = node.tagName
        const label = short([...(node.labels || [])].map((item) => item.textContent).join(' '))
        const named = short((node.getAttribute('aria-labelledby') || '').split(/\s+/).map((id) => document.getElementById(id)?.textContent || '').join(' ')) || short(node.getAttribute('aria-label'))
        const text = node.matches('textarea, input, [contenteditable=true]') ? '' : short(node.innerText)
        const type = node.getAttribute('type')?.toLowerCase() || 'text'
        const inputRole = ({ search: 'searchbox', checkbox: 'checkbox', radio: 'radio', button: 'button', submit: 'button' })[type] || 'textbox'
        return {
          role: node.getAttribute('role') || roles[tag] || (tag === 'INPUT' ? inputRole : ''),
          name: named || label || (tag === 'FIELDSET' ? short(node.querySelector('legend')?.textContent) : text),
          label: label || named,
          placeholder: short(node.getAttribute('placeholder')),
          text,
          testId: short(node.getAttribute('data-testid')),
          editable: ['INPUT', 'TEXTAREA'].includes(tag) && !['checkbox', 'radio', 'button', 'submit', 'file', 'hidden'].includes(type) || node.isContentEditable,
          secret: ['password', 'hidden', 'file'].includes(type) || /password|passwd|otp|captcha|one-time|验证码|密码/i.test([node.getAttribute('autocomplete'), node.getAttribute('name'), label, named].join(' '))
        }
      }
      const scopes = []
      for (let node = target.parentElement; node && node !== document.body && scopes.length < 5; node = node.parentElement) {
        if (node.matches('[data-testid], section, form, fieldset, dialog, [role=region], [role=group], [role=dialog]')) scopes.push(describe(node))
      }
      return { target: describe(target), scopes }
    }, { ...local, pickText })
    if (!hit?.iframe) {
      if (!hit || frame !== page.mainFrame() && !browserPath(frame.url())) return null
      const frames = []
      for (let current = frame; current.parentFrame(); current = current.parentFrame()) frames.unshift(browserPath(current.url()))
      return { ...hit, frames }
    }
    let child
    for (const candidate of frame.childFrames()) {
      if (new URL(candidate.url()).origin !== new URL(page.url()).origin) continue
      const element = await candidate.frameElement()
      const box = await element.boundingBox()
      await element.dispose()
      if (box && x >= box.x && x < box.x + box.width && y >= box.y && y < box.y + box.height) {
        child = candidate
        local = { x: x - box.x, y: y - box.y }
        break
      }
    }
    if (!child) return null
    frame = child
  }
}

/** 推荐语义定位，并保留全页和命名区域选项以便解释多匹配。
 * @param {object} page 当前受控页面。
 * @param {number} x 视口横向坐标。
 * @param {number} y 视口纵向坐标。
 * @param {string} action 计划核对的操作。
 * @param {boolean} pickText 是否仅选择命中的文字。
 * @param {string} boundPath 绑定的同源相对路径。
 * @param {number} deadline 扫描截止毫秒时间戳，点选不共享扫描预算。
 * @returns {Promise<object>} 候选与可操作性诊断，敏感控件不带定位。
 */
async function pointTargets(page, x, y, action, pickText, boundPath, deadline = Infinity) {
  const point = await inspectPoint(page, x, y, pickText)
  if (!point) return { targets: [], editable: false, secret: false }
  const { target, scopes, frames } = point
  if (target.secret) return { targets: [], editable: target.editable, secret: true }
  const candidates = []
  if (target.label && target.editable) candidates.push({ locator: LocatorKind.Label, target: target.label })
  if (target.role && target.name && ['alert', 'button', 'cell', 'checkbox', 'combobox', 'dialog', 'form', 'group', 'heading', 'link', 'list', 'listitem', 'main', 'menuitem', 'navigation', 'option', 'radio', 'region', 'row', 'searchbox', 'status', 'tab', 'table', 'textbox'].includes(target.role)) {
    candidates.push({ locator: LocatorKind.Role, role: target.role, target: target.name })
  }
  if (target.placeholder) candidates.push({ locator: LocatorKind.Placeholder, target: target.placeholder })
  if (target.text && !target.editable) candidates.push({ locator: LocatorKind.Text, target: target.text })
  if (target.testId) {
    const fixed = { locator: LocatorKind.TestID, target: target.testId }
    if (Number.isFinite(deadline)) candidates.unshift(fixed)
    else candidates.push(fixed)
  }
  const locations = [{}]
  for (const scope of scopes) {
    if (scope.role && scope.name) locations.push({ scope: scope.name, scopeLocator: LocatorKind.Role, scopeRole: scope.role })
    else if (scope.testId) locations.push({ scope: scope.testId, scopeLocator: LocatorKind.TestID })
  }
  const targets = []
  for (const candidate of candidates.slice(0, 4)) {
    for (const scope of locations.slice(0, 3)) {
      if (Date.now() >= deadline) return { targets: [], editable: target.editable, secret: target.secret }
      const step = { name: candidate.target, phase: 'verify', action: target.editable && !pickText ? Action.Fill : action, value: '', output: '', scope: '', ...candidate, ...scope, frames, pagePath: boundPath }
      const diagnostic = await diagnose(page, step)
      targets.push({ step, diagnostic })
    }
  }
  return { targets: target.secret ? [] : targets, editable: target.editable, secret: target.secret }
}

/** 采集当前视口和可见同源框架内的控件中心，点选逻辑随后复核遮挡和实际命中。
 * @param {object} page 受控页面。
 * @param {number} deadline 截止时间戳，毫秒。
 * @returns {Promise<object[]>} 最多 81 个坐标，末项仅用于提示截断。
 */
async function scanPoints(page, deadline) {
  const points = []
  const viewport = page.viewportSize() ?? await page.evaluate(() => ({ width: innerWidth, height: innerHeight }))
  for (const frame of page.frames().slice(0, 24)) {
    if (points.length > 80 || Date.now() >= deadline) break
    if (!URL.canParse(frame.url()) || new URL(frame.url()).origin !== new URL(page.url()).origin) continue
    let offset = { x: 0, y: 0 }
    if (frame !== page.mainFrame()) {
      const handle = await frame.frameElement()
      try { offset = await handle.boundingBox() } finally { await handle.dispose() }
      if (!offset) continue
    }
    const visible = await frame.locator('button, a[href], input:not([type=password]), textarea, select, [role], [data-testid]').evaluateAll((nodes) =>
      nodes.slice(0, 400).filter((node) => node.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true }) && !node.isContentEditable)
        .map((node) => node.getBoundingClientRect()).map(({ left, top, width, height }) => ({ x: left + width / 2, y: top + height / 2 }))
        .filter(({ x, y }) => x >= 0 && y >= 0 && x < innerWidth && y < innerHeight).slice(0, 81))
    for (const point of visible) {
      const x = point.x + offset.x, y = point.y + offset.y
      if (x >= 0 && y >= 0 && x < viewport.width && y < viewport.height) points.push({ x, y })
      if (points.length > 80) break
    }
  }
  return points
}

/** 启动与工作台绑定的 Chromium，并按顺序处理有界的鼠标或输入操作。 */
async function recordBrowser(input) {
  const spec = input.recording
  const base = new URL(spec.environment.url)
  const viewport = spec.viewport === Viewport.Mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 }
  const required = ['manual', 'credential'].includes(spec.environment.login)
  const runtime = await launchTestBrowser(undefined, true)
  if (!runtime) return
  const { browser } = runtime
  try {
    const context = await browser.newContext({ viewport, serviceWorkers: 'block', acceptDownloads: false, storageState: input.session?.storage })
    if (input.session) await restoreSession(context, base, input.session)
    await restrictOrigin(context, base, input.probe)
    const main = await context.newPage()
    let page = main
    context.on('page', (tab) => { page = tab; tab.on('close', () => { if (page === tab) page = main }) })
    let response
    try {
      response = await main.goto(base.href, { waitUntil: 'domcontentloaded', timeout })
      if (new URL(main.url()).origin !== base.origin) throw new Error('站点跳转到未配置来源')
    } catch {
      if (input.probe) send({ step: { status: Outcome.Failed, actual: '无法打开测试地址，请核对地址并重试' } })
      else send({ recording: { state: RecordingState.Failed, error: '无法打开测试地址，请核对地址后重试', steps: [], targets: [] } })
      return
    }
    const loginVisible = await needsInteractiveLogin(main, response)
    if (canceled) return
    if (input.probe) {
      if (loginVisible || required && !input.session && response?.ok()) send({ step: { status: Outcome.Blocked, actual: '地址可访问 · 待登录', diagnostic: { issue: Issue.Login, count: 0, actionable: false } } })
      else if (response?.ok()) send({ step: { status: Outcome.Passed, actual: '地址可访问' } })
      else send({ step: { status: Outcome.Failed, actual: `连接失败 · HTTP ${response?.status() ?? '无响应'}` } })
      return
    }
    if (!response?.ok() && !loginVisible) {
      send({ recording: { state: RecordingState.Failed, error: `站点响应失败 · HTTP ${response?.status() ?? '无响应'}`, steps: [], targets: [] } })
      return
    }
    let state = required && (!input.session || loginVisible) ? RecordingState.Login : RecordingState.Active
    const steps = []
    let error = ''
    let targets = []
    let selected
    let frame
    let number = 0
    let inputCounter = 0
    let inFlight = false
    let closed = false
    let captureTask
    function path() { return browserPath(page.url()) || '/' }
    function status(reply = '') { send({ recording: { state, path: path(), steps, targets, frame, reply, error } }) }
    function record(step) {
      if (state !== RecordingState.Active || spec.mode !== 'record') return
      if (steps.length >= 80) throw new Error('录制已达 80 步，请生成草稿后继续')
      steps.push(step)
    }
    function recordNavigation() { record({ name: '打开 ' + path(), phase: steps.length ? 'verify' : 'prepare', action: Action.Open, value: path(), target: '', scope: '', output: '' }) }
    if (state === RecordingState.Active) recordNavigation()
    async function sample(afterControl = false) {
      if (closed || (!afterControl && inFlight) || captureTask || page.isClosed() || new URL(page.url()).origin !== base.origin) return
      captureTask = page.screenshot({ type: 'jpeg', quality: 52, timeout: 1600, animations: 'disabled', mask: editableMasks(page, state === RecordingState.Login), maskColor: '#c5cbd5' })
        .then((jpeg) => {
          if (jpeg.length < 230000 && !closed && !process.stdout.writableNeedDrain) {
            frame = { ...viewport, number: ++number, jpeg: jpeg.toString('base64'), batch: 0, index: 0 }
            if (!afterControl) status()
          }
        }).catch(() => {}).finally(() => { captureTask = undefined })
      await captureTask
    }
    /** 控制处理与画面采集互斥，避免把过期选区用于另一个页面。 */
    async function apply(command) {
      const { action, x, y, text, step, delta } = command
      if (new URL(page.url()).origin !== base.origin) throw new Error('当前标签页已离开配置环境，请重试')
      if (state === RecordingState.Login && [RecordingAction.Assert, RecordingAction.Pause, RecordingAction.Resume, RecordingAction.Finish].includes(action)) throw new Error('请先完成正常登录')
      switch (action) {
        case RecordingAction.Scan: {
          if (state === RecordingState.Login || await needsInteractiveLogin(page)) throw new Error('请先完成正常登录')
          targets = []
          const deadline = Date.now() + 15000
          const url = page.url()
          const points = await scanPoints(page, deadline)
          const seen = new Set()
          const collected = []
          for (const point of points.slice(0, 80)) {
            if (Date.now() >= deadline) break
            const hit = await pointTargets(page, point.x, point.y, Action.Click, false, '', deadline)
            if (url !== page.url()) throw new Error('扫描时页面发生跳转，请重新核对')
            if (hit.secret) continue
            const eligible = hit.targets.filter(({ step, diagnostic }) => diagnostic.actionable && diagnostic.count === 1 &&
              !/[@{}]|\d{4}|密码|验证码|token|secret|password/i.test([step.target, step.scope, ...step.frames].join(' ')))
            const item = eligible[0]
            if (!item) continue
            const key = JSON.stringify(item.step)
            if (seen.has(key)) continue
            seen.add(key)
            // 在浏览器内验证候选确实指向同一节点，禁止以命名相近替代真实匹配。
            const primary = await locateOn(page, item.step, new Map())
            item.alternatives = []
            for (const { step } of eligible.slice(1)) {
              if (step.scope !== item.step.scope || step.scopeLocator !== item.step.scopeLocator || step.scopeRole !== item.step.scopeRole) continue
              const other = await locateOn(page, step, new Map())
              if (await primary.and(other).count() === 1) item.alternatives.push(step.locator === LocatorKind.Role
                ? { type: step.locator, name: step.target, role: step.role } : { type: step.locator, value: step.target })
            }
            collected.push(item)
          }
          if (points.length > 80 || Date.now() >= deadline) error = '扫描已截断，最多 80 项或 15 秒'
          targets = collected
          break
        }
        case RecordingAction.Navigate: {
          const result = await page.goto(targetURL(text, base).href, { waitUntil: 'domcontentloaded', timeout })
          if (!result?.ok() && ![401, 403].includes(result?.status())) throw new Error('无法打开所选站内页面')
          selected = undefined
          targets = []
          recordNavigation()
          break
        }
        case RecordingAction.Click:
        case RecordingAction.Pick: {
          if (x >= viewport.width || y >= viewport.height) throw new Error('请选择当前画面内的目标')
          const picking = action === RecordingAction.Pick
          const described = await pointTargets(page, x, y, picking ? Action.Visible : Action.Click, picking, page === main ? '' : path())
          targets = described.targets
          const preferred = targets.find((item) => item.diagnostic.actionable) || targets[0]
          if (!picking) {
            if (state !== RecordingState.Login && targets.length && !targets.some((item) => item.diagnostic.actionable && item.diagnostic.count===1)) throw new Error('目标不唯一或不可操作，请先点选并限定区域')
            await page.mouse.click(x, y)
            selected = described.editable ? { step: preferred?.step, secret: described.secret } : undefined
            if (!described.editable && !described.secret && preferred) record({ ...preferred.step, name: '点击 ' + preferred.step.target })
          }
          break
        }
        case RecordingAction.Input: {
          if (!selected) throw new Error('请先点击页面中的可输入控件')
          const focused = page.locator(':focus')
          const target = selected.step ? await locateOn(page, selected.step, new Map()) : focused
          if (await target.count() !== 1) throw new Error('输入目标不唯一，请重新点选')
          await target.fill(text || '', { timeout })
          if (!selected.secret && state === RecordingState.Active && spec.mode === 'record') {
            if (!selected.step) throw new Error('输入已完成，但没有可保存的语义定位，请为草稿手动补齐')
            const previous = steps.at(-1)
            const locateKey = ({ target, scope, pagePath, frames }) => JSON.stringify([target, scope, pagePath, frames])
            if (previous?.action === Action.Fill && locateKey(previous) === locateKey(selected.step)) break
            record({ ...selected.step, name: '输入 ' + selected.step.target, value: `{{input${++inputCounter}}}` })
          }
          break
        }
        case RecordingAction.Scroll:
          await page.mouse.move(viewport.width / 2, viewport.height / 2)
          await page.mouse.wheel(0, delta || 0)
          break
        case RecordingAction.Inspect:
          targets = [{ step, diagnostic: await diagnose(page, step) }]
          break
        case RecordingAction.Assert: {
          const diagnostic = await diagnose(page, step)
          targets = [{ step, diagnostic }]
          if (state !== RecordingState.Active || !diagnostic.actionable) throw new Error('请在录制中选择唯一可见的断言目标')
          record(step)
          break
        }
        case RecordingAction.Pause:
          if (state === RecordingState.Active) state = RecordingState.Paused
          break
        case RecordingAction.Resume:
          if (state === RecordingState.Paused) state = RecordingState.Active
          break
        case RecordingAction.Credential: {
          if (state !== RecordingState.Login || !input.credential) throw new Error('当前环境没有可用于登录的账号引用')
          const password = page.locator('input[type=password]:visible')
          const username = page.locator('input[autocomplete=username]:visible')
          const fallback = page.locator('input:is([type=text],[type=email],:not([type])):visible')
          const account = await username.count() === 1 ? username : fallback
          if (await password.count() !== 1 || await account.count() !== 1) throw new Error('登录控件不唯一，请在页面中手动填写')
          await account.fill(input.credential.username, { timeout })
          await password.fill(input.credential.password, { timeout })
          break
        }
        case RecordingAction.Login: {
          if (state !== RecordingState.Login || await needsInteractiveLogin(page)) throw new Error('登录表单仍可见，请先完成登录')
          const storage = await context.storageState({ indexedDB: true })
          storage.origins = storage.origins.filter((item) => item.origin === base.origin)
          const tab = await page.evaluate(() => Object.entries(sessionStorage))
          const session = { storage, tab }
          if (JSON.stringify(session).length > 170000) throw new Error('浏览器登录会话过大，无法保存')
          send({ login: session })
          state = RecordingState.Active
          selected = undefined
          targets = []
          recordNavigation()
          break
        }
        case RecordingAction.Finish:
          if (!steps.length && spec.mode === 'record') throw new Error('请至少录制一个步骤')
          state = RecordingState.Complete
          frame = undefined
          break
        default:
          throw new Error('未知浏览器操作')
      }
    }
    status()
    const timer = setInterval(sample, 650)
    try {
      await new Promise((resolve) => {
        const close = () => { closed = true; resolve() }
        control.once('close', close)
        control.on('line', async (line) => {
          if (line === 'cancel') { close(); return }
          if (closed || inFlight) return
          inFlight = true
          let command
          try {
            command = JSON.parse(line)
            await captureTask
            error = ''
            await apply(command)
            if (!closed && state !== RecordingState.Complete) await sample(true)
          } catch (reason) {
            error = reason instanceof LocatorFailure ? reason.message : String(reason.message).startsWith('locator.') || String(reason.message).startsWith('page.') ? '浏览器操作未完成，请重新点选或尝试连接' : String(reason.message).split('\n')[0].slice(0, 140)
          } finally {
            if (!closed && command?.id) status(command.id)
            inFlight = false
            if (state === RecordingState.Complete) close()
          }
        })
      })
    } finally {
      clearInterval(timer)
      await captureTask
    }
  } finally {
    await browser.close()
  }
}
