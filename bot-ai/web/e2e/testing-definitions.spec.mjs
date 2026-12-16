import { createServer } from 'node:http'
import { expect, test } from './workbench.mjs'

/** 无标识站点与两条共享同一流程的规则。 */
const bundle = `schemaVersion: 2
files:
  elements/order.yaml: |
    schemaVersion: 2
    kind: elements
    id: order
    path: /orders/{{chosen}}
    elements:
      cancel:
        description: 取消本轮订单
        locators: [{type: role, role: button, name: 取消订单}]
      stock:
        description: 可用库存
        locators: [{type: role, role: status, name: 可用库存}]
  cases/create.yaml: |
    schemaVersion: 1
    name: 创建订单
    steps:
      - {name: 进入订单页, phase: prepare, action: open, value: /}
      - {name: 保存订单号, phase: prepare, action: read, locator: role, role: status, target: 订单号, output: orderId}
  cases/check.yaml: |
    schemaVersion: 2
    id: check
    kind: case
    name: 取消订单
    steps:
      - {id: enter, name: 打开本轮订单, phase: verify, action: open, value: '/orders/{{chosen}}'}
      - {id: cancel, name: 取消本轮订单, phase: verify, action: click, target: '@order.cancel'}
      - {id: stock, name: 核对库存, phase: verify, action: text_equals, target: '@order.stock', value: '12'}
  flows/order-flow.yaml: |
    schemaVersion: 2
    kind: flow
    id: order-flow
    name: 订单取消与库存
    members:
      - {id: create, memberId: create}
      - {id: check, memberId: verify, bindings: {chosen: '{{orderId}}'}}
  suites/smoke.yaml: |
    schemaVersion: 2
    kind: suite
    id: smoke
    name: 订单回归
    members: [{id: order-flow}]
  plans/nightly.yaml: |
    schemaVersion: 2
    kind: plan
    id: nightly
    name: 订单定时
    suiteId: smoke
    trigger: schedule
    viewport: desktop
    interval: 60
  plans/ci.yaml: |
    schemaVersion: 2
    kind: plan
    id: ci
    name: 订单构建验收
    taskId: order
    suiteId: smoke
    trigger: ci
    viewport: desktop
  requirements/order.yaml: |
    schemaVersion: 2
    id: order
    kind: requirement
    name: 订单需求
    rules:
      - {id: first, expected: 恢复库存, verification: {flowId: order-flow, memberId: verify, assertionId: stock}}
      - {id: second, expected: 库存为十二, verification: {flowId: order-flow, memberId: verify, assertionId: stock}}
`

