import { randomUUID } from 'node:crypto'
import { copyFile, readFile, readdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

test('本机 Codex 可直接用于工作台，只确认缺少的适配器', async ({ page, workbench }) => {
  test.skip(process.platform === 'win32', '本机 CLI 夹具使用 POSIX 脚本')
  workbench.codexTerminalProgram = join(workbench.directory, 'codex')
  workbench.codexAdapterProgram = join(workbench.directory, 'codex-acp.cjs')
  await writeFile(
    workbench.codexTerminalProgram,
    '#!/bin/sh\nif [ "$1" = --version ]; then printf "codex-cli 3.4.5\\n"; else printf "Logged in\\n"; fi\n',
    { mode: 0o700 }
  )
  await workbench.restart()
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '添加 AI', exact: true }).click()
  await settings.getByRole('button', { name: '安装适配器 Codex', exact: true }).click()
  await expect(settings.getByText('只补齐缺少的组件。')).toBeVisible()
  await expect(settings.getByText('适配器版本', { exact: true })).toBeVisible()
  // 确认前本机已有适配器，Go 应再次检查并复用两个组件。
  await copyFile(new URL('./fixtures/acp.cjs', import.meta.url), workbench.codexAdapterProgram)
  const installed = page.waitForResponse((response) =>
    response.url().endsWith('/api/v1/settings/ai/directory/codex/install')
  )
  await settings.getByRole('button', { name: '安装适配器', exact: true }).click()
  const response = await installed
  expect(response.request().postDataJSON().component).toBe('adapter')
  expect(response.status()).toBe(202)
  await expect(settings.getByText(/所需组件已就绪/)).toBeVisible()
  const connection = await workbench.get('/api/v1/settings/ai/connections')
  expect(connection.connections.find(({ provider }) => provider === 'codex').mode).toBe('acp')
  const tools = await readdir(join(workbench.directory, 'web-agent-tools'))
  for (const platform of tools) {
    expect(await readdir(join(workbench.directory, 'web-agent-tools', platform))).not.toContain(
      'codex'
    )
  }
})

test('公共设置自动检查本机 Git 并保留手动复检', async ({ page, workbench }) => {
  const path = '/api/v1/settings/git'
  const git = await workbench.get(path)
  expect(['available', 'missing', 'check-failed']).toContain(git.status)
  const rejected = await page.request.post(workbench.url + path + '/install', {
    headers: { Origin: 'https://example.test' },
    data: {}
  })
  expect(rejected.status()).toBe(403)
  const unknown = await page.request.get(
    workbench.url + '/api/v1/settings/workspaces/' + randomUUID() + '/git'
  )
  expect(unknown.status()).toBe(404)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  const autoCheck = page.waitForResponse((response) => new URL(response.url()).pathname === path)
  await settings.getByRole('button', { name: '工作空间', exact: true }).click()
  expect((await autoCheck).ok()).toBe(true)
  const panel = settings.getByRole('region', { name: '本机 Git' })
  await expect(panel.getByRole('status')).not.toContainText('正在检查 Git')
  if (git.status === 'available') {
    await expect(panel.getByRole('status')).toContainText(git.version)
    await expect(panel.getByRole('status')).toContainText(git.path)
  }
  const recheck = page.waitForResponse((response) => new URL(response.url()).pathname === path)
  await panel.getByRole('button', { name: '重新检查 Git' }).click()
  expect((await recheck).ok()).toBe(true)
})

test('公共设置保存终端运行方式并确认本机服务重启', async ({ page, workbench }) => {
  const path = '/api/v1/settings/server'
  const before = await workbench.get(path)
  expect(before.ptyBackend).toBe('auto')
  const foreign = await page.request.post(workbench.url + path + '/restart', {
    headers: { Origin: 'https://example.test' },
    data: { instanceId: before.instanceId }
  })
  expect(foreign.status()).toBe(403)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '本机服务', exact: true }).click()
  const backend = settings.getByRole('combobox', { name: '终端运行方式' })
  await expect(backend).toContainText('自动选择')
  await backend.click()
  await page.getByRole('option', { name: '兼容终端模式', exact: true }).click()
  await settings.getByRole('button', { name: '保存终端设置' }).click()
  await expect(settings.getByText('终端设置已保存')).toBeVisible()
  expect(JSON.parse(await readFile(join(workbench.directory, 'server.json'), 'utf8'))).toEqual({
    ptyBackend: 'node'
  })

  await settings.getByRole('button', { name: '重启本机服务' }).click()
  const confirm = page.getByRole('dialog', { name: '确认重启本机服务' })
  await confirm.getByRole('button', { name: '取消' }).click()
  await expect(workbench.get(path)).resolves.toMatchObject({ instanceId: before.instanceId })
  await settings.getByRole('button', { name: '重启本机服务' }).click()
  await confirm.getByRole('button', { name: '确认重启' }).click()
  await expect(settings.getByText('本机服务已重启')).toBeVisible({ timeout: 22_000 })
  const after = await workbench.get(path)
  expect(after.instanceId).not.toBe(before.instanceId)
  expect(after.ptyBackend).toBe('node')
  const repeated = await page.request.post(workbench.url + path + '/restart', {
    data: { instanceId: before.instanceId }
  })
  expect(repeated.status()).toBe(409)
  await expect(backend).toContainText('兼容终端模式')
  await page.setViewportSize({ width: 320, height: 812 })
  const categories = settings.getByRole('navigation', { name: '设置分类' })
  await expect
    .poll(() => categories.evaluate((element) => element.scrollWidth <= element.clientWidth))
    .toBe(true)
  await expect(settings.getByRole('button', { name: '重启本机服务' })).toBeInViewport()
})

