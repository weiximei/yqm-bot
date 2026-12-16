import { createServer } from 'node:http'
import {
  chmod,
  copyFile,
  mkdir,
  readFile,
  readdir,
  rename,
  symlink,
  writeFile
} from 'node:fs/promises'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { expect, test } from './workbench.mjs'

/** 启动独立的被测订单站点。只有本测试的随机回环端口可访问。
 * @returns {Promise<{url:string, close:Function}>} 被测站点及清理入口。
 */
async function orderFixture() {
  const html = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>订单夹具</title>
    <main><h1>订单测试</h1><button data-testid="order.cancel">取消订单</button>
    <p data-testid="order.status">待付款</p><div data-testid="order.scene">确认区</div>
    <label for="order-dictionary">订单字典状态</label>
    <select id="order-dictionary"><option value="">请选择</option></select>
    <p data-testid="order.dictionary-result">未选择</p>
    <input data-testid="test.user" placeholder="测试账号"><input data-testid="test.password" type="password" placeholder="测试密码">
    <button data-testid="test.submit">验证测试账号</button><p data-testid="test.result">未登录</p></main>
    <script>const status = document.querySelector('[data-testid="order.status"]');
    if (sessionStorage.getItem('canceled')) status.textContent = '已取消';
    document.querySelector('button').addEventListener('click', () => {
      status.textContent = '已取消'; sessionStorage.setItem('canceled', '1');
    });
    const dictionary = document.getElementById('order-dictionary');
    setTimeout(() => {
      dictionary.add(new Option('done', 'label-match'));
      dictionary.add(new Option('已完成', 'done'));
    }, 300);
    dictionary.addEventListener('change', () => {
      document.querySelector('[data-testid="order.dictionary-result"]').textContent = dictionary.value || '空选项';
    });
    document.querySelector('[data-testid="test.submit"]').addEventListener('click', () => {
      const account = document.querySelector('[data-testid="test.user"]').value;
      const password = document.querySelector('[data-testid="test.password"]').value;
      if (account === 'phase1-fixture-reader' && password === 'phase1-fixture-password') {
        document.querySelector('[data-testid="test.result"]').textContent = '测试登录成功';
      }
    });</script></html>`
  let changed = false
  let deployment = 'qa-1'
  let orderState = '待付款'
  const server = createServer((request, response) => {
    if (request.url === '/_version') {
      response.writeHead(200, { 'Content-Type': 'application/json' })
      response.end(JSON.stringify({ version: deployment }))
      return
    }
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    const page = html.replace('>待付款</p>', '>' + orderState + '</p>')
    response.end(
      changed
        ? page.replace(
            '<title>',
            '<style>[data-testid="order.scene"]{background:tomato}</style><title>'
          )
        : page
    )
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  return {
    url: 'http://127.0.0.1:' + server.address().port,
    change: () => {
      changed = true
    },
    deploy: (version) => {
      deployment = version
    },
    orderState: (status) => {
      orderState = status
    },
    close: () => new Promise((resolve) => server.close(resolve))
  }
}

/** 从应用同源 API 准备需要较多表单步骤的测试夹具。
 * @param {object} workbench 隔离后端。
 * @param {string} path 写入路径。
 * @param {object} data 真实接口的业务字段。
 * @param {string} [method] HTTP 方法，默认 PUT。
 * @returns {Promise<object>} 确认持久化的实体。
 */
async function put(workbench, path, data, method = 'PUT') {
  const response = await fetch(workbench.url + path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data)
  })
  const body = await response.text()
  expect(response.ok, body).toBe(true)
  return JSON.parse(body)
}

/** 组装一个真实运行步骤，省略参数保留零值。
 * @param {string} name 可读步骤名。
 * @param {string} action 执行策略。
 * @param {string} [target] 页面稳定标识。
 * @param {string} [value] 路径或预期。
 * @returns {object} Go 运行契约中的一项。
 */
function step(name, action, target = '', value = '') {
  return {
    name,
    phase: 'verify',
    action,
    target,
    scope: '',
    value,
    output: ''
  }
}

test('用 YAML 按值和显示文字选择动态字典的原生下拉框', async ({ page, workbench }) => {
  test.setTimeout(45000)
  const fixture = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      name: '原生下拉框项目',
      environments: [{ name: 'QA', url: fixture.url }]
    })
    await page.goto(workbench.url + '/?workspace=testing')
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByRole('button', { name: '管理项目', exact: true }).click()
    await main.getByRole('button', { name: '打开 原生下拉框项目', exact: true }).click()
    await page.getByRole('button', { name: '用例库', exact: true }).click()
    await main.getByRole('button', { name: '手动新建用例' }).click()
    await main.getByRole('button', { name: '编辑 YAML' }).click()
    const editor = page.getByRole('dialog', { name: '编辑用例 YAML' })
    await editor.getByRole('textbox', { name: '用例 YAML', exact: true }).fill(`schemaVersion: 1
name: 核对字典选项
steps:
  - {name: 打开订单页, phase: verify, action: open, value: /}
  - {name: 按值选择, phase: verify, action: select_option, locator: label, target: 订单字典状态, value: done}
  - {name: 校验按值结果, phase: verify, action: text_equals, target: order.dictionary-result, value: done}
  - name: 按文字选择
    phase: verify
    action: select_option
    locator: label
    target: 订单字典状态
    optionBy: label
    value: '{{statusLabel}}'
  - {name: 校验按文字结果, phase: verify, action: text_equals, target: order.dictionary-result, value: label-match}
  - {name: 选择空值, phase: verify, action: select_option, locator: label, target: 订单字典状态, value: ''}
  - {name: 校验空值结果, phase: verify, action: text_equals, target: order.dictionary-result, value: 空选项}
`)
    await editor.getByRole('button', { name: '校验并应用' }).click()
    await main
      .getByText(/4 · 按文字选择/)
      .locator('../..')
      .getByRole('button', { name: '编辑步骤' })
      .click()
    const stepEditor = page.getByRole('dialog', { name: '用例步骤与断言' })
    const match = stepEditor.getByLabel('选项匹配方式')
    await expect(match).toHaveValue('label')
    await match.selectOption('value')
    await expect(stepEditor.getByRole('textbox', { name: '选项值（value）' })).toHaveValue(
      '{{statusLabel}}'
    )
    await match.selectOption('label')
    await stepEditor.getByRole('button', { name: '保存步骤' }).click()
    await main.getByRole('button', { name: '保存用例', exact: true }).click()
    await main.getByRole('button', { name: '运行当前', exact: true }).click()
    const setup = page.getByRole('dialog', { name: '运行设置' })
    await setup.getByLabel('本轮输入').fill('statusLabel=done')
    await setup.getByRole('button', { name: '开始运行' }).click()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeEnabled({ timeout: 18000 })
    const report = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(report.runnerKind).toBe('playwright')
    expect(report.status).toBe('passed')
    expect(report.results).toHaveLength(7)
    expect(report.batches[0].steps[3]).toMatchObject({ action: 'select_option', optionBy: 'label' })
    const caseFile = join(
      workbench.directory,
      'test',
      project.directory,
      'cases',
      report.start.assetId + '.yaml'
    )
    expect(await readFile(caseFile, 'utf8')).toContain('optionBy: label')

    const missing = await put(
      workbench,
      '/api/v1/testing/runs',
      {
        start: { ...report.start, requestId: '', parameters: { statusLabel: '不存在的字典项' } }
      },
      'POST'
    )
    await expect
      .poll(async () => (await workbench.get('/api/v1/testing/runs/' + missing.id)).status, {
        timeout: 18000
      })
      .toBe('failed')
    const failed = await workbench.get('/api/v1/testing/runs/' + missing.id)
    expect(failed.results[3]).toMatchObject({
      status: 'failed',
      actual: expect.stringContaining('无法选中下拉选项')
    })
    expect(failed.results[4].status).toBe('blocked')
  } finally {
    await fixture.close()
  }
})

test('用例 YAML 在表单编辑、试跑和外部修改后保留注释', async ({ page, workbench }, info) => {
  const fixture = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      name: 'YAML 用例项目',
      environments: [{ name: 'QA', url: fixture.url }]
    })
    await page.goto(workbench.url + '/?workspace=testing')
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByRole('button', { name: '管理项目', exact: true }).click()
    await main.getByRole('button', { name: '打开 YAML 用例项目' }).click()
    await page.getByRole('button', { name: '用例库', exact: true }).click()
    await main.getByRole('button', { name: '手动新建用例' }).click()

    const dialog = page.getByRole('dialog', { name: '编辑用例 YAML' })
    await main.getByRole('button', { name: '编辑 YAML' }).click()
    const input = dialog.getByRole('textbox', { name: '用例 YAML', exact: true })
    const syntax = dialog.locator('[data-slot="yaml-syntax"]')
    const yamlKey = syntax.getByText('schemaVersion', { exact: true })
    await expect(input).toHaveValue(/schemaVersion: 1/)
    const source = `# 整条用例的说明
schemaVersion: 1
name: 核对取消订单
steps:
  - name: 打开订单页
    phase: verify
    action: open
    value: /
  # 这是取消动作的业务原因
  - name: 点击取消
    phase: verify
    action: click
    target: order.cancel # 取消按钮的定位
  # 页面也要保留确认区
  - name: 确认区可见
    phase: verify
    action: visible
    target: order.scene
  - name: 核对订单状态
    phase: verify
    action: text_equals
    target: order.status
    value: 已取消
`
    await input.fill(source + '# ' + '长行滚动测试'.repeat(45) + '\n')
    const yamlComment = syntax.getByText('# 整条用例的说明', { exact: true })
    await expect(yamlComment).toBeVisible()
    await expect(yamlKey).toBeVisible()
    const darkKeyColor = await yamlKey.evaluate((element) => getComputedStyle(element).color)
    const darkCommentColor = await yamlComment.evaluate(
      (element) => getComputedStyle(element).color
    )
    expect(darkCommentColor).not.toBe(darkKeyColor)
    await input.evaluate((element) => element.scrollTo(0, 0))
    await expect(syntax.locator(':scope > div')).toHaveCSS('transform', 'matrix(1, 0, 0, 1, 0, 0)')
    const beforeScroll = await yamlKey.boundingBox()
    const offset = await input.evaluate((element) => {
      element.scrollTo(72, 95)
      return { x: element.scrollLeft, y: element.scrollTop }
    })
    expect(offset.x).toBeGreaterThan(0)
    expect(offset.y).toBeGreaterThan(0)
    await expect
      .poll(async () => {
        const box = await yamlKey.boundingBox()
        return { x: Math.round(beforeScroll.x - box.x), y: Math.round(beforeScroll.y - box.y) }
      })
      .toEqual(offset)
    await input.evaluate((element) => element.scrollTo(0, 0))
    await input.fill(source)
    await expect(yamlKey).toBeVisible()
    await dialog.screenshot({ path: info.outputPath('yaml-syntax-violet-dark.png') })
    await input.dispatchEvent('compositionstart')
    await expect(syntax).toBeHidden()
    await expect(input).toHaveValue(source)
    await input.dispatchEvent('compositionend')
    await expect(yamlKey).toBeVisible()
    await input.fill('#'.repeat(18001))
    await expect(syntax).toBeHidden()
    await input.fill(source)
    await dialog.getByRole('button', { name: '校验并应用' }).click()
    await expect(dialog).toBeHidden()
    const cancel = main.getByText(/2 · 点击取消/).locator('../..')
    await cancel.getByRole('button', { name: '编辑步骤' }).click()
    const stepEditor = page.getByRole('dialog', { name: '用例步骤与断言' })
    await stepEditor.getByRole('textbox', { name: '步骤名称' }).fill('点击取消订单')
    await stepEditor.getByRole('button', { name: '保存步骤' }).click()
    await cancel.getByRole('button', { name: '下移步骤' }).click()
    await main.getByRole('button', { name: '保存用例', exact: true }).click()
    await expect(main.getByRole('button', { name: '运行当前', exact: true })).toBeVisible()

    const { assets } = await workbench.get('/api/v1/testing/snapshot')
    const saved = assets.find((asset) => asset.draft.name === '核对取消订单')
    const yamlPath = join(
      workbench.directory,
      'test',
      project.directory,
      'cases',
      saved.id + '.yaml'
    )
    const archived = await readFile(yamlPath, 'utf8')
    expect(archived).toContain('# 整条用例的说明')
    expect(archived).toMatch(/# 这是取消动作的业务原因\n\s*- name: 点击取消订单/)
    expect(archived).toContain('target: order.cancel # 取消按钮的定位')
    expect(archived.indexOf('页面也要保留确认区')).toBeLessThan(
      archived.indexOf('取消动作的业务原因')
    )

    await main.getByRole('button', { name: '运行当前', exact: true }).click()
    await page
      .getByRole('dialog', { name: '运行设置' })
      .getByRole('button', { name: '开始运行' })
      .click()
    await expect(main.getByText('文本与预期一致')).toBeVisible({ timeout: 20000 })
    const report = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(report.batches[0].steps.map((entry) => entry.name)).toEqual([
      '打开订单页',
      '确认区可见',
      '点击取消订单',
      '核对订单状态'
    ])

    await main.getByRole('button', { name: '返回编辑', exact: true }).click()
    const navigation = page.locator('[data-global-navigation]')
    await navigation.getByRole('button', { name: '设置', exact: true }).click()
    const settings = page.getByRole('main', { name: '设置', exact: true })
    await settings.getByRole('button', { name: '外观', exact: true }).click()
    await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
    await settings.getByRole('button', { name: '浅色', exact: true }).click()
    await navigation.getByRole('button', { name: 'AI 测试', exact: true }).click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
    const external = archived + '# 外部编辑新增的说明\n'
    await writeFile(yamlPath, external)
    await main.getByRole('button', { name: '保存用例', exact: true }).click()
    await expect(
      main.getByRole('alert').filter({
        has: page.getByRole('button', { name: '刷新数据' })
      })
    ).toContainText('YAML 文件已在外部修改')
    expect(await readFile(yamlPath, 'utf8')).toBe(external)

    await main.getByRole('button', { name: '编辑 YAML' }).click()
    await expect(dialog.getByRole('status')).toContainText('源文件已在工作台外更新')
    await expect(yamlKey).toBeVisible()
    expect(await yamlKey.evaluate((element) => getComputedStyle(element).color)).not.toBe(
      darkKeyColor
    )
    await dialog.screenshot({ path: info.outputPath('yaml-syntax-blue-light.png') })
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(yamlKey).toBeVisible()
    await expect.poll(() => page.locator('body').evaluate((body) => body.scrollWidth)).toBe(390)
    await page.setViewportSize({ width: 1440, height: 960 })
    await input.fill(external + 'unknown: true\n')
    await dialog.getByRole('button', { name: '校验并应用' }).click()
    await expect(dialog.getByRole('alert')).toContainText('YAML 字段无效')
    await expect(input).toHaveValue(/unknown: true/)
    await expect(dialog.locator('[data-slot="yaml-error-line"]')).toHaveAttribute(
      'data-line',
      String(external.split('\n').length)
    )
    await dialog.screenshot({ path: info.outputPath('yaml-validation-error.png') })
    await dialog.getByRole('button', { name: '重新读取 YAML' }).click()
    await expect(input).toHaveValue(external)
    await dialog.getByRole('button', { name: '校验并应用' }).click()
    await expect(dialog).toBeHidden()
    await main.getByRole('button', { name: '保存用例', exact: true }).click()
    await expect
      .poll(async () => {
        const snapshot = await workbench.get('/api/v1/testing/snapshot')
        return snapshot.assets.find(({ id }) => id === saved.id)?.revision
      })
      .toBe(saved.revision + 1)
    expect(await readFile(yamlPath, 'utf8')).toBe(external)
  } finally {
    await fixture.close()
  }
})

test('AI 测试滚动条贴右，悬浮导航覆盖正文并保持视口位置', async ({ page, workbench }) => {
  await page.setViewportSize({ width: 1440, height: 600 })
  await page.goto(workbench.url + '/?workspace=testing')
  const main = page.getByRole('main', { name: 'AI 测试工作台' })
  const scroller = main.locator('.testing-scroll')
  const toolbar = main.locator('.testing-toolbar')
  const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
  await expect(main.getByRole('heading', { name: 'AI 测试工作台', exact: true })).toBeVisible()

  const start = await main.getByRole('button', { name: '发起测试', exact: true }).boundingBox()
  const dock = await navigation.boundingBox()
  expect(start.x + start.width).toBeGreaterThan(dock.x)
  expect(dock.x + dock.width).toBe(1432)
  expect(dock.y + dock.height / 2).toBe(300)

  const scrollWidth = await scroller.evaluate((element) => element.clientWidth)
  await page.setViewportSize({ width: 1440, height: 1440 })
  await expect
    .poll(() =>
      scroller.evaluate(({ clientWidth, clientHeight, scrollHeight }) => ({
        width: clientWidth,
        overflows: scrollHeight > clientHeight
      }))
    )
    .toEqual({ width: scrollWidth, overflows: false })

  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 600 })
    const box = await scroller.boundingBox()
    expect(box.x + box.width).toBe(width)
    expect(await scroller.evaluate((element) => element.scrollWidth)).toBe(
      await scroller.evaluate((element) => element.clientWidth)
    )
    const navPosition = await navigation.boundingBox()
    await scroller.evaluate((element) => element.scrollTo(0, 0))
    const headerY = (await toolbar.boundingBox()).y
    await page.mouse.move(box.x + box.width / 2, box.y + 32)
    await page.mouse.wheel(0, 240)
    await expect.poll(() => scroller.evaluate((element) => element.scrollTop)).toBeGreaterThan(0)
    expect((await toolbar.boundingBox()).y).toBe(headerY)
    expect(await navigation.boundingBox()).toEqual(navPosition)
  }
})

test('AI 测试工作台从项目列表进入各自环境，新建由明确按钮触发', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'AI 测试', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'AI 测试工作台' })
  const sidebar = page.getByRole('navigation', { name: 'AI 测试导航' })
  const dashboard = sidebar.getByRole('button', { name: 'AI 测试工作台', exact: true })
  const projects = sidebar.getByRole('button', { name: '项目与环境', exact: true })
  const manage = main.getByRole('button', { name: '管理项目', exact: true })
  const projectList = main.getByRole('heading', { name: '管理项目', exact: true })
  const environment = main.getByRole('heading', { name: '项目与环境', exact: true })
  const form = page.getByRole('dialog', { name: '新建测试项目' })
  await expect(main.getByRole('heading', { name: 'AI 测试工作台', exact: true })).toBeVisible()
  await expect(projects).toHaveCount(0)
  await expect(form).toBeHidden()

  await manage.click()
  await expect(projectList).toBeVisible()
  await expect(projects).toHaveCount(0)
  await expect(sidebar.getByRole('button', { name: '新建测试项目' })).toHaveCount(0)
  await expect(sidebar.getByText('暂无测试项目', { exact: true })).toBeVisible()
  await expect(form).toBeHidden()

  await dashboard.click()
  await expect(main.getByRole('heading', { name: 'AI 测试工作台', exact: true })).toBeVisible()
  await expect(form).toBeHidden()
  await main.getByRole('button', { name: '新建测试项目', exact: true }).click()
  await expect(form).toBeVisible()
  await form.getByRole('button', { name: '取消', exact: true }).click()
  await expect(form).toBeHidden()
  await expect(main.getByRole('heading', { name: 'AI 测试工作台', exact: true })).toBeVisible()

  await manage.click()
  await main.getByRole('button', { name: '新建测试项目', exact: true }).click()
  await form.getByLabel('项目名称').fill('导航验证项目')
  await form.getByLabel('环境名称').fill('QA')
  await form.getByLabel('测试地址').fill(workbench.url)
  await form.getByRole('button', { name: '保存项目与环境', exact: true }).click()
  await expect(form).toBeHidden()
  await expect(environment).toBeVisible()
  await expect(projects).toHaveAttribute('aria-current', 'page')
  const projectSelect = sidebar.getByRole('combobox', { name: '切换测试项目' })
  await expect(projectSelect).toHaveText('导航验证项目')

  await put(workbench, '/api/v1/testing/projects', {
    name: '外部验证项目',
    kind: 'external_web',
    environments: [{ name: '外部 QA', url: workbench.url, login: 'none' }]
  })
  await page.reload()
  await expect(environment).toBeVisible()
  await expect(main.getByRole('button', { name: '检查 QA', exact: true })).toBeVisible()
  await expect(main.getByRole('button', { name: '打开 外部验证项目', exact: true })).toHaveCount(0)
  await projectSelect.click()
  await page.getByRole('option', { name: '外部验证项目', exact: true }).click()
  await expect(main.getByRole('heading', { name: '外部验证项目', exact: true })).toBeVisible()
  await projects.click()
  await expect(environment).toBeVisible()
  await expect(main.getByLabel('环境名称')).toHaveValue('外部 QA')
  await main.getByRole('button', { name: '返回项目列表', exact: true }).click()
  await expect(projectList).toBeVisible()
  await expect(projects).toHaveCount(0)
  await expect(main.getByRole('button', { name: '打开 外部验证项目', exact: true })).toBeVisible()
  await expect(main.getByRole('button', { name: '打开 导航验证项目', exact: true })).toBeVisible()
})

test('AI 测试项目从空态配置并真实运行，报告证据和版本在重启后可复测', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(65000)
  const fixture = await orderFixture()
  try {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(workbench.url)
    const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
    await nav.getByRole('button', { name: 'AI 测试', exact: true }).click()
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await expect(main.getByRole('heading', { name: 'AI 测试工作台' })).toBeVisible()
    await main.getByRole('button', { name: '新建测试项目' }).click()
    const form = page.getByRole('dialog', { name: '新建测试项目' })
    await form.getByLabel('项目名称').fill('订单系统')
    await form.getByLabel('环境名称').fill('QA')
    await form.getByLabel('测试地址').fill(fixture.url)
    await form.getByLabel('部署版本').fill('2.18.5')
    await form.getByRole('button', { name: '保存项目与环境' }).click()
    await expect(main.getByRole('heading', { name: '项目与环境' })).toBeVisible()
    await expect(main.getByText('订单系统', { exact: true }).last()).toBeVisible()
    await page.screenshot({
      path: info.outputPath('testing-project-violet-dark.png'),
      animations: 'disabled'
    })
    const {
      projects: [project]
    } = await workbench.get('/api/v1/testing/snapshot')
    const saved = await put(workbench, '/api/v1/testing/assets', {
      publish: true,
      asset: {
        id: '',
        projectId: project.id,
        revision: 0,
        kind: 'case',
        versions: [],
        draft: {
          name: '取消后刷新核对',
          goal: '刷新后订单仍显示已取消',
          module: '订单管理',
          dependencies: ['公共弹窗'],
          members: [],
          steps: [
            step('打开订单', 'open', '', '/'),
            step('取消订单', 'click', 'order.cancel'),
            step('刷新', 'reload'),
            step('核对订单状态', 'text_equals', 'order.status', '已取消'),
            step('记录现场', 'screenshot', 'order.scene')
          ]
        }
      }
    })
    const sidebar = page.getByRole('navigation', { name: 'AI 测试导航' })
    await sidebar.getByRole('button', { name: '用例库' }).click()
    await expect(main.getByText('取消后刷新核对', { exact: true })).toBeVisible({ timeout: 8000 })
    await main.getByRole('button', { name: '运行', exact: true }).click()
    const runSetup = page.getByRole('dialog', { name: '运行设置' })
    await runSetup.getByLabel('视口').selectOption('mobile')
    await runSetup.getByRole('switch', { name: '记录浏览器轨迹（仅使用隔离测试数据）' }).click()
    await runSetup.getByRole('button', { name: '开始运行' }).click()
    await expect(main.getByRole('heading', { name: '执行步骤' })).toBeVisible()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeEnabled({ timeout: 18000 })
    await expect(main.getByRole('img', { name: '本轮步骤现场截图' })).toHaveJSProperty(
      'complete',
      true
    )
    await expect(main.getByText('文本与预期一致')).toBeVisible()
    const trace = main.getByRole('link', { name: '浏览器轨迹' })
    await expect(trace).toBeVisible()
    const zipped = await page.request.get(
      new URL(await trace.getAttribute('href'), workbench.url).href
    )
    expect(zipped.headers()['content-type']).toBe('application/zip')
    expect((await zipped.body()).subarray(0, 2).toString()).toBe('PK')
    await page.screenshot({
      path: info.outputPath('testing-report-violet-dark.png'),
      animations: 'disabled'
    })
    await main.getByRole('button', { name: '设为截图基准' }).click()
    await page
      .getByRole('dialog', { name: '设为截图基准' })
      .getByRole('button', { name: '确认基准' })
      .click()
    await expect(main.getByText('基准已保存，将用于同版本同视口的后续运行。')).toBeVisible()
    const sourceURL = new URL(page.url())
    const actual = await workbench.get(
      '/api/v1/testing/runs/' + sourceURL.searchParams.get('detail')
    )
    expect(actual).toMatchObject({
      status: 'passed',
      start: { assetId: saved.id, version: 0, current: true, viewport: 'mobile' },
      environment: { version: '2.18.5' }
    })
    const artifact = await page.request.get(
      workbench.url +
        '/api/v1/testing/runs/' +
        actual.id +
        '/artifacts/' +
        actual.results.at(-1).artifact
    )
    expect(artifact.headers()['content-type']).toContain('image/png')
    expect((await artifact.body()).subarray(0, 8).toString('hex')).toBe('89504e470d0a1a0a')

    const settings = page.getByRole('main', {
      name: '设置',
      exact: true
    })
    await nav.getByRole('button', { name: '设置', exact: true }).click()
    await settings.getByRole('button', { name: '外观', exact: true }).click()
    await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
    await settings.getByRole('button', { name: '浅色', exact: true }).click()
    await page
      .locator('[data-global-navigation]')
      .getByRole('button', { name: 'AI 测试', exact: true })
      .click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
    await expect(main.getByRole('heading', { name: '执行步骤' })).toBeVisible()
    await page.screenshot({
      path: info.outputPath('testing-report-blue-light.png'),
      animations: 'disabled'
    })
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(main.getByRole('heading', { name: '执行步骤' })).toBeVisible()
    await expect.poll(() => page.locator('body').evaluate((body) => body.scrollWidth)).toBe(390)
    await page.setViewportSize({ width: 1440, height: 900 })

    fixture.change()
    await workbench.restart()
    await page.goto(workbench.url + sourceURL.search)
    await expect(main.getByText('文本与预期一致')).toBeVisible()
    await main.getByRole('button', { name: '按原版本复测' }).click()
    await expect
      .poll(async () => (await workbench.get('/api/v1/testing/snapshot')).runs.length)
      .toBe(2)
    await expect(main.getByRole('button', { name: '基准与差异' })).toBeVisible({
      timeout: 18000
    })
    await main.getByRole('button', { name: '基准与差异' }).click()
    await expect(page.getByRole('img', { name: '差异像素图' })).toBeVisible()
    await expect
      .poll(async () => {
        const { runs } = await workbench.get('/api/v1/testing/snapshot')
        return runs.find(({ previous }) => previous === actual.id)
      })
      .toMatchObject({
        previous: actual.id,
        status: 'failed',
        start: { version: 0, current: true }
      })
    await page.goto(`${workbench.url}/?workspace=testing&section=library&project=${project.id}`)
    await main.getByRole('button', { name: '打开', exact: true }).click()
    await main.getByLabel('名称', { exact: true }).fill('取消订单后核对当前脚本')
    await main.getByRole('button', { name: '保存用例', exact: true }).click()
    await expect
      .poll(async () => {
        const { assets } = await workbench.get('/api/v1/testing/snapshot')
        return assets.find(({ id }) => id === saved.id)?.current?.definition.name
      })
      .toBe('取消订单后核对当前脚本')
    await main.getByRole('button', { name: '版本记录' }).click()
    await main.getByRole('button', { name: '查看快照' }).click()
    const latest = (await workbench.get('/api/v1/testing/snapshot')).assets.find(
      ({ id }) => id === saved.id
    )
    expect(latest.versions).toEqual(saved.versions)
    expect((await workbench.get('/api/v1/testing/runs/' + actual.id)).name).toBe(saved.draft.name)
  } finally {
    await fixture.close()
  }
})

test('Bot 与 Agent 关联同一个开发任务并遵守收集开关', async ({ page, workbench }, info) => {
  const project = await put(workbench, '/api/v1/testing/projects', {
    id: '',
    revision: 0,
    name: '联动项目',
    description: '',
    environments: [
      {
        id: '',
        name: 'QA',
        url: workbench.url,
        version: 'test-1',
        account: '',
        conditions: ''
      }
    ]
  })
  await workbench.createBot('验收助手', 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '验收助手', exact: true }).click()
  const conversation = page.getByRole('region', { name: '历史对话' })
  await conversation.getByRole('button', { name: '需求与测试' }).click()
  const panel = page.getByRole('complementary', { name: '需求与测试侧栏' })
  await panel.getByLabel('任务名称').fill('共享验收')
  await panel.getByRole('button', { name: '确认关联' }).click()
  await expect(panel.getByRole('heading', { name: '共享验收' })).toBeVisible()
  const message = conversation.getByRole('textbox', {
    name: '消息内容',
    exact: true
  })
  await message.fill('验收规则：刷新后保留已取消状态')
  await message.press('Enter')
  await expect(panel.getByRole('heading', { name: '需求版本 R1' })).toBeVisible({ timeout: 10000 })
  await expect(panel.getByText('新增草稿', { exact: true })).toBeVisible({
    timeout: 12000
  })
  const panelBounds = await panel.boundingBox()
  const dock = page.getByRole('navigation', { name: '全局悬浮导航' })
  const dockBounds = await dock.boundingBox()
  expect(panelBounds.x + panelBounds.width).toBe(1440)
  expect(panelBounds.x).toBeLessThan(dockBounds.x)
  await dock.getByRole('button', { name: '设置', exact: true }).click({ trial: true })
  await page.screenshot({
    path: info.outputPath('testing-bot-linked-dark.png'),
    animations: 'disabled'
  })
  await message.fill('候选规则：订单详情应显示完整物流状态')
  await message.press('Enter')
  await expect(panel.getByText('待确认 · 订单详情应显示完整物流状态')).toBeVisible({
    timeout: 15000
  })
  await expect(panel.getByRole('heading', { name: '需求版本 R1' })).toBeVisible()
  await message.fill('确认就按当前方案')
  await message.press('Enter')
  await expect(panel.getByRole('heading', { name: '需求版本 R2' })).toBeVisible({ timeout: 15000 })
  await message.fill('确认当前日志只返回 HTTP 502，继续排查')
  await message.press('Enter')
  await panel.getByRole('switch').click()
  await expect(panel.getByText('仅此窗口关闭')).toBeVisible()
  await message.fill('验收规则：这条消息不收集')
  await message.press('Enter')
  await expect
    .poll(
      async () =>
        (await workbench.get('/api/v1/testing/snapshot')).tasks.find(
          ({ projectId }) => projectId === project.id
        )?.revision
    )
    .toBe(2)
  await panel.getByRole('button', { name: '打开测试任务' }).click()
  const testingPage = page.getByRole('main', { name: 'AI 测试工作台' })
  await expect(testingPage.getByRole('heading', { name: '共享验收' })).toBeVisible()
  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  await put(
    workbench,
    '/api/v1/agent/sessions',
    { id: crypto.randomUUID(), provider: 'codex', workspaceId: '' },
    'POST'
  )
  await nav.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('button', { name: '需求与测试' }).click()
  await panel.getByLabel('开发任务').selectOption({ label: '共享验收' })
  await panel.getByRole('button', { name: '确认关联' }).click()
  await expect(panel.getByRole('heading', { name: '需求版本 R2' })).toBeVisible()
  const agentMessage = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await agentMessage.fill('确认：退款后订单应保留支付时间')
  await agentMessage.press('Enter')
  await expect(panel.getByRole('heading', { name: '需求版本 R3' })).toBeVisible({ timeout: 15000 })
  const {
    tasks: [task]
  } = await workbench.get('/api/v1/testing/snapshot')
  expect(task.requirements).toEqual(
    expect.arrayContaining([
      expect.objectContaining({
        kind: 'bot',
        source: '确认就按当前方案',
        reference: '订单详情应显示完整物流状态'
      }),
      expect.objectContaining({
        kind: 'agent',
        source: '确认：退款后订单应保留支付时间',
        expected: '退款后订单应保留支付时间'
      })
    ])
  )
  await nav.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: 'AI 测试', exact: true }).click()
  const collect = settings.getByRole('switch', { name: '开发需求自动收集' })
  await expect(collect).toBeChecked()
  await page.screenshot({
    path: info.outputPath('testing-global-settings-dark.png'),
    animations: 'disabled'
  })
  await collect.click()
  await expect(collect).not.toBeChecked()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  await agent.getByRole('button', { name: '需求与测试' }).click()
  await expect(panel.getByText('跟随全局 · 已停收')).toBeVisible()
})

test('原生 Codex 终端提交规则，随后在共享任务中看到修改与新增草稿', async ({ page, workbench }) => {
  test.skip(process.platform === 'win32', '原生终端夹具使用 POSIX 程序入口')
  test.setTimeout(60000)
  const program = join(workbench.directory, 'codex')
  await copyFile(new URL('./fixtures/agent-terminal.cjs', import.meta.url), program)
  await chmod(program, 0o700)
  workbench.codexTerminalProgram = program
  await workbench.restart()
  await put(workbench, '/api/v1/settings/workspaces', {
    id: crypto.randomUUID(),
    version: 0,
    name: '终端新规则项目',
    root: workbench.directory
  })
  const project = await put(workbench, '/api/v1/testing/projects', {
    name: '终端规则 QA',
    environments: [{ name: 'QA', url: workbench.url, version: '1' }]
  })
  const asset = await put(workbench, '/api/v1/testing/assets', {
    publish: true,
    asset: {
      kind: 'case',
      projectId: project.id,
      draft: {
        name: '旧物流用例',
        goal: '订单详情应显示旧物流状态',
        steps: [step('核对物流', 'text_equals', 'order.shipping', '旧状态')]
      }
    }
  })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('button', { name: '新建 Agent 标签' }).click()
  await page
    .getByRole('group', { name: '新标签类型' })
    .getByRole('button', { name: '终端' })
    .click()
  await page.getByRole('button', { name: /Codex.*可用/ }).click()
  const terminal = agent.getByRole('region', { name: 'Agent 原生 CLI 终端' })
  await expect(terminal.getByText(/首条消息提交后保存/)).toBeVisible()
  await expect(terminal.locator('.xterm-accessibility-tree')).toContainText('history fixture:')
  /** 通过浏览器向真实 PTY 输入测试夹具的公开用户消息。
   * @param {string} value 已确认规则或原来的开发对话。
   */
  async function terminalMessage(value) {
    const textarea = terminal.locator('.xterm-helper-textarea')
    await textarea.focus()
    await textarea.evaluate((element, text) => {
      const clipboardData = new DataTransfer()
      clipboardData.setData('text/plain', text)
      element.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true }))
    }, value)
    await page.keyboard.press('Enter')
    await expect(terminal.locator('.xterm-accessibility-tree')).toContainText(
      'fixture answered: ' + value
    )
  }
  await terminalMessage('terminal testing link')
  await expect
    .poll(() => workbench.get('/api/v1/agent/sessions'))
    .toMatchObject([{ kind: 'terminal', title: 'terminal testing link' }])
  const [archived] = await workbench.get('/api/v1/agent/sessions')
  const task = await put(workbench, '/api/v1/testing/tasks', {
    name: '终端共享验收',
    projectId: project.id,
    environmentId: project.environments[0].id
  })
  await put(workbench, '/api/v1/testing/links', {
    kind: 'terminal',
    sessionId: archived.id,
    taskId: task.id
  })
  await terminalMessage('验收规则：订单详情应显示旧物流状态')
  await expect
    .poll(
      async () =>
        (await workbench.get('/api/v1/testing/snapshot')).tasks[0].requirements[0]?.assetId,
      { timeout: 12000 }
    )
    .toBe(asset.id)
  await terminalMessage('更正：订单详情应显示最新物流状态')
  await terminalMessage('验收规则：订单取消后必须保留确认时间')
  await expect
    .poll(async () => (await workbench.get('/api/v1/testing/snapshot')).tasks[0], {
      timeout: 18000
    })
    .toMatchObject({
      revision: 3,
      requirements: expect.arrayContaining([
        expect.objectContaining({
          kind: 'terminal',
          expected: '订单详情应显示旧物流状态',
          superseded: true
        }),
        expect.objectContaining({
          kind: 'terminal',
          expected: '订单详情应显示最新物流状态',
          priorAssetId: asset.id,
          coverage: 'draft'
        }),
        expect.objectContaining({
          kind: 'terminal',
          expected: '订单取消后必须保留确认时间',
          coverage: 'draft'
        })
      ])
    })
  await agent.getByRole('button', { name: '需求与测试', exact: true }).click()
  const panel = page.getByRole('complementary', { name: '需求与测试侧栏' })
  await expect(panel.getByText('修改草稿', { exact: true })).toBeVisible()
  await expect(panel.getByText('新增草稿', { exact: true })).toBeVisible()
  await expect(terminal).toBeVisible()
})

test('CI 在隔离 yqm-bot 实例按模块选测，不执行不相关的套件成员', async ({
  page,
  workbench
}, info) => {
  const project = await put(workbench, '/api/v1/testing/projects', {
    id: '',
    revision: 0,
    name: 'yqm-bot 隔离实例',
    description: '',
    environments: [
      {
        id: '',
        name: '本机回归',
        url: workbench.url,
        version: 'fixture',
        account: '',
        conditions: ''
      }
    ]
  })
  const scan = await put(workbench, '/api/v1/testing/assets', {
    publish: true,
    asset: {
      id: '',
      projectId: project.id,
      revision: 0,
      kind: 'case',
      versions: [],
      draft: {
        name: 'AI 测试导航可见',
        goal: '测试工作台能从 URL 打开',
        module: '工作台导航',
        dependencies: ['悬浮工具栏'],
        members: [],
        steps: [
          step('打开 AI 测试', 'open', '', '/?workspace=testing'),
          step('核对可见工作台', 'visible', 'testing.workbench')
        ]
      }
    }
  })
  const other = await put(workbench, '/api/v1/testing/assets', {
    publish: true,
    asset: {
      id: '',
      projectId: project.id,
      revision: 0,
      kind: 'case',
      versions: [],
      draft: {
        name: '另一个模块',
        goal: '用于验证未选中的成员不会执行',
        module: '其他模块',
        dependencies: [],
        members: [],
        steps: [step('不可运行的目标', 'visible', 'unrelated.workflow')]
      }
    }
  })
  const suite = await put(workbench, '/api/v1/testing/assets', {
    publish: true,
    asset: {
      id: '',
      projectId: project.id,
      revision: 0,
      kind: 'suite',
      versions: [],
      draft: {
        name: '工作台回归',
        goal: '',
        module: '',
        dependencies: [],
        steps: [],
        members: [scan, other].map((item) => ({
          id: item.id,
          version: 1,
          bindings: {}
        }))
      }
    }
  })
  const rule = await put(workbench, '/api/v1/testing/rules', {
    id: '',
    name: '构建后验收',
    trigger: 'ci',
    enabled: true,
    interval: 0,
    lastRun: '0001-01-01T00:00:00Z',
    start: {
      projectId: project.id,
      environmentId: project.environments[0].id,
      assetId: suite.id,
      version: 1,
      viewport: 'desktop',
      parameters: {}
    }
  })
  const run = await put(
    workbench,
    '/api/v1/testing/rules/' + rule.id + '/trigger',
    { source: 'ci', version: 'release-b', changes: ['悬浮工具栏'] },
    'POST'
  )
  expect(run.batches.map((value) => value.name)).toEqual(['AI 测试导航可见'])
  expect(run.rationale).toEqual(['AI 测试导航可见 · 悬浮工具栏'])
  await expect
    .poll(async () => (await workbench.get('/api/v1/testing/runs/' + run.id)).status, {
      timeout: 18000
    })
    .toBe('passed')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(workbench.url + '/?workspace=testing')
  const main = page.getByRole('main', { name: 'AI 测试工作台' })
  await expect(main.getByRole('heading', { name: '运行趋势' })).toBeVisible()
  await expect(main.getByText('工作台回归', { exact: true })).toBeVisible()
  await expect(main.locator('.testing-icon').first()).not.toHaveCSS('mask-image', 'none')
  await page.screenshot({
    path: info.outputPath('testing-dashboard-violet-dark.png'),
    animations: 'disabled'
  })
  await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=automation`)
  await main.getByRole('button', { name: '预览选测', exact: true }).click()
  const selection = page.getByRole('dialog', { name: '预览选测范围' })
  await selection.getByLabel('变更模块或文件').fill('src/components/悬浮工具栏.vue')
  await selection.getByRole('button', { name: '查看推荐' }).click()
  await expect(selection.getByText('AI 测试导航可见 · V1')).toBeVisible()
  await expect(selection.getByText('另一个模块')).toHaveCount(0)
})

