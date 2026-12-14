/** 验证 Bot 新入口使用真实 Go 持久化和隔离 ACP 夹具。 */
import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

test('Bot 打开和切回对话时预读权限，重复打开菜单复用本次选项', async ({ page, workbench }) => {
  const name = '预读权限助手'
  const id = await workbench.createBot(name, 'codex')
  for (let index = 0; index < 2; index++) {
    const created = await page.request.post(workbench.url + `/api/v1/bots/${id}/conversations`, {
      data: { requestId: crypto.randomUUID() }
    })
    expect(created.ok(), await created.text()).toBe(true)
  }
  const probes = []
  await page.route(
    (url) => url.pathname.endsWith('/settings/ai/permissions'),
    async (route) => {
      const url = new URL(route.request().url())
      probes.push(url.searchParams.get('provider'))
      await route.fulfill({
        json: {
          optionId: 'mode',
          options: [{ value: 'approval', label: `Bot 最新选项 ${probes.length}` }]
        }
      })
    }
  )

  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const mode = chat.getByRole('button', { name: '权限模式' })
  const threads = chat.getByRole('combobox', { name: '选择历史会话' })
  await expect.poll(() => probes.length).toBe(1)
  for (let index = 0; index < 2; index++) {
    await mode.click()
    await expect(page.getByRole('menuitemradio', { name: 'Bot 最新选项 1' })).toBeVisible()
    await page.keyboard.press('Escape')
  }
  expect(probes).toEqual(['codex'])

  await threads.click()
  await page.getByRole('option', { name: '对话 1', exact: true }).click()
  await expect.poll(() => probes.length).toBe(2)
  await mode.click()
  await expect(page.getByRole('menuitemradio', { name: 'Bot 最新选项 2' })).toBeVisible()
  await page.keyboard.press('Escape')
  await threads.click()
  await page.getByRole('option', { name: '对话 2', exact: true }).click()
  await expect.poll(() => probes.length).toBe(3)
  await mode.click()
  await expect(page.getByRole('menuitemradio', { name: 'Bot 最新选项 3' })).toBeVisible()
  expect(probes).toEqual(['codex', 'codex', 'codex'])
})