test('目录连接可在工作台终端授权，首次更正后收到 Bot 回复', async ({ page, workbench }) => {
  test.skip(process.platform === 'win32', '目录识别夹具依赖 POSIX 的用户级标准目录')
  await workbench.prepareInstalledCatalogTool(true)
  const added = await fetch(workbench.url + '/api/v1/settings/ai/directory/kimi/add', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}'
  })
  expect(added.status, await added.text()).toBe(200)
  await page.goto(workbench.url)

  await page.getByRole('button', { name: '新建 Bot', exact: true }).click()
  const bot = page.getByRole('dialog', { name: '新建 Bot', exact: true })
  await bot.getByRole('combobox', { name: '共享工具连接' }).click()
  await page.getByRole('option', { name: /Kimi Code CLI 1/ }).click()
  await bot.getByRole('textbox', { name: 'Bot 名称' }).fill('授权测试 Bot')
  await bot.getByRole('textbox', { name: 'Bot 指令' }).fill('返回固定测试正文。')
  await bot.getByRole('button', { name: '创建 Bot', exact: true }).click()
  await expect(bot).toBeHidden()
  const history = page.getByRole('region', { name: '历史对话', exact: true })
  const input = history.getByRole('textbox', { name: '消息内容' })
  const send = history.getByRole('button', { name: '发送消息' })
  await input.fill('授权前发送')
  await send.click()
  await expect(history.getByText(/此 AI 连接尚未授权/)).toBeVisible()
  await expect(history.getByText('Fixture auth detail is private')).toHaveCount(0)

  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: 'AI 设置', exact: true }).click()
  await settings.getByRole('button', { name: '管理 Kimi Code CLI 1', exact: true }).click()
  await settings.getByRole('button', { name: '打开登录终端', exact: true }).click()
  const terminal = page.getByRole('dialog', { name: 'Kimi Code CLI 1 · 登录终端' })
  await expect(
    terminal.getByRole('listitem').filter({ hasText: /^FIXTURE-LOGIN-READY$/ })
  ).toBeVisible()
  await terminal.locator('.xterm-helper-textarea').pressSequentially('fixture-confirm')
  await terminal.locator('.xterm-helper-textarea').press('Enter')
  await expect(
    terminal.getByRole('listitem').filter({ hasText: /^FIXTURE-LOGIN-DONE$/ })
  ).toBeVisible()
  await terminal.getByRole('button', { name: '关闭原生 CLI', exact: true }).click()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()

  await input.fill('授权后发送')
  await send.click()
  await expect(
    history.getByText('模型 fixture-default，等级 medium', { exact: true })
  ).toBeVisible()
  const registered = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
    data: { id: randomUUID(), name: 'Kimi 工具测试目录', root: workbench.directory, version: 0 }
  })
  expect(registered.ok()).toBe(true)
  const workspace = await registered.json()
  await history.getByRole('button', { name: '当前对话设置' }).click()
  const panel = page.getByRole('complementary', { name: '对话设置' })
  await expect(panel.getByRole('combobox', { name: '文件访问' })).toHaveCount(0)
  await panel.getByRole('combobox', { name: '本次工作目录' }).click()
  await page.getByRole('option', { name: 'Kimi 工具测试目录' }).click()
  await panel.getByRole('button', { name: '保存设置' }).click()
  await expect(panel).toHaveCount(0)
  await input.fill('只测试一次性授权：Kimi 工作目录')
  await send.click()
  const permission = history.getByRole('region', { name: '一次性授权' })
  await permission.getByRole('button', { name: '允许本次' }).click()
  await expect(history.getByText('已收到一次性允许。', { exact: true })).toBeVisible()
  expect((await workbench.acpEvents()).trim().split('\n').map(JSON.parse)).toContainEqual(
    expect.objectContaining({
      method: 'session/new',
      cwd: workspace.root,
      processDirectory: workspace.root
    })
  )
})

