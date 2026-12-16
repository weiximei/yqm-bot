import { access, chmod, copyFile, mkdir, readFile, realpath, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 用真实 SQLite 创建隔离项目和多品牌对话。
 * @param {object} workbench 测试 Go 服务。
 * @param {string} name 显示名。
 * @returns {Promise<object>} 已保存项目及其根目录。
 */
async function project(workbench, name) {
  const root = join(workbench.directory, name)
  await mkdir(root, { recursive: true })
  const result = await fetch(workbench.url + '/api/v1/settings/workspaces', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id: crypto.randomUUID(), version: 0, name, root })
  })
  expect(result.status).toBe(200)
  return result.json()
}

/** 在实际 API 上准备一条项目聊天，不发起模型请求。
 * @param {object} workbench 当前 Go 服务。
 * @param {string} provider 确定的夹具品牌。
 * @param {string} workspaceId 用户已登记的项目。
 * @returns {Promise<object>} 项目对话。
 */
async function session(workbench, provider, workspaceId) {
  const result = await fetch(workbench.url + '/api/v1/agent/sessions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id: crypto.randomUUID(), provider, workspaceId })
  })
  expect(result.status).toBe(200)
  return result.json()
}

test('Agent 模型切换根据 CLI 实际档位创建新标签，保留原草稿', async ({ page, workbench }, info) => {
  workbench.antigravityFixture = true
  await writeFile(workbench.eventsPath + '.no-effort', '')
  await workbench.restart()
  const workspace = await project(workbench, '模型选择项目')
  const original = await session(workbench, 'codex', workspace.id)
  await page.emulateMedia({ colorScheme: 'dark' })
  const prefetch = page.waitForResponse((response) => {
    const url = new URL(response.url())
    return (
      response.ok() &&
      url.pathname.endsWith('/settings/ai/catalog') &&
      url.searchParams.get('provider') === 'antigravity' &&
      response.request().postDataJSON().allModels === true
    )
  })
  const claudePrefetch = page.waitForResponse(
    (response) =>
      response.ok() &&
      response.url().includes('/settings/ai/catalog?provider=claude') &&
      response.request().postDataJSON().allModels === true
  )
  let modelRequests = 0
  page.on('request', (request) => {
    if (request.url().includes('/settings/ai/catalog?provider=')) modelRequests++
  })
  await page.goto(workbench.url)
  expect(await (await prefetch).json()).toMatchObject({
    efforts: [],
    modelEfforts: { 'fixture-pro': { efforts: [] } }
  })
  expect(await (await claudePrefetch).json()).toMatchObject({
    modelEfforts: {
      'fixture-pro': { efforts: expect.arrayContaining([{ value: 'fast:burst#2', label: '⚡' }]) }
    }
  })
  const warmedRequests = modelRequests
  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  await nav.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await input.fill('原标签草稿')
  const trigger = agent.getByRole('button', { name: '模型与思考等级' })
  const menu = page.getByRole('dialog', { name: '模型与思考等级' })
  await expect(menu).toHaveCount(0)
  await trigger.click()
  const effort = menu.getByRole('slider', { name: '思考等级' })
  await expect(effort).toHaveAttribute('aria-valuetext', '中')
  await expect(menu).toHaveCSS('width', '292px')
  await expect(effort).toHaveAttribute('aria-valuemax', '1')
  await menu.getByRole('button', { name: 'Claude Code', exact: true }).click()
  await menu.getByRole('button', { name: '测试模型 Pro', exact: true }).click()
  await expect(effort).toHaveAttribute('aria-valuemax', '3')
  expect(modelRequests).toBe(warmedRequests)
  const thumb = await effort.boundingBox()
  const track = await menu.locator('[data-slot="effort-slider"]').boundingBox()
  await page.mouse.move(thumb.x + thumb.width / 2, thumb.y + thumb.height / 2)
  await page.mouse.down()
  await page.mouse.move(track.x + 1, thumb.y + thumb.height / 2, { steps: 8 })
  await page.mouse.up()
  await expect(effort).toHaveAttribute('aria-valuetext', '⚡')
  await effort.focus()
  await page.keyboard.press('ArrowRight')
  await expect(effort).toHaveAttribute('aria-valuetext', '中')
  const restore = menu.getByRole('button', { name: '恢复默认', exact: true })
  await restore.click()
  await expect(restore).toBeDisabled()
  await expect(effort).toHaveAttribute('aria-valuetext', '中')
  await effort.focus()
  await page.keyboard.press('Home')
  await expect(effort).toHaveAttribute('aria-valuetext', '⚡')
  await menu.screenshot({
    path: info.outputPath('agent-model-violet-dark.png'),
    animations: 'disabled'
  })
  await menu.getByRole('button', { name: '在新标签使用' }).click()
  await expect(input).toHaveValue('')
  await expect(trigger).toContainText('⚡')
  await input.fill('验证 CLI 接收实际档位')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(
    agent.getByText('模型 fixture-pro，等级 fast:burst#2', { exact: true })
  ).toBeVisible()

  const sessions = await workbench.get('/api/v1/agent/sessions')
  expect(sessions).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ id: original.id, provider: 'codex' }),
      expect.objectContaining({ workspaceId: workspace.id, provider: 'claude' })
    ])
  )
  const tabs = agent.getByLabel('Agent 会话标签')
  await tabs.getByRole('button', { name: 'Codex', exact: true }).click()
  await expect(input).toHaveValue('原标签草稿')

  await nav.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  await page.setViewportSize({ width: 375, height: 812 })
  await trigger.click()
  await expect(effort).toHaveAttribute('aria-valuetext', '中')
  const bounds = await menu.boundingBox()
  expect(bounds.x).toBeGreaterThanOrEqual(0)
  expect(bounds.x + bounds.width).toBeLessThanOrEqual(375)
  await menu.screenshot({
    path: info.outputPath('agent-model-blue-light.png'),
    animations: 'disabled'
  })
  await menu.getByRole('button', { name: 'Google Antigravity', exact: true }).click()
  await expect(menu.getByRole('button', { name: '测试模型标准版', exact: true })).toBeVisible()
  await expect(effort).toHaveCount(0)
})

test('Antigravity 在 Agent 项目目录执行并等待一次性授权', async ({ page, workbench }) => {
  workbench.antigravityFixture = true
  await workbench.restart()
  const workspace = await project(workbench, 'Antigravity 测试项目')
  await session(workbench, 'antigravity', workspace.id)
  await page.goto(workbench.url)
  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  const loadedPermissions = page.waitForResponse((response) =>
    response.url().endsWith('/settings/ai/permissions?provider=antigravity')
  )
  await nav.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  expect((await loadedPermissions).ok()).toBe(true)
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await input.fill('只测试一次性授权：Antigravity 项目任务')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  const permission = agent.getByRole('region', { name: '原生会话操作' })
  await permission.getByRole('button', { name: '拒绝本次' }).click()
  await expect(agent.getByText('本次工具未获允许。', { exact: true })).toBeVisible()
  expect((await workbench.acpEvents()).trim().split('\n').map(JSON.parse)).toContainEqual(
    expect.objectContaining({
      provider: 'antigravity',
      method: 'session/new',
      cwd: workspace.root,
      processDirectory: workspace.root
    })
  )
})