test('Bot 模型选择、文本附件和结果确认反映在真实轮次中', async ({ page, workbench }, info) => {
  const name = '工作台验证助手'
  const botID = await workbench.createBot(name, 'codex')
  await page.emulateMedia({ colorScheme: 'dark' })
  let codexProbes = 0
  let releaseCodex
  const pendingCodex = new Promise((resolve) => (releaseCodex = resolve))
  await page.route(
    (url) =>
      url.pathname.endsWith('/settings/ai/catalog') && url.searchParams.get('provider') === 'codex',
    async (route) => {
      codexProbes++
      await pendingCodex
      await route.continue()
    }
  )
  const claudePrefetch = page.waitForResponse((response) => {
    const url = new URL(response.url())
    return (
      response.ok() &&
      url.pathname.endsWith('/settings/ai/catalog') &&
      url.searchParams.get('provider') === 'claude'
    )
  })
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const model = chat.getByRole('button', { name: '模型与思考等级' })
  const menu = page.getByRole('dialog', { name: '模型与思考等级' })
  try {
    // 暂停实际网络请求，证明进入对话已发起查询，菜单不会另发相同请求。
    await expect.poll(() => codexProbes).toBe(1)
    await expect(menu).toHaveCount(0)
    await expect(chat.getByRole('textbox', { name: '消息内容' })).toBeEditable()
    await model.focus()
    await page.keyboard.press('Enter')
    await expect(menu.getByText('正在读取模型目录…')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    expect(codexProbes).toBe(1)
  } finally {
    releaseCodex()
  }
  await claudePrefetch
  await model.click()
  await expect(menu.getByRole('button', { name: '测试模型标准版', exact: true })).toBeVisible()
  await menu.getByRole('button', { name: 'Claude Code', exact: true }).click()
  const effort = menu.getByRole('slider', { name: '思考等级' })
  await expect(effort).toHaveAttribute('aria-valuetext', '中')
  expect(codexProbes).toBe(1)
  const search = menu.getByRole('searchbox', { name: '搜索模型或 CLI' })
  await search.fill('pro')
  await expect(menu.getByRole('button', { name: '测试模型标准版', exact: true })).toHaveCount(0)
  await menu.getByRole('button', { name: '测试模型 Pro', exact: true }).click()
  await expect(effort).toHaveAttribute('aria-valuemax', '3')
  await effort.focus()
  await page.keyboard.press('End')
  const extended = 'Extended analysis / Deep Mode v2'
  await expect(effort).toHaveAttribute('aria-valuetext', extended)
  await page.keyboard.press('Shift+Tab')
  await expect(page.getByRole('tooltip')).toHaveText(extended)
  await search.clear()
  await search.focus()
  await expect(menu).toHaveCSS('width', '292px')
  await menu.screenshot({
    path: info.outputPath('bot-model-violet-dark.png'),
    animations: 'disabled'
  })
  await page.keyboard.press('Escape')
  await expect(model).toContainText('测试模型 Pro')
  await expect(model).toContainText(extended)
  await expect(model).toBeFocused()

  const inputActions = chat.getByRole('button', { name: '输入功能', exact: true })
  await expect(inputActions).toHaveText('')
  await inputActions.click()
  await page.getByRole('menuitem', { name: '附件', exact: true }).click()
  const addFiles = page.getByRole('button', { name: '浏览本机…' })
  const chooser = page.waitForEvent('filechooser')
  await addFiles.click()
  await (
    await chooser
  ).setFiles({
    name: 'requirements.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('真实附件正文', 'utf8')
  })
  await chat.getByRole('button', { name: '输入功能' }).click()
  await page.getByRole('menuitem', { name: '做到完成' }).click()
  const composer = chat.getByRole('textbox', { name: '消息内容' })
  await composer.fill('请整理需求摘要')
  await chat.getByRole('button', { name: '发送消息' }).click()
  await expect(chat.getByText('模型 fixture-pro，等级 🧠:extended+', { exact: true })).toBeVisible()
  expect((await workbench.acpEvents()).trim().split('\n').map(JSON.parse)).toEqual(
    expect.arrayContaining([
      expect.objectContaining({
        provider: 'claude',
        method: 'session/new',
        claudeToolListOverridden: false
      })
    ])
  )
  const result = chat.getByRole('region', { name: '结果确认' })
  await expect(result.getByText('结果待确认')).toBeVisible()
  await result.getByRole('button', { name: '继续处理' }).click()
  await expect(composer).toHaveValue(/上一份结果/)
  await expect(composer).toBeFocused()
  const download = page.waitForEvent('download')
  await result.getByRole('button', { name: '下载结果 Markdown' }).click()
  expect((await download).suggestedFilename()).toBe('bot-result.md')
  await result.getByRole('button', { name: '接受结果' }).click()
  await expect(result.getByText('结果已接受')).toBeVisible()

  const [thread] = await workbench.get(`/api/v1/bots/${botID}/conversations`)
  await expect(
    workbench.get(`/api/v1/bots/${botID}/conversations/${thread.id}/messages`)
  ).resolves.toMatchObject({
    messages: [{ body: expect.stringContaining('真实附件正文') }, { result: 'accepted' }]
  })
  await workbench.restart()
  await page.goto(workbench.url)
  await expect(result.getByText('结果已接受')).toBeVisible()
})

test('Bot 一次性授权允许、拒绝和停止分别结算', async ({ page, workbench }, info) => {
  const name = '授权验证助手'
  await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const composer = chat.getByRole('textbox', { name: '消息内容' })
  const card = chat.getByRole('region', { name: '一次性授权' })
  const cases = [
    { action: '允许本次', outcome: /已收到一次性允许/, receipt: '已允许本次操作' },
    { action: '拒绝本次', outcome: /本次工具未获允许/, receipt: '已拒绝本次操作' },
    { action: '停止生成', outcome: '回复已中断', receipt: '授权已取消' }
  ]

  for (const { action, outcome, receipt } of cases) {
    const input = '只测试一次性授权：' + action
    await composer.fill(input)
    await chat.getByRole('button', { name: '发送消息' }).click()
    await expect(card.getByText('保存测试报告')).toBeVisible()
    await expect(card.getByText('/example/release-notes.md')).toBeVisible()
    const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
    expect(events.findLast((event) => event.method === 'session/prompt')).toMatchObject({
      provider: 'codex',
      method: 'session/prompt',
      codexMode: 'workspace-write'
    })
    if (action === '允许本次') {
      const running = await workbench.get('/api/v1/live-turns/bot')
      expect(running).toHaveLength(1)
      await page.reload()
      await expect(card.getByText('保存测试报告')).toBeVisible()
      expect(await workbench.get('/api/v1/live-turns/bot')).toEqual(running)
    }
    await expect(card.getByRole('button')).toHaveCount(2)
    if (action === '拒绝本次') {
      await page.getByRole('button', { name: '收起 Bot 侧栏', exact: true }).click()
      await page.setViewportSize({ width: 375, height: 812 })
      await page.route(
        '**/chat/replies/*/native',
        (route) => route.fulfill({ status: 503, json: { message: '本次授权暂未提交' } }),
        { times: 1 }
      )
      await card.getByRole('button', { name: action, exact: true }).click()
      await expect(card.getByRole('alert')).toHaveText('本次授权暂未提交')
      await expect(card.getByRole('button', { name: '允许本次' })).toBeEnabled()
      const bounds = await card.getByRole('button', { name: action, exact: true }).boundingBox()
      expect(bounds && bounds.x >= 0 && bounds.x + bounds.width <= 375).toBe(true)
      await page.screenshot({
        path: info.outputPath('bot-permission-narrow.png'),
        animations: 'disabled'
      })
      await page.setViewportSize({ width: 1440, height: 960 })
    }
    await chat.getByRole('button', { name: action, exact: true }).click()
    await expect(card).toHaveCount(0)
    await expect(composer).toBeEditable()
    const reply = chat.getByRole('article', { name, exact: true }).filter({
      has: page.getByRole('button', { name: '回复你： ' + input, exact: true })
    })
    await expect(reply.getByText(outcome)).toBeVisible()
    const archive = reply.getByRole('region', { name: '本次执行记录' })
    await expect(archive.getByText(receipt, { exact: true })).toBeVisible()
    if (action === '允许本次') await expect(archive.getByText('1 项失败')).toBeVisible()
  }
  await page.reload()
  const audit = chat.getByRole('region', { name: '本次执行记录' }).filter({
    hasText: '已允许本次操作'
  })
  await audit.getByRole('button', { name: '查看记录' }).click()
  const receipt = audit.getByRole('button', { name: /已允许本次操作/ })
  await expect(receipt).toBeFocused()
  await expect(receipt).toHaveAttribute('aria-expanded', 'true')
  await expect(audit.getByText('权限范围 · /example/release-notes.md')).toBeVisible()
  const failed = audit.getByRole('button', { name: /执行失败/ })
  await failed.press('Enter')
  await expect(failed).toHaveAttribute('aria-expanded', 'true')
  await expect(audit.locator('pre').getByText('模拟写入失败')).toBeVisible()
  await page.screenshot({
    path: info.outputPath('bot-execution-archive.png'),
    animations: 'disabled'
  })
  const toggle = audit.getByRole('button', { name: /执行记录/ })
  await toggle.click()
  await expect(receipt).toBeHidden()
  await toggle.click()
  await expect(failed).toHaveAttribute('aria-expanded', 'false')
})

test('Bot 按公开事件顺序显示过程，完成后收起且重启能展开', async ({ page, workbench }, info) => {
  const name = '交付核对助手'
  const botID = await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  await chat.getByRole('textbox', { name: '消息内容' }).fill('验证 Bot 执行过程')
  await chat.getByRole('button', { name: '发送消息' }).click()
  const archive = chat.getByRole('region', { name: '本次执行记录' })
  const first = '我先核对项目说明。📄\n\n'
  const second = '已找到交付标准，接着核对测试结果。\n\n'
  const final = '**核对完成。** 交付符合项目说明。'
  await expect(archive.getByRole('button', { name: /核对测试结果.*执行中/ })).toBeVisible()
  const ordered =
    /我先核对项目说明。📄\s*读取项目说明.*已完成.*已找到交付标准，接着核对测试结果。\s*核对测试结果/s
  await expect(archive).toHaveText(ordered)
  await expect(archive.getByRole('button', { name: /用时.*执行记录/ })).toHaveCount(0)
  await expect(chat.getByRole('region', { name: '原生会话操作' })).toHaveCount(0)
  await page.screenshot({
    path: info.outputPath('bot-process-running.png'),
    animations: 'disabled'
  })

  await writeFile(workbench.eventsPath + '.timeline-finish', '')
  const summary = archive.getByRole('button', { name: /用时.*执行记录/ })
  const reply = chat.getByRole('article', { name, exact: true })
  await expect(summary).toHaveAttribute('aria-expanded', 'false')
  await expect(archive.getByText(first.trim(), { exact: true })).toBeHidden()
  await expect(reply.getByText('核对完成。', { exact: true })).toBeVisible()
  const [thread] = await workbench.get(`/api/v1/bots/${botID}/conversations`)
  await expect(
    workbench.get(`/api/v1/bots/${botID}/conversations/${thread.id}/messages`)
  ).resolves.toMatchObject({
    messages: [
      { body: '验证 Bot 执行过程' },
      {
        body: first + second + final,
        elapsedMs: expect.any(Number),
        executionRecords: [
          { id: 'tool:timeline-read', textOffset: first.length, state: 'completed' },
          { id: 'tool:timeline-test', textOffset: first.length + second.length, state: 'completed' }
        ]
      }
    ]
  })
  await page.screenshot({
    path: info.outputPath('bot-process-finished.png'),
    animations: 'disabled'
  })

  await workbench.restart()
  await page.goto(workbench.url)
  await expect(summary).toHaveAttribute('aria-expanded', 'false')
  await summary.press('Enter')
  await expect(archive).toHaveText(ordered)
  await expect(reply.getByText('核对完成。', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await page.getByRole('button', { name: '收起 Bot 侧栏', exact: true }).click()
  await page.setViewportSize({ width: 375, height: 812 })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await expect(summary).toHaveAttribute('aria-expanded', 'true')
  const bounds = await archive.boundingBox()
  expect(bounds && bounds.x >= 0 && bounds.x + bounds.width <= 375).toBe(true)
  await page.screenshot({ path: info.outputPath('bot-process-narrow.png'), animations: 'disabled' })
})

test('Pi 在 Bot 和 Agent 的纯文本任务中使用原生工具和扩展确认', async ({ page, workbench }) => {
  test.skip(process.platform === 'win32', '目录识别夹具依赖 POSIX 的用户级标准目录')
  workbench.catalogHome = join(workbench.directory, 'pi-home')
  const bin = join(workbench.catalogHome, '.local', 'bin')
  for (const [program, packageName, fixture] of [
    ['pi', '@earendil-works/pi-coding-agent', './fixtures/pi.cjs'],
    ['pi-acp', 'pi-acp', './fixtures/acp.cjs']
  ]) {
    const pkg = join(bin, 'node_modules', packageName)
    await mkdir(pkg, { recursive: true })
    await copyFile(new URL(fixture, import.meta.url), join(pkg, 'cli.cjs'))
    await writeFile(
      join(pkg, 'package.json'),
      JSON.stringify({ name: packageName, version: '1.8.0', bin: { [program]: 'cli.cjs' } })
    )
    await writeFile(join(bin, program), '', { mode: 0o700 })
  }
  await workbench.restart()
  const added = await page.request.post(workbench.url + '/api/v1/settings/ai/directory/pi/add', {
    data: {}
  })
  expect(added.status(), await added.text()).toBe(200)
  const { profileId } = await added.json()
  const name = 'Pi 工具测试'
  const created = await page.request.post(workbench.url + '/api/v1/bots', {
    data: {
      kind: 'assistant',
      name,
      provider: 'external',
      connectionId: profileId,
      avatar: 'general',
      directory: '',
      instructions: '运行测试。'
    }
  })
  expect(created.status(), await created.text()).toBe(204)
  const registered = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
    data: { id: crypto.randomUUID(), name: 'Pi 项目', root: workbench.directory, version: 0 }
  })
  expect(registered.ok()).toBe(true)
  const workspace = await registered.json()

  const botPermissions = page.waitForResponse((response) =>
    response.url().endsWith('/settings/ai/permissions?provider=external')
  )
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const botProbe = await botPermissions
  expect(botProbe.ok()).toBe(true)
  expect(botProbe.request().postDataJSON().connectionId).toBe(profileId)
  const chat = page.getByRole('region', { name: '历史对话' })
  const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
  await page.setViewportSize({ width: 820, height: 840 })
  const dockPosition = await navigation.boundingBox()
  await chat.getByRole('button', { name: '当前对话设置' }).click()
  const panel = page.getByRole('complementary', { name: '对话设置' })
  await expect(panel).toBeVisible()
  expect(await navigation.boundingBox()).toEqual(dockPosition)
  expect(dockPosition.x + dockPosition.width).toBe(812)
  await navigation.getByRole('button', { name: '设置', exact: true }).click({ trial: true })
  await page.setViewportSize({ width: 1440, height: 960 })
  await panel.getByRole('combobox', { name: '本次工作目录' }).click()
  await page.getByRole('option', { name: 'Pi 项目' }).click()
  await panel.getByRole('button', { name: '保存设置' }).click()
  await expect(panel).toHaveCount(0)
  await chat.getByRole('textbox', { name: '消息内容' }).fill('请通过 Pi 工具写入测试文件')
  await chat.getByRole('button', { name: '发送消息' }).click()
  const actions = chat.getByRole('region', { name: '原生会话操作' })
  await expect(actions.getByText('确认写入测试文件')).toBeVisible()
  const file = join(workbench.directory, 'pi-tool-fixture.txt')
  await expect(readFile(file, 'utf8')).rejects.toMatchObject({ code: 'ENOENT' })
  await actions.getByRole('button', { name: '确认', exact: true }).click()
  await actions.getByRole('button', { name: '提交回答' }).click()
  await expect(chat.getByText('已写入 Pi 测试文件。')).toBeVisible()
  await expect(readFile(file, 'utf8')).resolves.toBe('confirmed')

  const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: {
      id: crypto.randomUUID(),
      workspaceId: workspace.id,
      provider: 'external',
      connectionId: profileId
    }
  })
  expect(session.ok()).toBe(true)
  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  const agentPermissions = page.waitForResponse((response) =>
    response.url().endsWith('/settings/ai/permissions?provider=external')
  )
  await nav.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agentProbe = await agentPermissions
  expect(agentProbe.ok()).toBe(true)
  expect(agentProbe.request().postDataJSON().connectionId).toBe(profileId)
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('请在 Agent 用 Pi 工具写入')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  const agentActions = agent.getByRole('region', { name: '原生会话操作' })
  await agentActions.getByRole('button', { name: '拒绝', exact: true }).click()
  await agentActions.getByRole('button', { name: '提交回答' }).click()
  await expect(agent.getByText('已拒绝 Pi 写入。')).toBeVisible()

  const library = join(workbench.directory, 'skill', 'pi-local-files')
  await mkdir(join(library, 'templates'), { recursive: true })
  await writeFile(join(library, 'SKILL.md'), '# Pi 平台 Skill\n\n读取 templates/payload.md。')
  await writeFile(join(library, 'templates', 'payload.md'), 'Pi 已读取平台 Skill 附件。')
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await expect(input).toBeEditable()
  await input.fill('$platform:pi-local-files Pi Skill 附件夹具')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByText('Pi 已读取平台 Skill 附件。', { exact: true })).toBeVisible()
})

