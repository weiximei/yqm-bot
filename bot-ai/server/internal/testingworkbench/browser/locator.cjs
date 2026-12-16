/** 固定的 locator 策略及诊断，运行、录制和定位核验共用。 */
const LocatorKind = Object.freeze({ TestID: 'test_id', Placeholder: 'placeholder', Text: 'text', Role: 'role', Label: 'label', CSS: 'css', XPath: 'xpath' })
const Issue = Object.freeze({ Missing: 'not_found', Multiple: 'multiple', Unusable: 'not_actionable', Mismatch: 'assertion_failed', Login: 'login_required' })
const locators = new Map([
  [LocatorKind.TestID, (region, target) => region.getByTestId(target)],
  [LocatorKind.Placeholder, (region, target) => region.getByPlaceholder(target, { exact: true })],
  [LocatorKind.Text, (region, target) => region.getByText(target, { exact: true })],
  [LocatorKind.Role, (region, target, role) => region.getByRole(role, { name: target, exact: true })],
  [LocatorKind.Label, (region, target) => region.getByLabel(target, { exact: true })],
  [LocatorKind.CSS, (region, target) => rawLocator(region, LocatorKind.CSS, target)],
  [LocatorKind.XPath, (region, target) => rawLocator(region, LocatorKind.XPath, target)]
])

/** 将原生选择器交给固定引擎，保留当前标签页、框架和区域。
 * @param {object} region 当前定位范围。
 * @param {string} kind css 或 xpath。
 * @param {string} target 解析参数后的选择器文本。
 * @returns {object} 当前范围的 Playwright 定位器。
 * @throws {Error} 存在 Playwright 引擎串接符或 XPath 向上越出父区域。
 */
function rawLocator(region, kind, target) {
  if (target.includes('>>') || kind === LocatorKind.XPath && /\.\.|(?:ancestor(?:-or-self)?|parent|following(?:-sibling)?|preceding(?:-sibling)?)\s*::/i.test(target)) {
    throw new Error('选择器必须在当前范围内使用单一引擎定位')
  }
  return region.locator(`${kind}=${target}`)
}

/** 将错误原因和匹配数交给报告，不解析 Playwright 的日志或选择器文本。 */
class LocatorFailure extends Error {
  constructor(message, issue, count = 0) {
    super(message)
    this.diagnostic = { issue, count, actionable: false }
  }
}

/** 返回安全的页面路径。动态查询值不进入定位或录制快照。 */
function browserPath(href) {
  try {
    const url = new URL(href)
    return ['http:', 'https:'].includes(url.protocol) ? url.pathname + (url.hash.startsWith('#/') ? url.hash.split('?')[0] : '') : ''
  } catch { return '' }
}

/** 在同源上下文查询唯一目标标签页。 */
function pageForStep(page, step, inputs) {
  if (!step.pagePath) return page
  const base = new URL(page.url())
  const path = bind(step.pagePath, inputs, true)
  const pages = page.context().pages().filter((tab) => !tab.isClosed() && new URL(tab.url()).origin === base.origin && browserPath(tab.url()) === path)
  if (!pages.length) throw new LocatorFailure('未找到目标标签页', Issue.Missing)
  if (pages.length > 1) throw new LocatorFailure('目标标签页匹配多个', Issue.Multiple, pages.length)
  return pages[0]
}

/** 优先采集该步骤绑定的标签页，页面缺失时保留当前主窗口现场。 */
function evidencePage(page, step, inputs) {
  try { return pageForStep(page, step, inputs) } catch { return page }
}

/** 解析步骤指定的站内标签页、框架和父区域，保留精确范围。 */
async function locatorRegion(page, step, inputs) {
  const base = new URL(page.url())
  let root = pageForStep(page, step, inputs).mainFrame()
  for (const value of step.frames || []) {
    const path = bind(value, inputs, true)
    const frames = root.childFrames().filter((frame) => new URL(frame.url()).origin === base.origin && browserPath(frame.url()) === path)
    if (!frames.length) throw new LocatorFailure('未找到同源目标框架', Issue.Missing)
    if (frames.length > 1) throw new LocatorFailure('目标框架匹配多个', Issue.Multiple, frames.length)
    root = frames[0]
  }
  if (step.scope) {
    const strategy = locators.get(step.scopeLocator || LocatorKind.TestID)
    if (!strategy) throw new Error('父区域策略未登记')
    root = strategy(root, bind(step.scope, inputs), step.scopeRole)
    const count = await root.count()
    if (!count) throw new LocatorFailure('未找到定位父区域', Issue.Missing)
    if (count !== 1) throw new LocatorFailure('定位父区域不唯一', Issue.Multiple, count)
  }
  return root
}