test('Agent 项目、标签、一次性授权、待处理筛选与交接使用真实本机记录', async ({
  page,
  workbench
}, info) => {
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const sidebar = page.getByRole('complementary', { name: 'Agent 项目' })
  const scope = sidebar.getByRole('group', { name: '会话范围' })
  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url)
  await nav.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await expect(agent.getByRole('heading', { name: '从一个本地目录开始' })).toBeVisible()
  await page.screenshot({ path: info.outputPath('agent-empty.png'), animations: 'disabled' })

  await agent.getByRole('button', { name: '新建项目', exact: true }).click()
  const create = page.getByRole('dialog', { name: '新建项目' })
  await create.getByRole('textbox', { name: '项目名称' }).fill('yqm-bot')
  const parent = await realpath(workbench.directory)
  await create.getByRole('textbox', { name: '存放位置' }).fill(parent)
  await create.getByRole('button', { name: '选择本机目录' }).click()
  await page
    .getByRole('dialog', { name: '选择本机目录' })
    .getByRole('button', { name: '选择此目录' })
    .click()
  await expect(create.getByRole('textbox', { name: '存放位置' })).toHaveValue(parent)
  await page.screenshot({
    path: info.outputPath('agent-create-project.png'),
    animations: 'disabled'
  })
  await create.getByRole('button', { name: '创建并打开' }).click()
  await expect(agent.getByRole('heading', { name: 'yqm-bot', exact: true })).toBeVisible()
  const spaces = await workbench.get('/api/v1/settings/workspaces')
  const main = spaces.find((item) => item.name === 'yqm-bot')
  await access(main.root)
  const added = await project(workbench, 'plan-word')
  await project(workbench, 'yqm-shop-java-server-tenant')
  await project(workbench, 'yqm-site-java')

  await agent.getByRole('button', { name: '新建对话', exact: true }).click()
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await expect(input).toBeVisible()
  await input.fill('Codex 切换时的草稿')
  await agent.getByRole('button', { name: '新建 Agent 标签' }).click()
  await page.getByRole('textbox', { name: '搜索 Agent CLI' }).fill('claude')
  await page.screenshot({ path: info.outputPath('agent-new-tab.png'), animations: 'disabled' })
  await page.getByRole('button', { name: /Claude Code.*可用/ }).click()
  await expect(input).toHaveValue('')
  const tabs = agent.getByLabel('Agent 会话标签')
  await tabs.getByRole('button', { name: 'Codex', exact: true }).click()
  await expect(input).toHaveValue('Codex 切换时的草稿')
  await input.clear()
  await expect(agent.getByRole('button', { name: '访问前询问', exact: true })).toHaveCount(0)
  await agent.getByRole('button', { name: '输入功能', exact: true }).click()
  await expect(page.getByRole('menuitem', { name: '附件', exact: true })).toHaveCount(1)
  await expect(page.getByRole('menuitem', { name: '保存草稿', exact: true })).toBeDisabled()
  await page.keyboard.press('Escape')
  await page.screenshot({ path: info.outputPath('agent-project-dark.png'), animations: 'disabled' })

  const permissionTask = '只测试一次性授权：Agent 独立任务'
  await input.fill(main.root + '\n' + permissionTask)
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  const permission = agent.getByRole('region', { name: '原生会话操作' })
  await expect(permission.getByText('需要你确认')).toBeVisible()
  await expect(input).toHaveAttribute('readonly', '')
  await expect(agent.getByText('准备整理本轮测试结果。')).toBeVisible()
  const permissionRow = sidebar.getByRole('button', { name: new RegExp(permissionTask) })
  await expect(permissionRow.getByText(permissionTask, { exact: true })).toBeVisible()
  await expect(permissionRow.getByText('等待你授权', { exact: true })).toBeVisible()
  await expect(permissionRow.getByText('保存测试报告', { exact: true })).toBeVisible()
  await sidebar.screenshot({ path: info.outputPath('agent-sidebar-permission.png') })
  await page.screenshot({ path: info.outputPath('agent-permission.png'), animations: 'disabled' })
  await tabs.getByRole('button', { name: 'Claude Code', exact: true }).click()
  await expect(sidebar.getByText('等待你授权', { exact: true })).toBeVisible()
  await scope.getByRole('button', { name: /待处理/ }).click()
  await expect(sidebar.getByText('等待你授权', { exact: true })).toBeVisible()
  await input.fill('Claude 并行任务')
  const dropped = await page.evaluateHandle(() => {
    const transfer = new DataTransfer()
    transfer.items.add(new File(['可移除正文'], 'remove-me.txt', { type: 'text/plain' }))
    return transfer
  })
  try {
    await input.dispatchEvent('drop', { dataTransfer: dropped })
  } finally {
    await dropped.dispose()
  }
  const remove = agent.getByRole('button', { name: '移除 remove-me.txt', exact: true })
  await remove.click()
  await expect(remove).toHaveCount(0)
  await expect(input).toHaveValue('Claude 并行任务')
  await agent.getByLabel('选择图片或文本附件').setInputFiles({
    name: 'notes.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('夹具文件正文')
  })
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  const occupied = page.getByRole('dialog', { name: '当前工作区已有 Agent', exact: true })
  await expect(occupied.getByText(main.root, { exact: true })).toBeVisible()
  await occupied.getByRole('button', { name: '取消', exact: true }).click()
  await expect(input).toHaveValue('Claude 并行任务')
  await expect(sidebar.getByText('等待你授权', { exact: true })).toHaveCount(1)
  await tabs.getByRole('button', { name: 'Codex', exact: true }).click()
  await permission.getByRole('button', { name: '拒绝本次', exact: true }).click()
  await expect(agent.getByText('本次工具未获允许。')).toBeVisible()
  await expect(input).toBeEditable()
  await expect(sidebar.getByText('没有匹配的会话', { exact: true })).toBeVisible()
  await expect(agent.getByRole('button', { name: '继续处理', exact: true })).toHaveCount(0)
  await scope.getByRole('button', { name: /全部/ }).click()
  await expect(permissionRow.getByText('本次工具未获允许。', { exact: true })).toBeVisible()
  await expect(permissionRow.getByText('等待你授权', { exact: true })).toHaveCount(0)
  await sidebar.screenshot({ path: info.outputPath('agent-sidebar-result.png') })
  await page.screenshot({ path: info.outputPath('agent-result.png'), animations: 'disabled' })

  await expect(agent.getByRole('button', { name: '停止', exact: true })).toHaveCount(0)
  await tabs.getByRole('button', { name: 'Claude Code', exact: true }).click()
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(
    agent.getByRole('heading', { name: 'ACP 测试回复 · claude', exact: true })
  ).toBeVisible()
  await expect(agent.getByText(/夹具文件正文/)).toBeVisible()
  await expect(agent.getByRole('button', { name: '接受结果', exact: true })).toHaveCount(0)
  await tabs.getByRole('button', { name: 'Codex', exact: true }).click()

  await input.fill('只测试一次性授权：停止当前任务')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(sidebar.getByText('等待你授权', { exact: true })).toBeVisible()
  await agent.getByRole('button', { name: '停止', exact: true }).click()
  await expect(permission).toHaveCount(0)
  await expect(sidebar.getByText('等待你授权', { exact: true })).toHaveCount(0)
  await expect(agent.getByText('已中断', { exact: true })).toBeVisible()

  await writeFile(join(main.root, 'report.md'), '# 夹具接口参考\n正文仅来自隔离项目。')
  await input.fill('请引用项目内的 Markdown 产物')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await agent.getByRole('button', { name: 'report.md', exact: true }).click()
  const artifact = agent.getByRole('complementary', { name: '项目文件预览' })
  await expect(artifact.getByRole('heading', { name: '夹具接口参考' })).toBeVisible()
  await page.screenshot({ path: info.outputPath('agent-artifact.png'), animations: 'disabled' })
  await artifact.getByRole('button', { name: '关闭文件预览' }).click()

  await nav.getByRole('button', { name: '代理对话历史', exact: true }).click()
  const history = page.getByRole('dialog', { name: '代理对话历史', exact: true })
  await history.getByRole('textbox', { name: '搜索 Agent 对话' }).fill('Claude 并行任务')
  await expect(history.getByRole('button', { name: /Claude 并行任务/ }).first()).toBeVisible()
  await page.screenshot({ path: info.outputPath('agent-history.png'), animations: 'disabled' })
  await history.getByRole('button', { name: '交接给其他 Agent', exact: true }).click()
  const transfer = page.getByRole('dialog', { name: '交接给其他 Agent', exact: true })
  const draft = transfer.getByRole('textbox', { name: '交接草稿' })
  await expect(draft).toHaveValue(/Claude 并行任务/)
  await draft.fill('仅保存经过审阅的交接内容')
  await transfer.getByRole('button', { name: '准备交接' }).click()
  await expect(input).toHaveValue('仅保存经过审阅的交接内容')
  const sessions = await workbench.get('/api/v1/agent/sessions')
  const target = sessions.find((item) => item.draft === '仅保存经过审阅的交接内容')
  expect(target.workspaceId).toBe(main.id)
  expect(await workbench.get('/api/v1/agent/sessions/' + target.id + '/turns')).toEqual([])
  const claude = sessions.find((item) => item.title.startsWith('Claude'))
  expect(claude.activity).toBe('idle')
  const [resolved] = await workbench.get('/api/v1/agent/sessions/' + claude.id + '/turns')
  expect(resolved).toMatchObject({ state: 'completed', accepted: false })
  const launches = (await readFile(workbench.eventsPath, 'utf8'))
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line))
  expect(launches).toEqual(
    expect.arrayContaining([
      expect.objectContaining({
        provider: 'codex',
        method: 'session/prompt',
        codexMode: 'workspace-write'
      }),
      expect.objectContaining({
        provider: 'claude',
        method: 'session/new',
        claudeToolListOverridden: false
      })
    ])
  )

  await agent.getByRole('button', { name: '项目与会话操作' }).click()
  await page.getByRole('menuitem', { name: '归档当前对话' }).click()
  await page
    .getByRole('dialog', { name: '归档对话？' })
    .getByRole('button', { name: '归档对话' })
    .click()
  await expect
    .poll(async () => (await workbench.get('/api/v1/agent/sessions/' + target.id)).archived)
    .toBe(true)
  await session(workbench, 'codex', added.id)

  await page.setViewportSize({ width: 375, height: 812 })
  await expect(page.getByRole('complementary', { name: 'Agent 项目' })).not.toBeVisible()
  await agent.getByRole('button', { name: '展开项目侧栏' }).click()
  await expect(page.getByRole('complementary', { name: 'Agent 项目' })).toBeVisible()
  await page.screenshot({ path: info.outputPath('agent-375.png'), animations: 'disabled' })
})

