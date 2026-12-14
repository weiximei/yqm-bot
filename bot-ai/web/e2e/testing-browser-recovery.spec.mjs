import { createServer } from 'node:http'
import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 启动独占回环站点，记录业务页面请求以核对检测与重跑边界。
 * @returns {Promise<{url:string, requests:string[], close:Function}>} 站点地址、请求与回收入口。
 */
async function recoverySite() {
  const requests = []
  const server = createServer((request, response) => {
    if (request.url.startsWith('/order/')) requests.push(request.url)
    response.end('<!doctype html><meta charset="utf-8"><h1>订单业务现场</h1>')
  })
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  return {
    url: 'http://127.0.0.1:' + server.address().port,
    requests,
    close: () => new Promise((resolve) => server.close(resolve))
  }
}

/** 安装夹具控制浏览器可用性，成功后由真实 Chromium 打开站点。
 * @param {object} workbench 隔离的本机测试服务。
 * @returns {Promise<string>} 写入此文件会模拟浏览器在提交动作后退出。
 */
async function prepareRecoveryBrowser(workbench) {
  const fixture = join(workbench.directory, 'repair-playwright')
  const source = new URL('./fixtures/testing-browser-recovery.cjs', import.meta.url)
  const crash = join(fixture, 'crash-on-navigation')
  await mkdir(fixture)
  await Promise.all([
    copyFile(source, join(fixture, 'index.cjs')),
    copyFile(source, join(fixture, 'cli.js')),
    writeFile(join(fixture, 'package.json'), JSON.stringify({ main: 'index.cjs' })),
    writeFile(
      join(fixture, 'fixture.json'),
      JSON.stringify({
        playwright: createRequire(import.meta.url).resolve('playwright'),
        originalCache: process.env.PLAYWRIGHT_BROWSERS_PATH ?? '',
        privateCache: join(workbench.directory, 'testing', 'browser-cache'),
        crash
      })
    )
  ])
  workbench.testingPlaywright = fixture
  workbench.testingBrowsersPath = join(workbench.directory, 'uninstalled-browsers')
  await workbench.restart()
  return crash
}

/** 走本机服务真实写入接口准备隔离测试数据。
 * @param {object} workbench 当前用例的本机测试服务。
 * @param {string} path 接口相对路径。
 * @param {object} body 明确提交的请求。
 * @param {string} [method] HTTP 方法，默认 POST。
 * @returns {Promise<object>} 通过本机服务校验的响应。
 */
async function submit(workbench, path, body, method = 'POST') {
  const response = await fetch(workbench.url + '/api/v1/testing' + path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body)
  })
  const text = await response.text()
  expect(response.ok, text).toBeTruthy()
  return JSON.parse(text)
}