test('进入 AI 设置时自动检查所有已添加的连接', async ({ page, workbench }) => {
  const requests = []
  const firstClaudeCheck = Promise.withResolvers()
  let failClaude = false
  let signedOutClaude = true
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === '/api/v1/settings/ai/check')
      requests.push(url.searchParams.get('provider'))
  })
  await page.route('**/api/v1/settings/ai/check?provider=claude', async (route) => {
    await firstClaudeCheck.promise
    if (failClaude) await route.fulfill({ status: 503, json: { error: '诊断服务暂不可用' } })
    else if (signedOutClaude)
      await route.fulfill({
        json: { status: 'signed-out', version: '2.1.5', checkedAt: '2026-12-09T00:00:00Z' }
      })
    else await route.continue()
  })
  await page.goto(workbench.url)
  const open = page.getByRole('button', { name: '设置', exact: true })
  const settings = page.getByRole('main', { name: '设置', exact: true })
  const connections = settings.getByRole('region', { name: 'AI 连接', exact: true })
  const statuses = connections.getByRole('status')
  try {
    await open.click()
    await expect(statuses).toHaveText(['CLI · 未安装', 'CLI · 正在检查本机安装信息…'])
    await expect(settings.getByRole('combobox', { name: '默认 AI', exact: true })).toBeEnabled()
  } finally {
    firstClaudeCheck.resolve()
  }
  await expect(statuses).toHaveText(['CLI · 未安装', '2.1.5 · 未登录'])
  await expect(statuses.nth(1)).toHaveAttribute('title', /2\.1\.5 · 未登录 · 检查时间/)
  await expect(statuses.nth(0)).toHaveAttribute('title', /未安装 · 检查时间/)
  expect([...requests].sort()).toEqual(['claude', 'codex'])

  const claude = connections.getByRole('switch', { name: 'Claude Code启用状态' })
  await claude.click()
  await expect(claude).not.toBeChecked()
  expect(requests).toHaveLength(2)
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  failClaude = true
  await settings.getByRole('button', { name: 'AI 设置', exact: true }).click()
  await expect(statuses).toHaveText(['CLI · 未安装', 'CLI · 已停用 · 检查失败'])
  expect(requests.slice(2).sort()).toEqual(['claude', 'codex'])
  await connections.getByRole('button', { name: '查看详情 Claude Code', exact: true }).click()
  await expect(connections.getByText('未能从本地服务取得此连接的检查结果。')).toBeVisible()
  failClaude = false
  signedOutClaude = false
  await connections.getByRole('button', { name: '重试 Claude Code', exact: true }).click()
  await expect(statuses).toHaveText(['CLI · 未安装', 'CLI · 已停用 · 未安装'])
  expect(requests.slice(4)).toEqual(['claude'])

  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await open.click()
  await expect(statuses).toHaveText(['CLI · 未安装', 'CLI · 已停用 · 未安装'])
  await expect(claude).not.toBeChecked()
  expect(requests.slice(5).sort()).toEqual(['claude', 'codex'])
})