test('AI 用例与编排共用请求字段校验，无效请求不登记生成进度', async ({ request, workbench }) => {
  const base = '/api/v1/testing'
  const project = await put(workbench, base + '/projects', { name: '生成请求校验项目' })
  const draftRequest = {
    projectId: project.id,
    goal: '核对订单状态',
    requestId: 'draft-validation'
  }
  const cases = [
    { payload: { kind: 'case', projectId: '' }, field: 'projectId' },
    { payload: { kind: 'case', goal: '  ' }, field: 'goal' },
    { payload: { kind: 'flow', goal: '测'.repeat(2667) }, field: 'goal' },
    { payload: { kind: 'flow', requestId: '无效标识' }, field: 'requestId' },
    { payload: { kind: 'flow', resume: { id: '', revision: 1 } }, field: 'resume.id' },
    { payload: { kind: 'flow', resume: { id: 'case-id', revision: 0 } }, field: 'resume.revision' },
    { payload: { kind: 'case', resume: { id: 'case-id', revision: 1 } }, field: 'caseAnswers' },
    {
      payload: { kind: 'flow', caseAnswers: [{ step: 1, field: 'path', value: '/orders' }] },
      field: 'caseAnswers'
    },
    { payload: { kind: 'other' }, field: 'kind' }
  ]
  for (const { payload, field } of cases) {
    const response = await request.post(workbench.url + base + '/drafts', {
      data: { ...draftRequest, ...payload }
    })
    expect(response.status()).toBe(400)
    expect(await response.json()).toEqual({ field, message: expect.any(String) })
  }
  const progress = await request.get(
    workbench.url + base + '/projects/' + project.id + '/drafts/' + draftRequest.requestId
  )
  expect(progress.status()).toBe(404)
})