test('Agent 每次打开对话都预读当前连接的权限，菜单开关复用结果', async ({ page, workbench }) => {
  const workspace = await project(workbench, '预读权限项目')
  await session(workbench, 'claude', workspace.id)
  const probes = []
  await page.route(
    (url) => url.pathname.endsWith('/settings/ai/permissions'),
    async (route) => {
      const url = new URL(route.request().url())
      probes.push(url.searchParams.get('provider'))
      await route.fulfill({
        json: {
          optionId: 'mode',
          options: [{ value: 'approval', label: `Agent 最新选项 ${probes.length}` }]
        }
      })
    }
  )

  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const mode = agent.getByRole('button', { name: 'Claude Code 权限模式', exact: true })
  await expect.poll(() => probes.length).toBe(1)
  for (let index = 0; index < 2; index++) {
    await mode.click()
    await expect(page.getByRole('menuitemradio', { name: 'Agent 最新选项 1' })).toBeVisible()
    await page.keyboard.press('Escape')
  }
  expect(probes).toEqual(['claude'])

  await agent.getByRole('button', { name: '新建 Agent 标签' }).click()
  await page.getByRole('button', { name: /Claude Code.*可用/ }).click()
  await expect.poll(() => probes.length).toBe(2)
  await mode.click()
  await expect(page.getByRole('menuitemradio', { name: 'Agent 最新选项 2' })).toBeVisible()
  await page.keyboard.press('Escape')
  await agent
    .getByLabel('Agent 会话标签')
    .getByRole('button', { name: 'Claude Code', exact: true })
    .first()
    .click()
  await expect.poll(() => probes.length).toBe(3)
  await mode.click()
  await expect(page.getByRole('menuitemradio', { name: 'Agent 最新选项 3' })).toBeVisible()
  expect(probes).toEqual(['claude', 'claude', 'claude'])
})

test('Claude Agent 先确认手动审批再提交，模式未确认时保留失败记录', async ({ page, workbench }) => {
  const workspace = await project(workbench, '审批模式项目')
  const other = await project(workbench, '独立连接项目')
  const claude = await session(workbench, 'claude', workspace.id)
  const codex = await session(workbench, 'codex', other.id)
  let busyProbe = true
  await page.route(
    (url) =>
      url.pathname.endsWith('/settings/ai/permissions') &&
      url.searchParams.get('provider') === 'claude',
    async (route) => {
      if (!busyProbe) return route.continue()
      busyProbe = false
      await route.fulfill({ status: 409, json: { message: '有模型目录正在读取，请稍后重试' } })
    }
  )
  await page.goto(workbench.url)
  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const sidebar = page.getByRole('complementary', { name: 'Agent 项目' })
  const claudeRow = sidebar
    .locator('section')
    .filter({ has: page.getByRole('button', { name: /审批模式项目/ }) })
    .getByRole('button', { name: /^新对话/ })
  const codexRow = sidebar
    .locator('section')
    .filter({ has: page.getByRole('button', { name: /独立连接项目/ }) })
    .getByRole('button', { name: /^新对话/ })
  const mode = agent.getByRole('button', { name: 'Claude Code 权限模式', exact: true })
  await claudeRow.click()
  await expect(mode).toHaveText('工具默认')
  await mode.click()
  await page.getByRole('menuitemradio', { name: '手动审批', exact: true }).click()
  expect(busyProbe).toBe(false)
  await expect(mode).toHaveText('手动审批')
  await codexRow.click()
  await expect(mode).toHaveCount(0)
  await claudeRow.click()
  await expect(mode).toHaveText('手动审批')

  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const send = agent.getByRole('button', { name: '发送', exact: true })
  await input.fill('验证 Claude 审批模式')
  await send.click()
  await expect(agent.getByText('已按手动审批提交任务。', { exact: true })).toBeVisible()
  await expect(mode).toHaveText('手动审批')
  await writeFile(workbench.eventsPath + '.refuse-mode', '')
  await input.fill('验证审批模式未获确认')
  await send.click()
  await expect(
    agent.getByText('Claude Code 未确认手动审批，本轮任务未提交', { exact: false })
  ).toBeVisible()
  const events = (await readFile(workbench.eventsPath, 'utf8'))
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line))
  expect(
    events.filter((entry) => entry.provider === 'claude' && entry.method === 'session/prompt')
  ).toEqual([expect.objectContaining({ permissionMode: 'default' })])
  await expect(
    workbench.get('/api/v1/agent/sessions/' + claude.id + '/turns')
  ).resolves.toMatchObject([
    { state: 'completed' },
    { state: 'failed', issue: 'manual_approval_unconfirmed', reply: '' }
  ])
  await expect(workbench.get('/api/v1/agent/sessions/' + codex.id + '/turns')).resolves.toEqual([])
  await mode.click()
  await page.getByRole('menuitemradio', { name: '工具默认', exact: true }).click()
  await input.fill('验证 Claude 审批模式')
  await send.click()
  await expect(agent.getByText('已按工具默认提交任务。', { exact: true })).toBeVisible()
})

test('Agent 首字前展示连接与工具状态，重启后可展开过程', async ({ page, workbench }, info) => {
  const workspace = await project(workbench, '过程验证项目')
  const run = await session(workbench, 'codex', workspace.id)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url)
  const navigation = page.getByRole('button', { name: 'Agent 工作台', exact: true })
  await navigation.click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const send = agent.getByRole('button', { name: '发送', exact: true })
  const signal = workbench.eventsPath + '.agent-timeline'
  await input.fill('验证 Agent 执行过程')
  await send.click()
  await expect(agent.getByRole('status').getByText('已连接，等待首条更新')).toBeVisible()
  await expect(agent.getByText(/^已用 \d+ 秒$/)).toBeVisible()
  await page.screenshot({ path: info.outputPath('agent-connected.png'), animations: 'disabled' })
  await page.getByRole('button', { name: '代理对话历史', exact: true }).click()
  await page
    .getByRole('dialog', { name: '代理对话历史' })
    .getByRole('button', { name: '验证 Agent 执行过程', exact: true })
    .click()
  const historyPreview = page.getByRole('dialog', { name: '验证 Agent 执行过程' })
  await expect(historyPreview.getByText('等待回复', { exact: true })).toBeVisible()
  await expect(historyPreview.getByText('已中断', { exact: true })).toHaveCount(0)
  await page.keyboard.press('Escape')

  const archive = agent.getByRole('region', { name: '本次执行记录' })
  const progress = '读过项目说明 📄，现在检查测试。\n\n'
  const followup = '找到测试入口，接着核对结果。\n\n'
  await writeFile(signal + '.start', '')
  await expect(archive.getByRole('button', { name: /读取项目说明.*执行中/ })).toBeVisible()
  const sidebar = page.getByRole('complementary', { name: 'Agent 项目' })
  const activeRow = sidebar.getByRole('button', { name: /验证 Agent 执行过程/ })
  await expect(activeRow.getByText('运行中', { exact: true })).toBeVisible()
  await expect(activeRow.getByText('读取项目说明', { exact: true })).toBeVisible()
  await sidebar.screenshot({ path: info.outputPath('agent-sidebar-running.png') })
  await expect(archive.getByText(progress.trim())).toHaveCount(0)
  await writeFile(signal + '.next', '')
  const ordered =
    /读取项目说明.*已完成.*读过项目说明 📄，现在检查测试。\s*运行 JavaScript\s*3 次.*找到测试入口，接着核对结果。\s*运行 JavaScript\s*已完成.*检查测试结果/s
  await expect(archive).toHaveText(ordered)
  await page.screenshot({ path: info.outputPath('agent-working.png'), animations: 'disabled' })

  await writeFile(signal + '.finish', '')
  const summary = archive.getByRole('button', { name: /用时.*执行记录/ })
  await expect(summary).toHaveAttribute('aria-expanded', 'false')
  await expect(agent.getByText('检查已完成。', { exact: true })).toBeVisible()
  await expect(agent.getByRole('button', { name: '接受结果', exact: true })).toHaveCount(0)
  await expect(workbench.get('/api/v1/agent/sessions/' + run.id + '/turns')).resolves.toMatchObject(
    [
      {
        reply: progress + followup + '**检查已完成。** 项目说明与测试一致。',
        elapsedMs: expect.any(Number),
        executionRecords: [
          { id: 'tool:agent-read', operation: 'read', textOffset: 0, state: 'completed' },
          ...[1, 2, 3].map((index) => ({
            id: 'tool:agent-js-' + index,
            operation: 'execute',
            textOffset: progress.length,
            state: 'completed'
          })),
          {
            id: 'tool:agent-js-4',
            operation: 'execute',
            textOffset: progress.length + followup.length,
            state: 'completed'
          },
          {
            id: 'tool:agent-test',
            textOffset: progress.length + followup.length,
            state: 'completed'
          }
        ]
      }
    ]
  )
  await page.screenshot({ path: info.outputPath('agent-finished.png'), animations: 'disabled' })

  await expect(agent.getByRole('button', { name: '继续处理', exact: true })).toHaveCount(0)
  await expect(input).toBeEditable()
  await workbench.restart()
  await page.goto(workbench.url)
  await navigation.click()
  await expect(
    activeRow.getByText('检查已完成。 项目说明与测试一致。', { exact: true })
  ).toBeVisible()
  await expect(activeRow.getByText('运行中', { exact: true })).toHaveCount(0)
  await expect(summary).toHaveAttribute('aria-expanded', 'false')
  await summary.press('Enter')
  await expect(archive).toHaveText(ordered)
  await page.screenshot({
    path: info.outputPath('agent-process-summary.png'),
    animations: 'disabled'
  })
  const grouped = archive.getByRole('button', { name: '运行 JavaScript 3 次', exact: true })
  await expect(grouped).toHaveAttribute('aria-expanded', 'false')
  await grouped.press('Enter')
  const original = archive.getByRole('button', { name: '2. 运行 JavaScript 已完成', exact: true })
  await original.press('Enter')
  await expect(archive.getByText('工具 · node_repl: js', { exact: false })).toHaveCount(0)
  await expect(archive.getByText('连接上报 · node_repl: js', { exact: true })).toBeVisible()
  await expect(archive.locator('pre').getByText('公开工具结果 2', { exact: true })).toBeVisible()
})