test('工具更新显示真实版本，确认、失败重试及关闭后进度均保留', async ({
  page,
  workbench
}, testInfo) => {
  const profile = await page.request.put(workbench.url + '/api/v1/settings/ai/profiles', {
    data: {
      revision: 0,
      defaultId: '',
      profiles: [
        {
          id: randomUUID(),
          name: '更新期间可管理的 Codex',
          provider: 'codex',
          mode: 'acp',
          enabled: true,
          command: '',
          args: [],
          environment: [],
          preferences: { model: '', effort: '' }
        }
      ]
    }
  })
  expect(profile.status()).toBe(200)
  const version = { latest: '2.1.5', installed: '2.1.4', managed: '', updateAvailable: true }
  await page.route('**/api/v1/settings/ai/check?provider=claude', (route) =>
    route.fulfill({
      json: { status: 'authenticated', version: '2.1.4', checkedAt: new Date().toISOString() }
    })
  )
  await page.route('**/api/v1/settings/ai/release?provider=claude', (route) =>
    route.fulfill({ json: version })
  )
  const installs = []
  let operation
  await page.route('**/api/v1/settings/ai/operation', (route) =>
    route.fulfill({ json: operation || null })
  )
  await page.route('**/api/v1/settings/ai/install?provider=claude', (route) => {
    installs.push(route.request().postDataJSON())
    if (installs.length === 1)
      return route.fulfill({ status: 502, json: { message: '下载未完成' } })
    operation = {
      id: randomUUID(),
      provider: 'claude',
      version: version.latest,
      update: true,
      phase: 'waiting',
      queuedAt: Date.now(),
      startedAt: 0,
      finishedAt: 0
    }
    return route.fulfill({ status: 202, json: operation })
  })
  await page.goto(workbench.url)
  const open = page.getByRole('button', { name: '设置', exact: true })
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await open.click()
  const update = settings.getByRole('button', { name: '更新 Claude Code', exact: true })
  await expect(update).toBeVisible()
  await expect(settings.getByText(/1 个可更新/)).toBeVisible()
  await expect(settings.getByRole('combobox', { name: '思考等级', exact: true })).toBeEnabled()
  await page.screenshot({ path: testInfo.outputPath('ai-overview.png'), animations: 'disabled' })
  await update.click()
  const release = settings.getByRole('region', { name: '更新详情', exact: true })
  await expect(release.getByText('2.1.5 · 稳定版')).toBeVisible()
  expect(installs).toEqual([])
  await page.screenshot({
    path: testInfo.outputPath('ai-update-confirm.png'),
    animations: 'disabled'
  })
  await settings.getByRole('button', { name: '更新', exact: true }).click()
  await expect(release.getByRole('alert')).toContainText('下载未完成')
  await settings.getByRole('button', { name: '重新检查版本', exact: true }).click()
  await expect(release.getByText('2.1.5 · 稳定版')).toBeVisible()
  const request = { version: '2.1.5', background: true, update: true }
  expect(installs).toEqual([request])
  await settings.getByRole('button', { name: '更新', exact: true }).click()
  await expect(settings.getByRole('button', { name: '等待空闲', exact: true })).toBeVisible()
  await settings.getByRole('button', { name: '管理 更新期间可管理的 Codex', exact: true }).click()
  await expect(settings.getByRole('heading', { name: '管理命名连接' })).toBeVisible()
  await settings.getByRole('button', { name: '查看更新状态', exact: true }).click()
  await expect(release.getByRole('heading', { name: '等待空闲', exact: true })).toBeVisible()
  await page.screenshot({
    path: testInfo.outputPath('ai-update-waiting.png'),
    animations: 'disabled'
  })
  await page.reload()
  await open.click()
  await settings.getByRole('button', { name: '等待空闲', exact: true }).click()
  await expect(release.getByRole('heading', { name: '等待空闲', exact: true })).toBeVisible()
  operation = { ...operation, phase: 'running', startedAt: Date.now() }
  await expect(release.getByRole('progressbar')).toBeVisible()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await open.click()
  await expect(release.getByRole('progressbar')).toBeVisible()
  await page.screenshot({
    path: testInfo.outputPath('ai-update-progress.png'),
    animations: 'disabled'
  })
  version.managed = version.latest
  operation = { ...operation, phase: 'done', finishedAt: Date.now(), result: { profileId: '' } }
  await expect(release.getByText(/更新包已安装/)).toBeVisible()
  await release.getByText('查看日志', { exact: true }).click()
  await expect(release.getByText('已校验并发布发行包')).toBeVisible()
  expect(installs).toEqual([request, request])
  await settings.getByRole('button', { name: '完成', exact: true }).click()
  await expect(update).toHaveCount(0)
})