test('AI 起草通过已登记页面取得稳定定位并在真实 Chromium 中试跑', async ({
  page,
  workbench
}, info) => {
  const generated = Promise.withResolvers()
  const site = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      id: '',
      revision: 0,
      name: '页面定位项目',
      description: '',
      environments: [
        {
          id: '',
          name: '页面定位 QA',
          url: site.url,
          version: 'qa-1',
          account: '',
          conditions: ''
        }
      ]
    })
    await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=library`)
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByRole('button', { name: 'AI 起草用例' }).click()
    const draft = page.getByRole('dialog', { name: 'AI 起草用例' })
    const goal = '核对订单页面的初始状态'
    await draft.getByLabel('AI 目标').fill(goal)
    await draft.getByLabel('页面定位参考').selectOption({ label: '页面定位 QA' })
    await draft.getByLabel('页面路径').fill('//example.invalid')
    await draft.getByRole('button', { name: '生成用例' }).click()
    await expect(draft.getByRole('alert')).toContainText('请选择同源页面路径')
    await expect(draft.getByLabel('AI 目标')).toHaveValue(goal)
    await draft.getByLabel('页面路径').fill('/draft-page')
    await draft.screenshot({ path: info.outputPath('draft-case-violet-dark.png') })
    await page.route(
      '**/api/v1/testing/drafts',
      async (route) => {
        const response = await route.fetch()
        await generated.promise
        await route.fulfill({ response })
      },
      { times: 1 }
    )
    await draft.getByRole('button', { name: '生成用例' }).click()
    await expect(draft.getByText('正在等待生成结果')).toBeVisible()
    await page.setViewportSize({ width: 390, height: 844 })
    await draft.getByText('查看已提交的目标与参考选项').click()
    await expect(draft.getByText('页面定位 QA · /draft-page')).toBeVisible()
    await draft.screenshot({ path: info.outputPath('draft-progress-violet-narrow.png') })
    await draft.getByRole('button', { name: '收起' }).click()
    await expect(draft).toBeHidden()
    await main.getByRole('button', { name: '查看生成进度' }).click()
    await expect(draft.getByText('正在等待生成结果')).toBeVisible()
    generated.resolve()
    const result = page.getByRole('dialog', { name: '用例草稿已生成' })
    await expect(result).toBeVisible({ timeout: 20000 })
    await page.setViewportSize({ width: 1440, height: 960 })
    await result.screenshot({ path: info.outputPath('draft-result-violet-dark.png') })
    await result.getByRole('button', { name: '试跑用例' }).click()
    const saved = (await workbench.get('/api/v1/testing/snapshot')).assets.find(
      ({ projectId }) => projectId === project.id
    )
    expect(saved.draft.steps).toMatchObject([
      { action: 'open', value: '/draft-page' },
      { action: 'text_equals', target: 'order.status' }
    ])
    await page
      .getByRole('dialog', { name: '运行设置' })
      .getByRole('button', { name: '开始运行' })
      .click()
    await expect(main.getByText('文本与预期一致', { exact: true })).toBeVisible({ timeout: 20000 })
  } finally {
    generated.resolve()
    await site.close()
  }
})

test('AI 用例按真实阶段生成，逐项补齐且刷新后保留已确认步骤', async ({ page, workbench }, info) => {
  test.setTimeout(55000)
  const site = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      name: '逐项补齐订单',
      environments: [{ name: 'QA', url: site.url }]
    })
    const url = workbench.url + '/?workspace=testing&section=library&project=' + project.id
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await page.goto(url)
    await main.getByRole('button', { name: 'AI 起草用例' }).click()
    const draft = page.getByRole('dialog', { name: 'AI 起草用例' })
    await draft.getByLabel('AI 目标').fill('生成缺项夹具，打开订单详情后核对订单状态。')
    await draft.getByRole('button', { name: '生成用例' }).click()

    const live = draft.getByRole('list', { name: '服务端生成阶段' })
    await expect(live.getByRole('listitem').filter({ hasText: 'AI 生成' })).toContainText('进行中')
    await expect(live.getByText('保存草稿', { exact: true })).toHaveCount(0)
    await draft.screenshot({ path: info.outputPath('case-real-generation-progress.png') })

    const result = page.getByRole('dialog', { name: '用例草稿已生成' })
    await expect(result.getByText('待补 2 项')).toBeVisible()
    await result.getByText('查看生成阶段').click()
    await expect(
      result.getByRole('list', { name: '服务端生成阶段' }).getByRole('listitem')
    ).toHaveText([/请求已受理/, /准备参考/, /等待模型连接/, /AI 生成/, /校验草稿/, /保存草稿/])
    const original = (await workbench.get('/api/v1/testing/snapshot')).assets.find(
      ({ projectId }) => projectId === project.id
    )
    expect(original.draftGaps).toEqual([
      { step: 2, field: 'target' },
      { step: 2, field: 'expected_text' }
    ])
    await result.getByRole('button', { name: '继续生成' }).click()
    const completion = page.getByRole('dialog', { name: 'AI 补齐用例' })
    await expect(completion.getByText('步骤 1 · 打开订单详情')).toBeVisible()
    await expect(completion.getByText('已确认', { exact: true })).toBeVisible()
    await completion.getByLabel('步骤 2 定位目标').fill('order.status')
    await completion.getByRole('button', { name: '继续生成' }).click()
    await expect(result.getByText('待补 1 项')).toBeVisible()

    await page.goto(url)
    await main.getByRole('button', { name: '打开', exact: true }).click()
    await expect(main.getByRole('button', { name: '试跑用例' })).toBeDisabled()
    await main.getByRole('button', { name: 'AI 补齐用例' }).click()
    await expect(completion.getByLabel('步骤 2 定位目标')).toHaveCount(0)
    await completion.getByLabel('步骤 2 预期文本').fill('待付款')
    await completion.screenshot({ path: info.outputPath('case-confirm-missing-expected.png') })
    await completion.getByRole('button', { name: '继续生成' }).click()
    await expect(result.getByText('已通过草稿保存检查 · 尚未试跑')).toBeVisible()
    const saved = (await workbench.get('/api/v1/testing/snapshot')).assets.filter(
      ({ projectId }) => projectId === project.id
    )
    expect(saved).toHaveLength(1)
    expect(saved[0]).toMatchObject({ id: original.id, revision: original.revision + 2 })
    expect(saved[0].draft.steps[0]).toEqual(original.draft.steps[0])
    expect(saved[0].draft.steps[1]).toMatchObject({ target: 'order.status', value: '待付款' })
    expect(saved[0].draftGaps).toBeUndefined()
    await result.getByRole('button', { name: '试跑用例' }).click()
    await page
      .getByRole('dialog', { name: '运行设置' })
      .getByRole('button', { name: '开始运行' })
      .click()
    await expect(main.getByText('文本与预期一致', { exact: true })).toBeVisible({ timeout: 20000 })
  } finally {
    await site.close()
  }
})

test('AI 起草默认参考关联源码，沿用 Agent 任务关联并可跳过源码', async ({
  page,
  workbench
}, info) => {
  const site = await orderFixture()
  try {
    await page.addInitScript(() => {
      localStorage.setItem('yqm-bot.web.theme', 'blue')
      localStorage.setItem('yqm-bot.web.color-mode', 'light')
    })
    const root = join(workbench.directory, 'source-repo')
    const relative = join('src', 'OrderSummary.vue')
    const file = join(root, relative)
    const original =
      '<template>\n  <p title="fixture-secret"\n     data-testid="order.status">待付款</p>\n</template>'
    await mkdir(join(root, 'src'), { recursive: true })
    await Promise.all([
      writeFile(file, original),
      writeFile(join(root, '.hidden.html'), '<div data-testid="hidden-test-id"></div>')
    ])
    const space = await put(workbench, '/api/v1/settings/workspaces', {
      id: crypto.randomUUID(),
      version: 0,
      root,
      name: '订单源码'
    })
    const project = await put(workbench, '/api/v1/testing/projects', {
      name: '源码定位项目',
      workspaceId: space.id,
      environments: [{ name: '订单 QA', url: site.url }]
    })
    const other = await page.request.post(workbench.url + '/api/v1/testing/drafts', {
      data: {
        projectId: project.id,
        kind: 'case',
        goal: '核对源码定位',
        source: { workspaceId: crypto.randomUUID() }
      }
    })
    expect(other.status()).toBe(400)
    await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=library`)
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByRole('button', { name: 'AI 起草用例' }).click()
    const draft = page.getByRole('dialog', { name: 'AI 起草用例' })
    const source = draft.getByRole('switch', { name: '参考关联源码' })
    const goal = draft.getByLabel('AI 目标')
    await expect(source).toBeChecked()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
    await page.screenshot({
      path: info.outputPath('testing-draft-source-blue-light.png'),
      animations: 'disabled'
    })
    await goal.fill('模拟未经证实的定位')
    const submission = page.waitForRequest(
      (request) => request.method() === 'POST' && request.url().endsWith('/api/v1/testing/drafts')
    )
    await draft.getByRole('button', { name: '生成用例' }).click()
    const payload = (await submission).postDataJSON()
    expect(payload.source).toBeUndefined()
    expect(payload.skipSource).toBeUndefined()
    await expect(draft.getByRole('alert')).toContainText('未找到的 data-testid')
    expect((await workbench.get('/api/v1/testing/snapshot')).assets).toEqual([])
    await expect(source).toBeChecked()
    await goal.fill('根据关联源码核对 order.status')
    await draft.getByRole('button', { name: '生成用例' }).click()
    await page
      .getByRole('dialog', { name: '用例草稿已生成' })
      .getByRole('button', { name: '查看草稿' })
      .click()
    await expect(main.getByRole('heading', { name: '使用源码定位的订单用例' })).toBeVisible()
    const {
      assets: [saved]
    } = await workbench.get('/api/v1/testing/snapshot')
    expect(saved.draft.steps[1]).toMatchObject({ action: 'text_equals', target: 'order.status' })
    const product = join(
      workbench.directory,
      'test',
      project.directory,
      'cases',
      saved.id + '.yaml'
    )
    expect(await readFile(product, 'utf8')).toContain('target: order.status')
    expect(await readFile(file, 'utf8')).toBe(original)
    expect((await readdir(root)).sort()).toEqual(['.hidden.html', 'src'])
    const sessions = (await workbench.acpEvents())
      .trim()
      .split('\n')
      .map((event) => JSON.parse(event))
      .filter(({ method }) => method === 'session/new')
    expect(sessions.length).toBeGreaterThan(0)
    expect(
      sessions.every(
        ({ cwd, processDirectory }) => cwd !== space.root && processDirectory !== space.root
      )
    ).toBe(true)
    await main.getByRole('button', { name: '试跑用例', exact: true }).click()
    await page
      .getByRole('dialog', { name: '运行设置' })
      .getByRole('button', { name: '开始运行' })
      .click()
    await expect(main.getByText('文本与预期一致', { exact: true })).toBeVisible({ timeout: 20000 })

    const session = await put(
      workbench,
      '/api/v1/agent/sessions',
      {
        id: crypto.randomUUID(),
        workspaceId: space.id,
        provider: 'codex'
      },
      'POST'
    )
    const task = await put(workbench, '/api/v1/testing/tasks', {
      name: 'Agent 共享订单验收',
      projectId: project.id,
      environmentId: project.environments[0].id
    })
    await put(workbench, '/api/v1/testing/links', {
      kind: 'agent',
      sessionId: session.id,
      taskId: task.id
    })
    await put(
      workbench,
      `/api/v1/testing/tasks/${task.id}/requirements`,
      {
        kind: 'agent',
        sessionId: session.id,
        source: '确认订单状态',
        expected: '订单页面初始状态应显示待付款'
      },
      'POST'
    )
    await expect
      .poll(async () => {
        const { tasks, assets } = await workbench.get('/api/v1/testing/snapshot')
        const rule = tasks.find(({ id }) => id === task.id).requirements[0]
        return assets.find(({ id }) => id === rule.assetId)?.draft.steps[1]?.target
      })
      .toBe('order.status')

    await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=library`)
    await main.getByRole('button', { name: 'AI 起草用例' }).click()
    await expect(source).toBeChecked()
    await source.click()
    await expect(source).not.toBeChecked()
    await goal.fill('本次只根据文字起草订单用例')
    await draft.getByRole('button', { name: '生成用例' }).click()
    await page
      .getByRole('dialog', { name: '用例草稿已生成' })
      .getByRole('button', { name: '查看草稿' })
      .click()
    await expect(main.getByRole('heading', { name: '测试 Agent 建议稿' })).toBeVisible()

    await rename(root, root + '-moved')
    const fallback = await put(
      workbench,
      '/api/v1/testing/drafts',
      {
        projectId: project.id,
        kind: 'case',
        goal: '源码目录临时不可用时起草'
      },
      'POST'
    )
    expect(fallback.draft.name).toBe('测试 Agent 建议稿')
  } finally {
    await site.close()
  }
})

test('运行遇到缺失定位时自动复测，通过后生效并保留报告和历史版本', async ({ page, workbench }) => {
  test.setTimeout(65_000)
  const site = await orderFixture()
  try {
    const root = join(workbench.directory, 'repair-source')
    await mkdir(root)
    const markup =
      '<p data-testid="order.status">待付款</p><p data-testid="order.not-on-page">订单备注</p>'
    const file = join(root, 'OrderSummary.html')
    await writeFile(file, markup)
    const space = await put(workbench, '/api/v1/settings/workspaces', {
      id: crypto.randomUUID(),
      name: '定位修订源码',
      root,
      version: 0
    })
    const project = await put(workbench, '/api/v1/testing/projects', {
      name: '自动定位修订项目',
      workspaceId: space.id,
      environments: [{ name: 'QA', url: site.url }]
    })
    /** 保存历史测试用例，便于核对复测生效后仍保留历史。
     * @param {string} name 用例标题。
     * @param {string} target 旧的静态目标。
     * @param {object[]} [extra] 首个断言之后的测试步骤。
     * @returns {Promise<object>} 原资产及其正式版本。
     */
    function publishCase(name, target, extra = []) {
      return put(workbench, '/api/v1/testing/assets', {
        asset: {
          projectId: project.id,
          kind: 'case',
          draft: {
            name,
            steps: [
              step('打开订单首页', 'open', '', '/'),
              step('核对订单状态', 'text_equals', target, '待付款'),
              ...extra
            ]
          }
        },
        publish: true
      })
    }
    /** 从当前脚本发起真实浏览器执行。
     * @param {object} asset 原测试用例。
     * @returns {Promise<object>} 受理后的运行。
     */
    function startCurrent(asset) {
      return put(
        workbench,
        '/api/v1/testing/runs',
        {
          start: {
            assetId: asset.id,
            projectId: project.id,
            environmentId: project.environments[0].id,
            version: 0,
            current: true,
            viewport: 'desktop'
          }
        },
        'POST'
      )
    }
    const asset = await publishCase('可修正的订单状态', 'order.status.old')
    const original = await startCurrent(asset)
    await page.goto(
      `${workbench.url}/?workspace=testing&section=report&project=${project.id}&detail=${original.id}`
    )
    const panel = page.getByRole('article', { name: '自动定位修订' })
    await expect(panel.getByText('order.status.old → order.status', { exact: true })).toBeVisible({
      timeout: 25000
    })
    const report = await workbench.get('/api/v1/testing/runs/' + original.id)
    expect(report.status).toBe('failed')
    expect(report.start).toMatchObject({ version: 0, current: true })
    expect(report.batches[0].version).toBe(1)
    expect(report.results[1].diagnostic.issue).toBe('not_found')
    expect(report.batches[0].steps[1].target).toBe('order.status.old')
    const { assets, runs } = await workbench.get('/api/v1/testing/snapshot')
    expect(runs).toHaveLength(2)
    const changed = assets.find(({ id }) => id === asset.id)
    expect(changed.revision).toBe(asset.revision + 1)
    expect(changed.versions).toEqual(asset.versions)
    expect(changed.draft.steps[1]).toEqual({ ...asset.draft.steps[1], target: 'order.status' })
    expect(await readFile(file, 'utf8')).toBe(markup)
    const archived = await readFile(
      join(workbench.directory, 'test', project.directory, 'cases', asset.id + '.yaml'),
      'utf8'
    )
    expect(archived).toContain('target: order.status\n')

    const retest = runs.find(({ id }) => id === report.locatorRepair.retestRunId)
    expect(retest).toMatchObject({
      previous: original.id,
      runnerKind: report.runnerKind,
      trigger: 'locator_retest',
      start: { assetId: asset.id, version: 0 },
      batches: [{ revision: changed.revision }]
    })
    expect(retest.batches[0].steps[1].target).toBe('order.status')
    await panel.getByRole('button', { name: '查看自动复测' }).click()
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await expect(main.getByText('自动复测通过，已更新 1 个当前用例。')).toBeVisible({
      timeout: 20000
    })
    const { assets: promotedAssets } = await workbench.get('/api/v1/testing/snapshot')
    const promoted = promotedAssets.find(({ id }) => id === asset.id)
    expect(promoted.current).toMatchObject({
      revision: changed.revision,
      definition: changed.draft
    })
    expect(promoted.versions).toEqual(asset.versions)
    await main.getByRole('button', { name: '打开原运行报告' }).click()
    await expect(panel.getByRole('button', { name: '查看自动复测' })).toBeVisible()

    const unknown = await publishCase('现场没有可信替换', 'order.unknown')
    const unresolved = await startCurrent(unknown)
    await expect
      .poll(
        async () =>
          (await workbench.get('/api/v1/testing/runs/' + unresolved.id)).locatorRepair?.state,
        { timeout: 25000 }
      )
      .toBe('unresolved')
    const { assets: after, runs: afterUnknown } = await workbench.get('/api/v1/testing/snapshot')
    expect(after.find(({ id }) => id === unknown.id)).toEqual(unknown)
    expect(afterUnknown.filter(({ previous }) => previous === unresolved.id)).toHaveLength(0)

    const twoFailures = await publishCase('复测遇到另一处缺失定位', 'order.status.old', [
      step('核对下一处定位', 'visible', 'order.status.old')
    ])
    const failed = await startCurrent(twoFailures)
    const failurePath = '/api/v1/testing/runs/' + failed.id
    await expect
      .poll(async () => (await workbench.get(failurePath)).locatorRepair?.retestRunId, {
        timeout: 25000
      })
      .toBeTruthy()
    const linked = (await workbench.get(failurePath)).locatorRepair.retestRunId
    await expect
      .poll(async () => (await workbench.get('/api/v1/testing/runs/' + linked)).status, {
        timeout: 25000
      })
      .toBe('failed')
    const again = await workbench.get('/api/v1/testing/runs/' + linked)
    expect(again.results[2].diagnostic.issue).toBe('not_found')
    expect(again.locatorRepair).toBeUndefined()
    const { assets: latest, runs: all } = await workbench.get('/api/v1/testing/snapshot')
    const pending = latest.find(({ id }) => id === twoFailures.id)
    expect(pending.current).toBeUndefined()
    expect(pending.draft.steps[1].target).toBe('order.status')
    expect(pending.versions).toEqual(twoFailures.versions)
    expect(again.activatedDrafts).toBeUndefined()
    expect(all.filter(({ previous }) => previous === failed.id)).toHaveLength(1)
    expect(all.filter(({ previous }) => previous === linked)).toHaveLength(0)
  } finally {
    await site.close()
  }
})

test('用例运行和试跑共用浏览器选择，报告保存实际版本与指定启动错误', async ({
  page,
  workbench
}) => {
  test.setTimeout(55000)
  const site = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      name: '运行浏览器验收',
      environments: [{ name: 'QA', url: site.url }]
    })
    const asset = await put(workbench, '/api/v1/testing/assets', {
      activate: true,
      asset: {
        projectId: project.id,
        kind: 'case',
        draft: { name: '打开订单站点', steps: [step('打开首页', 'open', '', '/')] }
      }
    })
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    const settings = page.getByRole('dialog', { name: '运行设置' })
    const browser = settings.getByRole('combobox', { name: '运行浏览器' })
    const retry = main.getByRole('button', { name: '按原版本复测' })
    /** 从用例库打开用例，在后端重启后使用新的端口。
     * @returns {Promise<void>} 编辑器已打开。
     */
    async function openCase() {
      await page.goto(`${workbench.url}/?workspace=testing&section=library&project=${project.id}`)
      await main
        .getByRole('row')
        .filter({ hasText: '打开订单站点' })
        .getByRole('button', { name: '打开', exact: true })
        .click()
    }
    await openCase()
    await main.getByRole('button', { name: '运行当前', exact: true }).click()
    await expect(browser).toHaveValue('auto')
    await expect(browser.getByRole('option')).toHaveCount(4)
    await settings.getByRole('button', { name: '开始运行' }).click()
    await expect(retry).toBeVisible({ timeout: 20000 })
    const id = new URL(page.url()).searchParams.get('detail')
    const run = await workbench.get('/api/v1/testing/runs/' + id)
    expect(run).toMatchObject({
      status: 'passed',
      start: { assetId: asset.id, current: true, browser: 'auto' },
      browser: { version: expect.stringMatching(/^\d+(\.\d+)+$/) }
    })
    await expect(
      main.getByRole('definition').filter({ hasText: run.browser.version })
    ).toBeVisible()
    await retry.click()
    await expect.poll(() => new URL(page.url()).searchParams.get('detail')).not.toBe(id)
    await expect(retry).toBeVisible({ timeout: 20000 })
    const retried = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(retried).toMatchObject({
      status: 'passed',
      previous: id,
      start: { browser: run.browser.kind },
      browser: run.browser
    })

    workbench.testingBrowsersPath = join(workbench.directory, 'missing-chromium')
    await workbench.restart()
    await openCase()
    await main.getByRole('button', { name: '试跑用例', exact: true }).click()
    await expect(browser).toHaveValue('auto')
    await browser.selectOption('chromium')
    await settings.getByRole('button', { name: '开始运行' }).click()
    await expect(main.getByRole('alert')).toContainText('Playwright Chromium：未安装', {
      timeout: 10000
    })
    const blocked = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(blocked).toMatchObject({
      status: 'blocked',
      start: { browser: 'chromium', version: 0 },
      results: []
    })
    expect(blocked.browser).toBeUndefined()
    const persisted = await workbench.get('/api/v1/testing/runs/' + id)
    expect(persisted.browser).toEqual(run.browser)
  } finally {
    await site.close()
  }
})

test('有界面浏览器点击真实控件时显示点击标记', async ({ page, workbench }) => {
  test.skip(process.env.YQM_E2E_HEADED_TARGET !== '1', '需要可见的本机图形桌面')
  const site = createServer((request, response) => {
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    if (request.url === '/start') {
      response.end(`<!doctype html><meta charset="utf-8"><title>有界面浏览器验收</title>
        <button>查看详情</button><script>
        document.querySelector('button').onclick = () => {
          const marker = document.querySelector('[data-yqm-click-indicator]');
          location.href = marker && getComputedStyle(marker).pointerEvents === 'none'
            ? '/details' : '/missing-marker';
        };
        </script>`)
      return
    }
    response.end('<h1>详情页</h1>')
  })
  await new Promise((resolve, reject) => {
    site.once('error', reject)
    site.listen(0, '127.0.0.1', resolve)
  })
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      id: '',
      revision: 0,
      name: '有界面浏览器验收',
      environments: [{ id: '', name: 'QA', url: 'http://127.0.0.1:' + site.address().port }]
    })
    const asset = await put(workbench, '/api/v1/testing/assets', {
      activate: true,
      asset: {
        id: '',
        revision: 0,
        projectId: project.id,
        kind: 'case',
        draft: {
          name: '可见点击导航',
          steps: [
            step('打开首页', 'open', '', '/start'),
            { ...step('点击真实按钮', 'click', '查看详情'), locator: 'role', role: 'button' },
            step('确认实际地址', 'url_equals', '', '/details')
          ]
        }
      }
    })
    await page.goto(`${workbench.url}/?workspace=testing&section=library&project=${project.id}`)
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main
      .getByRole('row')
      .filter({ hasText: '可见点击导航' })
      .getByRole('button', { name: '打开', exact: true })
      .click()
    await main.getByRole('button', { name: '运行当前', exact: true }).click()
    const settings = page.getByRole('dialog', { name: '运行设置' })
    const showBrowser = settings.getByRole('switch', { name: '有界面浏览器' })
    await expect(showBrowser).not.toBeChecked()
    await showBrowser.click()
    await settings.getByRole('switch', { name: '慢速演示' }).click()
    await settings.getByLabel('每步停留').selectOption('2000')
    await settings.getByRole('button', { name: '开始运行' }).click()
    await expect(main.getByText('可在本机浏览器窗口观看脚本操作')).toBeVisible({ timeout: 12000 })
    await expect(page.getByRole('dialog', { name: '浏览器观察' })).toBeHidden()
    const live = main.getByRole('switch', { name: '平台内实时画面' })
    await expect(live).not.toBeChecked()
    await live.click()
    await expect(main.getByRole('img', { name: '被测页面缩略画面' })).toHaveAttribute(
      'src',
      /^data:image\/jpeg;base64,/
    )
    await live.click()
    await expect(main.getByText('可在本机浏览器窗口观看脚本操作')).toBeVisible()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 20000 })
    const actual = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(actual).toMatchObject({
      status: 'passed',
      start: { assetId: asset.id, browserMode: 'headed', current: true },
      stepDelayMs: 2000
    })
  } finally {
    await new Promise((resolve) => site.close(resolve))
  }
})

test('编排慢速设置遵循 YAML 默认值并支持本轮覆盖', async ({ page, workbench }, info) => {
  test.setTimeout(55000)
  const arrivals = new Map()
  const server = createServer((request, response) => {
    if (!arrivals.has(request.url)) arrivals.set(request.url, Date.now())
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    response.end(request.url === '/start' ? '<a href="/details">查看详情</a>' : '<h1>详情页</h1>')
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      id: '',
      revision: 0,
      name: '慢速导航',
      environments: [{ id: '', name: 'QA', url: 'http://127.0.0.1:' + server.address().port }]
    })
    const member = await put(workbench, '/api/v1/testing/assets', {
      activate: true,
      asset: {
        id: '',
        revision: 0,
        projectId: project.id,
        kind: 'case',
        draft: {
          name: '打开详情页',
          steps: [
            step('打开首页', 'open', '', '/start'),
            { ...step('查看详情', 'click', '查看详情'), locator: 'role', role: 'link' },
            step('核对跳转', 'url_equals', '', '/details')
          ]
        }
      }
    })
    const flow = await put(workbench, '/api/v1/testing/assets', {
      asset: {
        id: '',
        revision: 0,
        projectId: project.id,
        kind: 'flow',
        draft: { name: '慢速编排', members: [{ id: member.id, version: 0 }] }
      }
    })
    await page.goto(`${workbench.url}/?workspace=testing&section=flows&project=${project.id}`)
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main
      .getByRole('row')
      .filter({ hasText: '慢速编排' })
      .getByRole('button', { name: '编辑' })
      .click()
    await main.getByRole('button', { name: '试跑流程' }).click()
    const settings = main.getByRole('region', { name: '试跑设置' })
    await expect(settings.getByRole('combobox', { name: '运行浏览器' })).toHaveValue('auto')
    const slow = settings.getByRole('switch', { name: '慢速演示' })
    await expect(slow).not.toBeChecked()
    await slow.click()
    await expect(settings.getByLabel('每步停留')).toHaveValue('1000')
    await settings.getByRole('button', { name: '取消' }).click()

    await main.getByRole('button', { name: '编辑 YAML' }).click()
    const yaml = page.getByRole('dialog', { name: '编辑流程 YAML' })
    const input = yaml.getByRole('textbox', { name: '流程 YAML', exact: true })
    await input.fill(
      (await input.inputValue()).replace('members:', 'stepDelayMs: 2000 # 逐步观察\nmembers:')
    )
    await yaml.getByRole('button', { name: '校验并应用' }).click()
    await main.getByRole('button', { name: '试跑流程' }).click()
    await expect(slow).toBeChecked()
    await expect(settings.getByLabel('每步停留')).toHaveValue('2000')
    await settings.getByLabel('每步停留').selectOption('1000')
    await settings.screenshot({ path: info.outputPath('testing-slow-settings-violet-dark.png') })
    const openedStreams = []
    page.on('request', (request) => {
      if (new URL(request.url()).pathname.endsWith('/live/frames')) openedStreams.push(request)
    })
    await settings.getByRole('button', { name: '开始运行' }).click()

    const observation = page.getByRole('dialog', { name: '浏览器观察' })
    await expect(main.getByRole('switch', { name: '平台内实时画面' })).not.toBeChecked()
    await expect(observation).toBeHidden()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 20000 })
    const id = new URL(page.url()).searchParams.get('detail')
    const run = await workbench.get('/api/v1/testing/runs/' + id)
    expect(openedStreams).toHaveLength(0)
    expect(run).toMatchObject({
      status: 'passed',
      start: { assetId: flow.id, browser: 'auto', stepDelayMs: 1000 },
      browser: { version: expect.stringMatching(/^\d+(\.\d+)+$/) },
      stepDelayMs: 1000
    })
    expect(arrivals.get('/details') - arrivals.get('/start')).toBeGreaterThanOrEqual(950)
    expect(
      await readFile(
        join(workbench.directory, 'test', project.directory, 'flows', flow.id + '.yaml'),
        'utf8'
      )
    ).toContain('stepDelayMs: 2000 # 逐步观察')
    await main.getByRole('button', { name: '返回编辑' }).click()
    await main.getByRole('button', { name: '保存流程', exact: true }).click()
    await main.getByRole('button', { name: '运行当前', exact: true }).click()
    const currentSettings = page.getByRole('dialog', { name: '运行设置' })
    await expect(currentSettings.getByRole('switch', { name: '慢速演示' })).toBeChecked()
    await expect(currentSettings.getByLabel('每步停留')).toHaveValue('2000')
    await currentSettings.getByRole('button', { name: '开始运行' }).click()
    await main.getByRole('button', { name: '打开大图' }).click()
    const live = observation.getByRole('switch', { name: '平台内实时画面' })
    const picture = observation.getByRole('img', { name: '被测页面画面' })
    await expect(live).not.toBeChecked()
    await live.click()
    await expect(picture).toHaveAttribute('src', /^data:image\/jpeg;base64,/)
    await page.screenshot({ path: info.outputPath('testing-embedded-live.png') })
    const initialFrame = await picture.getAttribute('src')
    await expect(picture).not.toHaveAttribute('src', initialFrame)
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(live).toBeVisible()
    const disconnected = page.waitForEvent('requestfailed', {
      predicate: (request) => request === openedStreams[0]
    })
    await live.click()
    await disconnected
    await expect(observation.getByText('实时画面', { exact: true })).toBeHidden()
    await expect(picture).toBeHidden()
    await observation.getByRole('button', { name: '关闭', exact: true }).click()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 20000 })
    const savedRun = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(savedRun).toMatchObject({
      status: 'passed',
      start: { assetId: flow.id, current: true },
      stepDelayMs: 2000
    })
    expect(savedRun.start.stepDelayMs).toBeUndefined()
  } finally {
    await new Promise((resolve) => server.close(resolve))
  }
})

test('AI 编排可补齐旧草稿，生成 YAML 用例并验证真实跳转', async ({ page, workbench }, info) => {
  test.setTimeout(65000)
  let destination = '/details'
  const server = createServer((request, response) => {
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    if (request.url === '/start') {
      response.end(`<button onclick="location.href='${destination}'">查看详情</button>`)
      return
    }
    response.end('<h1>详情</h1>')
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  try {
    const goal = '导航编排夹具，点击按钮后检查所在页面。'
    const url = 'http://127.0.0.1:' + server.address().port
    const project = await put(workbench, '/api/v1/testing/projects', {
      id: '',
      revision: 0,
      name: '服务端渲染页面',
      environments: []
    })
    await page.goto(`${workbench.url}/?workspace=testing&section=flows&project=${project.id}`)
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByRole('button', { name: 'AI 编排', exact: true }).click()
    const draftPanel = main.getByRole('region', { name: 'AI 编排', exact: true })
    await draftPanel.getByLabel('测试目标').fill(goal)
    await draftPanel.getByRole('button', { name: '生成流程' }).click()
    await expect(draftPanel.getByText('待补 3 个环节')).toBeVisible()
    await draftPanel.getByText('查看生成阶段').click()
    await expect(
      draftPanel.getByRole('list', { name: '服务端生成阶段' }).getByRole('listitem')
    ).toHaveText([/请求已受理/, /准备参考/, /等待模型连接/, /AI 生成/, /校验草稿/, /保存草稿/])
    await draftPanel.screenshot({ path: info.outputPath('draft-flow-missing-violet-dark.png') })
    await draftPanel.getByRole('button', { name: '查看草稿' }).click()
    await expect(main.getByText(/草稿待补齐 · 3 个环节/)).toBeVisible()
    await expect(main.getByRole('button', { name: '试跑流程' })).toBeDisabled()
    const before = await workbench.get('/api/v1/testing/snapshot')
    const [flow] = before.assets.filter(({ projectId }) => projectId === project.id)
    expect(flow.draft.members.map(({ id }) => id)).toEqual(['', '', ''])

    const sourcePath = join(
      workbench.directory,
      'test',
      project.directory,
      'flows',
      flow.id + '.yaml'
    )
    await main.getByRole('button', { name: '编辑 YAML' }).click()
    const yaml = page.getByRole('dialog', { name: '编辑流程 YAML' })
    const input = yaml.getByRole('textbox', { name: '流程 YAML', exact: true })
    const original = await input.inputValue()
    await input.fill(original.replace('members:', 'members:\n  # 保留起始环节注释'))
    await yaml.getByRole('button', { name: '校验并应用' }).click()
    await main.getByRole('button', { name: '保存草稿' }).click()
    await expect.poll(() => readFile(sourcePath, 'utf8')).toContain('# 保留起始环节注释')

    await main.getByRole('button', { name: 'AI 补齐环节' }).click()
    const completion = page.getByRole('dialog', { name: 'AI 补齐环节' })
    await expect(completion.getByText(/提供预期跳转路径/)).toBeVisible()
    await expect(completion.getByLabel('测试目标')).toBeVisible()
    await completion
      .getByLabel('测试目标')
      .fill(goal + ' 打开 /start，点击「查看详情」按钮，预期页面 /details。')
    await completion.getByLabel('环节 1 页面路径').fill('/start')
    const resumed = page.waitForRequest(
      (request) => request.method() === 'POST' && request.url().endsWith('/api/v1/testing/drafts')
    )
    await completion.getByRole('button', { name: '继续生成' }).click()
    expect((await resumed).postDataJSON()).toMatchObject({
      resume: { id: flow.id },
      goal: expect.stringContaining('环节 1 · 页面路径 /start')
    })
    await expect(
      page.getByRole('dialog', { name: '流程草稿已生成' }).getByText('试跑待配置')
    ).toBeVisible()
    await page
      .getByRole('dialog', { name: '流程草稿已生成' })
      .getByRole('button', { name: '查看草稿' })
      .click()
    await expect(completion).toBeHidden()
    await expect(main.getByRole('button', { name: '试跑流程' })).toBeDisabled()
    await main.getByRole('button', { name: '配置测试环境' }).click()
    const projectSettings = page.getByRole('dialog', { name: '项目与环境设置' })
    await projectSettings.getByRole('button', { name: '添加测试环境' }).click()
    await projectSettings.getByLabel('环境名称').fill('QA')
    await projectSettings.getByLabel('测试地址').fill(url)
    await projectSettings.getByLabel('部署版本').fill('nav-1')
    await projectSettings.getByRole('button', { name: '保存项目与环境' }).click()
    await expect(main.getByRole('button', { name: '试跑流程' })).toBeEnabled()
    const after = await workbench.get('/api/v1/testing/snapshot')
    const completed = after.assets.find(({ id }) => id === flow.id)
    const cases = after.assets.filter(
      ({ projectId, kind }) => projectId === project.id && kind === 'case'
    )
    expect(cases).toHaveLength(3)
    expect(completed.draft.members.map(({ id }) => id).sort()).toEqual(
      cases.map(({ id }) => id).sort()
    )
    expect(await readFile(sourcePath, 'utf8')).toContain('# 保留起始环节注释')
    const assertion = cases.find(({ draft }) => draft.steps[0].action === 'url_equals')
    const caseSource = join(
      workbench.directory,
      'test',
      project.directory,
      'cases',
      assertion.id + '.yaml'
    )
    expect(await readFile(caseSource, 'utf8')).toContain('action: url_equals')

    await main.getByRole('button', { name: '试跑流程' }).click()
    await main
      .getByRole('region', { name: '试跑设置' })
      .getByRole('button', { name: '开始运行' })
      .click()
    await expect(main.getByText('页面地址与预期一致')).toBeVisible({ timeout: 20000 })
    const first = new URL(page.url()).searchParams.get('detail')
    await expect
      .poll(async () => (await workbench.get('/api/v1/testing/runs/' + first)).status)
      .toBe('passed')

    destination = '/incorrect'
    await main.getByRole('button', { name: '按原版本复测' }).click()
    await expect(main.getByText('页面地址与预期不一致').first()).toBeVisible({ timeout: 20000 })
    const next = new URL(page.url()).searchParams.get('detail')
    expect(next).not.toBe(first)
    expect((await workbench.get('/api/v1/testing/runs/' + next)).status).toBe('failed')
  } finally {
    await new Promise((resolve) => server.close(resolve))
  }
})

test('AI 编排标出缺失环节和后序绑定，两次复测使用各自真实创建的数据', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(60000)
  const created = []
  const removed = []
  let nextNumber = 0
  let duplicateStatus = false
  let creationUnavailable = false
  const server = createServer((request, response) => {
    const location = new URL(request.url, 'http://127.0.0.1')
    if (request.method === 'POST' && location.pathname === '/orders') {
      const id = 'record-' + ++nextNumber
      created.push(id)
      response.writeHead(303, { Location: '/?latest=' + id })
      response.end()
      return
    }
    const removal = /^\/orders\/(record-\d+)\/remove$/.exec(location.pathname)
    if (
      request.method === 'POST' &&
      removal &&
      created.includes(removal[1]) &&
      !removed.includes(removal[1])
    ) {
      removed.push(removal[1])
      response.writeHead(303, { Location: '/' })
      response.end()
      return
    }
    const latest = created.includes(location.searchParams.get('latest'))
      ? location.searchParams.get('latest')
      : ''
    const rows = ['previous', ...created.filter((item) => !removed.includes(item))].map(
      (id) =>
        `<section data-testid="order.${id}"><p data-testid="status">${id === 'previous' ? '已取消' : '待付款'}</p>${duplicateStatus ? '<p data-testid="status">重复状态</p>' : ''}<form method="post" action="/orders/${id}/remove"><button data-testid="remove">清理本轮订单</button></form></section>`
    )
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    response.end(
      `<main><form method="post" action="/orders">${creationUnavailable ? '暂时无法创建订单' : '<button data-testid="create">创建订单</button>'}</form><p data-testid="latest">${latest}</p><button data-testid="sort" onclick="const list = document.getElementById('rows'); list.replaceChildren(...[...list.children].reverse());">排序</button><div id="rows">${rows.join('')}</div></main>`
    )
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  try {
    const url = 'http://127.0.0.1:' + server.address().port
    const project = await put(workbench, '/api/v1/testing/projects', {
      id: '',
      revision: 0,
      name: '流程数据项目',
      environments: [{ id: '', name: '业务 QA', url, version: 'flow-1' }]
    })
    const setup = [
      step('打开订单系统', 'open', '', '/'),
      step('从页面创建订单', 'click', 'create'),
      { ...step('读取新订单标识', 'read', 'latest'), output: 'orderId' }
    ].map((item) => ({ ...item, phase: 'prepare' }))
    const verify = [
      step('打开订单列表', 'open', '', '/'),
      step('重排订单列表', 'click', 'sort'),
      {
        ...step('核对本轮订单', 'text_equals', 'status', '待付款'),
        scope: 'order.{{selectedOrder}}'
      },
      { ...step('确认本轮订单可清理', 'actionable', 'remove'), scope: 'order.{{selectedOrder}}' },
      {
        ...step('清理本轮订单', 'click', 'remove'),
        scope: 'order.{{selectedOrder}}',
        phase: 'cleanup'
      }
    ]
    const cases = []
    for (const [name, steps] of [
      ['创建隔离订单', setup],
      ['核对本轮订单', verify]
    ]) {
      const saved = await put(workbench, '/api/v1/testing/assets', {
        publish: true,
        asset: {
          id: '',
          revision: 0,
          projectId: project.id,
          kind: 'case',
          draft: { name, steps }
        }
      })
      cases.push(saved.id)
    }
    await put(workbench, '/api/v1/settings/ai/connections', {
      provider: 'claude',
      version: 0,
      makeDefault: true
    })
    const claudePreferences = { model: 'fixture-pro', effort: 'high' }
    await put(workbench, '/api/v1/settings/ai?provider=claude', {
      mode: 'acp',
      version: 0,
      preferences: claudePreferences
    })
    const named = await workbench.get('/api/v1/settings/ai/profiles')
    const unavailableConnection = {
      id: crypto.randomUUID(),
      provider: 'claude',
      name: '不可启动的命名默认连接',
      mode: 'acp',
      enabled: true,
      command: join(
        workbench.directory,
        'removed-program',
        process.platform === 'win32' ? 'claude.exe' : 'claude'
      ),
      args: [],
      environment: [],
      preferences: { model: '', effort: '' }
    }
    await put(workbench, '/api/v1/settings/ai/profiles', {
      ...named,
      profiles: [...named.profiles, unavailableConnection],
      defaultId: unavailableConnection.id
    })
    const choices = await workbench.get('/api/v1/settings/ai/runtime?access=restricted')
    expect(choices[0]).toEqual({
      id: '',
      provider: 'claude',
      name: '',
      preferences: claudePreferences,
      defaultModel: claudePreferences.model
    })
    expect(choices.some(({ id }) => id === unavailableConnection.id)).toBe(false)
    const explicit = await page.request.post(workbench.url + '/api/v1/testing/drafts', {
      data: {
        projectId: project.id,
        kind: 'flow',
        goal: '保留显式连接身份',
        connectionId: unavailableConnection.id
      }
    })
    expect(explicit.status()).toBe(503)
    await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=library`)
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await page.setViewportSize({ width: 1440, height: 880 })
    await main.getByRole('button', { name: '测试流程', exact: true }).click()
    await expect(page).toHaveURL(/section=flows/)
    await expect(page.getByRole('button', { name: '测试编排', exact: true })).toHaveAttribute(
      'aria-current',
      'page'
    )
    await main.getByRole('button', { name: '手动新建' }).click()
    const panel = main.getByRole('complementary', { name: '流程环节与参数' })
    await panel.getByRole('textbox', { name: '名称', exact: true }).fill('手动订单流程')
    await main.getByRole('button', { name: '添加环节', exact: true }).click()
    await panel.getByRole('searchbox', { name: '搜索项目用例' }).fill('创建隔离订单')
    await panel.getByRole('button', { name: /创建隔离订单/ }).click()
    await panel.getByRole('button', { name: '添加所选环节' }).click()
    const canvas = main.getByRole('region', { name: '测试流程画布' })
    await expect(canvas.getByRole('button', { name: /创建隔离订单/ })).toBeVisible()
    await main.getByRole('button', { name: '保存草稿' }).click()
    await expect(main.getByRole('button', { name: '保存草稿' })).toBeEnabled()
    await page.getByRole('button', { name: '测试编排', exact: true }).click()
    await expect(main.getByRole('cell', { name: /手动订单流程/ })).toBeVisible()

    await main.getByRole('button', { name: 'AI 编排', exact: true }).click()
    const draftPanel = main.getByRole('region', { name: 'AI 编排', exact: true })
    await draftPanel.getByLabel('测试目标').fill('编排隔离订单')
    await expect(draftPanel.getByRole('switch', { name: '关联已有用例' })).toBeChecked()
    await page.screenshot({ path: info.outputPath('flow-library-violet-dark.png') })
    await draftPanel.getByRole('button', { name: '生成流程' }).click()
    await draftPanel.getByText(/数据来源（/).click()
    await expect(draftPanel.getByText('试跑时读取 orderId', { exact: false })).toBeVisible()
    expect(created).toEqual([])
    await draftPanel.getByRole('button', { name: '查看草稿' }).click()
    await expect(main.getByRole('heading', { name: '隔离订单流程' })).toBeVisible()
    const modelRequests = (await workbench.acpEvents())
      .trim()
      .split('\n')
      .map((line) => JSON.parse(line))
      .filter(({ method }) => method === 'session/prompt')
    expect(modelRequests).toMatchObject([{ provider: 'claude', ...claudePreferences }])
    await canvas.getByRole('button', { name: /补充退款提醒/ }).click()
    await expect(panel.getByText('请选择已保存的同项目用例版本')).toBeVisible()
    const snapshot = await workbench.get('/api/v1/testing/snapshot')
    const flow = snapshot.assets.find(
      ({ kind, draft }) => kind === 'flow' && draft.name === '隔离订单流程'
    )
    const sourcePath = join(
      workbench.directory,
      'test',
      project.directory,
      'flows',
      flow.id + '.yaml'
    )
    expect(await readFile(sourcePath, 'utf8')).toContain('members:')
    await main.getByRole('button', { name: '编辑 YAML' }).click()
    const yaml = page.getByRole('dialog', { name: '编辑流程 YAML' })
    const input = yaml.getByRole('textbox', { name: '流程 YAML', exact: true })
    await expect(input).toHaveValue(/selectedOrder: /)
    await yaml.screenshot({ path: info.outputPath('flow-yaml-violet-dark.png') })
    const originalYAML = await input.inputValue()
    await input.fill(
      originalYAML
        .replace(`  - id: ${cases[1]}`, `  # 核对环节复用本轮订单\n  - id: ${cases[1]}`)
        .replace(/(selectedOrder: [^\n]+)/, '$1 # 使用前序输出')
    )
    await yaml.getByRole('button', { name: '校验并应用' }).click()
    await expect(yaml).toBeHidden()
    await canvas.getByRole('button', { name: /补充退款提醒/ }).click()
    await panel.getByRole('button', { name: '删除环节', exact: true }).click()
    await canvas.getByRole('button', { name: '顺序视图' }).click()
    await expect(canvas.getByRole('button', { name: '画布视图' })).toBeVisible()
    await canvas.getByRole('button', { name: '画布视图' }).click()
    await canvas.getByRole('button', { name: '输出 orderId', exact: true }).click()
    await panel.getByRole('button', { name: /选择 selectedOrder/ }).click()
    await panel.getByRole('button', { name: '确认绑定' }).click()
    await expect(panel.getByText('{{orderId}} → selectedOrder')).toBeVisible()
    await expect(main.getByRole('button', { name: '试跑流程' })).toBeEnabled()
    await page.screenshot({ path: info.outputPath('flow-canvas-violet-dark.png') })
    await page.setViewportSize({ width: 390, height: 844 })
    await expect.poll(() => page.locator('body').evaluate((body) => body.scrollWidth)).toBe(390)
    await expect(panel.getByText('{{orderId}} → selectedOrder')).toBeVisible()
    await page.setViewportSize({ width: 1440, height: 880 })
    await panel.getByText('流程设置', { exact: true }).click()
    await panel.getByRole('textbox', { name: '测试目标' }).fill('核对本轮创建的测试订单')
    await panel.getByRole('button', { name: '上移环节', exact: true }).click()
    await expect(panel.getByText('orderId 需要由前序环节输出，请调整绑定或顺序')).toBeVisible()
    await expect(main.getByRole('button', { name: '试跑流程' })).toBeDisabled()
    await page.screenshot({ path: info.outputPath('flow-canvas-forward-output.png') })
    await panel.getByRole('button', { name: '恢复原顺序' }).click()
    await expect(main.getByRole('button', { name: '试跑流程' })).toBeEnabled()
    await panel.getByRole('button', { name: '上移环节', exact: true }).click()
    await expect(main.getByRole('button', { name: '试跑流程' })).toBeDisabled()
    await main.getByRole('button', { name: '保存草稿', exact: true }).click()
    await expect
      .poll(async () => await readFile(sourcePath, 'utf8'))
      .toContain('核对本轮创建的测试订单')
    const reordered = await readFile(sourcePath, 'utf8')
    expect(reordered).toContain(`# 核对环节复用本轮订单\n  - id: ${cases[1]}`)
    expect(reordered.indexOf(cases[1])).toBeLessThan(reordered.indexOf(cases[0]))
    expect(reordered).toContain('# 使用前序输出')
    await canvas.getByRole('button', { name: /核对本轮订单/ }).click()
    await panel.getByRole('button', { name: '下移环节', exact: true }).click()
    await main.getByRole('button', { name: '保存流程' }).click()
    await expect
      .poll(async () => {
        const saved = await readFile(sourcePath, 'utf8')
        return saved.indexOf(cases[0]) < saved.indexOf(cases[1])
      })
      .toBe(true)
    expect(await readFile(sourcePath, 'utf8')).toContain('# 使用前序输出')
    await main.getByRole('button', { name: '试跑流程' }).click()
    const trialSettings = panel.getByRole('region', { name: '试跑设置' })
    await expect(trialSettings.getByRole('button', { name: '开始运行' })).toBeEnabled()
    await expect(canvas.getByRole('button', { name: '添加环节', exact: true })).toBeDisabled()
    await page.screenshot({ path: info.outputPath('flow-trial-settings.png') })
    await trialSettings.getByRole('button', { name: '开始运行' }).click()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 20000 })
    const first = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(first.status).toBe('passed')
    expect(first.batches).toMatchObject([
      { reset: true },
      { reset: false, bindings: { selectedOrder: '{{orderId}}' } }
    ])
    await main.getByRole('button', { name: '按原版本复测' }).click()
    await expect
      .poll(
        async () => {
          const id = new URL(page.url()).searchParams.get('detail')
          if (id === first.id) return undefined
          return (await workbench.get('/api/v1/testing/runs/' + id)).status
        },
        { timeout: 20000 }
      )
      .toBe('passed')
    expect(created).toEqual(['record-1', 'record-2'])
    expect(removed).toEqual(created)
    const retryId = new URL(page.url()).searchParams.get('detail')
    duplicateStatus = true
    await main.getByRole('button', { name: '按原版本复测' }).click()
    await expect
      .poll(
        async () => {
          const id = new URL(page.url()).searchParams.get('detail')
          if (id === retryId) return undefined
          return (await workbench.get('/api/v1/testing/runs/' + id)).status
        },
        { timeout: 20000 }
      )
      .toBe('failed')
    const duplicateId = new URL(page.url()).searchParams.get('detail')
    const duplicate = await workbench.get('/api/v1/testing/runs/' + duplicateId)
    expect(duplicate.results).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          batch: 1,
          index: 2,
          status: 'failed',
          actual: '定位目标匹配多个元素'
        }),
        expect.objectContaining({ batch: 1, index: 3, status: 'blocked' }),
        expect.objectContaining({ batch: 1, index: 4, status: 'passed' })
      ])
    )
    expect(removed).toEqual(['record-1', 'record-2', 'record-3'])
    creationUnavailable = true
    await main.getByRole('button', { name: '按原版本复测' }).click()
    await expect
      .poll(
        async () => {
          const id = new URL(page.url()).searchParams.get('detail')
          if (id === duplicateId) return undefined
          return (await workbench.get('/api/v1/testing/runs/' + id)).status
        },
        { timeout: 20000 }
      )
      .toBe('failed')
    const unavailable = await workbench.get(
      '/api/v1/testing/runs/' + new URL(page.url()).searchParams.get('detail')
    )
    expect(unavailable.results).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ batch: 0, index: 1, status: 'failed' }),
        expect.objectContaining({ batch: 1, index: 2, status: 'blocked' })
      ])
    )
    expect(created).toEqual(removed)
  } finally {
    await new Promise((resolve) => server.close(resolve))
  }
})

