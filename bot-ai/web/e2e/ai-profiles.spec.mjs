import { chmod, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

test('添加 AI 可选择所有目录工具，Claude 网关支持请求头及编号', async ({
  page,
  workbench
}, testInfo) => {
  const path = '/api/v1/settings/ai/profiles'
  const credential = 'fixture-private-claude-token'
  const address = 'https://gateway.example.invalid/anthropic'
  await page.goto(workbench.url)
  const open = page.getByRole('button', { name: '设置', exact: true })
  const directory = page.getByRole('button', { name: '添加 AI', exact: true })
  const section = page.getByRole('region', { name: '命名 AI 连接' })
  const name = section.getByRole('textbox', { name: '连接名称', exact: true })
  const save = section.getByRole('button', { name: '保存命名连接', exact: true })
  await open.click()
  await directory.click()
  const directoryView = page.getByRole('region', { name: '本机接入方式' })
  await expect(
    directoryView.getByRole('heading', { name: 'Claude Code', exact: true })
  ).toBeVisible()
  const create = page
    .getByRole('main', { name: '设置', exact: true })
    .getByRole('button', { name: '新增连接', exact: true })
  await expect(create).toBeInViewport()
  await page.screenshot({ path: testInfo.outputPath('ai-directory-entry.png') })
  await create.click()
  await expect(section.getByRole('heading', { name: '命名 AI 连接', exact: true })).toBeFocused()
  await section.getByRole('combobox', { name: '新增连接品牌' }).click()
  for (const tool of [
    'Claude Code',
    'Codex',
    'Gemini CLI',
    'OpenCode',
    'GitHub Copilot CLI',
    'Qwen Code',
    'Kimi Code CLI',
    'Pi'
  ])
    await expect(page.getByRole('option', { name: tool, exact: true })).toBeAttached()
  await page.getByRole('option', { name: 'Claude Code', exact: true }).click()
  const add = section.getByRole('button', { name: '添加 AI 连接', exact: true })
  await add.click()
  await expect(name).toHaveValue('Claude 1')
  await add.click()
  await expect(name).toHaveValue('Claude 2')
  expect((await workbench.get(path)).profiles).toEqual([])
  await name.fill(' claude 1 ')
  await expect(name).toHaveAttribute('aria-invalid', 'true')
  await expect(section.getByRole('alert')).toHaveText('此连接名称已存在，请另取名称。')
  await expect(save).toBeDisabled()
  await name.fill('Claude Code')
  await expect(section.getByRole('alert')).toContainText('已由品牌占用')
  await name.fill('Claude 网关')
  await expect(save).toBeEnabled()

  const gateway = section.locator('details').filter({ has: page.getByLabel('网关地址') })
  const url = gateway.getByLabel('网关地址', { exact: true })
  const token = gateway.getByLabel('网关凭据', { exact: true })
  const sonnet = gateway.getByLabel('Sonnet 模型 ID', { exact: true })
  await expect(url).toBeVisible()
  await expect(section.getByRole('button', { name: '添加环境变量' })).toBeHidden()
  await url.fill(address)
  await token.fill(credential)
  const type = gateway.getByRole('combobox', { name: '网关凭据类型' })
  await expect(token).toHaveAttribute('type', 'password')
  await type.click()
  await page.getByRole('option', { name: 'API Key', exact: true }).click()
  await expect(token).toHaveValue('')
  await type.click()
  await page.getByRole('option', { name: 'Bearer Token', exact: true }).click()
  await expect(token).toHaveValue(credential)
  await gateway.getByText('请求头', { exact: true }).click()
  const headers = gateway.getByRole('textbox', { name: '自定义请求头' })
  await headers.fill('X-Test-Route: fake-route\nX-Test-Auth: fake-header-secret')
  await expect(sonnet).toBeHidden()
  await gateway.getByText('网关模型映射', { exact: true }).click()
  await sonnet.fill('gateway-sonnet')
  await gateway.screenshot({ path: testInfo.outputPath('claude-gateway-wide.png') })

  for (const width of [375, 320]) {
    await page.setViewportSize({ width, height: 812 })
    // 设置弹窗在视口切换时过渡宽度，布局稳定后再判断边界。
    await expect
      .poll(async () => {
        const panel = await gateway.boundingBox()
        return !!panel && panel.x >= 0 && panel.x + panel.width <= width
      })
      .toBe(true)
    const [panel, urlBox, tokenBox] = await Promise.all([
      gateway.boundingBox(),
      url.boundingBox(),
      token.boundingBox()
    ])
    expect(panel.x).toBeGreaterThanOrEqual(0)
    expect(panel.x + panel.width).toBeLessThanOrEqual(width)
    expect(urlBox.x + urlBox.width).toBeLessThan(panel.x + panel.width)
    expect(tokenBox.y).toBeGreaterThan(urlBox.y)
  }
  await gateway.screenshot({ path: testInfo.outputPath('claude-gateway-narrow.png') })
  await save.click()
  await expect(section.getByText('命名连接已保存')).toBeVisible()
  const saved = await workbench.get(path)
  expect(saved.profiles.map(({ name }) => name)).toEqual(['Claude 1', 'Claude 网关'])
  expect(saved.profiles[1].environment).toEqual([
    { name: 'ANTHROPIC_BASE_URL', stored: true },
    { name: 'ANTHROPIC_AUTH_TOKEN', stored: true },
    { name: 'ANTHROPIC_CUSTOM_HEADERS', stored: true },
    { name: 'ANTHROPIC_DEFAULT_SONNET_MODEL', stored: true }
  ])
  expect(JSON.stringify(saved)).not.toContain(credential)
  expect(JSON.stringify(saved)).not.toContain('fake-header-secret')
  await expect(headers).toHaveValue('')
  await expect(token).toHaveValue('')
  await expect(token).toHaveAttribute('placeholder', '已保存，留空沿用')

  await workbench.restart()
  await page.goto(workbench.url)
  await open.click()
  const list = page.getByRole('region', { name: 'AI 连接' })
  await expect(list.getByRole('heading', { name: 'Claude Code', exact: true })).toBeVisible()
  await list.getByRole('button', { name: '管理 Claude 网关', exact: true }).click()
  await expect(name).toHaveValue('Claude 网关')
  await expect(url).toHaveAttribute('placeholder', '已保存，留空沿用')
  await expect(token).toHaveValue('')
})

test('命名连接保留独立配置，重启后为 Bot 与 Agent 使用真实已存选择', async ({
  page,
  workbench
}, testInfo) => {
  await page.goto(workbench.url)
  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  const open = nav.getByRole('button', { name: '设置', exact: true })
  const section = page.getByRole('region', { name: '命名 AI 连接', exact: true })
  const manage = section.getByRole('button', { name: '管理命名连接' })
  const name = section.getByRole('textbox', { name: '连接名称' })
  const model = section.getByRole('textbox', { name: '自定义模型 ID' })
  const save = section.getByRole('button', { name: '保存命名连接' })
  const add = section.getByRole('button', { name: '添加 AI 连接' })
  const profilesPath = '/api/v1/settings/ai/profiles'

  await open.click()
  await page.getByRole('button', { name: '添加 AI', exact: true }).click()
  await manage.click()
  await add.click()
  await expect(name).toHaveValue('Codex 1')
  await name.fill('Codex 专用')
  await model.fill('fixture-pro')
  await section.getByRole('combobox', { name: '命名连接思考等级' }).click()
  await page.getByRole('option', { name: '高', exact: true }).click()
  const secret = 'fixture-private-key-for-one-connection'
  await section.getByLabel('网关凭据', { exact: true }).fill(secret)
  await add.click()
  await expect(name).toHaveValue('Codex 1')
  await name.fill('Codex 普通')
  await model.fill('fixture-default')

  const defaultConnection = section.getByRole('combobox', { name: '命名连接默认项' })
  await defaultConnection.click()
  await page.getByRole('option', { name: 'Codex 专用', exact: true }).click()
  await section.getByRole('button', { name: 'Codex 专用', exact: true }).click()
  await expect(section.getByRole('switch', { name: '启用此连接' })).toBeDisabled()
  await expect(section.getByRole('button', { name: '移除此连接' })).toBeDisabled()
  await save.click()
  await expect(section.getByText('命名连接已保存')).toBeVisible()
  const first = await workbench.get(profilesPath)
  expect(first.profiles).toHaveLength(2)
  expect(first.profiles[0]).toMatchObject({
    id: first.defaultId,
    provider: 'codex',
    preferences: { model: 'fixture-pro', effort: 'high' },
    environment: [{ name: 'OPENAI_API_KEY', stored: true }]
  })
  expect(JSON.stringify(first)).not.toContain(secret)

  await name.fill('放弃的名字')
  await section.getByRole('button', { name: '取消编辑' }).click()
  await manage.click()
  await expect(name).toHaveValue('Codex 专用')
  await name.fill('重新读取应丢弃')
  await section.getByRole('button', { name: '重新读取', exact: true }).click()
  await page
    .getByRole('dialog', { name: '重新读取 AI 设置' })
    .getByRole('button', { name: '确认', exact: true })
    .click()
  await expect(name).toHaveValue('Codex 专用')

  await page.getByRole('button', { name: '返回 AI 设置', exact: true }).click()
  const list = page.getByRole('region', { name: 'AI 连接', exact: true })
  await expect(list.getByRole('heading', { name: 'Codex 专用', exact: true })).toBeVisible()
  await expect(list.getByRole('heading', { name: 'Codex 普通', exact: true })).toBeVisible()
  await list.getByRole('button', { name: '管理 Codex 普通', exact: true }).click()
  const catalog = section.getByRole('combobox', { name: '连接模型', exact: true })
  await expect(catalog).toBeEnabled()
  await page.screenshot({
    path: testInfo.outputPath('named-profile-expanded.png'),
    animations: 'disabled'
  })
  await catalog.click()
  await expect(page.getByRole('option', { name: '测试模型 Pro', exact: true })).toBeVisible()
  await page.keyboard.press('Escape')
  await name.fill('暂存连接名称')
  await page.getByRole('button', { name: '外观', exact: true }).click()
  await page.getByRole('button', { name: 'AI 设置', exact: true }).click()
  await expect(name).toHaveValue('暂存连接名称')
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await open.click()
  await expect(name).toHaveValue('暂存连接名称')
  await section.getByRole('button', { name: '移除此连接', exact: true }).click()
  const removal = page.getByRole('dialog', { name: '移除 AI 连接', exact: true })
  await expect(removal).toContainText('暂存连接名称')
  await removal.getByRole('button', { name: '取消', exact: true }).click()
  await expect(name).toHaveValue('暂存连接名称')
  expect((await workbench.get(profilesPath)).profiles[1].name).toBe('Codex 普通')
  const enabled = section.getByRole('switch', { name: '启用此连接', exact: true })
  await expect(enabled).toBeChecked()
  await enabled.click()
  await expect(enabled).not.toBeChecked()
  expect((await workbench.get(profilesPath)).profiles[1].enabled).toBe(true)
  await section.getByRole('button', { name: '移除此连接', exact: true }).click()
  await removal.getByRole('button', { name: '确认', exact: true }).click()
  await expect(list).toBeVisible()
  await expect(list.getByRole('heading', { name: '暂存连接名称' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '保存连接', exact: true })).toBeEnabled()
  await expect(removal).toBeHidden()
  await page
    .getByRole('main', { name: '设置', exact: true })
    .getByRole('button', { name: '取消', exact: true })
    .click()
  await expect(list.getByRole('heading', { name: 'Codex 普通' })).toBeVisible()
  expect((await workbench.get(profilesPath)).profiles[1].enabled).toBe(true)

  await workbench.restart()
  await page.goto(workbench.url)
  await open.click()
  await page.getByRole('button', { name: '添加 AI', exact: true }).click()
  await manage.click()
  await expect(defaultConnection).toHaveText('Codex 专用')
  await expect(section.getByLabel('网关凭据', { exact: true })).toHaveValue('')
  await expect(section.getByLabel('网关凭据', { exact: true })).toHaveAttribute(
    'placeholder',
    '已保存，留空沿用'
  )
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()

  await page.getByRole('button', { name: '新建 Bot', exact: true }).click()
  const bot = page.getByRole('dialog', { name: '新建 Bot', exact: true })
  await expect(bot.getByRole('combobox', { name: '共享工具连接' })).toContainText('Codex 专用')
  await bot.getByRole('textbox', { name: 'Bot 名称' }).fill('命名连接 Bot')
  await bot.getByRole('textbox', { name: 'Bot 指令' }).fill('请使用分配的连接。')
  await bot.getByRole('button', { name: '创建 Bot', exact: true }).click()
  await expect(bot).toBeHidden()
  await page.getByRole('textbox', { name: '消息内容', exact: true }).fill('通过默认的命名连接发送')
  await page.getByRole('button', { name: '发送消息', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话', exact: true })
  await expect(history.getByText('模型 fixture-pro，等级 high', { exact: true })).toBeVisible()
  await expect(history.getByRole('textbox', { name: '消息内容' })).toBeEditable()

  await nav.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const connection = agent.getByRole('combobox', { name: 'CLI 连接', exact: true })
  await expect(connection).toHaveText('Codex 专用')
  await connection.click()
  await page.getByRole('option', { name: 'Codex 普通', exact: true }).click()
  await agent.getByRole('button', { name: '新建对话', exact: true }).click()
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('通过另一个同品牌连接发送')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByText('模型 fixture-default，等级 medium', { exact: true })).toBeVisible()
  const sessions = await workbench.get('/api/v1/agent/sessions')
  expect(sessions[0].connectionId).toBe(first.profiles[1].id)
})

test('命名 CLI 的原生终端可输入并由 Go 关闭', async ({ page, workbench }) => {
  test.skip(process.platform === 'win32', '此自动用例的可执行夹具是 POSIX 脚本')
  const command = join(workbench.directory, 'codex')
  await writeFile(
    command,
    '#!/bin/sh\nprintf "PTY-READY\\n"\nwhile IFS= read -r line; do printf "PTY-RECEIVED:%s\\n" "$line"; done\n'
  )
  await chmod(command, 0o700)
  const connection = crypto.randomUUID()
  const response = await fetch(workbench.url + '/api/v1/settings/ai/profiles', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      revision: 0,
      defaultId: connection,
      profiles: [
        {
          id: connection,
          name: '测试原生终端',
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
  expect(response.status).toBe(200)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await page.getByRole('button', { name: '添加 AI', exact: true }).click()
  await page.getByRole('button', { name: '管理命名连接', exact: true }).click()
  await page.getByRole('button', { name: '打开原生 CLI', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '测试原生终端 · CLI 终端', exact: true })
  await expect(dialog.getByRole('listitem').filter({ hasText: /^PTY-READY$/ })).toBeVisible()
  const terminal = dialog.locator('.xterm-helper-textarea')
  await terminal.pressSequentially('local-test')
  await terminal.press('Enter')
  await expect(
    dialog.getByRole('listitem').filter({ hasText: /^PTY-RECEIVED:local-test$/ })
  ).toBeVisible()
  const stopped = page.waitForResponse(
    (reply) => reply.url().includes('/terminal/') && reply.url().endsWith('/stop')
  )
  await dialog.getByRole('button', { name: '关闭原生 CLI', exact: true }).click()
  expect(await (await stopped).json()).toMatchObject({ state: 'exited', text: '' })
  await expect(dialog).toBeHidden()
})

test('自定义外部 CLI 启动配置必须经用户确认，确认后进入统一连接总览', async ({
  page,
  workbench
}) => {
  const path = '/api/v1/settings/ai/profiles'
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await page.getByRole('button', { name: '添加 AI', exact: true }).click()
  const section = page.getByRole('region', { name: '命名 AI 连接' })
  await section.getByRole('button', { name: '管理命名连接' }).click()
  await section.getByRole('combobox', { name: '新增连接品牌' }).click()
  await page.getByRole('option', { name: /外部/ }).click()
  await section.getByRole('button', { name: '添加 AI 连接' }).click()
  await section.getByRole('textbox', { name: '连接名称' }).fill('本机外部连接')
  const program = section.getByRole('textbox', { name: 'CLI 可执行文件' })
  const pick = section.getByRole('button', { name: '选择程序', exact: true })
  const pickerPath = `${path}/choose-program`
  const rejected = await page.request.post(workbench.url + pickerPath, {
    data: { provider: 'external', mode: 'sdk' }
  })
  expect(rejected.status()).toBe(400)
  const crossOrigin = await page.request.post(workbench.url + pickerPath, {
    headers: { Origin: 'https://other.example.invalid' },
    data: { provider: 'external', mode: 'acp' }
  })
  expect(crossOrigin.status()).toBe(403)
  let choice = ''
  await page.route(`**${pickerPath}`, (route) => {
    expect(route.request().postDataJSON()).toEqual({ provider: 'external', mode: 'acp' })
    return route.fulfill({ json: { path: choice } })
  })
  await program.fill(process.execPath)
  await pick.click()
  await expect(pick).toBeEnabled()
  await expect(program).toHaveValue(process.execPath)
  await program.fill('')
  choice = process.execPath
  await pick.click()
  await expect(program).toHaveValue(process.execPath)
  expect((await workbench.get(path)).profiles).toEqual([])
  await section.getByRole('textbox', { name: '启动参数（每行一项）' }).fill('--version')
  await section.getByRole('button', { name: '添加环境变量' }).click()
  await section.getByRole('textbox', { name: '环境变量名', exact: true }).fill('CUSTOM_TOOL_ROUTE')
  await section.getByLabel('环境变量值', { exact: true }).fill('fixture-custom-route-secret')
  const save = section.getByRole('button', { name: '保存命名连接' })
  const trust = page.getByRole('dialog', { name: '信任并保存外部 CLI' })
  await save.click()
  await expect(trust.getByText('--version', { exact: false })).toBeVisible()
  await expect(trust.getByText(process.execPath, { exact: true })).toBeVisible()
  await expect(trust.getByText('环境变量 CUSTOM_TOOL_ROUTE', { exact: true })).toBeVisible()
  await expect(trust.getByText('fixture-custom-route-secret', { exact: true })).toHaveCount(0)
  expect((await workbench.get(path)).profiles).toEqual([])
  await trust.getByRole('button', { name: '取消', exact: true }).click()
  await expect(trust).toBeHidden()
  expect((await workbench.get(path)).profiles).toEqual([])
  await save.click()
  await trust.getByRole('button', { name: '信任并保存', exact: true }).click()
  await expect(section.getByText('命名连接已保存')).toBeVisible()
  const persisted = await workbench.get(path)
  expect(persisted.profiles).toContainEqual(
    expect.objectContaining({
      provider: 'external',
      command: process.execPath,
      args: ['--version'],
      environment: [{ name: 'CUSTOM_TOOL_ROUTE', stored: true }]
    })
  )
  await page.getByRole('button', { name: '返回 AI 设置', exact: true }).click()
  await expect(
    page.getByRole('region', { name: 'AI 连接', exact: true }).getByText('本机外部连接')
  ).toBeVisible()
})

test('命名 Codex 使用保存的程序检查账号、登录和退出', async ({ page, workbench }) => {
  test.skip(process.platform === 'win32', '此 CLI 夹具需要 POSIX 脚本')
  const command = join(workbench.directory, 'codex')
  const marker = join(workbench.directory, 'named-codex-login')
  await writeFile(
    command,
    [
      '#!/bin/sh',
      'case "$1 $2" in',
      '  "--version ") printf "codex 1.2.3\n" ;;',
      `  "login status") if test -f "${marker}"; then echo "Logged in"; else echo "Not logged in"; fi ;;`,
      `  "login --device-auth") touch "${marker}" ;;`,
      `  "logout ") rm -f "${marker}" ;;`,
      'esac'
    ].join('\n')
  )
  await chmod(command, 0o700)
  const id = crypto.randomUUID()
  const endpoint = workbench.url + '/api/v1/settings/ai/profiles'
  const stored = await fetch(endpoint, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      revision: 0,
      defaultId: '',
      profiles: [
        {
          id,
          name: '指定路径 Codex',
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
  expect(stored.status).toBe(200)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  await page.getByRole('button', { name: '管理 指定路径 Codex', exact: true }).click()
  const section = page.getByRole('region', { name: '命名 AI 连接' })
  await section.getByRole('button', { name: '检查此连接' }).click()
  await expect(section.getByRole('status').filter({ hasText: '未登录' })).toContainText(
    '版本 1.2.3'
  )
  await section.getByRole('button', { name: '管理登录' }).click()
  await section.getByRole('button', { name: '登录 CLI' }).click()
  await expect(section.getByText('CLI 已确认登录')).toBeVisible()
  await section.getByRole('button', { name: '退出登录', exact: true }).click()
  await section.getByRole('button', { name: '确认退出登录', exact: true }).click()
  await expect(section.getByText('CLI 已确认退出')).toBeVisible()
  await expect(section.getByRole('status').filter({ hasText: '未登录' })).toContainText(
    '版本 1.2.3'
  )
})