test('公共 AI 设置使用真实 Go 接口并在重启后恢复', async ({ page, workbench }, testInfo) => {
  await page.goto(workbench.url)
  const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await navigation.getByRole('button', { name: '设置', exact: true }).click()

  const defaultAI = settings.getByRole('combobox', { name: '默认 AI', exact: true })
  const defaults = settings.getByRole('region', { name: '新会话默认设置', exact: true })
  const defaultModel = defaults.getByRole('combobox', { name: '默认模型', exact: true })
  const defaultEffort = defaults.getByRole('combobox', { name: '思考等级', exact: true })
  await expect(defaultAI).toHaveText('Codex')
  await expect(defaultEffort).toBeEnabled()
  const [aiBox, modelBox, effortBox] = await Promise.all([
    defaultAI.boundingBox(),
    defaultModel.boundingBox(),
    defaultEffort.boundingBox()
  ])
  await expect(settings).toHaveCSS('width', '1440px')
  await expect(settings.locator('.settings-body')).toHaveCSS('width', '930px')
  expect(modelBox.y).toBeCloseTo(aiBox.y, 0)
  expect(effortBox.y).toBeCloseTo(aiBox.y, 0)
  expect(aiBox.x).toBeLessThan(modelBox.x)
  expect(modelBox.x).toBeLessThan(effortBox.x)
  await defaultAI.click()
  await page.getByRole('option', { name: 'Claude Code', exact: true }).click()
  await expect(settings.getByText('默认 AI 已保存。', { exact: true })).toBeVisible()
  await expect(defaultAI).toHaveText('Claude Code')

  await defaultModel.click()
  await page.getByRole('option', { name: '测试模型 Pro', exact: true }).click()
  await defaultEffort.click()
  await page.getByRole('option', { name: '高', exact: true }).click()
  await settings.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect(settings.getByText('模型设置已保存。', { exact: true })).toBeVisible()

  const manageCodex = settings.getByRole('button', { name: '管理 Codex', exact: true })
  await manageCodex.click()
  await expect(defaults).toBeHidden()
  const codex = settings.getByRole('region', { name: 'Codex 连接设置', exact: true })
  await expect(codex.getByText('CLI', { exact: true })).toBeVisible()
  const connectedModel = codex.getByRole('combobox', { name: '模型', exact: true })
  await expect(connectedModel).toBeEnabled()
  await page.screenshot({ path: testInfo.outputPath('ai-expanded.png'), animations: 'disabled' })
  await connectedModel.click()
  await page.getByRole('option', { name: '测试模型标准版', exact: true }).click()
  await codex.getByRole('combobox', { name: '思考等级', exact: true }).click()
  await page.getByRole('option', { name: '中', exact: true }).click()
  await settings.getByRole('button', { name: '保存设置', exact: true }).click()
  await expect(settings.getByText('模型设置已保存。', { exact: true })).toBeVisible()
  await settings.getByRole('button', { name: '取消', exact: true }).click()
  await expect(defaults).toBeVisible()
  await expect(defaultAI).toHaveText('Claude Code')
  await expect(defaultModel).toHaveText('测试模型 Pro')

  const power = settings.getByRole('switch', { name: 'Codex启用状态' })
  await expect(power).toHaveCSS('width', '36px')
  await expect(power).toHaveCSS('height', '20px')
  await power.click()
  await expect(power).not.toBeChecked()
  await expect(settings.getByText('连接已停用。', { exact: true })).toBeVisible()
  await expect(workbench.get('/api/v1/agent/providers')).resolves.toContainEqual(
    expect.objectContaining({ provider: 'codex', available: false })
  )
  await settings.getByRole('button', { name: '添加 AI', exact: true }).click()
  await expect(settings.getByRole('region', { name: '本机接入方式' })).toContainText('OpenCode')

  await workbench.restart()
  await page.goto(workbench.url)
  await navigation.getByRole('button', { name: '设置', exact: true }).click()
  await expect(defaultAI).toHaveText('Claude Code')
  await expect(defaultModel).toHaveText('测试模型 Pro')
  await expect(defaultEffort).toHaveText('高')
  await expect(power).not.toBeChecked()
  await expect(workbench.get('/api/v1/settings/ai?provider=claude')).resolves.toMatchObject({
    preferences: { model: 'fixture-pro', effort: 'high' }
  })
  await power.click()
  await expect(power).toBeChecked()
  await expect(settings.getByText('连接已启用。', { exact: true })).toBeVisible()
  await expect(workbench.get('/api/v1/settings/ai?provider=codex')).resolves.toMatchObject({
    preferences: { model: 'fixture-default', effort: 'medium' }
  })

  let modelProbeWasBusy = false
  await page.route(
    '**/api/v1/settings/ai/catalog?provider=codex',
    async (route) => {
      modelProbeWasBusy = true
      await route.fulfill({ status: 409, json: { message: '探测额度暂满' } })
    },
    { times: 1 }
  )
  const claude = settings.getByRole('switch', { name: 'Claude Code启用状态' })
  await claude.click()
  await expect(settings.getByText('连接已停用。', { exact: true })).toBeVisible()
  await expect(defaultAI).toHaveText('Codex')
  await expect(defaultModel).toHaveText('测试模型标准版')
  await expect(defaultEffort).toHaveText('中')
  expect(modelProbeWasBusy).toBe(true)
})