test('重复失败归组，复制脱敏摘要并打开通过的关联复测', async ({ page, workbench }, info) => {
  test.setTimeout(45000)
  const site = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      name: '失败聚合项目',
      environments: [{ name: 'QA', url: site.url, version: 'qa-1' }]
    })
    const asset = await put(workbench, '/api/v1/testing/assets', {
      activate: true,
      asset: {
        projectId: project.id,
        kind: 'case',
        draft: {
          name: '订单取消状态',
          steps: [
            step('打开订单', 'open', '', '/'),
            step('核对取消状态', 'text_equals', 'order.status', '已取消'),
            step('后续检查', 'visible', 'order.scene')
          ]
        }
      }
    })
    const waitReport = async (id, status) =>
      expect
        .poll(async () => (await workbench.get('/api/v1/testing/runs/' + id)).status, {
          timeout: 15000
        })
        .toBe(status)
    const start = {
      projectId: project.id,
      environmentId: project.environments[0].id,
      assetId: asset.id,
      current: true,
      viewport: 'desktop',
      parameters: { reference: 'private-order-123' }
    }
    const first = await put(workbench, '/api/v1/testing/runs', { start }, 'POST')
    await waitReport(first.id, 'failed')
    const second = await put(workbench, '/api/v1/testing/runs', { start }, 'POST')
    await waitReport(second.id, 'failed')
    await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=history`)
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByRole('button', { name: '重复失败' }).click()
    await expect(main.getByText('1 组', { exact: true })).toBeVisible()
    await main.getByText('订单取消状态 · 核对取消状态', { exact: true }).click()
    await expect(main.getByRole('button', { name: '打开失败报告' })).toHaveCount(2)
    await expect(main.getByText(/QA · 断言不符 · 2 轮/)).toBeVisible()
    await main.getByRole('button', { name: '打开失败报告' }).first().click()
    await expect(page).toHaveURL(new RegExp('detail=' + second.id))
    await main.getByRole('button', { name: '复制缺陷摘要' }).click()
    const summary = page.getByRole('dialog', { name: '复制缺陷摘要' })
    const text = summary.getByRole('textbox', { name: '缺陷摘要' })
    await expect(text).toHaveValue(/断言不符/)
    const preview = await text.inputValue()
    expect(preview).toContain('qa-1')
    expect(preview).toContain(second.id)
    expect(preview).toContain(workbench.url + '/?detail=' + second.id)
    expect(preview).not.toContain('private-order-123')
    expect(preview).not.toContain('待付款')
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
    await summary.getByRole('button', { name: '复制摘要', exact: true }).click()
    await expect(summary.getByRole('status')).toHaveText('已复制缺陷摘要。')
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(preview)
    await page.screenshot({ path: info.outputPath('defect-summary.png') })
    await summary.getByRole('button', { name: '关闭', exact: true }).click()
    site.orderState('已取消')
    const retry = await put(workbench, '/api/v1/testing/runs/' + second.id + '/retry', {}, 'POST')
    await waitReport(retry.id, 'passed')
    await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=history`)
    await main.getByRole('button', { name: '重复失败' }).click()
    await main.getByText('订单取消状态 · 核对取消状态', { exact: true }).click()
    await expect(main.getByRole('button', { name: '打开复测报告' })).toBeVisible()
    await main.getByRole('button', { name: '打开复测报告' }).click()
    await expect(page).toHaveURL(new RegExp('detail=' + retry.id))
  } finally {
    await site.close()
  }
})

