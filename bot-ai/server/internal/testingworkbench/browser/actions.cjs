/** 手势、断言、文件、同源请求及有界步骤块。只由固定适配器按动作枚举分派。 */
const { copyFile } = require('node:fs/promises')
const { constants: fileFlags } = require('node:fs')
const { createHash } = require('node:crypto')
const { isDeepStrictEqual } = require('node:util')

/** 已知 HTTP 方法。字符串值与 Go 请求契约一致。 */
const RequestMethod = Object.freeze({ Get: 'GET', Head: 'HEAD', Post: 'POST', Put: 'PUT', Patch: 'PATCH', Delete: 'DELETE' })
/** 操作凭据和临时浏览器资源都在原运行内复用。 */
const mouseActions = new Map([
  [Action.Hover, (target) => target.hover({ timeout })],
  [Action.DoubleClick, (target) => target.dblclick({ timeout })],
  [Action.RightClick, (target) => target.click({ button: 'right', timeout })],
  [Action.Check, (target) => target.setChecked(true, { timeout })],
  [Action.Uncheck, (target) => target.setChecked(false, { timeout })]
])

/** 调用已登记的扩展动作，依据当前页面、参数与步骤索引保留原有结果语义。
 * @param {object} execution 当前 Playwright 页面、冻结步骤、环境、参数、证据名及私有夹具。
 * @param {Function} executeChild 在同一页面和参数集合中执行选中的子步骤。
 * @returns {Promise<object>} 实际结果及可选下载证据。
 * @throws {Error} 目标、文件、操作或断言不满足时交由本轮失败处理。
 */
async function executeExtendedStep({ page, step, base, inputs, name, uploads }, executeChild) {
  const locator = () => lookup(page, step, inputs)
  const value = () => bind(step.value, inputs)
  const mouse = mouseActions.get(step.action)
  if (mouse) {
    await requireAction(async () => mouse(await locator()))
    return { actual: '操作已完成' }
  }
  switch (step.action) {
    case Action.Press: {
      if (step.target) await requireAction(async () => (await locator()).press(value(), { timeout }))
      else await pageForStep(page, step, inputs).keyboard.press(value())
      return { actual: '按键已执行' }
    }
    case Action.Drag: {
      const [source, destination] = await Promise.all([
        locator(), lookup(page, { ...step, target: step.destination }, inputs)
      ])
      await requireAction(() => source.dragTo(destination, { timeout }))
      return { actual: '拖拽已完成' }
    }
    case Action.Scroll: {
      const target = step.target ? await locator() : await locatorRegion(page, step, inputs)
      const offset = { left: step.scrollX || 0, top: step.scrollY || 0, behavior: 'instant' }
      if (!offset.left && !offset.top) await target.scrollIntoViewIfNeeded({ timeout })
      else if (step.target || step.scope) await target.evaluate((element, movement) => element.scrollBy(movement), offset, { timeout })
      else await target.evaluate((movement) => window.scrollBy(movement), offset)
      return { actual: '滚动已执行' }
    }
    case Action.Upload: {
      if (!uploads || !Object.hasOwn(uploads, step.value)) throw new Error('上传夹具缺失、不可读取或超出大小限制')
      const file = uploads[step.value]
      const target = await locator()
      await requireAction(() => target.setInputFiles({ name: step.value, mimeType: file.mimeType, buffer: Buffer.from(file.data, 'base64') }, { timeout }))
      return { actual: '文件已填入上传控件' }
    }
    case Action.Download: {
      const expectedText = step.expectedDownloadText === undefined ? undefined : bind(step.expectedDownloadText, inputs)
      return saveStepDownload(pageForStep(page, step, inputs), await locator(), base, name, {
        filename: value(), text: expectedText, sha256: step.expectedSHA256
      })
    }
    case Action.Hidden:
    case Action.ValueEquals:
    case Action.AttributeEquals:
    case Action.CountEquals:
    case Action.Checked:
    case Action.Unchecked:
    case Action.Disabled:
      return assertBrowserState(page, step, inputs)
    case Action.HTTPRequest:
      return executeHTTPRequest(page, step, base, inputs)
    case Action.If:
    case Action.Repeat:
      return executeStepBlock(step, inputs, executeChild)
    default:
      throw new Error('不支持该浏览器动作')
  }
}

/** 在元素异步变化时等待断言满足，数量断言接受多个结果，其余断言定位唯一目标。
 * @param {object} page 当前 Playwright 页面。
 * @param {object} step 状态断言步骤。
 * @param {Map<string,string>} inputs 本轮参数。
 * @returns {Promise<object>} 通过时的可读结论。
 * @throws {LocatorFailure|Error} 目标歧义、状态不符或超时。
 */