test('目录补齐运行时和 Antigravity 本机复用沿用各自的确认方式', async ({ page, workbench }) => {
  await page.route('**/api/v1/settings/ai/directory', async (route) => {
    const response = await route.fetch()
    const entries = await response.json()
    await route.fulfill({
      response,
      json: entries.map((item) =>
        item.id === 'pi' ? { ...item, installed: true, canAdd: false, profileId: '' } : item
      )
    })
  })
  await page.route('**/api/v1/settings/ai/directory/pi/release', (route) =>
    route.fulfill({
      json: {
        latest: '22.18.0',
        installed: '',
        managed: '',
        updateAvailable: false,
        component: 'runtime'
      }
    })
  )
  await page.route('**/api/v1/settings/ai/release?provider=antigravity', (route) =>
    route.fulfill({
      json: {
        latest: '',
        installed: '1.0.0',
        managed: '',
        updateAvailable: false,
        component: 'existing'
      }
    })
  )
  const installs = []
  await page.route('**/api/v1/settings/ai/install?provider=antigravity', (route) => {
    installs.push(route.request().url())
    return route.abort()
  })
  await page.route('**/api/v1/settings/ai/directory/pi/install', (route) => {
    installs.push(route.request().postDataJSON())
    return route.fulfill({
      status: 202,
      json: {
        id: randomUUID(),
        provider: 'external',
        agent: 'pi',
        version: '22.18.0',
        component: 'runtime',
        update: false,
        phase: 'done',
        result: { profileId: '' },
        queuedAt: 1,
        startedAt: 2,
        finishedAt: 3
      }
    })
  })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '添加 AI', exact: true }).click()
  await settings.getByRole('button', { name: 'Google Antigravity 安装与更新' }).click()
  await expect(settings.getByText('已找到可用的本机工具，可以直接使用。')).toBeVisible()
  await settings.getByRole('button', { name: '完成', exact: true }).click()
  expect(installs).toEqual([])

  await settings.getByRole('button', { name: '添加 AI', exact: true }).click()
  await settings.getByRole('button', { name: '补齐组件 Pi', exact: true }).click()
  const release = settings.getByRole('region', { name: '安装详情', exact: true })
  await expect(release.getByText('运行时版本', { exact: true })).toBeVisible()
  expect(installs).toEqual([])
  await settings.getByRole('button', { name: '补齐运行时', exact: true }).click()
  await expect(release.getByText(/所需组件已就绪/)).toBeVisible()
  expect(installs).toEqual([
    { version: '22.18.0', background: true, update: false, component: 'runtime' }
  ])
})

test('Claude 手动授权打开系统终端，Web 只请求本机交接', async ({ page, workbench }) => {
  const calls = []
  await page.route('**/api/v1/settings/ai/auth/claude/system-terminal', (route) => {
    calls.push(route.request().postDataJSON())
    return route.fulfill({ status: 204 })
  })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await page.getByRole('button', { name: '管理 Claude Code', exact: true }).click()
  await page.getByRole('button', { name: '管理登录', exact: true }).click()
  await page.getByRole('button', { name: '在系统终端输入授权码', exact: true }).click()
  await expect(page.getByText(/请在本机 Claude Code 授权流程中输入授权码/)).toBeVisible()
  expect(calls).toEqual([{}])
})