test('开发任务打开验收范围，冻结正式版本与草稿并保留待验收项', async ({
  page,
  workbench
}, info) => {
  const site = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      id: '',
      revision: 0,
      name: '验收范围项目',
      description: '',
      environments: [
        {
          id: '',
          name: '验收 QA',
          url: site.url,
          version: 'qa-1',
          versionPath: '/_version',
          account: '',
          conditions: ''
        }
      ]
    })
    const environmentId = project.environments[0].id
    const task = await put(workbench, '/api/v1/testing/tasks', {
      id: '',
      projectId: project.id,
      name: '部分就绪的订单验收',
      environmentId,
      revision: 0
    })
    const taskPath = '/api/v1/testing/tasks/' + task.id
    const sessionId = crypto.randomUUID()
    await put(workbench, '/api/v1/testing/links', {
      kind: 'bot',
      sessionId,
      taskId: task.id
    })
    const open = step('打开订单页面', 'open', '', '/')
    const asset = await put(workbench, '/api/v1/testing/assets', {
      publish: true,
      asset: {
        id: '',
        projectId: project.id,
        revision: 0,
        kind: 'case',
        versions: [],
        draft: {
          name: '核对订单初始状态',
          goal: '初始订单显示待付款',
          module: '订单',
          steps: [open, step('核对待付款', 'text_equals', 'order.status', '待付款')]
        }
      }
    })
    await put(workbench, '/api/v1/testing/assets', {
      publish: true,
      asset: {
        ...asset,
        id: '',
        revision: 0,
        versions: [],
        draft: { ...asset.draft, name: '项目里的无关用例', goal: '与任务无关' }
      }
    })
    const suite = await put(workbench, '/api/v1/testing/assets', {
      publish: true,
      asset: {
        id: '',
        projectId: project.id,
        revision: 0,
        kind: 'suite',
        versions: [],
        draft: {
          name: '部署订单回归',
          members: [{ id: asset.id, version: 1, bindings: {} }]
        }
      }
    })
    const source = { kind: 'bot', sessionId }
    await put(
      workbench,
      taskPath + '/requirements',
      { ...source, source: '确认显示待付款', expected: asset.draft.goal },
      'POST'
    )
    await put(
      workbench,
      taskPath + '/requirements',
      {
        ...source,
        source: '确认页面显示当前测试状态',
        expected: '页面显示本轮输入的订单状态'
      },
      'POST'
    )
    await put(
      workbench,
      taskPath + '/requirements',
      { ...source, source: '退款审核中能否取消？', expected: '' },
      'POST'
    )
    const acceptancePath = taskPath + '/acceptance'
    await expect
      .poll(
        async () =>
          (await workbench.get(acceptancePath)).items.filter(
            ({ requirement }) => requirement.assetId
          ).length
      )
      .toBe(2)
    const initial = await workbench.get(acceptancePath)
    expect(initial.items.every(({ included }) => !included)).toBe(true)
    const draftRule = initial.items[1].requirement
    const draftId = draftRule.assetId
    const suggested = (await workbench.get('/api/v1/testing/snapshot')).assets.find(
      ({ id }) => id === draftId
    )
    const rejected = await page.request.put(
      `${workbench.url}${taskPath}/requirements/${draftRule.id}/verification`,
      {
        data: {
          assetId: draftId,
          version: 0,
          revision: suggested.revision,
          ruleRevision: draftRule.coverageRevision,
          steps: [0]
        }
      }
    )
    expect(rejected.status()).toBe(400)
    const revised = await put(workbench, '/api/v1/testing/assets', {
      publish: false,
      asset: {
        ...suggested,
        draft: {
          ...suggested.draft,
          name: '核对本轮输入',
          steps: [open, step('核对传入状态', 'text_equals', 'order.status', '{{orderState}}')]
        }
      }
    })
    await put(workbench, `${taskPath}/requirements/${draftRule.id}/verification`, {
      assetId: draftId,
      version: 0,
      revision: revised.revision,
      ruleRevision: draftRule.coverageRevision,
      steps: [1]
    })
    const stale = await page.request.post(workbench.url + '/api/v1/testing/runs', {
      data: {
        taskId: task.id,
        start: {
          projectId: project.id,
          environmentId,
          assetId: '',
          version: 0,
          acceptanceToken: initial.token,
          viewport: 'desktop'
        }
      }
    })
    expect(stale.status()).toBe(409)
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(`${workbench.url}/?workspace=testing&project=${project.id}&section=overview`)
    await page
      .getByRole('navigation', { name: 'AI 测试导航' })
      .getByRole('button', { name: '开发任务', exact: true })
      .click()
    await expect(page.getByRole('heading', { name: '开发任务', exact: true })).toBeVisible()
    await page.getByRole('button', { name: '打开任务' }).click()
    const ruleRow = page
      .locator('section')
      .filter({ has: page.getByText(asset.draft.goal, { exact: true }) })
      .filter({ has: page.getByRole('button', { name: '核对验收断言' }) })
      .last()
    await ruleRow.getByRole('button', { name: '核对验收断言' }).click()
    const binding = page.getByRole('dialog', { name: '核对验收断言' })
    await expect(binding.getByText('打开订单页面')).toHaveCount(0)
    await binding.getByRole('checkbox').click()
    await binding.getByRole('button', { name: '保存断言' }).click()
    const panel = page.getByRole('region', { name: '任务验收' })
    await expect(panel.getByText('复用版本', { exact: true })).toBeVisible()
    await expect(panel.getByText('新增草稿', { exact: true })).toBeVisible()
    await expect(panel.getByText('需填写 orderState')).toBeVisible()
    await expect(panel.getByText('退款审核中能否取消？')).toBeVisible()
    await expect(panel.getByText('项目里的无关用例')).toHaveCount(0)
    await page.getByRole('button', { name: '查看验收范围' }).click()
    await page.screenshot({
      path: info.outputPath('task-acceptance-desktop.png'),
      animations: 'disabled'
    })
    await panel.getByRole('button', { name: '开始验收' }).click()
    const dialog = page.getByRole('dialog', { name: '运行设置' })
    await dialog.getByRole('button', { name: '确认验收' }).click()
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 20000 })
    const firstId = new URL(page.url()).searchParams.get('detail')
    const first = await workbench.get('/api/v1/testing/runs/' + firstId)
    expect(first.status).toBe('passed')
    expect(first.deployment.version).toBe('qa-1')
    expect(first.acceptance[0].evidence).toEqual([{ batch: 0, index: 1 }])
    expect(first.batches).toMatchObject([{ assetId: asset.id, version: 1, reset: true }])
    expect(first.acceptance.map(({ included, reason }) => [included, reason])).toEqual([
      [true, undefined],
      [false, '缺少本轮输入：orderState'],
      [false, '等待确认验收预期']
    ])
    await main.getByRole('button', { name: '需求版本 R2' }).click()
    await panel.getByRole('button', { name: '只补测待验收规则' }).click()
    await dialog.getByLabel('本轮输入').fill('orderState=待付款')
    await dialog.getByRole('button', { name: '确认验收' }).click()
    await expect(main.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 20000 })
    const secondId = new URL(page.url()).searchParams.get('detail')
    const second = await workbench.get('/api/v1/testing/runs/' + secondId)
    expect(second.batches).toMatchObject([
      { assetId: draftId, revision: suggested.revision + 1, reset: true }
    ])
    expect(second.status).toBe('passed')
    expect(second.acceptance.map(({ included }) => included)).toEqual([false, true, false])
    const rule = await put(workbench, '/api/v1/testing/rules', {
      name: '部署就绪验收',
      taskId: task.id,
      trigger: 'deployment',
      enabled: true,
      start: {
        projectId: project.id,
        environmentId,
        assetId: suite.id,
        version: 1,
        viewport: 'desktop'
      }
    })
    const wrongVersion = await page.request.post(
      `${workbench.url}/api/v1/testing/rules/${rule.id}/trigger`,
      { data: { source: 'deployment', version: 'qa-2' } }
    )
    expect(wrongVersion.status()).toBe(409)
    site.deploy('qa-2')
    const deployed = await put(
      workbench,
      `/api/v1/testing/rules/${rule.id}/trigger`,
      { source: 'deployment', version: 'qa-2', changes: ['订单'] },
      'POST'
    )
    expect(deployed.taskRevision).toBe(2)
    expect(deployed.environment.version).toBe('qa-2')
    expect(deployed.acceptance.map(({ included }) => included)).toEqual([true, false, false])
    await expect
      .poll(async () => (await workbench.get('/api/v1/testing/runs/' + deployed.id)).status, {
        timeout: 20000
      })
      .toBe('passed')
    const requirement = initial.items[0].requirement
    await put(workbench, taskPath + '/requirements/' + requirement.id, {
      expected: '订单取消后显示已取消'
    })
    await expect
      .poll(async () => (await workbench.get(acceptancePath)).items[0].requirement.coverage)
      .toBe('draft')
    await main.getByRole('button', { name: '需求版本 R2' }).click()
    await expect(page.getByText('需求已更新，旧报告保持原版本，待按新版本复测。')).toBeVisible()
    await main
      .getByRole('article', { name: '需求来源与用例收集' })
      .getByRole('button', { name: '查看差异' })
      .click()
    const diff = page.getByRole('dialog', { name: '预期结果对照' })
    await expect(diff.getByText('初始订单显示待付款')).toBeVisible()
    await expect(diff.getByText('订单取消后显示已取消')).toBeVisible()
    await diff.getByRole('button', { name: '返回任务' }).click()
    const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
    await nav.getByRole('button', { name: '设置', exact: true }).click()
    const settings = page.getByRole('main', {
      name: '设置',
      exact: true
    })
    await settings.getByRole('button', { name: '外观', exact: true }).click()
    await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
    await settings.getByRole('button', { name: '浅色', exact: true }).click()
    await page
      .locator('[data-global-navigation]')
      .getByRole('button', { name: 'AI 测试', exact: true })
      .click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(panel.getByRole('heading', { name: '待覆盖规则' })).toBeVisible()
    await panel.getByRole('heading', { name: '任务验收', exact: true }).scrollIntoViewIfNeeded()
    await expect.poll(() => page.locator('body').evaluate((body) => body.scrollWidth)).toBe(390)
    await page.screenshot({
      path: info.outputPath('task-acceptance-mobile.png'),
      animations: 'disabled'
    })
    expect(
      (await workbench.get('/api/v1/testing/runs/' + secondId)).acceptance[0].requirement.expected
    ).toBe(asset.draft.goal)
  } finally {
    await site.close()
  }
})