async function assertBrowserState(page, step, inputs) {
  const expected = bind(step.value, inputs)
  const until = Date.now() + timeout
  let count = 0
  do {
    const locator = await locateOn(page, step, inputs).catch((error) => {
      if (error.diagnostic?.issue === Issue.Missing) return null
      throw error
    })
    count = locator ? await locator.count() : 0
    if (step.action === Action.CountEquals) {
      if (count === step.count) return { actual: `匹配数量为 ${count}` }
    } else {
      if (count > 1) throw new LocatorFailure('定位目标匹配多个元素', Issue.Multiple, count)
      if (step.action === Action.Hidden && (count === 0 || !await locator.isVisible())) return { actual: '目标已隐藏或不存在' }
      if (count === 1 && await matchesElementState(locator, step, expected, Math.max(1, until - Date.now()))) {
        return { actual: '控件状态与预期一致' }
      }
    }
    if (Date.now() < until) await wait(80)
  } while (Date.now() < until)
  if (count === 0 && step.action !== Action.CountEquals) throw new LocatorFailure('未找到定位目标', Issue.Missing)
  throw new LocatorFailure(step.action === Action.CountEquals ? `匹配数量不符，实际 ${count}` : '控件状态与预期不符', Issue.Mismatch, count)
}

/** 读取指定状态，完整值和属性使用精确比较，缺失属性不等同于空属性。
 * @param {object} locator 已唯一匹配的目标。
 * @param {object} step 当前断言步骤。
 * @param {string} expected 绑定后的预期值。
 * @param {number} remaining 剩余的毫秒预算。
 * @returns {Promise<boolean>} 当前状态是否符合预期。
 */
async function matchesElementState(locator, step, expected, remaining) {
  const options = { timeout: remaining }
  switch (step.action) {
    case Action.ValueEquals: return await locator.inputValue(options) === expected
    case Action.AttributeEquals: return await locator.getAttribute(step.attribute, options) === expected
    case Action.Disabled: return locator.isDisabled(options)
    case Action.Checked:
    case Action.Unchecked: {
      const checked = await locator.evaluate((element) => {
        if (element instanceof HTMLInputElement && ['checkbox', 'radio'].includes(element.type)) return element.checked
        return element.getAttribute('aria-checked')
      }, undefined, options)
      return step.action === Action.Checked ? checked === true || checked === 'true' : checked === false || checked === 'false'
    }
    default: return false
  }
}

/** 应用参数到 JSON 的字符串值，保留数字、布尔、空值及结构，避免拼接破坏文档。
 * @param {*} document 已解析的 JSON 值。
 * @param {Map<string,string>} inputs 本轮参数和前序输出。
 * @returns {*} 绑定后的 JSON 值。
 */
function bindJSON(document, inputs) {
  if (typeof document === 'string') return bind(document, inputs)
  if (Array.isArray(document)) return document.map((item) => bindJSON(item, inputs))
  if (document && typeof document === 'object') return Object.fromEntries(Object.entries(document).map(([key, item]) => [key, bindJSON(item, inputs)]))
  return document
}

/** 对配置环境发起请求，禁止跳转到其他来源，完成时释放响应。
 * @param {object} page 当前会话所属页面。
 * @param {object} step 请求及断言。
 * @param {URL} base 已配置的环境地址。
 * @param {Map<string,string>} inputs 本轮参数。
 * @returns {Promise<object>} 已核对状态和可选 JSON 的结论。
 * @throws {Error} 地址、方法、请求、状态或响应断言无效。
 */