test('新版 AI 目录支持查找、筛选和安装确认，浅色窄屏保持操作可见', async ({
  page,
  workbench
}, testInfo) => {
  await workbench.prepareInstalledCatalogTool()
  await page.route('**/api/v1/settings/ai/directory/kimi/release', (route) =>
    route.fulfill({
      json: { latest: '2.9.1', installed: '2.9.1', managed: '', updateAvailable: false }
    })
  )
  await page.goto(workbench.url)
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await settings.getByRole('button', { name: 'AI 设置', exact: true }).click()
  const add = settings.getByRole('button', { name: '添加 AI', exact: true })
  await expect(add).toBeVisible()
  await page.screenshot({
    path: testInfo.outputPath('ai-overview-light.png'),
    animations: 'disabled'
  })
  await add.click()
  const directory = settings.getByRole('region', { name: '本机接入方式' })
  await expect(directory.getByRole('button', { name: '全部 8', exact: true })).toBeVisible()
  for (const name of [
    'Codex',
    'Claude Code',
    'Gemini CLI',
    'OpenCode',
    'GitHub Copilot CLI',
    'Qwen Code',
    'Kimi Code CLI',
    'Pi'
  ])
    await expect(directory.getByRole('heading', { name, exact: true })).toBeAttached()
  await expect(directory.getByText('2.9.1 · 本机已安装 · 尚未添加到工作台')).toBeAttached()
  const addKimi = directory.getByRole('button', { name: '添加 Kimi Code CLI', exact: true })
  await addKimi.click()
  await expect(
    directory.getByRole('button', { name: '管理 Kimi Code CLI', exact: true })
  ).toBeVisible()
  await settings.getByRole('button', { name: '新增连接', exact: true }).click()
  const editor = directory.getByRole('region', { name: '命名 AI 连接' })
  await editor.getByRole('combobox', { name: '新增连接品牌' }).click()
  await page.getByRole('option', { name: 'Kimi Code CLI', exact: true }).click()
  await editor.getByRole('button', { name: '添加 AI 连接' }).click()
  await expect(editor.getByRole('textbox', { name: '连接名称' })).toHaveValue('Kimi Code CLI 2')
  await expect(editor.getByRole('textbox', { name: '启动参数（每行一项）' })).toHaveValue(
    /cli\.cjs\nacp$/
  )
  await editor.getByRole('button', { name: '取消编辑', exact: true }).click()
  const profiles = await workbench.get('/api/v1/settings/ai/profiles')
  expect(profiles.profiles).toEqual([
    expect.objectContaining({
      name: 'Kimi Code CLI 1',
      provider: 'external',
      mode: 'acp',
      args: [expect.stringContaining('cli.cjs'), 'acp']
    })
  ])
  await expect(directory.getByText('2.9.1 · 已添加到工作台')).toBeVisible()
  await settings.getByRole('button', { name: '返回 AI 设置', exact: true }).click()
  await expect(
    settings.getByRole('region', { name: 'AI 连接' }).getByText('Kimi Code CLI 1', { exact: true })
  ).toBeVisible()
  await add.click()
  await page.screenshot({ path: testInfo.outputPath('ai-directory.png'), animations: 'disabled' })
  const search = directory.getByRole('searchbox', { name: '搜索 Agent 名称' })
  await search.fill('opencode')
  await expect(directory.getByRole('button', { name: '未安装 1', exact: true })).toBeVisible()
  await directory.getByRole('button', { name: '本机已安装 0', exact: true }).click()
  await expect(directory.getByText('没有匹配的 Agent。')).toBeVisible()
  await directory.getByRole('button', { name: '未安装 1', exact: true }).click()
  await page.setViewportSize({ width: 375, height: 812 })
  await expect(search).toBeVisible()
  const install = directory.getByRole('button', { name: '安装并添加 OpenCode', exact: true })
  await expect(install).toBeVisible()
  const [action, dialog] = await Promise.all([install.boundingBox(), settings.boundingBox()])
  expect(action.x + action.width).toBeLessThan(dialog.x + dialog.width)
  const version = { latest: '1.19.6', installed: '', managed: '', updateAvailable: false }
  const installs = []
  await page.route('**/api/v1/settings/ai/directory/opencode/release', (route) =>
    route.fulfill({ json: version })
  )
  await page.route('**/api/v1/settings/ai/directory/opencode/install', (route) => {
    installs.push(route.request().postDataJSON())
    const now = Date.now()
    return route.fulfill({
      status: 202,
      json: {
        id: randomUUID(),
        provider: 'external',
        agent: 'opencode',
        version: version.latest,
        update: false,
        phase: 'done',
        result: { profileId: '' },
        queuedAt: now,
        startedAt: now,
        finishedAt: now
      }
    })
  })
  await install.click()
  const release = settings.getByRole('region', { name: '安装详情', exact: true })
  await expect(release.getByText('1.19.6 · 稳定版')).toBeVisible()
  expect(installs).toEqual([])
  await settings.getByRole('button', { name: '安装并添加', exact: true }).click()
  await expect(release.getByText('安装完成 · 1.19.6', { exact: true })).toBeVisible()
  expect(installs).toEqual([{ version: '1.19.6', background: true, update: false }])
  await release.getByRole('button', { name: '返回 Agent 目录', exact: true }).click()
  await expect(directory.getByRole('button', { name: '全部 8', exact: true })).toBeVisible()

  await workbench.restart()
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await expect(
    settings.getByRole('region', { name: 'AI 连接' }).getByText('Kimi Code CLI 1', { exact: true })
  ).toBeVisible()
  const persisted = await workbench.get('/api/v1/settings/ai/profiles')
  expect(persisted.profiles.map(({ id }) => id)).toEqual(profiles.profiles.map(({ id }) => id))
})

test('命名目录连接从总览更新，沿用工具自己的发行和安装入口', async ({ page, workbench }) => {
  await workbench.prepareInstalledCatalogTool()
  const added = await page.request.post(workbench.url + '/api/v1/settings/ai/directory/kimi/add', {
    data: {}
  })
  expect(added.status()).toBe(200)
  const { profileId } = await added.json()
  await page.route('**/api/v1/settings/ai/directory/kimi/release', (route) =>
    route.fulfill({
      json: { latest: '2.10.0', installed: '2.9.1', managed: '', updateAvailable: true }
    })
  )
  const installs = []
  await page.route('**/api/v1/settings/ai/directory/kimi/install', (route) => {
    installs.push(route.request().postDataJSON())
    return route.fulfill({
      status: 202,
      json: {
        id: randomUUID(),
        provider: 'external',
        agent: 'kimi',
        version: '2.10.0',
        update: true,
        phase: 'done',
        result: { profileId },
        queuedAt: 1,
        startedAt: 2,
        finishedAt: 3
      }
    })
  })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '更新 Kimi Code CLI 1', exact: true }).click()
  const release = settings.getByRole('region', { name: '更新详情', exact: true })
  await expect(release.getByText('2.10.0 · 稳定版')).toBeVisible()
  expect(installs).toEqual([])
  await settings.getByRole('button', { name: '更新', exact: true }).click()
  await release.getByRole('button', { name: '管理连接', exact: true }).click()
  await expect(settings.getByRole('textbox', { name: '连接名称', exact: true })).toHaveValue(
    'Kimi Code CLI 1'
  )
  expect(installs).toEqual([{ version: '2.10.0', background: true, update: true }])
})