test('升级启动补建旧工作空间的测试项目，按关联 ID 去重并保留解除关联', async ({
  page,
  workbench
}) => {
  const legacyRoot = join(workbench.directory, 'legacy')
  const linkedRoot = join(workbench.directory, 'linked')
  await Promise.all([mkdir(legacyRoot), mkdir(linkedRoot)])
  const legacy = await put(workbench, '/api/v1/settings/workspaces', {
    id: crypto.randomUUID(),
    name: '旧 Agent 工作空间',
    root: legacyRoot,
    version: 0
  })
  const linked = await put(workbench, '/api/v1/settings/workspaces', {
    id: crypto.randomUUID(),
    name: '已关联目录',
    root: linkedRoot,
    version: 0
  })
  const existing = await put(workbench, '/api/v1/testing/projects', {
    name: '自定义测试项目名',
    workspaceId: linked.id,
    environments: [{ name: 'QA', url: workbench.url }]
  })
  const unrelated = await put(workbench, '/api/v1/testing/projects', { name: legacy.name })

  // 模拟从上一版升级。只更改此用例已停机的临时库，保留真实旧工作空间及项目数据。
  await workbench.stop()
  const database = new DatabaseSync(join(workbench.directory, 'data', 'server.sqlite'))
  try {
    const removed = database
      .prepare('DELETE FROM testing_documents WHERE id=?')
      .run('settings:workspace-projects-restore-v1')
    expect(removed.changes).toBe(1)
  } finally {
    database.close()
  }
  await workbench.start()
  const { projects } = await workbench.get('/api/v1/testing/snapshot')
  const added = projects.find(({ workspaceId }) => workspaceId === legacy.id)
  expect(projects).toHaveLength(3)
  expect(projects.find(({ workspaceId }) => workspaceId === linked.id)).toEqual(existing)
  expect(projects.find(({ id }) => id === unrelated.id)).toEqual(unrelated)
  expect(added).toMatchObject({ name: legacy.name, environments: [], workspaceId: legacy.id })
  expect(added.directory).not.toBe(unrelated.directory)
  expect(
    JSON.parse(
      await readFile(join(workbench.directory, 'test', added.directory, 'project.json'), 'utf8')
    )
  ).toEqual({ id: added.id, name: added.name })
  await page.goto(workbench.url + '/?workspace=testing')
  const nav = page.getByRole('navigation', { name: 'AI 测试导航' })
  await expect(nav.getByRole('button', { name: legacy.name, exact: true })).toHaveCount(2)
  await expect(nav.getByRole('button', { name: existing.name, exact: true })).toBeVisible()

  await workbench.restart()
  expect((await workbench.get('/api/v1/testing/snapshot')).projects).toHaveLength(3)
  await put(workbench, '/api/v1/testing/projects', { ...added, workspaceId: '' })
  await workbench.restart()
  const { projects: restored } = await workbench.get('/api/v1/testing/snapshot')
  expect(restored).toHaveLength(3)
  expect(restored.find(({ id }) => id === added.id).workspaceId).toBeUndefined()
})

test('Agent 自动创建关联测试项目，导入子目录后快照留在测试项目产物目录', async ({
  page,
  workbench
}, info) => {
  const root = join(workbench.directory, 'agent-repo')
  const specs = join(root, 'docs', 'specs')
  const outside = join(workbench.directory, 'outside')
  await Promise.all([mkdir(specs, { recursive: true }), mkdir(outside)])
  const original = '# 验收\n\n订单取消后保留支付时间。\n'
  const source = join(specs, 'rules.md')
  await Promise.all([
    writeFile(source, original),
    writeFile(join(root, 'docs', 'other.md'), '# 不在本次选择范围\n'),
    writeFile(join(outside, 'outside.md'), '# 不在关联目录内\n'),
    writeFile(join(specs, '.private.md'), '# 隐藏资料\n')
  ])
  if (process.platform !== 'win32') {
    await Promise.all([
      symlink(outside, join(root, 'outside-link'), 'dir'),
      symlink(join(outside, 'outside.md'), join(specs, 'outside-link.md'))
    ])
  }

  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  await agent.getByRole('button', { name: '打开本地文件夹' }).click()
  const registration = page.getByRole('dialog', { name: '打开本地文件夹' })
  await registration.getByLabel('项目名称').fill('Agent 项目目录')
  await registration.getByLabel('本地文件夹').fill(root)
  expect((await workbench.get('/api/v1/testing/snapshot')).projects).toEqual([])
  await registration.getByRole('button', { name: '添加并打开' }).click()
  await expect(registration).toBeHidden()
  const [space] = await workbench.get('/api/v1/settings/workspaces')
  const {
    projects: [project]
  } = await workbench.get('/api/v1/testing/snapshot')
  expect(project).toMatchObject({ name: 'Agent 项目目录', workspaceId: space.id, environments: [] })
  const manifest = join(workbench.directory, 'test', project.directory, 'project.json')
  expect(JSON.parse(await readFile(manifest, 'utf8'))).toEqual({
    id: project.id,
    name: project.name
  })
  await page.getByRole('button', { name: 'AI 测试', exact: true }).click()
  const sidebar = page.getByRole('navigation', { name: 'AI 测试导航' })
  await expect(sidebar.getByRole('button', { name: 'Agent 项目目录', exact: true })).toBeVisible()

  const projectURL = workbench.url + '/?workspace=testing&section=projects&project=' + project.id
  await page.goto(projectURL)
  await page.getByRole('button', { name: '配置运行环境' }).click()
  const settings = page.getByRole('dialog', { name: '项目与环境设置' })
  const selector = settings.getByLabel('关联工作空间')
  await expect(settings.getByText(space.root, { exact: true })).toBeVisible()
  await expect(selector).toHaveValue(space.id)
  await settings.getByRole('button', { name: '添加测试环境' }).click()
  await settings.getByLabel('环境名称').fill('QA')
  await settings.getByLabel('测试地址').fill(workbench.url)
  await settings.getByRole('button', { name: '保存项目与环境' }).click()
  await expect(settings).toBeHidden()
  const {
    projects: [saved]
  } = await workbench.get('/api/v1/testing/snapshot')
  expect(saved.workspaceId).toBe(space.id)
  const task = await put(workbench, '/api/v1/testing/tasks', {
    projectId: saved.id,
    name: '工作空间需求验收',
    environmentId: saved.environments[0].id,
    requirements: []
  })

  const taskURL =
    workbench.url + '/?workspace=testing&section=task&project=' + saved.id + '&detail=' + task.id
  await page.goto(taskURL)
  await page.getByRole('button', { name: '导入需求目录' }).click()
  const dialog = page.getByRole('dialog', { name: '导入需求目录与原型图' })
  await expect(dialog.getByLabel('需求目录', { exact: true })).toBeAttached()
  await dialog.getByRole('button', { name: '从关联工作空间选择' }).click()
  const browser = dialog.getByRole('region', { name: '工作空间子目录' })
  await expect(browser.getByRole('button', { name: '选择此子目录' })).toBeDisabled()
  await expect(browser.getByRole('button', { name: 'outside-link' })).toHaveCount(0)
  await browser.getByRole('button', { name: 'docs', exact: true }).click()
  await browser.getByRole('button', { name: '上一级' }).click()
  await browser.getByRole('button', { name: 'docs', exact: true }).click()
  await browser.getByRole('button', { name: 'specs', exact: true }).click()
  await expect(browser.getByText('Agent 项目目录 / docs/specs')).toBeVisible()
  await page.screenshot({ path: info.outputPath('testing-workspace-directory.png') })
  await browser.getByRole('button', { name: '选择此子目录' }).click()
  await expect(dialog.getByText('已选子目录：docs/specs')).toBeVisible()
  const {
    tasks: [before]
  } = await workbench.get('/api/v1/testing/snapshot')
  expect(before.materials ?? []).toEqual([])
  await dialog.getByRole('button', { name: '导入资料' }).click()
  await expect(page.getByText('docs/specs/rules.md', { exact: true })).toBeVisible()
  const {
    tasks: [imported]
  } = await workbench.get('/api/v1/testing/snapshot')
  expect(imported.materials.map(({ name }) => name)).toEqual(['docs/specs/rules.md'])
  const [material] = imported.materials
  const copy = join(workbench.directory, 'test', saved.directory, 'materials', task.id, material.id)
  expect(await readFile(join(copy, 'docs', 'specs', 'rules.md'), 'utf8')).toBe(original)
  expect(await readFile(source, 'utf8')).toBe(original)
  const expectedFiles =
    process.platform === 'win32'
      ? ['.private.md', 'rules.md']
      : ['.private.md', 'outside-link.md', 'rules.md']
  expect((await readdir(specs)).sort()).toEqual(expectedFiles)

  await page.goto(projectURL)
  await page.getByRole('button', { name: '配置运行环境' }).click()
  await expect(selector).toHaveValue(space.id)
  await selector.selectOption('')
  await settings.getByRole('button', { name: '保存项目与环境' }).click()
  await expect(settings).toBeHidden()
  const {
    projects: [cleared]
  } = await workbench.get('/api/v1/testing/snapshot')
  expect(cleared.workspaceId).toBeUndefined()
  expect(cleared.directory).toBe(saved.directory)
  await page.getByRole('button', { name: '配置运行环境' }).click()
  await selector.selectOption({ label: 'Agent 项目目录' })
  await settings.getByRole('button', { name: '保存项目与环境' }).click()
  await expect(settings).toBeHidden()
  expect((await workbench.get('/api/v1/testing/snapshot')).projects).toMatchObject([
    { id: saved.id, workspaceId: space.id, directory: saved.directory }
  ])

  await page.goto(taskURL)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const global = page.getByRole('main', { name: '设置', exact: true })
  await global.getByRole('button', { name: '外观', exact: true }).click()
  await global.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await global.getByRole('button', { name: '浅色', exact: true }).click()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'AI 测试', exact: true })
    .click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: '导入需求目录' }).click()
  await dialog.getByRole('button', { name: '从关联工作空间选择' }).click()
  await expect(browser.getByRole('button', { name: 'docs', exact: true })).toBeVisible()
  await expect.poll(() => page.locator('body').evaluate((body) => body.scrollWidth)).toBe(390)
  await page.screenshot({ path: info.outputPath('testing-workspace-directory-mobile.png') })
})

