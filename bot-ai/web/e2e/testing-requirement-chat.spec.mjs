import { expect, test } from './workbench.mjs'

/** 从同源请求创建项目，可按场景留空环境来验证需求分析独立工作。
 * @param {object} request Playwright 请求客户端。
 * @param {object} workbench 本轮隔离服务。
 * @param {object[]} [environments] 测试部署，默认留空。
 * @returns {Promise<object>} Go 保存的项目。
 */
async function createProject(request, workbench, environments = []) {
  const response = await request.put(workbench.url + '/api/v1/testing/projects', {
    data: { id: '', revision: 0, name: '订单系统', description: '', environments }
  })
  expect(response.ok()).toBe(true)
  return response.json()
}

/**
 * 使用同源服务写入测试前置数据并检查结果。
 * @param {object} request Playwright 请求客户端。
 * @param {object} workbench 本轮隔离服务。
 * @param {string} path 同源 API 路径。
 * @param {object} data 需要真实持久化的数据。
 * @param {string} [method] HTTP 写入方法，默认为 PUT。
 * @returns {Promise<object>} 保存后的业务记录。
 */
async function save(request, workbench, path, data, method = 'PUT') {
  const response = await request.fetch(workbench.url + path, { method, data })
  expect(response.ok(), await response.text()).toBe(true)
  return response.json()
}