test('Claude 工具协议误发时保留任务，重启后用干净上下文续接', async ({ page, workbench }) => {
  const workspace = await project(workbench, 'Claude 续接验证')
  const run = await session(workbench, 'claude', workspace.id)
  await page.goto(workbench.url)
  const navigation = page.getByRole('button', { name: 'Agent 工作台', exact: true })
  await navigation.click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const send = agent.getByRole('button', { name: '发送', exact: true })
  await input.fill('验证正常历史')
  await send.click()
  await expect(agent.getByText('已保留上一轮有效结论。', { exact: true })).toBeVisible()

  await input.fill('验证异常工具协议后仍能续接')
  await send.click()
  const issue = agent.getByText(/当前连接返回了无法识别的工具调用/)
  await expect(issue).toBeVisible()
  await expect(agent.getByText('先收到一段公开进度。', { exact: true })).toBeVisible()
  await expect(agent.getByText(/DSML|无效的调用内容/)).toHaveCount(0)
  await expect(workbench.get('/api/v1/agent/sessions/' + run.id + '/turns')).resolves.toMatchObject(
    [
      { state: 'completed' },
      { reply: '先收到一段公开进度。\n\n', state: 'failed', issue: 'tool_protocol' }
    ]
  )

  await workbench.restart()
  await page.goto(workbench.url)
  await navigation.click()
  await expect(issue).toBeVisible()
  await input.fill('请继续刚才的任务')
  await send.click()
  await expect(agent.getByText('已接上原任务和有效上下文。', { exact: true })).toBeVisible()
  await expect(agent.getByText(/DSML|无效的调用内容/)).toHaveCount(0)
})

test('Agent 主题切换保持草稿，打开本地文件夹时使用绝对路径', async ({ page, workbench }, info) => {
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  await agent.getByRole('button', { name: '打开本地文件夹' }).click()
  const dialog = page.getByRole('dialog', { name: '打开本地文件夹' })
  await dialog.getByRole('textbox', { name: '项目名称' }).fill('主题校验项目')
  await dialog.getByRole('textbox', { name: '本地文件夹' }).fill(workbench.directory)
  await dialog.getByRole('button', { name: '添加并打开' }).click()
  await agent.getByRole('button', { name: '新建对话' }).click()
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await input.fill('主题变化时保留本地输入')
  const settings = page.getByRole('main', { name: '设置' })
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  await expect(input).toHaveValue('主题变化时保留本地输入')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await page.screenshot({ path: info.outputPath('agent-blue-light.png'), animations: 'disabled' })
  await agent.getByRole('button', { name: '输入功能', exact: true }).click()
  await page.getByRole('menuitem', { name: '保存草稿', exact: true }).click()
  await expect(agent.getByText('草稿已保存')).toBeVisible()
  await page.reload()
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await expect(input).toHaveValue('主题变化时保留本地输入')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
})

test('Agent 终端切换时保持运行，关闭标签才结束进程', async ({ page, workbench }, info) => {
  test.skip(process.platform === 'win32', '原生终端的本用例通过 POSIX 测试程序启动')
  const backend = await page.request.put(workbench.url + '/api/v1/settings/server', {
    data: { ptyBackend: 'go' }
  })
  expect(backend.ok()).toBe(true)
  const root = await project(workbench, 'terminal-project')
  const existing = await session(workbench, 'codex', root.id)
  const command = join(workbench.directory, 'codex')
  await writeFile(
    command,
    '#!/bin/sh\nprintf "PTY project: %s\\nPTY pid: %s\\n" "$PWD" "$$"\nread value\nprintf "PTY response: %s\\n" "$value"\nexit 7\n'
  )
  await chmod(command, 0o700)
  const id = crypto.randomUUID()
  const saved = await fetch(workbench.url + '/api/v1/settings/ai/profiles', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      revision: 0,
      defaultId: id,
      profiles: [
        {
          id,
          name: 'PTY 验证连接',
          provider: 'codex',
          mode: 'acp',
          enabled: true,
          command,
          args: [],
          environment: [],
          preferences: { model: '', effort: '' }
        }
      ]
    })
  })
  expect(saved.ok, await saved.text()).toBe(true)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await input.fill('原标签草稿')
  await agent.getByRole('button', { name: '新建 Agent 标签' }).click()
  await page
    .getByRole('group', { name: '新标签类型' })
    .getByRole('button', { name: '终端' })
    .click()
  await page.getByRole('button', { name: /PTY 验证连接.*可用/ }).click()
  const panel = agent.getByRole('region', { name: 'Agent 原生 CLI 终端' })
  await expect(panel.getByText('● 已连接')).toBeVisible()
  expect(workbench.logs).toContain('使用 go PTY')
  const changed = await page.request.put(workbench.url + '/api/v1/settings/server', {
    data: { ptyBackend: 'node' }
  })
  expect(changed.ok()).toBe(true)
  await expect(panel.getByRole('button', { name: '结束会话', exact: true })).toHaveCount(0)
  await expect(panel.locator('.xterm-accessibility-tree')).toContainText(root.root)
  await page.screenshot({ path: info.outputPath('agent-pty.png'), animations: 'disabled' })
  const terminalPath = /\/api\/v1\/settings\/ai\/profiles\/[^/]+\/terminal\/[^?]+\?after=/
  let original = ''
  await page.route(
    terminalPath,
    async (route) => {
      original = new URL(route.request().url()).pathname
      await route.abort()
    },
    { times: 1 }
  )
  await expect(panel.getByText('● 连接中断')).toBeVisible()
  await page.screenshot({
    path: info.outputPath('agent-pty-disconnected.png'),
    animations: 'disabled'
  })
  const resumed = page.waitForRequest((request) => terminalPath.test(request.url()))
  await panel.getByRole('button', { name: '重新连接' }).click()
  expect(new URL((await resumed).url()).pathname).toBe(original)
  await expect(panel.getByText('● 已连接')).toBeVisible()
  const tabs = agent.getByLabel('Agent 会话标签')
  await tabs.getByRole('button', { name: 'Codex', exact: true }).click()
  await expect(input).toHaveValue('原标签草稿')
  await tabs.getByRole('button', { name: /PTY 验证连接 · 终端/ }).click()
  await panel.locator('.xterm-helper-textarea').focus()
  await page.keyboard.type('terminal-fixture')
  await page.keyboard.press('Enter')
  await expect(panel.getByText('退出码 7')).toBeVisible()
  await page.screenshot({ path: info.outputPath('agent-pty-exited.png'), animations: 'disabled' })
  await expect(panel.locator('.xterm-accessibility-tree')).toContainText(
    'PTY response: terminal-fixture'
  )
  await expect(workbench.get('/api/v1/agent/sessions')).resolves.toEqual([
    expect.objectContaining({ id: existing.id })
  ])

  const restored = await page.request.put(workbench.url + '/api/v1/settings/server', {
    data: { ptyBackend: 'go' }
  })
  expect(restored.ok()).toBe(true)
  const reopened = page.waitForResponse(
    (response) =>
      response.request().method() === 'POST' &&
      /\/terminal\/[^/]+$/.test(new URL(response.url()).pathname)
  )
  await panel.getByRole('button', { name: '新建终端', exact: true }).click()
  const restartedPath = new URL((await reopened).url()).pathname
  expect(restartedPath).not.toBe(original)
  await expect(panel.getByText('● 已连接')).toBeVisible()
  await tabs.getByRole('button', { name: 'Codex', exact: true }).click()
  const closeTerminal = tabs.getByRole('button', { name: '关闭终端标签', exact: true })
  await closeTerminal.click()
  const closeDialog = page.getByRole('dialog', { name: '结束终端会话？', exact: true })
  await closeDialog.getByRole('button', { name: '取消', exact: true }).click()
  await expect(closeTerminal).toBeVisible()
  await closeTerminal.click()
  const stopped = page.waitForResponse((response) => {
    const path = new URL(response.url()).pathname
    return response.request().method() === 'POST' && path === restartedPath + '/stop'
  })
  await closeDialog.getByRole('button', { name: '结束会话', exact: true }).click()
  expect((await stopped).ok()).toBe(true)
  await expect(closeTerminal).toHaveCount(0)
  await expect(input).toHaveValue('原标签草稿')

  const terminalURL = `${workbench.url}/api/v1/settings/ai/profiles/${id}/terminal/${crypto.randomUUID()}`
  const active = await page.request.post(terminalURL, { data: { workspaceId: root.id } })
  expect(active.ok()).toBe(true)
  let pid = 0
  await expect
    .poll(async () => {
      const response = await page.request.get(terminalURL + '?after=0')
      pid = Number((await response.json()).text?.match(/PTY pid: (\d+)/)?.[1] ?? 0)
      return pid
    })
    .toBeGreaterThan(0)
  const servicePath = '/api/v1/settings/server'
  const { instanceId } = await workbench.get(servicePath)
  const restart = await page.request.post(workbench.url + servicePath + '/restart', {
    data: { instanceId }
  })
  expect(restart.status()).toBe(202)
  await expect
    .poll(async () => {
      const current = await workbench.get(servicePath).catch(() => undefined)
      return !!current?.instanceId && current.instanceId !== instanceId
    })
    .toBe(true)
  expect((await page.request.get(terminalURL + '?after=0')).status()).toBe(404)
  expect(() => process.kill(pid, 0)).toThrow(/ESRCH/)
})