async function executeHTTPRequest(page, step, base, inputs) {
  const method = step.method || RequestMethod.Get
  if (!Object.values(RequestMethod).includes(method)) throw new Error('未知的 HTTP 请求方法')
  const url = targetURL(bind(step.value, inputs, true), base)
  const options = { method, timeout, maxRedirects: 0 }
  if (step.body) {
    options.headers = { 'Content-Type': 'application/json' }
    options.data = JSON.stringify(bindJSON(JSON.parse(step.body), inputs))
  }
  const response = await page.request.fetch(url.href, options)
  try {
    const status = response.status()
    const expected = step.expectedStatus || 200
    if (status !== expected) throw new Error(`预期 HTTP ${expected}，实际 HTTP ${status}`)
    if (!step.expectedJSON) return { actual: `HTTP ${status}` }
    const data = await response.body()
    if (data.length > 1 << 20) throw new Error('响应 JSON 超出 1 MiB')
    const actual = (step.jsonPath || '').split('/').slice(1).reduce((item, part) => {
      const key = part.replace(/~1/g, '/').replace(/~0/g, '~')
      return item && typeof item === 'object' && (!Array.isArray(item) || /^(0|[1-9][0-9]*)$/.test(key)) && Object.hasOwn(item, key) ? item[key] : undefined
    }, JSON.parse(data.toString('utf8')))
    const expectedBody = bindJSON(JSON.parse(step.expectedJSON), inputs)
    if (!isDeepStrictEqual(actual, expectedBody)) throw new Error('HTTP 响应 JSON 与预期不一致')
    return { actual: `HTTP ${status}，JSON 与预期一致` }
  } finally {
    await response.dispose()
  }
}

/** 等待点击所触发的下载完成，只将有界同源文件复制到本轮证据目录。
 * @param {object} page 触发下载的标签页。
 * @param {object} locator 唯一点击目标。
 * @param {URL} base 已配置来源。
 * @param {string} name 既有截图索引，用其步序生成下载索引。
 * @param {{filename: string, text?: string, sha256?: string}} expected 可选的文件名、完整文本和 SHA-256。
 * @returns {Promise<object>} 保存结果和证据索引。
 * @throws {Error} 超时、文件名不符、超限或越过已配置来源。
 */
async function saveStepDownload(page, locator, base, name, expected) {
  const [download] = await Promise.all([page.waitForEvent('download', { timeout }), locator.click({ timeout })])
  const timer = setTimeout(() => download.cancel().catch(() => {}), 15000)
  try {
    const suggested = download.suggestedFilename().slice(0, 240)
    if (new URL(download.url()).origin !== base.origin) throw new Error('下载已离开测试环境')
    if (expected.filename && suggested !== expected.filename) throw new Error('下载文件名与预期不符')
    const source = await download.path()
    const info = await stat(source)
    if (info.size > 12 << 20) throw new Error('下载文件超出 12 MiB')
    if (expected.text !== undefined || expected.sha256) {
      const content = await readFile(source)
      if (expected.text !== undefined && !content.equals(Buffer.from(expected.text, 'utf8'))) {
        throw new Error('下载文件内容与预期文本不符')
      }
      if (expected.sha256 && createHash('sha256').update(content).digest('hex') !== expected.sha256.toLowerCase()) {
        throw new Error('下载文件的 SHA-256 与预期不符')
      }
    }
    const artifact = name.replace(/\.png$/, '.download')
    await copyFile(source, join(directory, artifact), fileFlags.COPYFILE_EXCL)
    return { actual: '下载已保存', download: { artifact, name: suggested, size: info.size } }
  } finally {
    clearTimeout(timer)
    await download.cancel().catch(() => {})
    await download.delete().catch(() => {})
  }
}

/** 依次执行命中的分支或循环体，保留输出并恢复外层的循环编号。
 * @param {object} step 冻结后的步骤块。
 * @param {Map<string,string>} inputs 原运行参数及前序输出。
 * @param {Function} executeChild 在同一浏览器会话执行单个子步骤。
 * @returns {Promise<object>} 分支及循环执行结论。
 * @throws {Error} 子步骤失败时保留其名称，结束当前块。
 */
async function executeStepBlock(step, inputs, executeChild) {
  const repeat = step.action === Action.Repeat
  const condition = repeat || bind(step.condition.left, inputs) === bind(step.condition.right, inputs)
  const children = (condition ? step.steps : step.elseSteps) || []
  const times = repeat ? step.times : 1
  const oldIteration = inputs.get('iteration')
  try {
    for (let i = 1; i <= times; i++) {
      if (repeat) inputs.set('iteration', String(i))
      for (const child of children) {
        if (canceled) throw new Error('步骤块已取消')
        try {
          await executeChild(child)
        } catch (error) {
          const iteration = repeat ? `第 ${i} 次循环 · ` : ''
          throw new Error(`${iteration}${child.name}：${error.message}`, { cause: error })
        }
      }
    }
    if (repeat) return { actual: `循环完成 ${times} 次` }
    return { actual: condition ? '条件成立，已完成对应分支' : '条件不成立，已完成其他分支' }
  } finally {
    if (repeat && oldIteration === undefined) inputs.delete('iteration')
    else if (repeat) inputs.set('iteration', oldIteration)
  }
}