test('测试任务从真实目录导入 Markdown 与原型图，保留部分失败、来源和确认版本', async ({
  page,
  workbench
}, info) => {
  const directory = join(workbench.directory, 'materials')
  // 复现真实原型被错误命名为 PNG 的项目资料。
  await page.setContent('<main>站点后台原型</main>')
  const prototype = await page.screenshot({ type: 'jpeg' })
  await mkdir(directory)
  await Promise.all([
    writeFile(join(directory, 'rules.md'), '# 验收\n\n订单取消后保留支付时间。\n'),
    writeFile(join(directory, 'conflict.md'), '# 退款\n\n退款期间必须显示关闭按钮。\n'),
    writeFile(join(directory, 'prototype.png'), prototype),
    writeFile(join(directory, 'unreadable.png'), 'invalid')
  ])
  const project = await put(workbench, '/api/v1/testing/projects', {
    id: '',
    revision: 0,
    name: '资料验收项目',
    description: '',
    environments: [
      {
        id: '',
        name: '资料 QA',
        url: workbench.url,
        version: 'fixture',
        account: '',
        conditions: ''
      }
    ]
  })
  const task = await put(workbench, '/api/v1/testing/tasks', {
    id: '',
    projectId: project.id,
    name: '原型与规则验收',
    environmentId: project.environments[0].id,
    revision: 0,
    requirements: []
  })
  const path = '/?workspace=testing&section=task&project=' + project.id + '&detail=' + task.id
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(workbench.url + path)
  await page.getByRole('button', { name: '导入需求目录' }).click()
  const dialog = page.getByRole('dialog', { name: '导入需求目录与原型图' })
  await dialog.getByLabel('需求目录', { exact: true }).setInputFiles(directory)
  await expect(dialog.getByText('已选 4 份资料。', { exact: false })).toBeVisible()
  await page.screenshot({
    path: info.outputPath('testing-material-dialog.png'),
    animations: 'disabled'
  })
  await dialog.getByRole('button', { name: '导入资料' }).click()
  // 导入弹窗关闭动画期间也会显示文件名，只核对已落库的资料及对应失败原因。
  const unreadable = page.locator('.testing-panel-row').filter({
    has: page.getByText('materials/unreadable.png', { exact: true })
  })
  await expect(unreadable).toBeVisible()
  await expect(unreadable.getByText('原型图须为有效的 PNG、JPEG 或 GIF')).toBeVisible()
  await expect(page.getByText('订单取消后保留支付时间。', { exact: true }).first()).toBeVisible({
    timeout: 20000
  })
  const candidate = page
    .locator('section')
    .filter({ has: page.getByText('是否要求展示确认区？', { exact: true }) })
    .filter({ has: page.getByRole('button', { name: '核对规则' }) })
    .last()
  await expect(candidate.getByText('待确认', { exact: true })).toBeVisible({
    timeout: 20000
  })
  await expect(page.getByText('退款期间必须显示关闭按钮。', { exact: true }).first()).toBeVisible({
    timeout: 20000
  })
  const {
    tasks: [analyzed]
  } = await workbench.get('/api/v1/testing/snapshot')
  expect(analyzed.revision).toBe(1)
  expect(analyzed.requirements).toEqual(
    expect.arrayContaining([
      expect.objectContaining({
        materialName: 'materials/rules.md',
        materialLine: 3,
        expected: '订单取消后保留支付时间。'
      }),
      expect.objectContaining({
        materialName: 'materials/prototype.png',
        candidate: '是否要求展示确认区？',
        expected: ''
      }),
      expect.objectContaining({
        materialName: 'materials/conflict.md',
        conflictMaterialName: 'materials/prototype.png',
        candidate: '退款期间必须显示关闭按钮。',
        expected: ''
      })
    ])
  )
  const image = analyzed.materials.find(({ name }) => name === 'materials/prototype.png')
  const original = await page.request.get(
    workbench.url + '/api/v1/testing/tasks/' + task.id + '/materials/' + image.id
  )
  const materialPath = join(
    workbench.directory,
    'test',
    project.directory,
    'materials',
    task.id,
    image.id,
    image.name
  )
  expect(await readFile(materialPath)).toEqual(prototype)
  expect(original.headers()['content-type']).toBe('image/jpeg')
  expect(await original.body()).toEqual(prototype)
  await candidate.getByRole('button', { name: '核对规则' }).click()
  await candidate.getByLabel('经用户确认的验收预期').fill('提交订单前必须展示确认区')
  await candidate.getByRole('button', { name: '确认规则', exact: true }).click()
  await expect(page.getByText('需求版本 R2')).toBeVisible()
  await workbench.restart()
  await page.goto(workbench.url + path)
  await expect(
    page
      .getByRole('article', { name: '需求来源与用例收集' })
      .getByText('提交订单前必须展示确认区', { exact: true })
  ).toBeVisible()
})

test('套件接入现有 Playwright 脚本与同源测试凭据，汇总并验证原版本复测', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(65000)
  const site = await orderFixture()
  try {
    const base = '/api/v1/testing'
    const require = createRequire(import.meta.url)
    const scriptHome = join(workbench.directory, 'trusted-regression')
    const manifest = join(workbench.directory, 'testing-local.json')
    const configName = 'playwright.config.cjs'
    const specName = 'order.smoke.spec.cjs'
    await mkdir(scriptHome)
    await Promise.all([
      writeFile(
        join(scriptHome, configName),
        'module.exports = ' +
          JSON.stringify({
            testDir: '.',
            use: { browserName: 'chromium', channel: process.env.YQM_E2E_BROWSER_CHANNEL }
          })
      ),
      writeFile(
        join(scriptHome, specName),
        `
        const {test, expect} = require(${JSON.stringify(require.resolve('@playwright/test'))});
        test('existing regression smoke', async ({page}) => {
          await page.goto(process.env.YQM_TEST_BASE_URL);
          await expect(page.getByTestId('order.status')).toHaveText('待付款');
        });
      `
      ),
      writeFile(
        join(scriptHome, 'unrelated.spec.cjs'),
        `
        const {test} = require(${JSON.stringify(require.resolve('@playwright/test'))});
        test('unregistered spec', () => { throw new Error('must not run'); });
      `
      ),
      writeFile(
        manifest,
        JSON.stringify({
          scripts: {
            'order-smoke': {
              name: '既有订单脚本',
              root: scriptHome,
              config: configName,
              spec: specName,
              origins: [site.url]
            }
          },
          credentials: {
            'order-qa': {
              origin: site.url,
              username: 'phase1-fixture-reader',
              password: 'phase1-fixture-password'
            }
          }
        }),
        { mode: 0o600 }
      )
    ])
    workbench.testingLocalConfig = manifest
    await workbench.restart()
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(workbench.url + '/?workspace=testing')
    await page
      .getByTestId('testing.workbench')
      .getByRole('button', { name: '新建测试项目' })
      .click()
    const projectForm = page.getByRole('dialog', { name: '新建测试项目' })
    await projectForm.getByLabel('项目名称').fill('订单回归项目')
    await projectForm.getByLabel('环境名称').fill('订单 QA')
    await projectForm.getByLabel('部署版本').fill('qa-3')
    await projectForm.getByLabel('测试地址').fill(site.url)
    await projectForm.getByLabel('测试账号引用').selectOption('order-qa')
    await page.screenshot({
      path: info.outputPath('testing-credential-environment.png'),
      animations: 'disabled'
    })
    await projectForm.getByRole('button', { name: '保存项目与环境' }).click()
    await expect(projectForm).toBeHidden()
    const {
      projects: [project]
    } = await workbench.get(base + '/snapshot')
    expect(project.environments[0].credentialRef).toBe('order-qa')
    const projectDirectory = join(workbench.directory, 'test', project.directory)
    expect(
      JSON.parse(await readFile(join(projectDirectory, 'project.json'), 'utf8'))
    ).toMatchObject({
      id: project.id,
      name: project.name
    })
    const checking = await put(workbench, base + '/assets', {
      publish: true,
      asset: {
        id: '',
        projectId: project.id,
        revision: 0,
        kind: 'case',
        versions: [],
        draft: {
          name: '专用账号登录',
          goal: '',
          module: '订单',
          dependencies: [],
          members: [],
          steps: [
            step('打开订单', 'open', '', '/'),
            {
              ...step('账号输入', 'fill', '测试账号', '{{credential.username}}'),
              locator: 'placeholder'
            },
            {
              ...step('密码输入', 'fill', '测试密码', '{{credential.password}}'),
              locator: 'placeholder'
            },
            step('登录验证', 'click', 'test.submit'),
            step('校验登录', 'text_equals', 'test.result', '测试登录成功')
          ]
        }
      }
    })
    await page.goto(workbench.url + '/?workspace=testing&section=suites&project=' + project.id)
    await page.getByRole('button', { name: '新建回归套件' }).click()
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main.getByLabel('名称', { exact: true }).fill('一期混合回归')
    await main.getByRole('button', { name: '添加环节' }).click()
    const member = page.getByRole('dialog', { name: '环节与套件成员' })
    await member.getByRole('button', { name: 'Playwright 脚本' }).click()
    await member.getByLabel('已登记脚本').selectOption({ label: '既有订单脚本' })
    await member.getByLabel('模块', { exact: true }).fill('订单')
    await page.screenshot({
      path: info.outputPath('testing-playwright-member.png'),
      animations: 'disabled'
    })
    await member.getByRole('button', { name: '保存环节' }).click()
    await expect(member).toBeHidden()
    await main.getByRole('button', { name: '添加环节' }).click()
    await member.getByLabel('引用资产').selectOption(checking.id)
    await member.getByRole('button', { name: '保存环节' }).click()
    await main.getByRole('button', { name: '保存套件' }).click()
    const path = base + '/snapshot'
    await expect
      .poll(async () =>
        (await workbench.get(path)).assets.some(
          ({ kind, current }) => kind === 'suite' && !!current
        )
      )
      .toBe(true)
    const { assets } = await workbench.get(path)
    const suite = assets.find(({ kind }) => kind === 'suite')
    const start = {
      projectId: project.id,
      environmentId: project.environments[0].id,
      assetId: suite.id,
      version: 0,
      current: true,
      viewport: 'desktop',
      parameters: {},
      trace: true
    }
    const saved = await put(workbench, base + '/runs', { start }, 'POST')
    const reportPath = base + '/runs/' + saved.id
    await expect
      .poll(async () => (await workbench.get(reportPath)).status, {
        timeout: 25000
      })
      .toMatch(/^(passed|failed|blocked|canceled)$/)
    const result = await workbench.get(reportPath)
    expect(result.status, JSON.stringify({ error: result.error, results: result.results })).toBe(
      'passed'
    )
    expect(result.batches.map(({ name }) => name)).toEqual(['既有订单脚本', '专用账号登录'])
    const archivedReport = join(projectDirectory, 'runs', saved.id, 'report.json')
    await expect
      .poll(async () => JSON.parse(await readFile(archivedReport, 'utf8').catch(() => '{}')).status)
      .toBe('passed')
    const registered = join(
      projectDirectory,
      'playwright',
      'registered',
      result.batches[0].assetId + '.json'
    )
    expect(JSON.parse(await readFile(registered, 'utf8')).draft.script.id).toBe('order-smoke')
    expect(JSON.stringify(result)).toContain('Playwright 通过 1，失败 0')
    expect(JSON.stringify(result)).toContain('已填写测试凭据')
    const publicData = JSON.stringify([result, await workbench.get(path)])
    expect(publicData).not.toMatch(/phase1-fixture-(reader|password)/)
    expect(publicData).not.toContain(scriptHome)
    await page.goto(
      workbench.url +
        '/?workspace=testing&section=report&project=' +
        project.id +
        '&detail=' +
        saved.id
    )
    await expect(main.getByText('Playwright 通过 1，失败 0，不稳定 0，跳过 0')).toBeVisible()
    await expect(main.getByRole('link', { name: '浏览器轨迹' })).toHaveCount(0)
    const currentProject = await put(workbench, base + '/projects', {
      ...project,
      name: '订单回归项目（已更名）',
      environments: [
        ...project.environments,
        {
          ...project.environments[0],
          id: '',
          name: '不匹配环境',
          url: workbench.url
        }
      ]
    })
    expect(currentProject.directory).toBe(project.directory)
    const badCredential = await put(
      workbench,
      base + '/runs',
      {
        start: {
          ...start,
          assetId: checking.id,
          environmentId: currentProject.environments[1].id
        }
      },
      'POST'
    )
    await expect
      .poll(async () => (await workbench.get(base + '/runs/' + badCredential.id)).error)
      .toContain('与环境来源不匹配')
    await writeFile(join(scriptHome, specName), '// changed after publishing')
    const repeated = await put(workbench, reportPath + '/retry', {}, 'POST')
    await expect
      .poll(async () => JSON.stringify(await workbench.get(base + '/runs/' + repeated.id)), {
        timeout: 20000
      })
      .toContain('脚本版本已变化或未获准在该环境运行')
    await expect
      .poll(async () => JSON.stringify(await workbench.get(base + '/runs/' + repeated.id)), {
        timeout: 20000
      })
      .toContain('文本与预期一致')
    await expect
      .poll(async () => (await workbench.get(base + '/runs/' + repeated.id)).status)
      .toBe('blocked')
    const memberRetry = await put(
      workbench,
      base + '/runs/' + repeated.id + '/retry-member',
      { batch: 0 },
      'POST'
    )
    expect(memberRetry.batches.map(({ name }) => name)).toEqual(['既有订单脚本'])
  } finally {
    await site.close()
  }
})