test('需求转测试处理长文末章、单章重试与按选择生成', async ({ page, request, workbench }, info) => {
  test.setTimeout(65000)
  const project = await createProject(request, workbench)
  const globalAI = '/api/v1/settings/ai?provider=codex'
  const { mode, version } = await workbench.get(globalAI)
  await save(request, workbench, globalAI, {
    mode,
    version,
    preferences: { model: 'fixture-default', effort: 'high' }
  })
  const body = [
    '# 第一章',
    '订单详情应显示订单标题。',
    '订单详情应显示订单编号。',
    '已付款订单应显示已付款。',
    '# 补充资料',
    ...Array.from({ length: 1800 }, () => '此行是需求资料的补充上下文。'),
    '# 末章退款',
    '退款时点需进一步确认。'
  ].join('\n')
  expect(Buffer.byteLength(body)).toBeGreaterThan(24000)
  await page.goto(workbench.url + '/?workspace=testing&section=overview&project=' + project.id)
  await page.getByRole('button', { name: '需求转测试', exact: true }).click()
  await expect(page.getByRole('button', { name: '测试编排', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: '想把哪份需求转成测试？' })).toBeVisible()
  const initialPanel = page.getByRole('region', { name: '测试点', exact: true })
  const panelToggle = page.getByRole('button', { name: '测试点 0', exact: true })
  await expect(panelToggle).toHaveAttribute('aria-expanded', 'false')
  await expect(initialPanel).toBeHidden()
  await panelToggle.click()
  await expect(page.getByText('发送需求后生成测试点')).toBeVisible()
  const bounds = await initialPanel.boundingBox()
  expect(bounds.x + bounds.width).toBe(1440)
  await initialPanel.getByRole('button', { name: '收起测试点' }).click()
  await expect(panelToggle).toBeFocused()
  await expect(initialPanel).toBeHidden()
  const composer = page.getByLabel('需求对话输入')
  const model = page
    .locator('.requirement-toolbar')
    .getByRole('button', { name: '模型与思考等级', exact: true })
  const modelMenu = page.getByRole('dialog', { name: '模型与思考等级' })
  await expect(model).toHaveAttribute('aria-description', /^Codex，.*思考等级/)
  await model.click()
  const effort = modelMenu.getByRole('slider', { name: '思考等级' })
  await expect(effort).toHaveAttribute('aria-valuetext', '高')
  await modelMenu.getByRole('button', { name: 'Claude Code', exact: true }).click()
  await modelMenu.getByRole('button', { name: '测试模型 Pro', exact: true }).click()
  await expect(effort).toHaveAttribute('aria-valuemax', '3')
  await effort.press('End')
  await expect(effort).toHaveAttribute('aria-valuetext', 'Extended analysis / Deep Mode v2')
  await modelMenu.screenshot({ path: info.outputPath('requirement-model-violet-dark.png') })
  await page.keyboard.press('Escape')
  await expect(model).toBeFocused()
  const toolbar = page
    .getByRole('region', { name: '需求转测试', exact: true })
    .locator('[data-conversation-composer] [data-slot="input-group-addon"]')
  await toolbar.dispatchEvent('click')
  await expect(composer).toBeFocused()
  await page.getByLabel('需求附件').setInputFiles({
    name: '订单业务.md',
    mimeType: 'text/markdown',
    buffer: Buffer.from(body)
  })
  await composer.fill('先覆盖买家端。')
  await page.screenshot({
    path: info.outputPath('requirement-chat-submit.png'),
    animations: 'disabled'
  })
  await composer.press('Enter')
  await expect(composer).toHaveValue('先覆盖买家端。\n')
  await composer.dispatchEvent('keydown', { key: 'Enter', ctrlKey: true, isComposing: true })
  await expect(composer).toHaveValue('先覆盖买家端。\n')
  await composer.press('Control+Enter')
  await expect(page.getByText('1 章读取失败，可查看章节后单独重试。')).toBeVisible()
  await page.getByRole('button', { name: '查看章节', exact: true }).click()
  const chapters = page.getByRole('dialog', { name: '分析章节' })
  await expect(chapters.getByRole('button', { name: '重试本章' })).toHaveCount(1)
  await chapters.getByRole('button', { name: '重试本章' }).click()
  await expect(chapters.getByRole('button', { name: '重试本章' })).toHaveCount(0)
  await chapters.getByRole('button', { name: '关闭', exact: true }).click()

  const points = page.getByRole('region', { name: '测试点', exact: true })
  const refund = points.getByRole('listitem').filter({ hasText: '末章退款时点' })
  await expect(refund).toBeVisible()
  const navigationBounds = await page.locator('.global-navigation.navigation-right').boundingBox()
  const clarifyBounds = await refund.getByRole('button', { name: '去确认' }).boundingBox()
  expect(clarifyBounds.x + clarifyBounds.width).toBeLessThan(navigationBounds.x)
  const sourceButton = refund.getByRole('button', { name: '末章退款', exact: true })
  await sourceButton.click()
  const original = page.getByRole('dialog', { name: '需求原文', exact: true })
  await expect(original.getByText('退款时点需进一步确认。', { exact: false })).toBeVisible()
  await expect(original.getByText('订单业务.md · 第 1807 行')).toBeVisible()
  await original.getByRole('button', { name: '返回会话' }).click()
  await expect(sourceButton).toBeFocused()
  await page.screenshot({
    path: info.outputPath('requirement-chat-clarification.png'),
    animations: 'disabled'
  })

  for (const title of ['检查订单标题', '检查订单编号', '检查已付款状态']) {
    await points.getByRole('listitem').filter({ hasText: title }).getByRole('checkbox').check()
  }
  await composer.fill('继续核对订单的验收条件')
  await points.getByRole('button', { name: '收起测试点' }).click()
  await expect(composer).toHaveValue('继续核对订单的验收条件')
  const reopen = page.getByRole('button', { name: '测试点 4', exact: true })
  await expect(reopen).toBeFocused()
  await reopen.click()
  await expect(points.getByRole('checkbox', { checked: true })).toHaveCount(3)
  await composer.clear()
  await points.getByRole('button', { name: '批量确认 3 条', exact: true }).click()
  await expect(points.getByRole('button', { name: '已确认 3', exact: true })).toBeVisible()
  for (const title of ['检查订单标题', '检查订单编号', '检查已付款状态']) {
    await points.getByRole('listitem').filter({ hasText: title }).getByRole('checkbox').check()
  }
  await points.getByRole('button', { name: '生成 3 条用例草稿', exact: true }).click()
  await expect(page.getByText(/用例生成结果 · 3 条(已生成草稿|待补齐)/)).toBeVisible()
  await expect(refund.getByText('待确认', { exact: true })).toBeVisible()
  await page.screenshot({
    path: info.outputPath('requirement-chat-results.png'),
    animations: 'disabled'
  })

  await points.getByRole('button', { name: '查看待确认规则' }).click()
  await expect(points.getByRole('listitem')).toHaveCount(1)
  await points.getByRole('button', { name: '全部 4', exact: true }).click()
  await refund.getByRole('button', { name: '去确认' }).click()
  await expect(page.getByLabel('需求对话输入')).toBeFocused()
  await composer.fill('订单取消后 24 小时内完成退款。')
  await composer.press('Meta+Enter')
  await page
    .locator('article.requirement-question')
    .filter({ hasText: '末章退款时点' })
    .getByRole('button', { name: '确认规则' })
    .click()
  await expect(points.getByRole('button', { name: '已确认 4', exact: true })).toBeVisible()
  await page.reload()
  await expect(points.getByRole('button', { name: '已确认 4', exact: true })).toBeVisible()
  await expect(page.getByText(/用例生成结果 · 3 条/)).toBeVisible()
  await expect(model).toHaveAttribute('aria-description', /^Claude Code，测试模型 Pro，思考等级/)

  await page.setViewportSize({ width: 390, height: 844 })
  const panelButton = page.getByRole('button', { name: '测试点 4', exact: true })
  await panelButton.click()
  const narrowPanel = page.getByRole('dialog', { name: '测试点' })
  await expect(narrowPanel).toBeVisible()
  await expect.poll(() => page.locator('body').evaluate((body) => body.scrollWidth)).toBe(390)
  await page.screenshot({
    path: info.outputPath('requirement-chat-narrow.png'),
    animations: 'disabled'
  })
  await narrowPanel.getByRole('button', { name: '收起测试点' }).click()
  await expect(panelButton).toBeFocused()

  await page.evaluate(() => {
    localStorage.setItem('yqm-bot.web.theme', 'blue')
    localStorage.setItem('yqm-bot.web.color-mode', 'light')
  })
  await page.setViewportSize({ width: 1440, height: 960 })
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await expect(points.getByRole('button', { name: '已确认 4', exact: true })).toBeVisible()
  await page.screenshot({
    path: info.outputPath('requirement-chat-light.png'),
    animations: 'disabled'
  })

  await page.getByLabel('需求附件').setInputFiles({
    name: '订单确认区原型.png',
    mimeType: 'image/png',
    buffer: Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jGs0AAAAASUVORK5CYII=',
      'base64'
    )
  })
  await page.getByRole('button', { name: '发送', exact: true }).click()
  const prototype = points.getByRole('listitem').filter({ hasText: '订单确认区原型规则' })
  await expect(prototype.getByText('待确认', { exact: true })).toBeVisible()
  await prototype.getByRole('button', { name: '订单确认区原型.png' }).click()
  await expect(original.getByRole('img', { name: '订单确认区原型.png' })).toBeVisible()
  await original.getByRole('button', { name: '返回会话' }).click()

  await refund.getByRole('checkbox').check()
  await points.getByRole('button', { name: '生成 1 条用例草稿' }).click()
  await expect(page.getByText(/用例生成结果 · 3 条已生成草稿，1 条生成失败/)).toBeVisible()
  await expect(refund.getByText('本次未生成可用的用例，请检查 AI 连接并重试。')).toBeVisible()
  await refund.getByRole('button', { name: '重试此项' }).click()
  await expect(page.getByText(/用例生成结果 · 3 条已生成草稿，1 条待补齐/)).toBeVisible()
  await expect(refund.getByText('第 1 步缺少定位目标')).toBeVisible()
  await expect(refund.getByRole('button', { name: '继续补齐' })).toBeVisible()
  const prompts = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter(({ method }) => method === 'session/prompt')
  expect(prompts.length).toBeGreaterThan(8)
  for (const prompt of prompts) {
    expect(prompt).toMatchObject({
      provider: 'claude',
      model: 'fixture-pro',
      effort: '🧠:extended+'
    })
  }

  await page.setViewportSize({ width: 390, height: 844 })
  await model.click()
  await expect(modelMenu).toBeVisible()
  const menuBounds = await modelMenu.boundingBox()
  expect(menuBounds.x).toBeGreaterThanOrEqual(0)
  expect(menuBounds.x + menuBounds.width).toBeLessThanOrEqual(390)
  await modelMenu.screenshot({ path: info.outputPath('requirement-model-blue-light.png') })
  await modelMenu.getByRole('button', { name: '恢复工作台默认' }).click()
  await expect(model).toHaveAttribute('aria-description', /^Codex，.*思考等级高$/)
  await model.click()
  await modelMenu.getByRole('button', { name: 'Claude Code', exact: true }).click()
  await modelMenu.getByRole('button', { name: '测试模型 Pro', exact: true }).click()
  await page.keyboard.press('Escape')
  await expect(model).toHaveAttribute('aria-description', /^Claude Code，测试模型 Pro，思考等级/)
  await page.getByRole('button', { name: '新建会话' }).click()
  await expect(page.getByRole('button', { name: '测试点 0', exact: true })).toBeVisible()
  await expect(model).toHaveAttribute('aria-description', /^Codex，.*思考等级高$/)
})