test('桌面与 Web 重开都只接回原 PTY，显式关闭标签才停止', async ({ browser, workbench }) => {
  test.skip(process.platform === 'win32', '验证夹具使用 POSIX PTY 程序')
  const command = join(workbench.directory, 'codex')
  await writeFile(
    command,
    '#!/bin/sh\nprintf "PTY pid: %s\\n" "$$"\nwhile IFS= read -r value; do printf "PTY reply: %s\\n" "$value"; done\n',
    { mode: 0o700 }
  )
  const id = crypto.randomUUID()
  const saved = await fetch(workbench.url + '/api/v1/settings/ai/profiles', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      revision: 0,
      defaultId: id,
      profiles: [
        {
          id,
          name: '桌面终端夹具',
          provider: 'codex',
          mode: 'acp',
          enabled: true,
          command,
          args: [],
          environment: [],
          preferences: { model: '', effort: '' }
        }
      ]
    })
  })
  expect(saved.ok, await saved.text()).toBe(true)
  await project(workbench, '桌面终端重连接续')
  const health = await fetch(workbench.url + '/api/v1/health')
  const dataID = health.headers.get('x-yqm-desktop-data-id')
  expect(health.headers.get('x-yqm-desktop-protocol')).toBe('yqm-workbench-v1')
  expect(dataID).toMatch(/^[a-f0-9]{64}$/)

  /** 从当前客户端打开一个终端，返回 Go 分配的原生接口与 PID。
   * @param {import('@playwright/test').Page} target 已进入 Agent 的客户端。
   * @returns 终端接口与原进程身份。
   */
  async function openTerminal(target) {
    const opened = target.waitForResponse(
      (response) =>
        response.request().method() === 'POST' && /\/terminal\/[^/?]+$/.test(response.url())
    )
    await target.getByRole('button', { name: '新建 Agent 标签' }).click()
    await target
      .getByRole('group', { name: '新标签类型' })
      .getByRole('button', { name: '终端' })
      .click()
    await target.getByRole('button', { name: /桌面终端夹具.*可用/ }).click()
    const response = await opened
    expect(response.ok(), await response.text()).toBe(true)
    const panel = target.getByRole('region', { name: 'Agent 原生 CLI 终端' })
    await expect(panel.locator('.xterm-accessibility-tree')).toContainText(/PTY pid: \d+/)
    const result = await target.request.get(response.url() + '?after=0')
    const view = await result.json()
    return {
      url: response.url(),
      pid: view.text.match(/PTY pid: (\d+)/)[1],
      session: view.sessionId,
      panel
    }
  }

  const desktop = await browser.newPage()
  await desktop.addInitScript(
    ({ origin, dataId }) => {
      if (location.origin === origin)
        Object.defineProperty(window, 'yqmDesktopDataId', { value: dataId })
    },
    { origin: workbench.url, dataId: dataID }
  )
  const web = await browser.newPage()
  try {
    await desktop.goto(workbench.url)
    const retained = await openTerminal(desktop)
    await desktop.reload()
    await expect(retained.panel.locator('.xterm-accessibility-tree')).toContainText(
      'PTY pid: ' + retained.pid
    )
    await retained.panel.locator('.xterm-helper-textarea').focus()
    await desktop.keyboard.type('reconnected')
    await desktop.keyboard.press('Enter')
    await expect(retained.panel.locator('.xterm-accessibility-tree')).toContainText(
      'PTY reply: reconnected'
    )
    expect(await (await desktop.request.get(retained.url + '?after=0')).json()).toMatchObject({
      state: 'running',
      sessionId: retained.session
    })

    await desktop.close()
    await web.goto(workbench.url)
    await web.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
    const webPanel = web.getByRole('region', { name: 'Agent 原生 CLI 终端' })
    await expect(webPanel.locator('.xterm-accessibility-tree')).toContainText(
      'PTY pid: ' + retained.pid
    )
    await web.reload()
    await web.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
    await expect(webPanel.locator('.xterm-accessibility-tree')).toContainText(
      'PTY reply: reconnected'
    )
    expect(await (await web.request.get(retained.url + '?after=0')).json()).toMatchObject({
      state: 'running',
      sessionId: retained.session
    })
    await web.getByRole('button', { name: '关闭终端标签', exact: true }).click()
    await web
      .getByRole('dialog', { name: '结束终端会话？' })
      .getByRole('button', { name: '结束会话' })
      .click()
    await expect(webPanel).toHaveCount(0)
    expect(await (await web.request.get(retained.url + '?after=0')).json()).toMatchObject({
      state: 'exited'
    })
  } finally {
    await Promise.all([desktop.close(), web.close()])
  }
})

test('Agent 对话重开后续接同一轮并完成原权限确认', async ({ page, workbench }) => {
  const workspace = await project(workbench, 'Agent 断线续接')
  const chat = await session(workbench, 'codex', workspace.id)
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const permission = agent.getByRole('region', { name: '原生会话操作' })
  /** 导航到重开后也可使用的 Agent 入口。 */
  async function enterAgent() {
    await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  }
  await page.goto(workbench.url)
  await enterAgent()
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('只测试一次性授权：重开后允许')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(permission.getByText('需要你确认')).toBeVisible()
  const active = await workbench.get('/api/v1/live-turns/agent')
  expect(active).toMatchObject([{ owner: chat.id }])
  await page.reload()
  await enterAgent()
  await permission.getByRole('button', { name: '允许本次', exact: true }).click()
  await expect(agent.getByText('已收到一次性允许。')).toBeVisible()
  await expect.poll(() => workbench.get('/api/v1/live-turns/agent')).toEqual([])
  expect(await workbench.get(`/api/v1/agent/sessions/${chat.id}/turns`)).toMatchObject([
    { id: active[0].id }
  ])
})