test('浏览器观察显示实时画面，人工步骤在刷新后继续且不保存输入', async ({
  page,
  workbench
}, info) => {
  const server = createServer((_request, response) => {
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    response.end(`<!doctype html><html lang="zh-CN"><meta charset="utf-8">
      <h1>独立测试窗口</h1><p>在此完成本轮人工确认</p>
      <input placeholder="现场确认码">
      <button onclick="document.querySelector('[data-testid=outcome]').textContent =
        document.querySelector('input').value === 'qa-manual-624' ? '已进入后台' : '未确认'">确认进入</button>
      <p data-testid="outcome">等待人工确认</p></html>`)
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  try {
    const base = '/api/v1/testing'
    const project = await put(workbench, base + '/projects', {
      name: '实时浏览器验收',
      environments: [
        {
          name: '隔离 QA',
          url: 'http://127.0.0.1:' + server.address().port,
          version: 'fixture'
        }
      ]
    })
    const asset = await put(workbench, base + '/assets', {
      publish: true,
      asset: {
        projectId: project.id,
        kind: 'case',
        draft: {
          name: '可见的人工步骤',
          steps: [
            step('打开独立测试窗口', 'open', '', '/'),
            {
              ...step('等待用户确认', 'manual_input', '现场确认码'),
              locator: 'placeholder'
            },
            { ...step('进入后台', 'click', '确认进入'), locator: 'text' },
            step('检查进入结果', 'text_equals', 'outcome', '已进入后台')
          ]
        }
      }
    })
    const start = {
      projectId: project.id,
      environmentId: project.environments[0].id,
      assetId: asset.id,
      version: 1,
      viewport: 'desktop',
      parameters: {},
      trace: true
    }
    const run = await put(workbench, base + '/runs', { start }, 'POST')
    const address =
      workbench.url +
      '/?workspace=testing&section=report&project=' +
      project.id +
      '&detail=' +
      run.id
    await page.goto(address)
    const dialog = page.getByRole('dialog', { name: '浏览器观察' })
    const picture = dialog.getByRole('img', { name: '被测页面画面' })
    await expect(dialog.getByText('等待人工输入 · 等待用户确认')).toBeVisible({
      timeout: 15000
    })
    await expect(picture).toHaveJSProperty('complete', true)
    await expect(picture).toHaveAttribute('src', /^data:image\/jpeg;base64,/)
    await page.screenshot({
      path: info.outputPath('testing-live-browser-manual.png')
    })

    await page.reload()
    await expect(dialog.getByText('等待人工输入 · 等待用户确认')).toBeVisible({
      timeout: 12000
    })
    await dialog.getByLabel('验证码或本轮要求的现场输入').fill('qa-manual-624')
    await dialog.getByRole('button', { name: '提交并继续' }).click()
    await expect(dialog.getByText('等待人工输入 · 等待用户确认')).toHaveCount(0)
    await expect
      .poll(async () => (await workbench.get(base + '/runs/' + run.id)).status, { timeout: 15000 })
      .toBe('passed')
    const report = await workbench.get(base + '/runs/' + run.id)
    expect(report.results.map((result) => result.actual)).toContain('已完成人工输入')
    expect(report.results.map((result) => result.actual)).toContain('文本与预期一致')
    expect(JSON.stringify(report)).not.toContain('qa-manual-624')
    expect(report.traces ?? []).toHaveLength(0)

    const next = await put(workbench, base + '/runs', { start }, 'POST')
    await page.goto(address.replace(run.id, next.id))
    await expect(dialog.getByRole('button', { name: '提交并继续' })).toBeVisible({ timeout: 15000 })
    await dialog.getByRole('button', { name: '关闭', exact: true }).click()
    await page.getByRole('button', { name: '取消运行', exact: true }).click()
    await expect
      .poll(async () => (await workbench.get(base + '/runs/' + next.id)).status, { timeout: 18000 })
      .toBe('canceled')
    expect((await workbench.get(base + '/runs/' + next.id + '/live')).active).toBe(false)
  } finally {
    await new Promise((resolve) => server.close(resolve))
  }
})

test('Bot 与 Agent 从原消息确认当前测试任务并读回同一报告', async ({ page, workbench }) => {
  test.setTimeout(60000)
  const site = await orderFixture()
  try {
    const { project, task, agent } = await prepareGroupTask(workbench, site)
    await workbench.createBot('会话验收 Bot', 'codex')
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '会话验收 Bot', exact: true }).click()
    const bot = page.getByRole('region', { name: '历史对话' })
    await bot.getByRole('button', { name: '需求与测试' }).click()
    const panel = page.getByRole('complementary', { name: '需求与测试侧栏' })
    await panel.getByLabel('开发任务').selectOption({ label: task.name })
    await panel.getByRole('button', { name: '确认关联' }).click()
    await expect(panel.getByRole('heading', { name: task.name })).toBeVisible()

    const ids = []
    for (const kind of ['bot', 'agent']) {
      if (kind === 'agent') {
        await page
          .getByRole('navigation', { name: '全局悬浮导航' })
          .getByRole('button', { name: 'Agent 工作台', exact: true })
          .click()
      }
      const input = page.getByRole('textbox', {
        name: kind === 'bot' ? '消息内容' : 'Agent 消息内容',
        exact: true
      })
      await input.fill('跑一下这个测试')
      await input.press('Enter')
      const card = page.getByRole('region', { name: '会话测试运行' })
      await expect(card.getByRole('heading', { name: task.name, exact: true })).toBeVisible()
      await expect(card.getByText('会话 QA · qa-1 · 需求 R1 · 桌面视口')).toBeVisible()
      expect((await workbench.get('/api/v1/testing/snapshot')).runs).toHaveLength(ids.length)
      await card.getByLabel('orderState').fill('待付款')
      if (kind === 'bot') {
        site.deploy('qa-2')
        await card.getByRole('button', { name: '确认运行' }).click()
        await expect(card.getByRole('alert')).toContainText('环境版本未达到本次验收目标')
        expect((await workbench.get('/api/v1/testing/snapshot')).runs).toHaveLength(0)
        site.deploy('qa-1')
      }
      const accepted = page.waitForResponse(
        (response) =>
          response.url().includes('/run-previews/') &&
          response.request().method() === 'POST' &&
          response.url().endsWith('/confirm')
      )
      await card.getByRole('button', { name: '确认运行' }).click()
      const confirmed = await accepted
      expect(confirmed.status(), await confirmed.text()).toBe(202)
      const run = await confirmed.json()
      ids.push(run.id)
      const previewURL = confirmed.url().replace(/\/[^/]+\/confirm$/, '')
      const crossSite = await page.request.get(previewURL, {
        headers: { 'Sec-Fetch-Site': 'cross-site' }
      })
      expect(crossSite.status()).toBe(403)
      if (kind === 'bot') {
        const wrongSession = new URL(confirmed.url())
        wrongSession.pathname = wrongSession.pathname.replace(
          /\/conversations\/bot\/[^/]+\//,
          '/conversations/agent/' + agent.id + '/'
        )
        const wrongOwner = await page.request.post(wrongSession.href, {
          data: confirmed.request().postDataJSON()
        })
        expect(wrongOwner.status()).toBe(404)
      }
      const duplicate = await page.request.post(confirmed.url(), {
        data: confirmed.request().postDataJSON()
      })
      expect(duplicate.status()).toBe(202)
      expect((await duplicate.json()).id).toBe(run.id)
      const different = await page.request.post(confirmed.url(), {
        data: { ...confirmed.request().postDataJSON(), parameters: { orderState: '已取消' } }
      })
      expect(different.status()).toBe(409)
      await expect(card.getByRole('status')).toHaveText('通过 · 2 / 2 步', { timeout: 20000 })
      await expect(card.getByText(/当前验收.*有效通过 1 \/ 1/)).toBeVisible()
      await card.getByText('本轮步骤报告', { exact: true }).click()
      await expect(card.getByText('会话订单状态用例 · 核对本轮订单状态 · 通过')).toBeVisible()
      await expect(card.getByRole('link', { name: '查看完整报告' })).toHaveAttribute(
        'href',
        '/?detail=' + run.id + '&project=' + project.id + '&section=report&workspace=testing'
      )
    }

    await page.reload()
    const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
    await navigation.getByRole('button', { name: 'Bot', exact: true }).click()
    await page.getByRole('button', { name: '会话验收 Bot', exact: true }).click()
    const report = page.getByRole('region', { name: '会话测试运行' })
    await expect(report.getByRole('link', { name: '查看完整报告' })).toHaveAttribute(
      'href',
      new RegExp('detail=' + ids[0] + '&')
    )
    const [fullReport] = await Promise.all([
      page.waitForEvent('popup'),
      report.getByRole('link', { name: '查看完整报告' }).click()
    ])
    await expect(fullReport.getByRole('heading', { name: task.name + ' · 任务验收' })).toBeVisible()
    await fullReport.close()
    const final = await workbench.get('/api/v1/testing/snapshot')
    expect(final.runs.map(({ id }) => id).sort()).toEqual(ids.sort())
  } finally {
    await site.close()
  }
})

test('内置测试包通过受管代理向 Bot 和 Agent 的原消息投递独立运行，确认去重', async ({
  page,
  workbench
}) => {
  test.setTimeout(65000)
  const site = await orderFixture()
  try {
    const project = await put(workbench, '/api/v1/testing/projects', {
      id: '',
      revision: 0,
      name: '内置订单项目',
      environments: [{ name: '订单 QA', url: site.url, version: 'qa-1', versionPath: '/_version' }]
    })
    const environmentId = project.environments[0].id
    const task = await put(workbench, '/api/v1/testing/tasks', {
      id: '',
      projectId: project.id,
      environmentId,
      name: '内置订单任务',
      revision: 0
    })
    const asset = await put(workbench, '/api/v1/testing/assets', {
      publish: true,
      asset: {
        id: '',
        projectId: project.id,
        revision: 0,
        kind: 'case',
        versions: [],
        draft: {
          name: '订单检查',
          steps: [
            step('打开订单', 'open', '', '/'),
            step('核对状态', 'text_equals', 'order.status', '待付款')
          ]
        }
      }
    })
    const bot = await workbench.createBot('内置验收 Bot', 'codex')
    const session = crypto.randomUUID()
    await put(
      workbench,
      '/api/v1/agent/sessions',
      { id: session, provider: 'codex', workspaceId: '' },
      'POST'
    )
    await put(workbench, '/api/v1/testing/links', {
      kind: 'agent',
      sessionId: session,
      taskId: task.id,
      disabled: true
    })
    const { servers } = await workbench.get('/api/v1/settings/mcp-servers/overview')
    const server = servers.find((x) => x.transport === 'builtin')
    expect(server.check.tools).toHaveLength(17)
    expect(server.rules).toBeUndefined()
    const tools = [
      'testing_project_get',
      'testing_case_search',
      'testing_case_generate',
      'testing_job_get',
      'testing_asset_get',
      'testing_run_preview'
    ]
    await put(workbench, '/api/v2/mcp/servers/' + server.id + '/policy', {
      expectedRevision: server.revision,
      rules: Object.fromEntries(
        tools.map((name) => [
          name,
          {
            digest: server.check.digests[name],
            agent: true,
            bots: [bot],
            readOnly: name !== 'testing_case_generate'
          }
        ])
      )
    })
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '内置验收 Bot', exact: true }).click()
    const chat = page.getByRole('region', { name: '历史对话' })
    await chat.getByRole('button', { name: '需求与测试' }).click()
    const panel = page.getByRole('complementary', { name: '需求与测试侧栏' })
    await panel.getByLabel('开发任务').selectOption({ label: task.name })
    await panel.getByRole('button', { name: '确认关联' }).click()
    await expect(panel.getByRole('heading', { name: task.name })).toBeVisible()
    const ids = []
    for (const kind of ['bot', 'agent']) {
      if (kind === 'agent')
        await page
          .getByRole('navigation', { name: '全局悬浮导航' })
          .getByRole('button', { name: 'Agent 工作台', exact: true })
          .click()
      const input = page.getByRole('textbox', {
        name: kind === 'bot' ? '消息内容' : 'Agent 消息内容',
        exact: true
      })
      await input.fill(
        '$builtin:yqm-testing 内置验收夹具 ' + [project.id, environmentId, asset.id].join(' ')
      )
      await input.press('Enter')
      await page.getByRole('button', { name: '仅允许此次' }).click({ timeout: 12000 })
      const card = page.getByRole('region', { name: '会话测试运行' })
      await expect(card.getByText('订单检查', { exact: true })).toBeVisible({ timeout: 12000 })
      const snapshot = await workbench.get('/api/v1/testing/snapshot')
      expect(snapshot.runs).toHaveLength(ids.length)
      const drafts = snapshot.assets.filter((a) => a.id !== asset.id)
      expect(drafts).toHaveLength(ids.length + 1)
      expect(drafts.every((draft) => !draft.current && !draft.versions?.length)).toBeTruthy()
      if (kind === 'agent') await page.setViewportSize({ width: 390, height: 844 })
      const wait = page.waitForResponse(
        (r) => r.url().endsWith('/confirm') && r.url().includes('/run-previews/')
      )
      await card.getByRole('button', { name: '确认运行' }).click()
      const response = await wait
      expect(response.status(), await response.text()).toBe(202)
      const run = await response.json()
      ids.push(run.id)
      const duplicate = await page.request.post(response.url(), {
        data: response.request().postDataJSON()
      })
      expect((await duplicate.json()).id).toBe(run.id)
      await expect(card.getByRole('status')).toContainText('通过', { timeout: 15000 })
      await expect(card.getByRole('link', { name: '查看完整报告' })).toHaveAttribute(
        'href',
        run.reportPath
      )
    }
    await workbench.restart()
    const audit = await workbench.get('/api/v2/mcp/calls?server=' + server.id)
    expect(audit.filter((entry) => entry.phase === 'succeeded').length).toBeGreaterThanOrEqual(12)
    expect(JSON.stringify(audit)).not.toContain('核对订单状态')
    expect((await workbench.get('/api/v1/testing/snapshot')).runs.map((x) => x.id).sort()).toEqual(
      ids.sort()
    )
    expect(
      (await workbench.get('/api/v2/skills')).filter((x) => x.origin === 'builtin')
    ).toHaveLength(1)
  } finally {
    site.close()
  }
})

/** 通过真实接口登记会话验收用例及已确认规则。
 * @param workbench 隔离的本地服务。
 * @param site 模拟部署环境。
 * @returns 已保存的任务、规则和会话引用，接口失败时终止测试。
 */
async function prepareGroupTask(workbench, site) {
  const project = await put(workbench, '/api/v1/testing/projects', {
    id: '',
    revision: 0,
    name: '会话验收项目',
    environments: [{ name: '会话 QA', url: site.url, version: 'qa-1', versionPath: '/_version' }]
  })
  const task = await put(workbench, '/api/v1/testing/tasks', {
    id: '',
    projectId: project.id,
    environmentId: project.environments[0].id,
    name: '会话订单验收',
    revision: 0
  })
  const asset = await put(workbench, '/api/v1/testing/assets', {
    publish: true,
    asset: {
      id: '',
      projectId: project.id,
      revision: 0,
      kind: 'case',
      versions: [],
      draft: {
        name: '会话订单状态用例',
        goal: '订单页面显示指定状态',
        steps: [
          step('打开订单页面', 'open', '', '/'),
          step('核对本轮订单状态', 'text_equals', 'order.status', '{{orderState}}')
        ]
      }
    }
  })
  const agent = { id: crypto.randomUUID(), provider: 'codex', workspaceId: '' }
  await put(workbench, '/api/v1/agent/sessions', agent, 'POST')
  await put(workbench, '/api/v1/testing/links', {
    kind: 'agent',
    sessionId: agent.id,
    taskId: task.id,
    disabled: true
  })
  const taskPath = '/api/v1/testing/tasks/' + task.id
  await put(
    workbench,
    taskPath + '/requirements',
    {
      kind: 'agent',
      sessionId: agent.id,
      source: '订单页面显示指定状态',
      expected: asset.draft.goal
    },
    'POST'
  )
  await expect
    .poll(async () => (await workbench.get(taskPath + '/acceptance')).items[0]?.requirement.assetId)
    .toBe(asset.id)
  const { requirement } = (await workbench.get(taskPath + '/acceptance')).items[0]
  await put(workbench, taskPath + '/requirements/' + requirement.id + '/verification', {
    assetId: asset.id,
    version: 1,
    revision: 0,
    ruleRevision: requirement.coverageRevision,
    steps: [1]
  })

  return { project, task, agent }
}

test('群协作验收按主任务派发，核对部署后交接缺陷并在新版本复测', async ({ page, workbench }) => {
  test.setTimeout(110000)
  page.setDefaultTimeout(8500)
  const site = await orderFixture()
  try {
    const { project, task } = await prepareGroupTask(workbench, site)
    const dev = await workbench.createBot('修复助手', 'codex')
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '新增 Bot' }).click()
    await page.getByRole('menuitem', { name: '从模板新建 Bot' }).click()
    const templates = page.getByRole('dialog', { name: 'Bot 模板' })
    await templates.getByLabel('搜索模板').fill('AI 测试工程师')
    await templates.locator('.bot-template-row').filter({ hasText: 'AI 测试工程师' }).click()
    await templates.getByRole('button', { name: '使用模板' }).click()
    const create = page.getByRole('dialog', { name: '新建 Bot' })
    await create.getByRole('textbox', { name: 'Bot 名称' }).fill('验收助手')
    await create.getByRole('button', { name: '创建 Bot', exact: true }).click()
    await expect(page.getByRole('button', { name: '验收助手', exact: true })).toBeVisible()
    const tester = (await workbench.get('/api/v1/bots')).catalog.find(
      (item) => item.name === '验收助手'
    ).id
    const res = await fetch(workbench.url + '/api/v1/bots', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        kind: 'group',
        name: '订单验证群',
        provider: 'codex',
        avatar: 'research',
        members: [dev, tester],
        instructions: '',
        directory: ''
      })
    })
    expect(res.status, await res.text()).toBe(204)
    const group = (await workbench.get('/api/v1/bots')).catalog.find(
      (i) => i.name === '订单验证群'
    ).id
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '订单验证群', exact: true }).click()
    await page.getByRole('button', { name: '需求与测试', exact: true }).click()
    const panel = page.getByRole('complementary', { name: '需求与测试侧栏' })
    await panel.getByLabel('开发任务').selectOption({ label: task.name })
    await panel.getByRole('button', { name: '确认关联' }).click()
    await panel.getByText('主 Bot 协作验收', { exact: true }).click()
    await panel.getByRole('combobox', { name: '开发成员', exact: true }).selectOption(dev)
    await panel.getByRole('combobox', { name: '测试成员', exact: true }).selectOption(tester)
    await panel.getByLabel('批准分享到群的需求').fill('核对订单状态')
    const start = panel.getByRole('button', { name: '确认分享并派发' })
    await start.click()
    await expect(panel.getByText(/请核对会话关联/)).toBeVisible()
    const server = (await workbench.get('/api/v1/settings/mcp-servers/overview')).servers.find(
      (x) => x.transport === 'builtin'
    )
    await put(workbench, '/api/v2/mcp/servers/' + server.id + '/policy', {
      expectedRevision: server.revision,
      rules: Object.fromEntries(
        ['testing_project_get', 'testing_run_preview'].map((name) => [
          name,
          { digest: server.check.digests[name], bots: [tester], groups: [group], readOnly: true }
        ])
      )
    })
    const accepted = page.waitForResponse(
      (r) => r.url().endsWith('/handoffs') && r.request().postDataJSON().action === 'begin'
    )
    await start.click()
    const response = await accepted
    expect(response.ok(), await response.text()).toBe(true)
    const state = await response.json()
    const path = '/api/v1/testing/handoffs'
    /** 重读已落库的交接，断线不触发重派。
     * @returns 当前协作。
     */
    const read = () =>
      put(
        workbench,
        path,
        {
          action: 'read',
          groupId: group,
          conversationId: state.conversationId,
          testTaskId: task.id
        },
        'POST'
      )
    const confirm = panel.getByRole('button', { name: '核对部署并确认验收' })
    await expect(confirm).toBeVisible({ timeout: 22000 })
    expect((await read()).jobs.every((j) => j.graphRunId && j.nodeId && j.attemptId)).toBe(true)
    await panel.getByLabel('orderState').fill('已取消')
    const toggle = panel.getByText('主 Bot 协作验收', { exact: true })
    await toggle.click()
    await expect(confirm).toBeHidden()
    await toggle.click()
    await expect(panel.getByLabel('orderState')).toHaveValue('已取消')
    await expect(panel.getByText(/已派发修复 0\/1 次/)).toBeVisible()
    site.deploy('qa-wrong')
    await confirm.click()
    await expect(panel.getByRole('alert').first()).toBeVisible()
    expect((await read()).testRunId).toBe('')
    site.deploy('qa-1')
    await confirm.click()
    const repair = panel.getByRole('button', { name: '确认分享到群并交给开发' })
    await expect(repair).toBeVisible({ timeout: 23000 })
    const before = await read()
    expect(before.share).not.toMatch(/已取消|待付款/)
    await repair.click()
    await expect(confirm).toBeVisible({ timeout: 22000 })
    await panel.getByLabel('orderState').fill('已取消')
    await confirm.click()
    await expect(panel.getByText(/修复后请先核对/)).toBeVisible()
    site.deploy('qa-2')
    site.orderState('已取消')
    await put(workbench, '/api/v1/testing/projects', {
      ...project,
      environments: project.environments.map((e) => ({ ...e, version: 'qa-2' }))
    })
    await expect(panel.getByText(/会话 QA.*qa-2/)).toBeVisible({ timeout: 10000 })
    await panel.getByLabel('orderState').fill('已取消')
    await confirm.click()
    await expect(panel.getByText(/当前部署全部验收通过/)).toBeVisible({ timeout: 20000 })
    const after = await read()
    expect(after.previousRunId).toBe(before.testRunId)
    expect((await workbench.get('/api/v1/testing/runs/' + after.testRunId)).previous).toBe(
      before.testRunId
    )
    await workbench.restart()
    expect((await read()).testRunId).toBe(after.testRunId)
    await expect.poll(async () => (await read()).receiptPending ?? false).toBe(false)
    const main = await workbench.get('/api/v2/conversations/main-bot/snapshot')
    const receipts = main.messages.filter((m) =>
      m.text?.includes('群协作验收 · 当前部署全部验收通过')
    )
    expect(receipts).toHaveLength(1)
    expect(receipts[0].text).toContain(after.testRunId)
  } finally {
    await site.close()
  }
})