test('Bot 可选择 Antigravity 原生审批模式，拒绝假回执并兼容缺少接口', async ({
  page,
  workbench
}) => {
  workbench.antigravityFixture = true
  await workbench.restart()
  const name = 'Antigravity 权限助手'
  await workbench.createBot(name, 'antigravity')
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const modes = chat.getByRole('button', { name: '权限模式' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const send = chat.getByRole('button', { name: '发送消息' })
  await modes.click()
  await page.getByRole('menuitemradio', { name: '手动审批' }).click()
  await input.fill('验证原生权限设置一')
  await send.click()
  await expect(chat.getByText('实际执行模式：default')).toBeVisible()
  await expect(send).toBeVisible()
  await writeFile(workbench.eventsPath + '.refuse-mode', '')
  await input.fill('验证原生权限设置二')
  await send.click()
  await expect(
    chat.getByText('工具未确认所选权限模式，本轮任务未提交', { exact: false })
  ).toBeVisible()
  await expect(send).toBeVisible()
  await writeFile(workbench.eventsPath + '.no-permissions', '')
  await input.fill('验证原生权限设置三')
  await send.click()
  await expect(chat.getByText('实际执行模式：沿用工具规则')).toBeVisible()
  await page.reload()
  await page.getByRole('button', { name, exact: true }).click()
  await modes.click()
  await expect(
    page.getByText('该连接沿用工具自己的权限规则。工具请求授权时，可在当前对话处理。')
  ).toBeVisible()
  const prompts = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter((entry) => entry.method === 'session/prompt')
  expect(prompts.map((entry) => entry.permissionMode)).toEqual(['default', 'auto'])
})

test('群聊按成员应用各自的原生权限选择', async ({ page, workbench }) => {
  const first = await workbench.createBot('手动成员', 'claude')
  const second = await workbench.createBot('默认成员', 'claude')
  const name = '权限群聊'
  const created = await page.request.post(workbench.url + '/api/v1/bots', {
    data: {
      kind: 'group',
      name,
      provider: 'codex',
      avatar: 'research',
      members: [first, second],
      instructions: '',
      directory: ''
    }
  })
  expect(created.status(), await created.text()).toBe(204)
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  await chat.getByRole('button', { name: '权限模式' }).click()
  await page.getByRole('menuitem', { name: '手动成员' }).click()
  await page.getByRole('menuitemradio', { name: '手动审批' }).click()
  const input = chat.getByRole('textbox', { name: '消息内容' })
  await input.fill('@全员')
  await expect(chat.getByRole('option', { name: /全员/ })).toBeVisible()
  await input.press('Enter')
  await expect(input).toHaveValue('')
  await input.fill('验证群成员权限')
  await input.press('Enter')
  await expect(chat.getByRole('heading', { name: 'ACP 测试回复 · claude' })).toHaveCount(2)
  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  expect(
    events.filter((entry) => entry.method === 'session/prompt').map((entry) => entry.permissionMode)
  ).toEqual(['default', 'auto'])
})

test('Bot 会话可选择受限文本并切回原生工具', async ({ page, workbench }) => {
  const name = '工具策略助手'
  await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const panel = page.getByRole('complementary', { name: '对话设置' })
  const open = chat.getByRole('button', { name: '当前对话设置' })

  for (const [current, selection, mode] of [
    ['原生工具', '受限文本', 'read-only'],
    ['受限文本', '原生工具', 'workspace-write']
  ]) {
    await open.click()
    const policy = panel.getByRole('combobox', { name: '文件访问' })
    await expect(policy).toHaveText(current)
    await policy.click()
    await page.getByRole('option', { name: selection, exact: true }).click()
    await panel.getByRole('button', { name: '保存设置' }).click()
    await expect(panel).toHaveCount(0)
    const input = chat.getByRole('textbox', { name: '消息内容' })
    const prompt = `验证工具设置 ${selection}`
    await input.fill(prompt)
    await chat.getByRole('button', { name: '发送消息' }).click()
    const reply = chat.getByRole('article', { name, exact: true }).filter({
      has: page.getByRole('button', { name: '回复你： ' + prompt, exact: true })
    })
    await expect(reply.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
    const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
    expect(events.findLast((event) => event.method === 'session/prompt')).toMatchObject({
      method: 'session/prompt',
      codexMode: mode
    })
    await expect(open).toBeEnabled()
  }
})

test('保存 Bot 头像后同步更新列表、历史消息与正在生成的群回复', async ({ page, workbench }) => {
  const name = '头像同步助手'
  const botId = await workbench.createBot(name, 'codex')
  const otherId = await workbench.createBot('头像对照助手', 'claude')
  const group = '头像同步群'
  const created = await page.request.post(workbench.url + '/api/v1/bots', {
    data: {
      kind: 'group',
      name: group,
      provider: 'codex',
      avatar: 'research',
      members: [botId, otherId],
      instructions: '',
      directory: ''
    }
  })
  expect(created.status(), await created.text()).toBe(204)

  await page.goto(workbench.url)
  const selectBot = page.getByRole('button', { name, exact: true })
  const selectGroup = page.getByRole('button', { name: group, exact: true })
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const send = chat.getByRole('button', { name: '发送消息' })
  const reply = chat.getByRole('article', { name, exact: true })
  const replyAvatar = reply.locator('.bot-history-avatar img')
  const botAvatar = page.locator(`[data-bot-id="${botId}"] .bot-avatar img`)
  await selectBot.click()
  await input.fill('保留一条更换头像前的单聊回复')
  await send.click()
  await expect(reply.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await expect(reply.getByRole('button', { name: '引用回复' })).toBeAttached()
  const originalAvatar = await botAvatar.getAttribute('src')
  await expect(replyAvatar).toHaveAttribute('src', originalAvatar)

  await selectGroup.click()
  await chat.getByRole('button', { name: '@ 选择成员' }).click()
  await chat.getByRole('option', { name, exact: true }).click()
  await input.fill('只测试中断：更换正在回复的成员头像')
  await send.click()
  await expect(reply.getByRole('heading', { name: 'ACP 测试部分回复 · codex' })).toBeVisible()
  await expect(replyAvatar).toHaveAttribute('src', originalAvatar)

  await page.getByRole('button', { name: `更多操作 ${name}` }).click()
  await page.getByRole('menuitem', { name: '编辑 Bot', exact: true }).click()
  const configuration = page.getByRole('dialog', { name: `配置${name}` })
  await configuration.getByRole('button', { name: '更换头像', exact: true }).click()
  const portrait = page.getByRole('button', { name: '研究员', exact: true })
  await portrait.click()
  const updatedAvatar = await portrait.locator('img').getAttribute('src')
  expect(updatedAvatar).not.toBe(originalAvatar)
  await page.keyboard.press('Escape')
  await configuration.getByRole('button', { name: '保存新版本' }).click()
  await expect(configuration).toBeHidden()
  await expect(botAvatar).toHaveAttribute('src', updatedAvatar)
  const groupId = (await workbench.get('/api/v1/bots')).catalog.find(
    (item) => item.name === group
  ).id
  await expect(page.locator(`[data-bot-id="${groupId}"] .bot-avatar img`).first()).toHaveAttribute(
    'src',
    updatedAvatar
  )
  await expect(replyAvatar).toHaveAttribute('src', updatedAvatar)
  await chat.getByRole('button', { name: `停止 ${name} 的回复` }).click()
  await expect(reply.getByRole('button', { name: '引用回复' })).toBeAttached()
  await expect(replyAvatar).toHaveAttribute('src', updatedAvatar)

  await selectBot.click()
  await expect(replyAvatar).toHaveAttribute('src', updatedAvatar)
  await page.reload()
  await expect(replyAvatar).toHaveAttribute('src', updatedAvatar)
  await selectGroup.click()
  await expect(replyAvatar).toHaveAttribute('src', updatedAvatar)
})

test('群聊成员头像反映实际执行及不可用连接，停止只影响目标成员', async ({ page, workbench }) => {
  const first = await workbench.createBot('研究成员', 'codex')
  const second = await workbench.createBot('写作成员', 'claude')
  const offline = await workbench.createBot('未配置成员', 'antigravity')
  const created = await fetch(workbench.url + '/api/v1/bots', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      kind: 'group',
      name: '协作群',
      provider: 'codex',
      avatar: 'research',
      members: [first, second, offline],
      instructions: '',
      directory: ''
    })
  })
  expect(created.status, await created.text()).toBe(204)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '协作群', exact: true }).click()
  const members = page.getByRole('group', { name: '群聊成员' })
  await expect(members.getByRole('button', { name: '未配置成员，不可用' })).toBeVisible()
  await members.getByRole('button', { name: '未配置成员，不可用' }).hover()
  await expect(page.getByRole('button', { name: '检查连接', exact: true })).toBeVisible()

  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  await input.fill('@研究')
  await expect(chat.getByRole('option', { name: '研究成员', exact: true })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  await input.press('Enter')
  await expect(input).toHaveValue('')
  await expect(input).toBeFocused()
  await expect(chat.getByRole('button', { name: '移除 @研究成员' })).toBeVisible()
  await chat.getByRole('button', { name: '@ 选择成员' }).click()
  await chat.getByRole('option', { name: '写作成员', exact: true }).click()
  await input.fill('只测试中断：验证群成员各自独立停止')
  await chat.getByRole('button', { name: '发送消息' }).click()
  await expect(members.getByRole('button', { name: '研究成员，工作中' })).toBeVisible()
  await expect(members.getByRole('button', { name: '写作成员，排队中' })).toBeVisible()
  await chat.getByRole('button', { name: '停止 研究成员 的回复' }).click()
  await expect(members.getByRole('button', { name: '写作成员，工作中' })).toBeVisible()
  await expect
    .poll(async () => await workbench.acpEvents())
    .toContain('"claudeToolListOverridden":false')
  await chat.getByRole('button', { name: '停止 写作成员 的回复' }).click()
  await expect(input).toBeEditable()
  await expect(members.getByRole('button', { name: '写作成员，空闲' })).toBeVisible()

  await chat.getByRole('button', { name: '@ 选择成员' }).click()
  await chat.getByRole('option', { name: '研究成员', exact: true }).click()
  await input.fill('请提供群聊引用样例')
  const send = chat.getByRole('button', { name: '发送消息' })
  await send.click()
  const reply = chat.getByRole('article', { name: '研究成员', exact: true }).last()
  await expect(reply.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  const quote = reply.getByRole('button', { name: '引用回复' })
  await quote.focus()
  await quote.press('Enter')
  await input.fill('请继续处理')
  const suggested = chat.getByRole('button', { name: '建议 @研究成员' })
  await expect(suggested).toBeVisible()
  await expect(send).toBeEnabled()
  await suggested.click()
  await expect(suggested).toHaveCount(0)
  await expect(chat.getByRole('button', { name: '移除 @研究成员' })).toBeVisible()
  await expect(send).toBeEnabled()
  await send.click()
  await expect(
    chat.getByRole('article', { name: '研究成员', exact: true }).last().getByText('请继续处理', {
      exact: false
    })
  ).toBeVisible()
})

test('切换 Bot 或群聊保留后台流、授权和独立执行', async ({ page, workbench }) => {
  const first = await workbench.createBot('后台研究助手', 'codex')
  const second = await workbench.createBot('并行写作助手', 'claude')
  const group = '并行测试群'
  const created = await fetch(workbench.url + '/api/v1/bots', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      kind: 'group',
      name: group,
      provider: 'codex',
      avatar: 'research',
      members: [first, second],
      instructions: '',
      directory: ''
    })
  })
  expect(created.status, await created.text()).toBe(204)
  await page.goto(workbench.url)
  const firstBot = page.getByRole('button', { name: '后台研究助手', exact: true })
  const secondBot = page.getByRole('button', { name: '并行写作助手', exact: true })
  const groupBot = page.getByRole('button', { name: group, exact: true })
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const send = chat.getByRole('button', { name: '发送消息' })
  const firstActivity = page.locator(`[data-bot-id="${first}"]`).getByLabel('执行中')
  const secondActivity = page.locator(`[data-bot-id="${second}"]`).getByLabel('等待确认')

  await firstBot.click()
  await input.fill('验证后台流式进度')
  await send.click()
  await expect(chat.getByText('后台任务已开始。', { exact: true })).toBeVisible()
  await secondBot.click()
  const permissionInput = '只测试一次性授权：并行助手'
  await input.fill(permissionInput)
  await send.click()
  const permission = chat.getByRole('region', { name: '一次性授权' })
  await expect(permission).toBeVisible()
  await expect(firstActivity).toBeVisible()
  await expect(secondActivity).toBeVisible()
  await writeFile(workbench.eventsPath + '.progress', '')
  const progress = page.getByText('后台任务已推进。', { exact: true })
  await expect(progress).toBeAttached()
  await expect(progress).toBeHidden()

  await firstBot.click()
  await expect(chat.getByText('后台任务已推进。', { exact: true })).toBeVisible()
  await expect(chat.getByRole('button', { name: '停止生成' })).toBeVisible()
  await expect(permission).toHaveCount(0)
  await page.getByRole('button', { name: '代理对话历史', exact: true }).click()
  const history = page.getByRole('dialog', { name: '代理对话历史' })
  await history.getByRole('button', { name: permissionInput + '操作', exact: true }).click()
  await page.getByRole('menuitem', { name: '切回对话', exact: true }).click()
  await expect(history).toBeHidden()
  await expect(permission).toBeVisible()
  await permission.getByRole('button', { name: '允许本次' }).click()
  await expect(chat.getByText('已收到一次性允许。')).toBeVisible()

  await groupBot.click()
  await chat.getByRole('button', { name: '@ 选择成员' }).click()
  await chat.getByRole('option', { name: '并行写作助手', exact: true }).click()
  await input.fill('只测试中断：群聊后台运行')
  await send.click()
  const stopGroupReply = chat.getByRole('button', { name: '停止 并行写作助手 的回复' })
  await expect(stopGroupReply).toBeVisible()
  await firstBot.click()
  await expect(chat.getByText('后台任务已推进。', { exact: true })).toBeVisible()
  await groupBot.click()
  await expect(stopGroupReply).toBeVisible()
  await writeFile(workbench.eventsPath + '.finish', '')
  const [thread] = await workbench.get(`/api/v1/bots/${first}/conversations`)
  await expect
    .poll(() => workbench.get(`/api/v1/bots/${first}/conversations/${thread.id}/messages`))
    .toMatchObject({
      messages: [
        { body: '验证后台流式进度' },
        { body: expect.stringContaining('后台任务已完成。'), state: 'completed' }
      ]
    })
  await expect(firstActivity).toBeHidden()
  await expect(groupBot).toHaveAttribute('aria-current', 'true')
  await expect(stopGroupReply).toBeVisible()
  await firstBot.click()
  await expect(chat.getByText('后台任务已完成。', { exact: true })).toBeVisible()
  await groupBot.click()
  await stopGroupReply.click()
  await expect(chat.getByText('回复已中断', { exact: true })).toBeVisible()
})