test('Agent 可直接打开已安装的 Claude 终端，停用品牌后拒绝再次启动', async ({
  page,
  workbench
}) => {
  test.skip(process.platform === 'win32', '内置原生终端使用 POSIX 夹具验证')
  const program = join(workbench.directory, 'claude-terminal')
  await writeFile(
    program,
    '#!/bin/sh\nprintf "BRAND TERMINAL: %s\\n" "$PWD"\nprintf "ARGS: %s\\n" "$*"\nexit 0\n'
  )
  await chmod(program, 0o700)
  workbench.claudeTerminalProgram = program
  await workbench.restart()
  const root = await project(workbench, 'builtin-terminal')
  await session(workbench, 'claude', root.id)
  const preferences = await fetch(workbench.url + '/api/v1/settings/ai?provider=claude', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      mode: 'acp',
      version: 0,
      preferences: { model: 'fixture-pro', effort: 'high' }
    })
  })
  expect(preferences.ok, await preferences.text()).toBe(true)
  await expect(workbench.get('/api/v1/settings/ai/profiles')).resolves.toMatchObject({
    profiles: []
  })
  await expect(workbench.get('/api/v1/agent/providers')).resolves.toEqual(
    expect.arrayContaining([
      expect.objectContaining({ provider: 'claude', available: true, terminalAvailable: true }),
      expect.objectContaining({ provider: 'codex', available: true, terminalAvailable: false }),
      expect.objectContaining({ provider: 'external', terminalAvailable: false })
    ])
  )
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('button', { name: '新建 Agent 标签' }).click()
  await page
    .getByRole('group', { name: '新标签类型' })
    .getByRole('button', { name: '终端' })
    .click()
  await page.getByRole('button', { name: /Claude Code.*可用/ }).click()
  const panel = agent.getByRole('region', { name: 'Agent 原生 CLI 终端' })
  await expect(panel.getByText('退出码 0')).toBeVisible()
  expect(workbench.logs).toContain('使用 go PTY')
  await expect(panel.locator('.xterm-accessibility-tree')).toContainText(
    'BRAND TERMINAL: ' + root.root
  )
  await expect(panel.locator('.xterm-accessibility-tree')).toContainText('--effort=high')
  await expect(panel.locator('.xterm-accessibility-tree')).toContainText('--model=fixture-pro')

  const { version } = await workbench.get('/api/v1/settings/ai/connections')
  const disabled = await fetch(workbench.url + '/api/v1/settings/ai/connections', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ provider: 'claude', version, enabled: false })
  })
  expect(disabled.ok, await disabled.text()).toBe(true)
  await expect(workbench.get('/api/v1/agent/providers')).resolves.toEqual(
    expect.arrayContaining([
      expect.objectContaining({ provider: 'claude', available: false, terminalAvailable: false })
    ])
  )
  const denied = await fetch(
    workbench.url + '/api/v1/settings/ai/profiles/claude/terminal/' + crypto.randomUUID(),
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: workbench.url },
      body: JSON.stringify({ workspaceId: root.id })
    }
  )
  expect(denied.status).toBe(503)
})

test('Agent 全文能找回较早正文，图片和文本可一起交接并在新草稿恢复', async ({
  page,
  workbench
}) => {
  const workspace = await project(workbench, '交接项目')
  const source = await session(workbench, 'codex', workspace.id)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const textbox = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const send = agent.getByRole('button', { name: '发送', exact: true })
  await textbox.fill('请检查这张图')
  await agent.getByLabel('选择图片或文本附件').setInputFiles({
    name: '交接图片.png',
    mimeType: 'image/png',
    buffer: await readFile(new URL('../src/assets/bot/portraits/researcher.png', import.meta.url))
  })
  await send.click()
  await expect(agent.getByText('ACP 已收到随本轮发送的 PNG。')).toBeVisible()
  await expect(agent.getByRole('img', { name: '交接图片.png' })).toBeVisible()

  await textbox.fill('随后附加文本')
  await agent.getByLabel('选择图片或文本附件').setInputFiles({
    name: '交接说明.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('这是文本附件原件。')
  })
  await send.click()
  await expect(agent.getByText('模型 fixture-default，等级 medium')).toBeVisible()
  await expect(agent.getByText('交接说明.txt', { exact: true })).toBeVisible()

  const matched = await workbench.get(
    '/api/v1/agent/sessions?query=' + encodeURIComponent('ACP 已收到随本轮发送的 PNG')
  )
  expect(matched.map((item) => item.id)).toEqual([source.id])
  const historyButton = page.getByRole('button', { name: '代理对话历史', exact: true })
  await historyButton.click()
  const history = page.getByRole('dialog', { name: '代理对话历史' })
  await history.getByRole('textbox', { name: '搜索 Agent 对话' }).fill('ACP 已收到随本轮发送的 PNG')
  await history.getByRole('button', { name: '交接给其他 Agent' }).click()
  const transfer = page.getByRole('dialog', { name: '交接给其他 Agent' })
  await transfer.getByRole('checkbox', { name: '交接图片.png' }).check()
  await transfer.getByRole('checkbox', { name: '交接说明.txt' }).check()
  await transfer.getByRole('button', { name: '准备交接' }).click()
  await expect(agent.getByRole('button', { name: '移除 交接图片.png' })).toBeVisible()
  await expect(agent.getByRole('button', { name: '移除 交接说明.txt' })).toBeVisible()
  const items = await workbench.get('/api/v1/agent/sessions')
  const saved = items.find((item) => item.id !== source.id)
  expect(saved.draftAttachments.map((file) => file.name)).toEqual(['交接图片.png', '交接说明.txt'])
  expect(await workbench.get('/api/v1/agent/sessions/' + saved.id + '/turns')).toEqual([])
})

test('Agent 页内浏览真实目录，取消保留表单，确认后才登记项目', async ({
  page,
  workbench
}, info) => {
  const root = await realpath(workbench.directory)
  const projectRoot = join(root, '项目 甲')
  await mkdir(projectRoot)
  await mkdir(join(root, '项目 乙'))
  await writeFile(join(root, '普通文件.txt'), '仅用于检查目录列表')

  const denied = await fetch(workbench.url + '/api/v1/settings/workspaces/browse-directory', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Origin: 'https://example.invalid' },
    body: JSON.stringify({ path: root })
  })
  expect(denied.status).toBe(403)

  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await page
    .getByRole('main', { name: 'Agent 工作台' })
    .getByRole('button', { name: '打开本地文件夹' })
    .click()
  const dialog = page.getByRole('dialog', { name: '打开本地文件夹' })
  const browse = dialog.getByRole('button', { name: '选择本机目录' })
  const path = dialog.getByRole('textbox', { name: '本地文件夹' })
  const missing = join(root, '不存在')
  await path.fill(missing)
  await browse.click()
  const browser = page.getByRole('dialog', { name: '选择本机目录' })
  const address = browser.getByRole('textbox', { name: '目录路径' })
  const confirm = browser.getByRole('button', { name: '选择此目录' })
  await expect(browser.getByRole('alert')).toContainText('请输入存在且可访问的本机绝对目录')
  await expect(confirm).toBeDisabled()
  await page.keyboard.press('Escape')
  await expect(path).toHaveValue(missing)
  await expect(browse).toBeFocused()

  await path.fill(root)
  await browse.click()
  await expect(address).toHaveValue(root)
  await expect(browser.getByRole('button', { name: '项目 甲', exact: true })).toBeVisible()
  await expect(browser.getByText('普通文件.txt')).toHaveCount(0)
  await browser.screenshot({
    path: info.outputPath('agent-directory-browser.png'),
    animations: 'disabled'
  })
  await browser.getByRole('button', { name: '项目 乙', exact: true }).click()
  await expect(browser.getByText('此目录没有可显示的子文件夹')).toBeVisible()
  await browser.getByRole('button', { name: '上一级目录' }).click()
  await expect(browser.getByRole('button', { name: '项目 甲', exact: true })).toBeVisible()
  await address.fill(projectRoot)
  await expect(confirm).toBeDisabled()
  await address.press('Enter')
  await expect(confirm).toBeEnabled()
  await confirm.click()
  await expect(path).toHaveValue(projectRoot)
  await expect(dialog.getByRole('textbox', { name: '项目名称' })).toHaveValue('项目 甲')
  expect(await workbench.get('/api/v1/settings/workspaces')).toEqual([])
  await dialog.getByRole('button', { name: '添加并打开' }).click()
  await expect
    .poll(() => workbench.get('/api/v1/settings/workspaces'))
    .toEqual([expect.objectContaining({ name: '项目 甲', root: projectRoot })])
})

/** 四个可打开原生终端的 Agent 使用完全相同的浏览器验收步骤。 */
const terminalProviders = [
  { name: 'Claude Code', provider: 'claude', program: 'claude', field: 'claudeTerminalProgram' },
  { name: 'Codex', provider: 'codex', program: 'codex', field: 'codexTerminalProgram' },
  {
    name: 'Antigravity',
    provider: 'antigravity',
    program: 'agy',
    field: 'antigravityTerminalProgram'
  },
  { name: 'Pi', provider: 'external', program: 'pi-terminal.cjs' }
]

