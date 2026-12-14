import { createServer } from 'node:http'
import { expect, test } from './workbench.mjs'

/**
 * 启动无测试标识的独立供应商门户，工作台只知道地址和正常登录流程。
 * @returns {Promise<{url: string, close: Function, change: Function, expire: Function}>} 夹具地址与受控改版入口。
 */
async function portal() {
  let modified = false
  let expired = false
  const loginHTML = `<main><h1>供应商门户</h1><form method="post" action="/login"><label style="position:absolute;left:36px;top:75px">验收账号<input name="user" style="display:block;width:230px;height:30px"></label><label style="position:absolute;left:36px;top:145px">密码<input type="password" name="password" style="display:block;width:230px;height:30px"></label><label style="position:absolute;left:36px;top:215px">验证码<input autocomplete="one-time-code" name="otp" style="display:block;width:230px;height:30px"></label><button style="position:absolute;left:36px;top:292px;width:140px;height:40px">登录</button></form></main>`
  const server = createServer(async (request, response) => {
    const path = new URL(request.url, 'http://127.0.0.1').pathname
    if (request.method === 'POST' && path === '/login') {
      const chunks = []
      for await (const chunk of request) chunks.push(chunk)
      const values = new URLSearchParams(Buffer.concat(chunks).toString())
      if (
        values.get('user') === 'phase2-reader' &&
        values.get('password') === 'phase2-example-password' &&
        values.get('otp') === '836410'
      ) {
        expired = false
        response.writeHead(303, {
          Location: '/orders',
          'Set-Cookie': 'portal=fixture-session; HttpOnly; SameSite=Strict; Path=/'
        })
      } else response.writeHead(401, { 'Content-Type': 'text/html; charset=utf-8' })
      response.end(loginHTML)
      return
    }
    if (
      path === '/orders' &&
      (expired || !request.headers.cookie?.includes('portal=fixture-session'))
    ) {
      response.writeHead(303, { Location: '/login' })
      response.end()
      return
    }
    response.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' })
    if (path === '/login') {
      response.end(loginHTML)
      return
    }
    if (path === '/legacy') {
      response.end('<main><h1 data-testid="legacy.heading">一期兼容页面</h1></main>')
      return
    }
    if (path === '/framed') {
      response.end(
        '<main><a href="/details" target="_blank">打开明细</a><iframe src="/orders-frame" style="position:absolute;left:24px;top:120px;width:540px;height:320px" title="订单框架"></iframe></main>'
      )
      return
    }
    if (path === '/orders-frame') {
      response.end(
        '<button style="position:absolute;left:35px;top:45px;width:120px;height:40px" onclick="document.querySelector(\'h2\').textContent=\'框架操作通过\'">框架按钮</button><h2>尚未操作</h2>'
      )
      return
    }
    if (path === '/details') {
      await new Promise((resolve) => setTimeout(resolve, 260))
      response.end('<h1>订单明细</h1>')
      return
    }
    const word = modified ? '搜索订单' : '查询'
    const filter = `<section aria-label="订单筛选区" style="position:absolute;left:36px;top:75px;width:360px;height:170px;background:#edf2f9;padding:10px"><h2>订单筛选</h2><label>订单号<input name="number" style="display:block;width:210px;height:28px"></label><button data-operation="filter" style="position:absolute;left:236px;top:107px;width:100px;height:35px">${word}</button></section>`
    const other =
      '<section aria-label="其他查询区" style="position:absolute;left:500px;top:75px;width:210px"><h2>其他业务</h2><button style="width:90px;height:32px">查询</button></section>'
    response.end(
      `<main><h1>供应商门户</h1><div id="panels">${modified ? other + filter : filter + other}</div><button aria-label="停用按钮" disabled style="position:absolute;left:480px;top:285px">不可执行</button><div style="position:absolute;top:350px;left:480px"><button>重复目标</button><button>重复目标</button></div><button aria-label="准备页面" style="position:absolute;left:36px;top:285px;width:140px;height:40px">准备页面</button><h2 id="result" style="position:absolute;left:36px;top:385px">等待查询</h2></main><script>document.querySelector('[data-operation=filter]').addEventListener('click',()=>{const value=document.querySelector('[name=number]').value;if(value==='PT-2048'){const panels=document.querySelector('#panels');panels.prepend(panels.lastElementChild);document.querySelector('#result').textContent='订单已查询'}})</script>`
    )
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  return {
    url: `http://127.0.0.1:${server.address().port}/orders`,
    close: () => new Promise((resolve) => server.close(resolve)),
    change: () => {
      modified = true
    },
    expire: () => {
      expired = true
    }
  }
}

/** 点击实时浏览器图中已知业务控件坐标并等待工位收到回执。
 * @param {object} dialog 工作台浏览器窗口。
 * @param {number} x 被测视口横坐标。
 * @param {number} y 被测视口纵坐标。
 */
async function point(dialog, x, y) {
  const canvas = dialog.getByRole('button', { name: '受控浏览器画面' })
  await expect(canvas).toBeVisible({ timeout: 12000 })
  await expect(canvas).toHaveAttribute('aria-busy', 'false', { timeout: 12000 })
  const bounds = await canvas.boundingBox()
  await canvas.click({ position: { x: (x * bounds.width) / 1440, y: (y * bounds.height) / 900 } })
  await expect(canvas).toHaveAttribute('aria-busy', 'false', { timeout: 15000 })
}

/** 在受控 Chromium 填写已选的控件。
 * @param {object} dialog 浏览器窗口。
 * @param {string} value 一次性现场数据。
 */
async function fill(dialog, value) {
  await dialog.getByLabel('选中控件的现场输入').fill(value)
  await dialog.getByRole('button', { name: '填入选中控件' }).click()
  await expect(dialog.getByRole('button', { name: '受控浏览器画面' })).toHaveAttribute(
    'aria-busy',
    'false'
  )
}

/** 经已挂载的本机 API 组装诊断与套件夹具。
 * @param {object} page 工作台浏览器页。
 * @param {string} path API 路径。
 * @param {object} data 夹具。
 * @param {string} [method] HTTP 方法。
 * @returns {Promise<object>} 已确认响应。
 */
async function write(page, path, data, method = 'PUT') {
  const response = await page.request.fetch(new URL('/api/v1/testing/' + path, page.url()).href, {
    method,
    data
  })
  expect(response.ok(), await response.text()).toBe(true)
  return response.json()
}

/** 等待运行回到终态，获取冻结的真实步骤结果。
 * @param {object} workbench 隔离服务。
 * @param {string} id 运行身份。
 * @returns {Promise<object>} 已完成报告。
 */
async function settled(workbench, id) {
  await expect
    .poll(async () => (await workbench.get('/api/v1/testing/runs/' + id)).finished, {
      timeout: 35000
    })
    .toBeTruthy()
  return workbench.get('/api/v1/testing/runs/' + id)
}

/** 在 Chromium 中核对按钮图标的可访问性、几何尺寸和主题前景。
 * @param {import('@playwright/test').Locator} button 通过可访问名称获取的按钮。
 * @param {string} name 预期素材名，包括使用两条竖线的暂停图标。
 */
async function expectActionIcon(button, name) {
  const icon = button.locator('[data-action-icon]')
  await expect(icon).toBeVisible()
  await expect(icon).toHaveAttribute('data-action-icon', name)
  await expect(icon).toHaveAttribute('aria-hidden', 'true')
  await expect(icon).toHaveCSS('width', '16px')
  await expect(icon).toHaveCSS('height', '16px')
  await expect(button).toHaveCSS('gap', '4px')
  const foreground = await button.evaluate((element) => getComputedStyle(element).color)
  if (name === 'pause') {
    const strokes = await icon.evaluate((element) =>
      ['::before', '::after'].map((pseudo) => {
        const { width, height, backgroundColor } = getComputedStyle(element, pseudo)
        return [width, height, backgroundColor]
      })
    )
    expect(strokes).toEqual(Array(2).fill(['1.5px', '9px', foreground]))
    return
  }
  await expect(icon).toHaveCSS('background-color', foreground)
  await expect(icon).toHaveCSS('mask-image', /^url\(/)
}

test('外部 Web 接入后人工登录、录制、修订、复测并与旧用例混跑', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(160000)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.emulateMedia({ colorScheme: 'dark' })
  const site = await portal()
  try {
    await page.goto(workbench.url + '/?workspace=testing&section=projects')
    await page.getByRole('button', { name: '接入无法修改源码的 Web 项目' }).click()
    await page.getByLabel('项目名称').fill('供应商门户')
    await page.getByLabel('环境名称').fill('联调验收')
    await page.getByLabel('测试地址').fill(site.url)
    const checkConnection = page.getByRole('button', { name: '检查连接', exact: true })
    await expectActionIcon(checkConnection, 'checkConnection')
    await checkConnection.click()
    await expect(page.getByText('地址可访问 · 待登录', { exact: true })).toBeVisible()
    await page.screenshot({
      path: info.outputPath('external-project-dark.png'),
      animations: 'disabled'
    })
    const saveProject = page.getByRole('button', { name: '保存并进入用例库' })
    await expectActionIcon(saveProject, 'save')
    await saveProject.click()
    const startRecording = page.getByRole('button', { name: '录制用例', exact: true })
    await expectActionIcon(startRecording, 'record')
    await startRecording.click()
    const dialog = page.getByRole('dialog', { name: '浏览器录制', exact: true })
    await dialog.getByRole('button', { name: '打开受控浏览器' }).click()
    await expect(dialog.getByText('等待手动登录')).toBeVisible({ timeout: 20000 })
    const projects = await workbench.get('/api/v1/testing/snapshot')
    const recordingsPath = '/api/v1/testing/recordings?project=' + projects.projects[0].id
    const activeRecording = await workbench.get(recordingsPath)
    expect(activeRecording).toHaveLength(1)
    await page.reload()
    await startRecording.click()
    await dialog.getByRole('button', { name: '打开受控浏览器' }).click()
    await expect(dialog.getByText('等待手动登录')).toBeVisible({ timeout: 20000 })
    expect(await workbench.get(recordingsPath)).toEqual(activeRecording)
    await point(dialog, 90, 110)
    await fill(dialog, 'phase2-reader')
    await point(dialog, 90, 180)
    await fill(dialog, 'phase2-example-password')
    await point(dialog, 90, 250)
    await fill(dialog, '836410')
    await point(dialog, 90, 310)
    const confirmLogin = dialog.getByRole('button', { name: '完成登录并开始录制' })
    await expectActionIcon(confirmLogin, 'login')
    await confirmLogin.click()
    const recorded = dialog.getByRole('list', { name: '已记录步骤' })
    await expect(recorded.getByRole('listitem')).toHaveCount(1)
    const pause = dialog.getByRole('button', { name: '暂停录制', exact: true })
    await expectActionIcon(pause, 'pause')
    await pause.click()
    await expect(dialog.getByText('录制已暂停，可继续在浏览器准备页面。')).toBeVisible()
    await point(dialog, 90, 304)
    await expect(recorded.getByRole('listitem')).toHaveCount(1)
    const resume = dialog.getByRole('button', { name: '继续录制', exact: true })
    await expectActionIcon(resume, 'play')
    await resume.click()
    await point(dialog, 90, 175)
    await fill(dialog, 'PT-2048')
    await expect(recorded.getByText(/输入 订单号/)).toBeVisible()
    await point(dialog, 312, 200)
    await expect(recorded.getByText(/点击 查询/)).toBeVisible()
    const addAssertion = dialog.getByRole('button', { name: '添加断言', exact: true })
    await expectActionIcon(addAssertion, 'add')
    await addAssertion.click()
    await point(dialog, 102, 420)
    await expect(dialog.getByRole('button', { name: /角色与名称 · 订单已查询/ })).toBeVisible()
    await dialog.getByLabel('断言方式').selectOption('text_equals')
    await dialog.getByLabel('预期文本').fill('订单已查询')
    await dialog.getByRole('button', { name: '确认并添加断言' }).click()
    await expect(recorded.getByRole('listitem')).toHaveCount(4)
    await page.screenshot({
      path: info.outputPath('external-recording-dark.png'),
      animations: 'disabled'
    })
    const finish = dialog.getByRole('button', { name: '结束并生成草稿' })
    await expectActionIcon(finish, 'stop')
    await finish.click()
    await expect(page.getByRole('heading', { name: '浏览器录制用例' })).toBeVisible()
    const snapshot = await workbench.get('/api/v1/testing/snapshot')
    const [asset] = snapshot.assets
    const [project] = snapshot.projects
    const [env] = project.environments
    expect(asset.draft.steps).toMatchObject([
      { action: 'open', value: '/orders' },
      { action: 'fill', locator: 'label', target: '订单号', value: '{{input1}}' },
      { action: 'click', locator: 'role', role: 'button', target: '查询', scope: '订单筛选区' },
      { action: 'text_equals', value: '订单已查询' }
    ])
    expect(JSON.stringify(snapshot)).not.toMatch(
      /phase2-reader|phase2-example-password|836410|fixture-session/
    )
    const main = page.getByRole('main', { name: 'AI 测试工作台' })
    await main
      .getByRole('button', { name: /试跑草稿|试跑用例|试跑/, exact: false })
      .first()
      .click()
    const runSettings = page.getByRole('dialog', { name: '运行设置' })
    await runSettings.getByLabel('本轮输入').fill('input1=PT-2048')
    const startRun = runSettings.getByRole('button', { name: '开始运行' })
    await expectActionIcon(startRun, 'play')
    await startRun.click()
    const publish = main.getByRole('button', { name: '保存为当前用例' })
    await expect(publish).toBeVisible({ timeout: 25000 })
    await expectActionIcon(publish, 'save')
    await publish.click()
    await expect(main.getByText('已保存用例 浏览器录制用例')).toBeVisible()
    const runInput = {
      projectId: project.id,
      environmentId: env.id,
      assetId: asset.id,
      version: 0,
      current: true,
      viewport: 'desktop',
      parameters: { input1: 'PT-2048' }
    }
    site.change()
    const failed = await write(page, 'runs', { start: runInput }, 'POST')
    const failure = await settled(workbench, failed.id)
    expect(failure.results[2]).toMatchObject({
      status: 'failed',
      actual: '未找到定位目标',
      diagnostic: { issue: 'not_found', count: 0 }
    })
    expect(failure.results[2].artifact).toBeTruthy()
    await page.goto(
      workbench.url + `/?workspace=testing&section=report&project=${project.id}&detail=${failed.id}`
    )
    await expect(main.getByText('未找到目标 · 点击 查询')).toBeVisible()
    const pick = main.getByRole('button', { name: '重新点选定位', exact: true }).first()
    await expectActionIcon(pick, 'pick')
    await pick.click()
    const repair = page.getByRole('dialog', { name: '重新点选定位' })
    await expect(repair.getByText('整个页面 → 查询')).toHaveCount(0)
    await point(repair, 310, 200)
    await repair.getByRole('button', { name: /角色与名称 · 搜索订单.*订单筛选区/ }).click()
    const verify = repair.getByRole('button', { name: '验证选择', exact: true })
    await expectActionIcon(verify, 'check')
    await verify.click()
    const saveRevision = repair.getByRole('button', { name: '保存并复测' })
    await expect(saveRevision).toBeEnabled()
    await expectActionIcon(saveRevision, 'save')
    await expect(repair.getByText('匹配 1 个 · 可操作', { exact: true })).toHaveCount(1)
    await saveRevision.click()
    await expect(main.getByText('复测通过', { exact: true })).toBeVisible({ timeout: 25000 })
    expect(
      (await workbench.get('/api/v1/testing/runs/' + failed.id)).batches[0].steps[2].target
    ).toBe('查询')
    await page.getByRole('button', { name: '设置', exact: true }).click()
    const settings = page.getByRole('main', { name: '设置', exact: true })
    await settings.getByRole('button', { name: '外观', exact: true }).click()
    await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
    await settings.getByRole('button', { name: '浅色', exact: true }).click()
    await page
      .locator('[data-global-navigation]')
      .getByRole('button', { name: 'AI 测试', exact: true })
      .click()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
    await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
    await page.setViewportSize({ width: 390, height: 844 })
    await expect.poll(() => page.locator('body').evaluate((body) => body.scrollWidth)).toBe(390)
    await expectActionIcon(main.getByRole('button', { name: '打开原运行报告' }), 'history')
    await expectActionIcon(main.getByRole('button', { name: '导出报告' }), 'download')
    await page.screenshot({
      path: info.outputPath('external-report-mobile.png'),
      animations: 'disabled'
    })

    const saved = (await workbench.get('/api/v1/testing/snapshot')).assets.find(
      ({ id }) => id === asset.id
    )
    const deprecated = await write(page, 'assets', {
      publish: true,
      asset: {
        kind: 'case',
        projectId: project.id,
        draft: {
          name: '一期 data-testid 用例',
          steps: [
            { ...asset.draft.steps[0], value: '/legacy' },
            {
              name: '按测试标识核对',
              phase: 'verify',
              action: 'visible',
              target: 'legacy.heading',
              scope: '',
              value: '',
              output: ''
            }
          ]
        }
      }
    })
    const suite = await write(page, 'assets', {
      activate: true,
      asset: {
        kind: 'suite',
        projectId: project.id,
        draft: {
          name: '混合回归',
          members: [
            { id: saved.id, version: 0 },
            { id: deprecated.id, version: 1 }
          ]
        }
      }
    })
    const mixed = await write(page, 'runs', { start: { ...runInput, assetId: suite.id } }, 'POST')
    expect(await settled(workbench, mixed.id)).toMatchObject({
      status: 'passed',
      batches: [
        { assetId: asset.id, currentRevision: saved.current.revision },
        { assetId: deprecated.id, version: 1 }
      ]
    })
    const cases = [
      {
        issue: 'multiple',
        count: 2,
        step: {
          ...asset.draft.steps[2],
          target: '重复目标',
          scope: '',
          scopeLocator: '',
          scopeRole: ''
        }
      },
      {
        issue: 'not_actionable',
        count: 1,
        step: {
          ...asset.draft.steps[2],
          target: '停用按钮',
          scope: '',
          scopeLocator: '',
          scopeRole: ''
        }
      },
      {
        issue: 'assertion_failed',
        count: 1,
        step: {
          ...asset.draft.steps[3],
          locator: 'role',
          role: 'heading',
          target: '等待查询',
          value: '其他状态'
        }
      }
    ]
    for (const { issue, count, step } of cases) {
      const candidate = await write(page, 'assets', {
        publish: true,
        asset: {
          kind: 'case',
          projectId: project.id,
          draft: { name: issue, steps: [asset.draft.steps[0], step] }
        }
      })
      const next = await write(
        page,
        'runs',
        { start: { ...runInput, assetId: candidate.id } },
        'POST'
      )
      expect((await settled(workbench, next.id)).results[1]).toMatchObject({
        status: 'failed',
        diagnostic: { issue, count }
      })
    }
    site.expire()
    const expired = await write(page, 'runs', { start: runInput }, 'POST')
    expect((await settled(workbench, expired.id)).results[0].diagnostic.issue).toBe(
      'login_required'
    )
  } finally {
    await site.close()
  }
})

test('点选同源框架并等待新标签页加载后执行语义定位', async ({ page, workbench }) => {
  const site = await portal()
  try {
    await page.goto(workbench.url)
    const project = await write(page, 'projects', {
      name: '框架和新标签',
      kind: 'external_web',
      environments: [{ name: 'QA', url: new URL('/framed', site.url).href, login: 'none' }]
    })
    const environmentId = project.environments[0].id
    const recording = await write(
      page,
      'recordings',
      { projectId: project.id, environmentId, mode: 'locator' },
      'POST'
    )
    await expect
      .poll(async () => (await workbench.get('/api/v1/testing/recordings/' + recording.id)).frame)
      .toBeTruthy()
    const pick = await write(
      page,
      `recordings/${recording.id}/control`,
      { action: 'pick', x: 90, y: 190 },
      'POST'
    )
    expect(pick.targets).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          step: expect.objectContaining({ target: '框架按钮', frames: ['/orders-frame'] })
        })
      ])
    )
    await write(page, `recordings/${recording.id}/stop`, {}, 'POST')

    const step = { phase: 'verify', value: '', output: '', scope: '' }
    const asset = await write(page, 'assets', {
      publish: true,
      asset: {
        kind: 'case',
        projectId: project.id,
        draft: {
          name: '新标签和同源框架',
          steps: [
            { ...step, name: '门户', action: 'open', target: '', value: '/framed' },
            {
              ...step,
              name: '打开新标签',
              action: 'click',
              locator: 'role',
              role: 'link',
              target: '打开明细'
            },
            {
              ...step,
              name: '等待明细加载',
              action: 'visible',
              locator: 'role',
              role: 'heading',
              target: '订单明细',
              pagePath: '/details'
            },
            {
              ...step,
              name: '点击框架内按钮',
              action: 'click',
              locator: 'role',
              role: 'button',
              target: '框架按钮',
              frames: ['/orders-frame']
            },
            {
              ...step,
              name: '框架业务结果',
              action: 'text_equals',
              locator: 'role',
              role: 'heading',
              target: '框架操作通过',
              value: '框架操作通过',
              frames: ['/orders-frame']
            }
          ]
        }
      }
    })
    const run = await write(
      page,
      'runs',
      {
        start: {
          projectId: project.id,
          environmentId,
          assetId: asset.id,
          version: 1,
          viewport: 'desktop'
        }
      },
      'POST'
    )
    const report = await settled(workbench, run.id)
    expect(report.status, JSON.stringify(report.results)).toBe('passed')
    expect(report.results[2]).toMatchObject({
      status: 'passed',
      artifact: expect.any(String),
      diagnostic: { count: 1, actionable: true }
    })
    expect(report.results[2].artifact).toBeTruthy()
  } finally {
    await site.close()
  }
})