test('两个工作台页面可以向不同 Bot 发送并各自保留选择', async ({ page, workbench }) => {
  const first = '窗口一的助手'
  const second = '窗口二的助手'
  await workbench.createBot(first, 'codex')
  await workbench.createBot(second, 'claude')
  const other = await page.context().newPage()
  await page.goto(workbench.url)
  await other.goto(workbench.url)
  const firstBot = page.getByRole('button', { name: first, exact: true })
  const secondBot = other.getByRole('button', { name: second, exact: true })
  await firstBot.click()
  await secondBot.click()

  const firstChat = page.getByRole('region', { name: '历史对话' })
  const secondChat = other.getByRole('region', { name: '历史对话' })
  const firstStop = firstChat.getByRole('button', { name: '停止生成' })
  const secondStop = secondChat.getByRole('button', { name: '停止生成' })
  await firstChat.getByRole('textbox', { name: '消息内容' }).fill('只测试中断：窗口一')
  await firstChat.getByRole('button', { name: '发送消息' }).click()
  await expect(firstStop).toBeVisible()
  await secondChat.getByRole('textbox', { name: '消息内容' }).fill('只测试中断：窗口二')
  await secondChat.getByRole('button', { name: '发送消息' }).click()
  await expect(secondStop).toBeVisible()
  await expect(firstBot).toHaveAttribute('aria-current', 'true')
  await expect(secondBot).toHaveAttribute('aria-current', 'true')
  await secondStop.click()
  await expect(secondChat.getByText('回复已中断', { exact: true })).toBeVisible()
  await expect(firstStop).toBeVisible()
  await firstStop.click()
  await expect(firstChat.getByText('回复已中断', { exact: true })).toBeVisible()
})