test('本地服务离线时提示检查失败，恢复后可重试', async ({ page, workbench }) => {
  const routePath = '**/api/v1/settings/ai/connections'
  await page.route(routePath, (route) => route.abort())
  await page.goto(workbench.url)
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await expect(settings.getByText('无法检查本地服务', { exact: true })).toBeVisible()
  await expect(settings.getByRole('combobox', { name: '默认 AI', exact: true })).toHaveCount(0)
  await page.unroute(routePath)
  await settings.getByRole('button', { name: '重新检查', exact: true }).click()
  await expect(settings.getByRole('combobox', { name: '默认 AI', exact: true })).toHaveText('Codex')
  await expect(settings.getByText('无法检查本地服务', { exact: true })).toHaveCount(0)
})

test('工作空间显示真实 Agent 占用，切换路径不会显示旧目录结果', async ({
  page,
  workbench
}, info) => {
  await page.goto(workbench.url)
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await settings.getByRole('button', { name: '工作空间', exact: true }).click()
  await settings.getByRole('button', { name: '新增空间', exact: true }).click()
  await settings.getByRole('textbox', { name: /空间名称/ }).fill('隔离工作空间')
  const root = settings.getByRole('textbox', { name: /根目录/ })
  await root.fill(workbench.directory)
  await settings.getByRole('button', { name: '保存空间', exact: true }).click()
  await expect(settings.getByText('工作空间已保存。')).toBeVisible()
  const [space] = await workbench.get('/api/v1/settings/workspaces')
  const activity = settings.getByRole('status', { name: '目录占用', exact: true })
  await expect(activity.getByText('暂无活动任务。')).toBeVisible()
  await settings.getByText('允许的根目录', { exact: true }).click()
  await expect(settings.getByText(/支持本机目录的连接可在/)).toBeVisible()

  const session = randomUUID()
  const turn = randomUUID()
  const options = { headers: { 'Content-Type': 'application/json' }, method: 'POST' }
  const created = await fetch(workbench.url + '/api/v1/agent/sessions', {
    ...options,
    body: JSON.stringify({ id: session, workspaceId: space.id, provider: 'codex' })
  })
  expect(created.ok, await created.text()).toBe(true)
  const stream = await fetch(workbench.url + `/api/v1/agent/sessions/${session}/turns`, {
    ...options,
    body: JSON.stringify({ id: turn, text: '只测试中断：等待核对目录占用' }),
    signal: AbortSignal.timeout(15_000)
  })
  expect(stream.status).toBe(200)
  try {
    await expect(activity.getByText('Agent · 1 项活动任务')).toBeVisible()
    await activity.scrollIntoViewIfNeeded()
    await page.screenshot({
      path: info.outputPath('workspace-activity.png'),
      animations: 'disabled'
    })
    await root.fill(workbench.directory + '/unsaved')
    await expect(activity).toHaveCount(0)
    await settings.getByRole('button', { name: '取消', exact: true }).click()
    await expect(activity.getByText('Agent · 1 项活动任务')).toBeVisible()
  } finally {
    const stopped = await fetch(workbench.url + `/api/v1/agent/turns/${turn}/stop`, {
      ...options,
      body: '{}'
    })
    expect(stopped.status).toBe(202)
    await stream.text()
  }
  await expect(activity.getByText('暂无活动任务。')).toBeVisible()
  const otherWindow = await fetch(workbench.url + '/api/v1/settings/workspaces', {
    ...options,
    method: 'PUT',
    body: JSON.stringify({ ...space, root: workbench.directory + '/isolated-claude' })
  })
  expect(otherWindow.ok, await otherWindow.text()).toBe(true)
  await expect(activity.getByText(/工作空间已在其他窗口更新/)).toBeVisible()
  await expect(activity.getByText('暂无活动任务。')).toHaveCount(0)
  await settings.getByRole('button', { name: '取消', exact: true }).click()
  await expect(root).toHaveValue(/isolated-claude$/)
  await expect(activity.getByText('暂无活动任务。')).toBeVisible()
})
