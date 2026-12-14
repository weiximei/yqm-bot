import { randomUUID } from 'node:crypto'
import { expect, test } from './workbench.mjs'

test('macOS 菜单栏在真实会话等待时可读摘要并定位原工作台', async ({ page, workbench }) => {
  const health = await fetch(workbench.url + '/api/v1/health')
  const dataId = health.headers.get('x-yqm-desktop-data-id')
  expect(dataId).toMatch(/^[a-f0-9]{64}$/)
  const getTasks = () =>
    fetch(workbench.url + '/api/v1/desktop/tasks', { headers: { 'X-Yqm-Desktop-Data-Id': dataId } })
  expect((await fetch(workbench.url + '/api/v1/desktop/tasks')).status).toBe(403)
  const empty = await getTasks()
  expect(empty.ok).toBe(true)
  expect(await empty.json()).toEqual([])
  const id = randomUUID()
  const created = await fetch(workbench.url + '/api/v1/agent/sessions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id, provider: 'codex', workspaceId: '' })
  })
  expect(created.ok).toBe(true)
  const name = '菜单栏测试助手'
  const bot = await workbench.createBot(name, 'codex')
  /** 应用名称由原生壳注入，使用不同于打包默认值的名称验证读取链路。 */
  const appName = '菜单栏联动测试应用'
  await page.addInitScript(
    ({ appName, dataId, id }) => {
      Object.defineProperty(window, 'yqmDesktopDataId', { value: dataId })
      Object.defineProperty(window, 'yqmDesktopAppName', { value: appName })
      window.yqmDesktopDestination = { kind: 'agent', id }
    },
    { appName, dataId, id }
  )
  await page.goto(workbench.url)
  await expect(page.getByRole('banner').getByText(appName, { exact: true })).toBeVisible()
  /** 向实际 Vue 入口传递原生定位请求，只用于浏览器联动验证。 */
  const open = (target) =>
    page.evaluate((value) => {
      window.yqmDesktopDestination = value
      window.dispatchEvent(new Event('yqm-desktop-destination'))
    }, target)
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('只测试一次性授权：菜单栏任务')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  const permission = agent.getByRole('region', { name: '原生会话操作' })
  await expect(permission.getByRole('button', { name: '拒绝本次' })).toBeVisible()
  const active = await getTasks()
  expect(active.headers.get('x-yqm-desktop-data-id')).toBe(dataId)
  expect(await active.json()).toEqual([
    expect.objectContaining({ source: 'agent', state: 'permission', id })
  ])
  await open({ kind: 'settings' })
  await expect(page.getByRole('main', { name: '设置', exact: true })).toBeVisible()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  await permission.getByRole('button', { name: '拒绝本次' }).click()
  await expect.poll(async () => (await (await getTasks()).json())[0]?.state).toBe('done')

  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await page.getByRole('button', { name, exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const input = history.getByRole('textbox', { name: '消息内容' })
  await input.fill('菜单栏 Bot 摘要')
  await input.press('Enter')
  await expect(history.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await expect
    .poll(async () => (await (await getTasks()).json())[0])
    .toMatchObject({
      source: 'bot',
      state: 'done',
      owner: bot,
      title: '菜单栏 Bot 摘要'
    })
  const [original] = await (await getTasks()).json()
  await open({ kind: 'agent', id })
  await expect(agent).toBeVisible()
  await open({ kind: 'bot', id: original.id, owner: original.owner })
  await expect(
    history
      .getByRole('article', { name: '你', exact: true })
      .getByText('菜单栏 Bot 摘要', { exact: true })
  ).toBeVisible()
})