/** 以执行和录制共用的定位策略返回当前步骤的目标。
 * @param {object} page 受控页面。
 * @param {object} step 已校验作用域及候选的步骤。
 * @param {Map<string,string>} inputs 当前流程输入与输出。
 * @returns {Promise<object>} 同一范围内唯一命中的定位器，均未命中时返回首选供等待。
 * @throws {LocatorFailure} 多匹配或多个候选指向不同控件。
 */
async function locateOn(page, step, inputs) {
  const root = await locatorRegion(page, step, inputs)
  const strategy = locators.get(step.locator || LocatorKind.TestID)
  if (!strategy) throw new Error('目标定位策略未登记')
  const primary = strategy(root, bind(step.target, inputs), step.role)
  if (!step.alternatives?.length) return primary
  // 所有候选只能命中同一节点。点击前判断，动作失败后不重放。
  let chosen
  for (const current of [primary, ...step.alternatives.map((item) => locators.get(item.type)(root, bind(item.name || item.value, inputs), item.role))]) {
    const count = await current.count()
    if (count > 1 || (count && chosen && await chosen.and(current).count() !== 1)) {
      throw new LocatorFailure('元素候选不唯一或指向不同控件', Issue.Multiple, count)
    }
    if (count) chosen ??= current
  }
  return chosen || primary
}

/** 在失败现场只读采集原范围内可见且唯一的静态测试标识。
 * @param {object} page 本轮当前页面。
 * @param {object} step 原失败步骤及其范围。
 * @param {Map<string,string>} inputs 本轮绑定值，由原定位解析复用。
 * @returns {Promise<string[]>} 有界候选标识。父区域、标签页或框架不存在时由调用方降级。
 */
async function repairCandidates(page, step, inputs) {
  const root = await locatorRegion(page, step, inputs)
  if (await root.getByTestId(step.target).count() !== 0) return []
  return root.locator('[data-testid]').evaluateAll((elements) => {
    if (elements.length > 300) return []
    const counts = new Map()
    const visible = new Set()
    for (const element of elements) {
      const id = element.getAttribute('data-testid')
      if (!id || !/^[A-Za-z_][A-Za-z0-9_.-]{0,63}$/.test(id)) continue
      counts.set(id, (counts.get(id) || 0) + 1)
      if (element.getClientRects().length && getComputedStyle(element).visibility === 'visible') visible.add(id)
    }
    return [...visible].filter((id) => counts.get(id) === 1).slice(0, 60)
  })
}

/** 等待当前位置的唯一目标，重渲染之后也由 Locator 重新解析。 */
async function lookup(page, step, inputs) {
  const deadline = Date.now() + timeout
  while (true) {
    try {
      const locator = await locateOn(page, step, inputs)
      const count = await locator.count()
      if (count === 1) return locator
      if (count > 1) throw new LocatorFailure('定位目标匹配多个元素', Issue.Multiple, count)
      throw new LocatorFailure('未找到定位目标', Issue.Missing)
    } catch (reason) {
      if (reason.diagnostic?.issue !== Issue.Missing || Date.now() >= deadline) throw reason
      await new Promise((resolve) => setTimeout(resolve, 80))
    }
  }
}

/** 真正试行点击条件或验证编辑性、可见性，只读断言目标无需接收指针事件。 */
async function diagnose(page, step) {
  try {
    const target = await locateOn(page, step, new Map())
    const count = await target.count()
    if (count !== 1) return { issue: count ? Issue.Multiple : Issue.Missing, count, actionable: false }
    let actionable
    if (step.action === Action.Click || step.action === Action.Actionable) {
      actionable = await target.click({ trial: true, timeout: 1000 }).then(() => true, () => false)
    } else if (step.action === Action.Fill || step.action === Action.ManualInput) {
      actionable = await target.isVisible() && await target.isEditable({ timeout: 1000 }).catch(() => false)
    } else if (step.action === Action.SelectOption) {
      actionable = await target.isVisible() && await target.evaluate((element) => {
        const select = element instanceof HTMLSelectElement ? element : element.closest('label')?.control
        return select instanceof HTMLSelectElement && !select.matches(':disabled')
      })
    } else actionable = await target.isVisible()
    return { issue: actionable ? undefined : Issue.Unusable, count, actionable }
  } catch (err) {
    return err.diagnostic || { issue: Issue.Missing, count: 0, actionable: false }
  }
}

/** 保留包含定位诊断的错误；物理动作超时或受阻由固定类型记录。 */
async function requireAction(action) {
  try { return await action() } catch (error) {
    if (error.diagnostic) throw error
    throw new LocatorFailure('目标唯一但当前无法操作', Issue.Unusable, 1)
  }
}