for (const source of terminalProviders) {
  test(
    source.name + ' 原生终端归档，支持切回存活进程与重启后继续同一会话',
    async ({ page, workbench }) => {
      test.skip(process.platform === 'win32', '原生终端夹具使用 POSIX 程序入口')
      test.setTimeout(60_000)
      const fixture = new URL('./fixtures/agent-terminal.cjs', import.meta.url)
      if (source.field) {
        const program = join(workbench.directory, source.program)
        await copyFile(fixture, program)
        await chmod(program, 0o700)
        workbench[source.field] = program
      } else {
        workbench.catalogHome = join(workbench.directory, 'pi-history-home')
        const bin = join(workbench.catalogHome, '.local', 'bin')
        const pkg = join(bin, 'node_modules', '@earendil-works/pi-coding-agent')
        await mkdir(pkg, { recursive: true })
        await copyFile(fixture, join(pkg, source.program))
        await writeFile(
          join(pkg, 'package.json'),
          JSON.stringify({
            name: '@earendil-works/pi-coding-agent',
            version: '1.8.0',
            bin: { pi: source.program }
          })
        )
        await writeFile(join(bin, 'pi'), '', { mode: 0o700 })
        const acp = join(bin, 'node_modules', 'pi-acp')
        await mkdir(acp, { recursive: true })
        await copyFile(new URL('./fixtures/acp.cjs', import.meta.url), join(acp, 'cli.cjs'))
        await writeFile(
          join(acp, 'package.json'),
          JSON.stringify({
            name: 'pi-acp',
            version: '1.8.0',
            bin: { 'pi-acp': 'cli.cjs' }
          })
        )
        await writeFile(join(bin, 'pi-acp'), '', { mode: 0o700 })
      }
      await workbench.restart()
      if (source.provider === 'external') {
        const added = await page.request.post(
          workbench.url + '/api/v1/settings/ai/directory/pi/add',
          { data: {} }
        )
        expect(added.status(), await added.text()).toBe(200)
      }
      const workspace = await project(workbench, '项目终端归档验证')
      await page.goto(workbench.url)
      const entry = page.getByRole('button', { name: 'Agent 工作台', exact: true })
      await entry.click()
      const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
      const sidebar = page.getByRole('complementary', { name: 'Agent 项目' })
      const scopes = sidebar.getByRole('group', { name: '会话范围' })
      const activeScope = scopes.getByRole('button', { name: /^运行中\s*1$/ })
      const idleScope = scopes.getByRole('button', { name: /^运行中\s*0$/ })
      await agent.getByRole('button', { name: '新建 Agent 标签' }).click()
      await page
        .getByRole('group', { name: '新标签类型' })
        .getByRole('button', { name: '终端' })
        .click()
      await page.getByRole('button', { name: new RegExp(source.name + '.*可用') }).click()
      const panel = agent.getByRole('region', { name: 'Agent 原生 CLI 终端' })
      await expect(panel.getByText(/首条消息提交后保存/)).toBeVisible()
      await expect(panel.locator('.xterm-accessibility-tree')).toContainText(workspace.root)
      await expect(idleScope).toBeVisible()
      expect(await workbench.get('/api/v1/agent/sessions')).toEqual([])

      const first = 'terminal history pending question'
      const next = 'terminal history follow-up'
      await panel.locator('.xterm-helper-textarea').focus()
      await page.keyboard.type(first, { delay: 18 })
      await expect(sidebar.getByRole('button', { name: new RegExp(first) })).toHaveCount(0)
      await page.keyboard.press('Enter')
      const row = sidebar.getByRole('button', { name: new RegExp(first) })
      await expect(panel.locator('.xterm-accessibility-tree')).toContainText(first)
      await expect
        .poll(() => workbench.get('/api/v1/agent/sessions'))
        .toMatchObject([
          {
            kind: 'terminal',
            provider: source.provider,
            workspaceId: workspace.id,
            title: first,
            activity: 'running'
          }
        ])
      await expect(row.getByText('等待回复', { exact: true })).toBeVisible()
      await activeScope.click()
      await expect(row).toBeVisible()
      await expect(scopes.getByRole('button', { name: /^待处理\s*0$/ })).toBeVisible()
      await scopes.getByRole('button', { name: /^全部/ }).click()
      await expect(panel.getByText(/已保存到代理历史/)).toBeVisible()
      const [saved] = await workbench.get('/api/v1/agent/sessions')
      expect(saved).toMatchObject({
        kind: 'terminal',
        provider: source.provider,
        workspaceId: workspace.id,
        title: first
      })

      await row.click()
      await expect(agent.getByText('等待回复', { exact: true })).toBeVisible()
      await expect(agent.getByText('已中断', { exact: true })).toHaveCount(0)
      const continueButton = agent.getByRole('button', { name: '在终端继续' })
      const firstResume = page.waitForResponse((response) =>
        response.url().endsWith('/terminal/resume')
      )
      await continueButton.click()
      expect(await (await firstResume).json()).toEqual({ id: saved.id })
      await expect(panel).toBeVisible()
      /** 提交夹具交互信号，由真实 PTY 报告相应状态。
       * @param {string} value 本次夹具交互命令。
       * @returns 终端按键提交完成。
       */
      async function signalTerminal(value) {
        await panel.locator('.xterm-helper-textarea').focus()
        await page.keyboard.type(value)
        await page.keyboard.press('Enter')
      }
      await signalTerminal('fixture permission')
      const pendingScope = scopes.getByRole('button', { name: /^待处理\s*1$/ })
      await expect(row.getByText('等待你授权', { exact: true })).toBeVisible()
      await expect(idleScope).toBeVisible()
      await pendingScope.click()
      await expect(row).toBeVisible()
      await scopes.getByRole('button', { name: /^全部/ }).click()
      await signalTerminal('fixture question')
      await expect(row.getByText('等待你回答', { exact: true })).toBeVisible()
      await expect(pendingScope).toBeVisible()
      await signalTerminal('fixture resume')
      await expect(row.getByText('等待回复', { exact: true })).toBeVisible()
      await expect(activeScope).toBeVisible()
      await panel.locator('.xterm-helper-textarea').focus()
      await page.keyboard.type(next, { delay: 18 })
      await page.keyboard.press('Enter')
      const reply = '终端公开回复：' + next
      await expect
        .poll(() => workbench.get('/api/v1/agent/sessions/' + saved.id + '/turns'))
        .toMatchObject([
          { request: first, reply: '', state: 'waiting_reply' },
          { request: next, reply, state: 'completed' }
        ])
      expect(await workbench.get('/api/v1/agent/sessions')).toHaveLength(1)
      await expect(row.getByText('等待回复', { exact: true })).toHaveCount(0)
      await expect(row.getByText('运行中', { exact: true })).toBeVisible()
      await expect(activeScope).toBeVisible()
      await signalTerminal('fixture finish')
      await expect(row.getByText('运行中', { exact: true })).toHaveCount(0)
      await expect(idleScope).toBeVisible()
      const turns = await workbench.get('/api/v1/agent/sessions/' + saved.id + '/turns')
      expect(
        await workbench.get('/api/v1/agent/sessions/' + saved.id + '/turns?before=' + turns[1].id)
      ).toEqual([turns[0]])
      await page.keyboard.type(first + ' again', { delay: 18 })
      await page.keyboard.press('Enter')
      await expect(row.getByText('等待回复', { exact: true })).toBeVisible()
      await expect(activeScope).toBeVisible()
      await agent.getByRole('button', { name: '关闭终端标签', exact: true }).click()
      await page
        .getByRole('dialog', { name: '结束终端会话？' })
        .getByRole('button', { name: '结束会话', exact: true })
        .click()
      await expect(panel).toHaveCount(0)
      await expect(row.getByText('等待回复', { exact: true })).toHaveCount(0)
      await expect(idleScope).toBeVisible()
      await row.click()
      await expect(agent.getByText('终端历史 · 只读')).toBeVisible()
      await expect(agent.getByText(reply, { exact: true })).toBeVisible()
      await expect(agent.getByText('已中断', { exact: true })).toHaveCount(2)
      await expect(agent.getByText('等待回复', { exact: true })).toHaveCount(0)
      await expect(agent.getByRole('textbox', { name: 'Agent 消息内容' })).toHaveCount(0)

      await workbench.restart()
      await page.goto(workbench.url)
      await entry.click()
      await page.getByRole('button', { name: '代理对话历史', exact: true }).click()
      const history = page.getByRole('dialog', { name: '代理对话历史' })
      await history.getByRole('textbox', { name: '搜索 Agent 对话' }).fill(reply)
      await history.getByRole('button', { name: first, exact: true }).click()
      const preview = page.getByRole('dialog', { name: first })
      await expect(preview.getByRole('article').getByText(first, { exact: true })).toBeVisible()
      await expect(preview.getByText(reply, { exact: true })).toBeVisible()
      await expect(preview.getByText(/不应/)).toHaveCount(0)
      await page.keyboard.press('Escape')
      await page.keyboard.press('Escape')
      await row.click()
      const secondResume = page.waitForResponse((response) =>
        response.url().endsWith('/terminal/resume')
      )
      await continueButton.click()
      const restored = await secondResume
      expect(restored.status(), await restored.text()).toBe(200)
      const restoredTerminal = await restored.json()
      expect(restoredTerminal.id).not.toBe(saved.id)
      const reconnected = await page.request.post(
        workbench.url + '/api/v1/agent/sessions/' + saved.id + '/terminal/resume',
        { data: {} }
      )
      expect(await reconnected.json()).toEqual(restoredTerminal)
      await expect(panel.locator('.xterm-accessibility-tree')).toContainText(
        'fixture resumed native conversation'
      )
      const continuation = 'terminal resumed follow-up'
      await signalTerminal(continuation)
      await expect
        .poll(async () => {
          const savedTurns = await workbench.get('/api/v1/agent/sessions/' + saved.id + '/turns')
          return savedTurns.map((item) => item.request)
        })
        .toEqual([first, next, first + ' again', continuation])
      expect(await workbench.get('/api/v1/agent/sessions')).toHaveLength(1)
    }
  )
}