test('需求转测试从 Agent 确认变更并保存原用例新版本', async ({
  page,
  request,
  workbench
}, info) => {
  test.setTimeout(65000)
  const project = await createProject(request, workbench, [{ name: '联动 QA', url: workbench.url }])
  const before = '订单详情应显示订单标题。'
  const after = '订单详情应显示订单标题及买家昵称。'
  const source = '这期详情页同时展示买家昵称，按这个验收。'
  const task = await save(request, workbench, '/api/v1/testing/tasks', {
    projectId: project.id,
    environmentId: project.environments[0].id,
    name: '订单详情联合验收'
  })
  const original = await save(request, workbench, '/api/v1/testing/assets', {
    publish: true,
    asset: {
      projectId: project.id,
      kind: 'case',
      draft: {
        name: '订单详情标题验收',
        goal: before,
        steps: [{ name: '打开订单详情', phase: 'verify', action: 'open', value: '/' }]
      }
    }
  })
  await save(
    request,
    workbench,
    '/api/v1/agent/sessions',
    {
      id: crypto.randomUUID(),
      provider: 'codex',
      workspaceId: ''
    },
    'POST'
  )

  await page.goto(workbench.url + '/?workspace=testing&section=requirements&project=' + project.id)
  await page.getByLabel('需求对话输入').fill(before)
  await page.getByRole('button', { name: '发送', exact: true }).click()
  const points = page.getByRole('region', { name: '测试点', exact: true })
  const rule = points.getByRole('listitem').filter({ hasText: '检查订单标题' })
  await rule.getByRole('checkbox').check()
  await points.getByRole('button', { name: '批量确认 1 条' }).click()
  await expect(points.getByRole('button', { name: '已确认 1', exact: true })).toBeVisible()
  await rule.getByRole('checkbox').check()
  const generate = points.getByRole('button', { name: '生成 1 条用例草稿' })
  await expect(generate).toBeEnabled()
  await generate.click()
  await expect(rule.getByRole('button', { name: '打开用例' })).toBeVisible()
  await page.getByRole('button', { name: '关联开发任务', exact: true }).click()
  const chooseTask = page.getByRole('dialog', { name: '关联开发任务' })
  await chooseTask.getByLabel('同项目开发任务').selectOption(task.id)
  await chooseTask.getByRole('button', { name: '关联此任务' }).click()
  await expect(page.getByRole('button', { name: task.name })).toBeVisible()
  const requirementURL = page.url()

  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('button', { name: '需求与测试' }).click()
  const sidebar = page.getByRole('complementary', { name: '需求与测试侧栏' })
  await sidebar.getByLabel('开发任务').selectOption({ label: task.name })
  await sidebar.getByRole('button', { name: '确认关联' }).click()
  await sidebar.locator('summary').filter({ hasText: before }).click()
  await sidebar.getByRole('button', { name: '引用规则' }).click()
  await sidebar.getByLabel('来源原话').fill(source)
  await sidebar.getByLabel('确认的验收预期').fill(after)
  await sidebar.getByRole('button', { name: '确认变更' }).click()
  await expect(sidebar.getByText(after, { exact: true }).first()).toBeVisible()

  await page.goto(requirementURL)
  await rule.getByRole('button', { name: '查看差异' }).click()
  const comparison = page.getByRole('dialog', { name: '查看用例差异' })
  await expect(comparison.getByText('Agent 确认原话')).toBeVisible()
  await expect(comparison.getByText(source)).toBeVisible()
  await expect(comparison.getByRole('region', { name: '当前用例' }).getByText(before)).toBeVisible()
  await expect(comparison.getByRole('region', { name: '修改草稿' }).getByText(after)).toBeVisible()
  await page.screenshot({
    path: info.outputPath('requirement-chat-revision.png'),
    animations: 'disabled'
  })
  await comparison.getByRole('button', { name: '保存为新版本' }).click()
  await expect(comparison).toBeHidden()
  await expect(rule.getByRole('button', { name: '打开用例' })).toBeVisible()
  const assetURL = workbench.url + `/api/v1/testing/projects/${project.id}/assets/${original.id}`
  const saved = await (await request.get(assetURL)).json()
  expect(saved.versions.map(({ definition }) => definition.goal)).toEqual([before, after])
})