test('浏览器全失败后安装修复、显示进度、重新检测并确认已开始业务的复测', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(60000)
  const site = await recoverySite()
  try {
    const crash = await prepareRecoveryBrowser(workbench)
    const project = await submit(
      workbench,
      '/projects',
      {
        name: '浏览器修复验收',
        environments: [{ name: '冻结 QA', version: 'qa-v1', url: site.url }]
      },
      'PUT'
    )
    const asset = await submit(
      workbench,
      '/assets',
      {
        publish: true,
        asset: {
          projectId: project.id,
          kind: 'case',
          draft: {
            name: '打开带参数的订单',
            steps: [
              { name: '打开业务页', phase: 'verify', action: 'open', value: '/order/{{orderId}}' }
            ]
          }
        }
      },
      'PUT'
    )
    const start = {
      projectId: project.id,
      environmentId: project.environments[0].id,
      assetId: asset.id,
      version: 1,
      viewport: 'desktop',
      browser: 'auto',
      parameters: { orderId: 'recovery-fixture-private' }
    }
    /** 通过报告链接打开运行快照。
     * @param {string} id 当前运行身份。
     * @returns {Promise<void>} 报告页面已导航。
     */
    async function openReport(id) {
      const url = new URL(workbench.url)
      url.search = new URLSearchParams({
        workspace: 'testing',
        section: 'report',
        project: project.id,
        detail: id
      })
      await page.goto(url.href)
    }
    /** 构造本机报告接口路径。
     * @param {string} id 运行身份。
     * @returns {string} 来源或复测报告的请求路径。
     */
    const reportPath = (id) => '/api/v1/testing/runs/' + id
    const first = await submit(workbench, '/runs', { start })
    await openReport(first.id)
    const repair = page.getByRole('article', { name: '修复后重试' })
    await expect(repair).toBeVisible({ timeout: 15000 })
    expect(site.requests).toHaveLength(0)
    const blocked = await workbench.get(reportPath(first.id))
    expect(blocked.browserFailure.attempts.map(({ kind }) => kind)).toEqual([
      'chromium',
      'chrome',
      'msedge'
    ])
    expect(blocked.business).toBe('not_started')
    await repair.getByRole('button', { name: '让 AI 帮我排查' }).click()
    await expect(repair.getByText('候选浏览器未能启动，可以先修复 Chromium。')).toBeVisible({
      timeout: 12000
    })

    const environment = await page.context().newPage()
    await environment.goto(workbench.url + '/?workspace=settings&section=environment')
    await expect(environment.getByRole('heading', { name: '环境检测' })).toBeVisible()
    await expect(environment.getByRole('region', { name: '本机 AI 工具' })).toBeVisible()
    await expect(environment.getByRole('region', { name: '本机 Git' })).toBeVisible()
    await expect(environment.getByRole('region', { name: '终端运行依赖' })).toBeVisible()
    const chromium = environment.getByRole('region', { name: '测试浏览器 Chromium' })
    await expect(chromium.getByText('Chromium 检测或修复未完成')).toBeVisible()
    expect(site.requests).toHaveLength(0)
    const [environmentResponse, reportResponse] = await Promise.all([
      environment.waitForResponse(
        (response) =>
          response.url().endsWith('/browser-environment') && response.request().method() === 'POST'
      ),
      page.waitForResponse((response) =>
        response.url().endsWith(reportPath(first.id) + '/browser-recovery')
      ),
      chromium.getByRole('button', { name: '安装或修复 Chromium' }).click(),
      repair.getByRole('button', { name: '安装或修复 Chromium' }).click()
    ])
    expect(environmentResponse.status()).toBe(202)
    expect(reportResponse.status()).toBe(202)
    const [environmentRequest, reportRequest] = await Promise.all([
      environmentResponse.json(),
      reportResponse.json()
    ])
    expect(reportRequest.taskId).toBe(environmentRequest.id)
    await expect(repair.getByText('正在下载并安装 Chromium…')).toBeVisible()
    await environment.reload()
    await expect(chromium.getByText('Chromium 已就绪', { exact: false })).toBeVisible()
    expect(await workbench.get('/api/v1/testing/browser-environment')).toMatchObject({
      id: environmentRequest.id,
      phase: 'ready'
    })
    expect(
      await readFile(
        join(workbench.directory, 'testing', 'browser-cache', 'fixture-installations'),
        'utf8'
      )
    ).toBe('install\n')
    await expect(environment.locator('html')).toHaveAttribute('data-theme', 'violet')
    await expect(environment.locator('html')).toHaveAttribute('data-mode', 'dark')
    await environment.screenshot({ path: info.outputPath('environment-default.png') })
    const settings = environment.getByRole('main', { name: '设置', exact: true })
    await settings.getByRole('button', { name: '外观', exact: true }).click()
    await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
    await settings.getByRole('button', { name: '浅色', exact: true }).click()
    await settings.getByRole('button', { name: '环境检测', exact: true }).click()
    await environment.setViewportSize({ width: 390, height: 844 })
    await environment.reload()
    await expect(environment.locator('html')).toHaveAttribute('data-theme', 'blue')
    await expect(environment.locator('html')).toHaveAttribute('data-mode', 'light')
    await expect(chromium.getByText('Chromium 已就绪', { exact: false })).toBeVisible()
    expect(
      await settings.locator('.settings-scroll').evaluate((el) => el.scrollWidth === el.clientWidth)
    ).toBe(true)
    await environment.screenshot({ path: info.outputPath('environment-blue-light-narrow.png') })
    await environment.close()
    await expect(repair.getByText('浏览器检测通过', { exact: false })).toBeVisible({
      timeout: 12000
    })
    await page.reload()
    await expect(repair.getByText('浏览器检测通过', { exact: false })).toBeVisible()
    expect(site.requests).toHaveLength(0)
    await repair.getByRole('button', { name: '按原快照重试' }).click()
    await expect(page.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 12000 })
    const replay = await workbench.get(reportPath(new URL(page.url()).searchParams.get('detail')))
    expect(replay).toMatchObject({
      status: 'passed',
      previous: first.id,
      environment: blocked.environment,
      start: { version: 1, browser: 'chromium', parameters: start.parameters },
      business: 'started'
    })
    expect(site.requests).toHaveLength(1)

    await writeFile(crash, '')
    const disrupted = await submit(workbench, '/runs', { start: { ...start, browser: 'chromium' } })
    await openReport(disrupted.id)
    await expect(repair).toBeVisible({ timeout: 15000 })
    expect(await workbench.get(reportPath(disrupted.id))).toMatchObject({
      status: 'blocked',
      business: 'started',
      results: [],
      browserFailure: { issue: 'disconnected' }
    })
    await repair.getByRole('button', { name: '重新检测', exact: true }).click()
    await expect(repair.getByText('浏览器检测通过', { exact: false })).toBeVisible({
      timeout: 12000
    })
    expect(site.requests).toHaveLength(2)
    const ready = await workbench.get(reportPath(disrupted.id))
    const retryPath = reportPath(disrupted.id) + '/browser-recovery/retry'
    const refused = await fetch(workbench.url + retryPath, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ attempt: ready.browserRecovery.id, confirmed: false })
    })
    expect(refused.status).toBe(400)
    await repair.getByRole('button', { name: '查看并确认重试' }).click()
    const confirm = page.getByRole('dialog', { name: '确认按原快照重试' })
    await expect(confirm.getByText(/本轮已开始执行/)).toBeVisible()
    expect(site.requests).toHaveLength(2)
    await confirm.getByRole('button', { name: '确认重试' }).click()
    await expect(page.getByRole('button', { name: '按原版本复测' })).toBeVisible({ timeout: 12000 })
    const again = await submit(workbench, '/runs/' + disrupted.id + '/browser-recovery/retry', {
      attempt: ready.browserRecovery.id,
      confirmed: true
    })
    expect(again.id).toBe(new URL(page.url()).searchParams.get('detail'))
    expect(site.requests).toHaveLength(3)
  } finally {
    await site.close()
  }
})