test('长会话在 Bot 及 Agent 的历史详情逐页加载并限制可见正文数量', async ({ page, workbench }) => {
  test.setTimeout(90_000)
  const bot = await workbench.createBot('历史分页 Bot', 'codex')
  const agentSession = await session(workbench, 'claude', '')
  const created = await page.request.post(
    workbench.url + '/api/v1/bots/' + bot + '/conversations',
    {
      data: { requestId: crypto.randomUUID() }
    }
  )
  expect(created.ok(), await created.text()).toBe(true)
  const botConversation = await created.json()
  const botPrefix = '长 Bot 测试消息'
  const agentPrefix = '长 Agent 测试任务'

  /** 通过正式入口独立写入有序消息，长会话超过三页。
   * @param {string} path 接收轮次的 Go API。
   * @param {string} prefix 每条用户消息的可辨识前缀。
   * @param {number} count 本会话要保存的轮次数量。
   * @param {string} [conversationId] Bot 指定会话身份。
   * @returns {Promise<void>} 所有夹具正文已结算。
   */
  async function seed(path, prefix, count, conversationId) {
    for (let index = 1; index <= count; index++) {
      const response = await fetch(workbench.url + path, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id: crypto.randomUUID(), text: prefix + index, conversationId }),
        signal: AbortSignal.timeout(15_000)
      })
      expect(response.ok, await response.text()).toBe(true)
    }
  }

  await Promise.all([
    seed('/api/v1/bots/' + bot + '/chat', botPrefix, 41, botConversation.id),
    seed('/api/v1/agent/sessions/' + agentSession.id + '/turns', agentPrefix, 81)
  ])

  /** 连续查看三页，验证切页后旧 DOM 已释放且可返回较新一页。
   * @param {import('@playwright/test').Locator} root 包含翻页控件及正文的区域。
   * @param {string} prefix 本组消息的前缀。
   * @param {number[]} last 最新到最早各页至少包含的一条明确消息。
   * @param {number[]} pageMessages 各页允许渲染的最大公开消息数。
   * @returns {Promise<void>} 已读回较新页。
   */
  async function verifyPages(root, prefix, last, pageMessages) {
    const older = root.getByRole('button', { name: '加载更早记录', exact: true })
    const newer = root.getByRole('button', { name: '返回较新记录', exact: true })
    for (const [index, number] of last.entries()) {
      if (index > 0) await older.click()
      await expect(
        root.getByRole('article').getByText(prefix + number, { exact: true })
      ).toBeVisible()
      await expect(root.getByRole('article')).toHaveCount(pageMessages[index])
      if (index > 0)
        await expect(
          root.getByRole('article').getByText(prefix + last[index - 1], { exact: true })
        ).toHaveCount(0)
    }
    await expect(older).toHaveCount(0)
    await newer.click()
    await expect(
      root.getByRole('article').getByText(prefix + last[1], { exact: true })
    ).toBeVisible()
    await expect(root.getByRole('article')).toHaveCount(pageMessages[1])
  }

  await page.goto(workbench.url)
  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  const toggleHistory = nav.getByRole('button', { name: '代理对话历史', exact: true })
  const dockPosition = await nav.boundingBox()
  await toggleHistory.click()
  const botHistory = page.getByRole('dialog', { name: '代理对话历史' })
  await expect(botHistory).toBeVisible()
  expect(await nav.boundingBox()).toEqual(dockPosition)
  await toggleHistory.click()
  await expect(botHistory).toBeHidden()
  await toggleHistory.click()
  await botHistory.getByRole('button', { name: '打开对话', exact: true }).click()
  await verifyPages(page.getByLabel('已保存正文'), botPrefix, [41, 21, 1], [40, 40, 2])
  await page.keyboard.press('Escape')
  await nav.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await verifyPages(agent.getByRole('log'), agentPrefix, [81, 41, 1], [40, 40, 1])

  await toggleHistory.click()
  const history = page.getByRole('dialog', { name: '代理对话历史' })
  await expect(history).toBeVisible()
  expect(await nav.boundingBox()).toEqual(dockPosition)
  await history.getByRole('button', { name: agentPrefix + '1', exact: true }).click()
  const agentPreview = page.getByRole('dialog', { name: agentPrefix + '1' })
  await verifyPages(agentPreview, agentPrefix, [81, 41, 1], [80, 80, 2])
  await agentPreview.getByRole('button', { name: '返回历史', exact: true }).click()
  await history.getByRole('button', { name: botPrefix + '1', exact: true }).click()
  await verifyPages(
    page.getByRole('dialog', { name: botPrefix + '1' }),
    botPrefix,
    [41, 21, 1],
    [40, 40, 2]
  )
})

test('主 Bot 派发到已选 Agent，重复请求只保留一轮真实交付', async ({ page, workbench }) => {
  const workspace = await project(workbench, '协作项目')
  const chat = await session(workbench, 'codex', workspace.id)
  const data = {
    requestId: crypto.randomUUID(),
    text: '帮我梳理这段说明',
    target: { kind: 'agent', ownerId: chat.id, conversationId: chat.id }
  }
  const path = workbench.url + '/api/v2/conversations/main-bot/messages'
  const sent = await page.request.post(path, { data })
  expect(sent.status(), await sent.text()).toBe(202)
  const accepted = await sent.json()
  expect(accepted.messages.at(-1).kind).toBe('ack')
  await expect
    .poll(async () => (await workbench.get('/api/v2/tasks/' + data.requestId)).phase, {
      timeout: 15000
    })
    .toBe('succeeded')
  expect(await (await page.request.post(path, { data })).json()).toEqual(accepted)
  const turns = await workbench.get('/api/v1/agent/sessions/' + chat.id + '/turns')
  expect(turns).toHaveLength(1)
  const snapshot = await workbench.get('/api/v2/conversations/main-bot/snapshot')
  expect(snapshot.tasks[0].steps[0]).toMatchObject({
    id: turns[0].id,
    kind: 'agent',
    conversationId: chat.id
  })
})

test('主 Bot 明确选择沿用项目和连接新建 Agent，原会话保持空白', async ({ page, workbench }) => {
  const workspace = await project(workbench, '独立分析项目')
  const source = await session(workbench, 'codex', workspace.id)
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('@新Agent 帮我核对文档')
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  const choice = main.getByRole('button', { name: /沿用项目和连接新建/ })
  await expect(choice).toBeVisible()
  expect(await workbench.get('/api/v1/agent/sessions')).toHaveLength(1)
  const result = page.waitForResponse(
    (r) => r.url().endsWith('/actions') && r.request().method() === 'POST'
  )
  await choice.click()
  const accepted = await result
  expect(accepted.status(), await accepted.text()).toBe(202)
  await expect(main.getByText('任务已完成，结果和审批记录见下方。')).toBeVisible({ timeout: 15000 })
  const { task } = await accepted.json()
  const sent = await workbench.get('/api/v2/tasks/' + task.taskId)
  const next = sent.steps[0].targetId
  expect(next).not.toBe(source.id)
  expect(sent.steps[0].conversationId).toBe(next)
  const sessions = await workbench.get('/api/v1/agent/sessions')
  expect(sessions).toHaveLength(2)
  expect(sessions.find((s) => s.id === next)).toMatchObject({
    workspaceId: workspace.id,
    provider: 'codex'
  })
  expect(await workbench.get('/api/v1/agent/sessions/' + source.id + '/turns')).toEqual([])
  expect(await workbench.get('/api/v1/agent/sessions/' + next + '/turns')).toHaveLength(1)
})