test('Bot 历史交接编辑后保存为独立 Agent 草稿，不自动执行', async ({ page, workbench }) => {
  const name = '交接测试助手'
  await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const botInput = chat.getByRole('textbox', { name: '消息内容' })
  await botInput.fill('保留这段交接背景')
  await chat.getByRole('button', { name: '发送消息' }).click()
  await expect(chat.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await expect(botInput).toBeEditable()

  await page.getByRole('button', { name: '代理对话历史', exact: true }).click()
  const history = page.getByRole('dialog', { name: '代理对话历史' })
  await history.getByRole('button', { name: '交接给其他 Agent', exact: true }).click()
  const transfer = page.getByRole('dialog', { name: '交接给其他 Agent' })
  const draft = transfer.getByRole('textbox', { name: '交接草稿' })
  await expect(draft).toHaveValue(/保留这段交接背景/)
  await draft.fill('已经审阅的交接文本')
  await transfer.getByRole('button', { name: '准备交接' }).click()

  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  await expect(agent.getByRole('textbox', { name: 'Agent 消息内容' })).toHaveValue(
    '已经审阅的交接文本'
  )
  const [session] = await workbench.get('/api/v1/agent/sessions')
  expect(session).toMatchObject({ provider: 'claude', draft: '已经审阅的交接文本' })
  await expect(workbench.get(`/api/v1/agent/sessions/${session.id}/turns`)).resolves.toEqual([])
})

test('Bot 紧凑管理弹窗可使用模板、编辑和删除，窄屏保留操作', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  const add = page.getByRole('button', { name: '新增 Bot' })
  await add.click()
  await page.getByRole('menuitem', { name: '从模板新建 Bot' }).click()
  const templates = page.getByRole('dialog', { name: 'Bot 模板' })
  await expect(templates.getByRole('button', { name: '使用模板' })).toBeEnabled()
  await expect(templates).toHaveCSS('width', '880px')
  await templates.getByRole('button', { name: '使用模板' }).click()
  const create = page.getByRole('dialog', { name: '新建 Bot' })
  await expect(create).toHaveCSS('width', '560px')
  await create.getByRole('textbox', { name: 'Bot 名称' }).fill('模板创建的助手')
  await create.getByRole('button', { name: '选择头像', exact: true }).click()
  const portrait = page.getByRole('button', { name: '研究员', exact: true })
  await portrait.click()
  await expect(portrait).toHaveAttribute('aria-pressed', 'true')
  await page.keyboard.press('Escape')
  await create.getByRole('button', { name: '创建 Bot', exact: true }).click()
  await expect(page.getByRole('button', { name: '模板创建的助手', exact: true })).toBeVisible()
  const catalog = await workbench.get('/api/v1/bots')
  expect(catalog.catalog.find((bot) => bot.name === '模板创建的助手')?.avatar).toBe(
    'portrait-researcher'
  )

  await page.getByRole('button', { name: '更多操作 模板创建的助手' }).click()
  await page.getByRole('menuitem', { name: '编辑 Bot', exact: true }).click()
  const settings = page.getByRole('dialog', { name: '配置模板创建的助手' })
  await settings.getByRole('textbox', { name: 'Bot 用途' }).fill('配置版本测试')
  await settings.getByRole('button', { name: '保存新版本' }).click()
  await expect(settings).toBeHidden()
  await expect(
    page.getByRole('complementary', { name: '我的 Bot' }).getByText('配置版本测试', { exact: true })
  ).toBeVisible()

  await page.setViewportSize({ width: 375, height: 812 })
  await page.getByRole('button', { name: '更多操作 模板创建的助手' }).click()
  await page.getByRole('menuitem', { name: '删除 Bot', exact: true }).click()
  const remove = page.getByRole('dialog', { name: '删除 Bot' })
  await expect(remove.getByRole('button', { name: '删除 Bot', exact: true })).toBeInViewport()
  await remove.getByRole('button', { name: '删除 Bot', exact: true }).click()
  await expect(page.getByRole('button', { name: '模板创建的助手', exact: true })).toHaveCount(0)
})