test('V2 定义交换、扫描、核对编排、分批验收与同订单断言', async ({ page, workbench, request }) => {
  test.setTimeout(160000)
  page.setDefaultTimeout(12000)
  let clicks = 0
  let restore = true
  let duplicate = false
  let createOrder = true
  const server = createServer((req, res) => {
    res.setHeader('Content-Type', 'text/html; charset=utf-8')
    if (req.url === '/frame') {
      res.end(
        '<button data-testid="check">查询状态</button><input aria-label="验证码" value="sensitive-value">'
      )
      return
    }
    if (req.url === '/version') {
      res.setHeader('Content-Type', 'application/json')
      res.end(JSON.stringify({ version: 'qa' }))
      return
    }
    if (req.url === '/clicked') {
      clicks++
      res.end('ok')
      return
    }
    res.end(
      req.url === '/'
        ? '<button>创建订单</button><iframe src="/frame"></iframe>' +
            (createOrder ? '<p role="status" aria-label="订单号">A42</p>' : '')
        : req.url === '/orders/A42'
          ? (duplicate ? '<button>取消订单</button>' : '') +
            "<button onclick=\"fetch('/clicked').then(()=>document.querySelector('p').textContent=" +
            (restore ? 12 : 11) +
            ')">取消订单</button><p role="status" aria-label="可用库存">11</p>'
          : '订单错误'
    )
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  try {
    const api = workbench.url + '/api/v1/testing/'
    const project = await (
      await request.put(api + 'projects', {
        data: {
          name: '订单 QA',
          environments: [
            {
              name: 'QA',
              url: 'http://127.0.0.1:' + server.address().port,
              version: 'qa',
              versionPath: '/version'
            }
          ]
        }
      })
    ).json()
    const environmentId = project.environments[0].id
    const base = workbench.url + '/?workspace=testing&project=' + project.id + '&section='
    const broken = await request.post(api + 'definitions', {
      data: {
        projectId: project.id,
        environmentId,
        text: bundle.replace('@order.stock', '@order.unknown')
      }
    })
    expect(broken.ok()).toBe(false)
    expect((await workbench.get('/api/v1/testing/snapshot')).assets).toHaveLength(0)
    await page.goto(base + 'library')
    const root = page.locator('html')
    await expect(root).toHaveAttribute('data-theme', 'violet')
    await expect(root).toHaveAttribute('data-mode', 'dark')
    const exchange = page.getByText('导入与导出测试定义', { exact: true })
    await exchange.focus()
    await page.keyboard.press('Enter')
    await page.getByLabel('测试定义包 YAML').fill(bundle)
    await page.getByLabel('导入目标环境').selectOption(environmentId)
    const nav = page.locator('[data-global-navigation]')
    await nav.getByRole('button', { name: '设置', exact: true }).click()
    const settings = page.getByRole('main', { name: '设置', exact: true })
    await settings.getByRole('button', { name: '外观', exact: true }).click()
    await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
    await settings.getByRole('button', { name: '浅色', exact: true }).click()
    await nav.getByRole('button', { name: 'AI 测试', exact: true }).click()
    await expect(root).toHaveAttribute('data-theme', 'blue')
    await expect(root).toHaveAttribute('data-mode', 'light')
    await page.setViewportSize({ width: 810, height: 800 })
    await expect(page.getByLabel('测试定义包 YAML')).toHaveValue(bundle)
    await expect(page.getByLabel('导入目标环境')).toHaveValue(environmentId)
    await page.getByRole('button', { name: '预检导入' }).click()
    await expect(page.getByRole('status').filter({ hasText: '预检通过' })).toBeVisible()
    await page.getByRole('button', { name: '确认导入' }).click()
    await expect(page.getByText(/已导入，计划默认关闭/)).toBeVisible()
    await page.setViewportSize({ width: 1440, height: 900 })
    const snapshot = await workbench.get('/api/v1/testing/snapshot')
    expect(snapshot.rules[0].enabled).toBe(false)
    const task = snapshot.tasks[0]
    const ci = snapshot.rules.find((r) => r.trigger === 'ci')
    expect(ci.taskId).toBe(task.id)
    const trigger = api + 'rules/' + ci.id + '/trigger'
    expect((await request.post(trigger, { data: { source: 'ci', version: 'qa' } })).ok()).toBe(
      false
    )
    await page.goto(base + 'task&detail=' + task.id)
    for (let i = 0; i < 2; i++) {
      await page.getByRole('button', { name: '核对验收断言' }).nth(i).click()
      const dialog = page.getByRole('dialog', { name: '核对验收断言' })
      await dialog.getByRole('checkbox').click()
      await dialog.getByRole('button', { name: '保存断言' }).click()
      await expect(dialog).toBeHidden()
    }
    const path = '/api/v1/testing/tasks/' + task.id + '/acceptance'
    /** 按本轮确认范围运行，等服务持久化终态后再检查聚合。
     * @param rule 当前选择的规则。
     * @returns 运行详情，接口失败时测试失败。
     */
    async function executeRule(rule) {
      const preview = await workbench.get(path)
      expect(preview.items.every((i) => i.included)).toBe(true)
      const response = await request.post(api + 'runs', {
        data: {
          taskId: task.id,
          start: {
            environmentId,
            projectId: project.id,
            viewport: 'desktop',
            acceptanceToken: preview.token,
            ruleIds: [rule.id]
          }
        }
      })
      expect(response.ok(), await response.text()).toBe(true)
      const run = await response.json()
      expect(run.batches).toHaveLength(2)
      expect(run.batches[1].reset).toBe(false)
      expect(run.acceptance.find((i) => i.included).evidence).toEqual([{ batch: 1, index: 2 }])
      const url = '/api/v1/testing/runs/' + run.id
      await expect
        .poll(async () => (await workbench.get(url)).finished, { timeout: 25000 })
        .toBeTruthy()
      return workbench.get(url)
    }
    for (const rule of task.requirements) expect((await executeRule(rule)).status).toBe('passed')
    expect(clicks).toBe(2)
    expect((await workbench.get(path)).summary.passed).toBe(2)
    await expect(page.getByRole('button', { name: '加入回归套件' })).toHaveCount(2, {
      timeout: 10000
    })
    await page.getByRole('button', { name: '加入回归套件' }).first().click()
    await page.getByRole('button', { name: '保存套件', exact: true }).click()
    await expect
      .poll(
        async () =>
          (await workbench.get('/api/v1/testing/snapshot')).assets.filter((a) => a.kind === 'suite')
            .length
      )
      .toBe(2)
    restore = false
    expect((await executeRule(task.requirements[0])).status).toBe('failed')
    const failed = await workbench.get(path)
    expect(failed.summary.passed).toBe(1)
    expect(failed.items.map((i) => i.outcome)).toEqual(['failed', 'passed'])
    expect(clicks).toBe(3)
    duplicate = true
    await executeRule(task.requirements[0])
    expect(clicks).toBe(3)
    expect((await workbench.get(path)).items[0].outcome).toBe('blocked')
    duplicate = false
    createOrder = false
    await executeRule(task.requirements[0])
    expect(clicks).toBe(3)
    expect((await workbench.get(path)).items[0].outcome).toBe('blocked')
    createOrder = true
    restore = true
    const enabled = await request.put(api + 'rules', { data: { ...ci, enabled: true } })
    expect(enabled.ok(), await enabled.text()).toBe(true)
    expect(
      (await request.post(trigger, { data: { source: 'ci', version: 'qa-mismatch' } })).ok()
    ).toBe(false)
    const scheduled = await request.post(trigger, { data: { source: 'ci', version: 'qa' } })
    expect(scheduled.ok(), await scheduled.text()).toBe(true)
    const result = await scheduled.json()
    expect(result.acceptance.filter((a) => a.included)).toHaveLength(2)
    await expect
      .poll(async () => (await workbench.get('/api/v1/testing/runs/' + result.id)).status, {
        timeout: 18000
      })
      .toBe('passed')
    expect(clicks).toBe(4)
    expect((await workbench.get(path)).summary.passed).toBe(2)
    await page.goto(base + 'requirements')
    await page.getByLabel('需求对话输入').fill('订单详情应显示订单标题。')
    await page.getByRole('button', { name: '发送', exact: true }).click()
    const points = page.getByRole('region', { name: '测试点', exact: true })
    await points
      .getByRole('listitem')
      .filter({ hasText: '检查订单标题' })
      .getByRole('checkbox')
      .check()
    await points.getByRole('button', { name: '批量确认 1 条' }).click()
    await expect(points.getByRole('button', { name: '已确认 1', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '关联开发任务', exact: true }).click()
    const create = page.getByRole('dialog', { name: '关联开发任务' })
    await create.getByLabel('新任务名称').fill('标题验收')
    await create.getByLabel('验收环境').selectOption(environmentId)
    await create.getByRole('button', { name: '创建并关联任务' }).click()
    await expect(page.getByRole('button', { name: '标题验收' })).toBeVisible()
    expect(
      (await workbench.get('/api/v1/testing/snapshot')).tasks.find((t) => t.name === '标题验收')
        .requirements
    ).toHaveLength(1)
    await page.goto(base + 'library')
    await page.getByRole('button', { name: '录制用例', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: '浏览器录制', exact: true })
    await dialog.getByRole('button', { name: '打开受控浏览器' }).click()
    await dialog.getByText('页面元素库 · YAML V2').click()
    await dialog.getByRole('button', { name: '读取元素库' }).click()
    await dialog.getByRole('button', { name: '扫描当前页' }).click()
    await dialog.getByRole('button', { name: /合并候选/ }).click()
    await expect(dialog.getByLabel('元素 YAML')).toHaveValue(/创建订单/)
    const yaml = await dialog.getByLabel('元素 YAML').inputValue()
    expect(yaml).toContain('/frame')
    expect(yaml).toContain('查询状态')
    expect(yaml).not.toMatch(/验证码|sensitive-value/)
    await dialog.getByRole('button', { name: '确认元素生效' }).click()
    await expect(dialog.getByText(/已保存并生效/)).toBeVisible()
  } finally {
    server.closeAllConnections()
    await new Promise((resolve) => server.close(resolve))
  }
})