test('表情和颜文字替换草稿选区，Esc 恢复编辑且最近使用保留', async ({ page, workbench }, info) => {
  await workbench.createBot('表情测试助手', 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '表情测试助手', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const trigger = chat.getByRole('button', { name: '表情与颜文字' })
  await input.fill('给你待替换继续')
  await input.evaluate((node) => node.setSelectionRange(2, 5))
  await trigger.click()
  const panel = page.getByRole('dialog', { name: '表情与颜文字' })
  const search = panel.getByRole('textbox', { name: '搜索表情或关键词' })
  await search.fill('小熊猫')
  await expect(panel.getByText('没有找到相关表情')).toBeVisible()
  await panel.getByRole('button', { name: '清空搜索' }).click()
  await panel.getByRole('button', { name: '微笑', exact: true }).click()
  await expect(input).toHaveValue('给你😊继续')
  await panel.getByRole('button', { name: '颜文字' }).click()
  await expect(panel.getByRole('button', { name: '微笑', exact: true })).toBeVisible()
  await panel.getByRole('button', { name: '微笑', exact: true }).focus()
  await page.keyboard.press('Enter')
  await expect(input).toHaveValue('给你😊(^_^)继续')
  await page.screenshot({ path: info.outputPath('bot-kaomoji-picker.png'), animations: 'disabled' })
  await page.keyboard.press('Escape')
  await expect(input).toBeFocused()
  await expect(chat.getByRole('article', { name: '你', exact: true })).toHaveCount(0)
  await page.reload()
  await trigger.click()
  await expect(panel.getByRole('button', { name: '最近使用 微笑', exact: true })).toBeVisible()
})

test('粘贴图片可重试上传，实际进入 ACP 并可从历史预览和下载', async ({ page, workbench }, info) => {
  await workbench.createBot('图片测试助手', 'codex')
  const bytes = await readFile(
    new URL('../src/assets/bot/portraits/researcher.png', import.meta.url)
  )
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '图片测试助手', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const send = chat.getByRole('button', { name: '发送消息' })
  let failed = false
  await page.route('**/api/v1/bots/*/images/*', async (route) => {
    if (route.request().method() === 'POST' && !failed) {
      failed = true
      await route.fulfill({ status: 503, json: { message: '测试上传中断' } })
    } else await route.continue()
  })
  await input.fill('请检查这张图')
  await input.evaluate((node, encoded) => {
    const clipboardData = new DataTransfer()
    const raw = Uint8Array.from(atob(encoded), (part) => part.charCodeAt(0))
    clipboardData.items.add(new File([raw], '示意图.png', { type: 'image/png' }))
    node.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true })
    )
  }, bytes.toString('base64'))
  await expect(chat.getByText('测试上传中断')).toBeVisible()
  await expect(send).toBeDisabled()
  await chat.getByRole('button', { name: '重试上传 示意图.png' }).click()
  await expect(send).toBeEnabled()
  await send.click()
  await expect(chat.getByText('ACP 已收到随本轮发送的 PNG。')).toBeVisible()
  await page.reload()
  await chat.getByRole('button', { name: '预览 示意图.png' }).click()
  const preview = page.getByRole('dialog', { name: '示意图.png' })
  await expect(preview.getByRole('img', { name: '示意图.png' })).toBeVisible()
  await expect.poll(() => preview.getByRole('img').evaluate((node) => node.naturalWidth)).toBe(80)
  await page.screenshot({ path: info.outputPath('bot-image-preview.png'), animations: 'disabled' })
  const download = page.waitForEvent('download')
  await preview.getByRole('link', { name: '下载图片' }).click()
  expect((await download).suggestedFilename()).toBe('示意图.png')
  await page.keyboard.press('Escape')
  await expect(preview).toHaveCount(0)
})
