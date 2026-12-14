import { writeFile } from 'node:fs/promises'
import { expect, test } from './workbench.mjs'

test('Bot 和 Agent 显示 CLI 实时日志、退出码和已归档文件变更', async ({ page, workbench }) => {
  const signal = workbench.eventsPath + '.native-trace'
  await writeFile(signal, '')
  const botID = await workbench.createBot('原生日志助手', 'codex')
  const agentID = crypto.randomUUID()
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: agentID, provider: 'claude', workspaceId: '' }
  })
  expect(created.ok()).toBe(true)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '原生日志助手', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话' })
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  for (const entry of [
    { surface: bot, input: '消息内容', send: '发送消息', provider: 'codex' },
    { surface: agent, input: 'Agent 消息内容', send: '发送', provider: 'claude' }
  ]) {
    if (entry.provider === 'claude') {
      await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
    }
    await entry.surface
      .getByRole('textbox', { name: entry.input })
      .fill('核对 CLI 原生日志与文件变更')
    await entry.surface.getByRole('button', { name: entry.send, exact: true }).click()
    const trace = entry.surface.getByRole('region', { name: '本次执行记录' })
    const command = trace.getByRole('button', { name: /运行回归夹具.*执行中/ })
    await expect(command).toHaveAttribute('aria-expanded', 'true')
    await expect(trace.locator('pre')).toHaveText('准备验证\n正在核对\n', { useInnerText: true })
    await expect(entry.surface.getByText('原生执行验证完成。')).toHaveCount(0)
    await writeFile(signal + '.' + entry.provider, '')
    await expect(entry.surface.getByText('原生执行验证完成。')).toBeVisible()
    await trace.getByRole('button', { name: /用时.*执行记录/ }).click()
    await trace.getByRole('button', { name: /运行回归夹具.*已完成/ }).click()
    await expect(trace.getByText('退出码 0', { exact: true })).toBeVisible()
    await expect(trace.getByText('验证已结束', { exact: false })).toBeVisible()
    await trace.getByRole('button', { name: /更新回归配置.*已完成/ }).click()
    const changes = trace.getByRole('region', { name: '文件变更' })
    await expect(changes.getByText(/trace-config\.txt/)).toBeVisible()
    await expect(changes.getByText('旧配置', { exact: true })).toBeVisible()
    await expect(changes.getByText('新配置', { exact: true })).toBeVisible()
  }

  const [thread] = await workbench.get(`/api/v1/bots/${botID}/conversations`)
  const botHistory = await workbench.get(
    `/api/v1/bots/${botID}/conversations/${thread.id}/messages`
  )
  const agentHistory = await workbench.get(`/api/v1/agent/sessions/${agentID}/turns`)
  for (const reply of [botHistory.messages.at(-1), agentHistory.at(-1)]) {
    expect(reply.executionRecords).toMatchObject([
      { log: '准备验证\n正在核对\n验证已结束\n', exitCode: 0, state: 'completed' },
      { fileChanges: [{ before: '旧配置\n', after: '新配置\n' }], state: 'completed' }
    ])
  }
  const traces = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter((item) => item.traceCapabilities?._meta?.terminal_output_delta)
  expect([...new Set(traces.map((item) => item.provider))].sort()).toEqual(['claude', 'codex'])
  expect(
    traces.every(
      ({ traceCapabilities: capabilities }) =>
        capabilities.terminal !== true &&
        capabilities.fs?.readTextFile !== true &&
        capabilities.fs?.writeTextFile !== true
    )
  ).toBe(true)
})

test('Bot 与 Agent 将以后都允许的原生选项回送 CLI', async ({ page, workbench }) => {
  await workbench.createBot('持久授权 Bot', 'codex')
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'claude', workspaceId: '' }
  })
  expect(created.ok()).toBe(true)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '持久授权 Bot', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话' })
  const botInput = bot.getByRole('textbox', { name: '消息内容' })
  await expect(botInput).toBeEditable()
  await botInput.fill('只测试一次性授权：持久授权夹具')
  await bot.getByRole('button', { name: '发送消息' }).click()
  const botCard = bot.getByRole('region', { name: '工具授权' })
  await botCard.getByRole('button', { name: /以后都允许.*记住保存测试报告的规则/ }).click()
  await expect(bot.getByText('CLI 已收到持久授权。', { exact: true })).toBeVisible()
  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const agentInput = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await expect(agentInput).toBeEditable()
  await agentInput.fill('只测试一次性授权：持久授权夹具')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await agent
    .getByRole('region', { name: '原生会话操作' })
    .getByRole('button', { name: /以后都允许.*记住保存测试报告的规则/ })
    .click()
  await expect(agent.getByText('CLI 已收到持久授权。', { exact: true })).toBeVisible()
})

test('启动和设置启用时按品牌预读，Bot 和 Agent 共用命令', async ({ page, workbench }) => {
  await workbench.createBot('固定 Codex 助手', 'codex')
  await workbench.createBot('Claude 助手', 'claude')
  const namedId = crypto.randomUUID()
  const profiles = await page.request.put(workbench.url + '/api/v1/settings/ai/profiles', {
    data: {
      revision: 0,
      defaultId: '',
      profiles: [
        {
          id: namedId,
          name: '同品牌命名连接',
          enabled: true,
          provider: 'codex',
          mode: 'acp',
          command: '',
          args: [],
          environment: [],
          preferences: { model: '', effort: '' }
        }
      ]
    }
  })
  expect(profiles.ok(), await profiles.text()).toBe(true)
  const namedBot = await page.request.post(workbench.url + '/api/v1/bots', {
    data: {
      name: '命名 Codex 助手',
      kind: 'assistant',
      provider: 'codex',
      connectionId: namedId,
      avatar: 'general',
      instructions: '仅返回虚构的测试回复。',
      directory: ''
    }
  })
  expect(namedBot.ok(), await namedBot.text()).toBe(true)
  const agentSession = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex', connectionId: namedId, workspaceId: '' }
  })
  expect(agentSession.ok()).toBe(true)
  const { version } = await workbench.get('/api/v1/settings/ai/connections')
  const disabled = await page.request.put(workbench.url + '/api/v1/settings/ai/connections', {
    data: { version, provider: 'claude', enabled: false }
  })
  expect(disabled.ok()).toBe(true)

  const reads = []
  await page.route('**/api/v1/settings/ai/commands?*', async (route) => {
    const provider = new URL(route.request().url()).searchParams.get('provider')
    const { connectionId } = route.request().postDataJSON()
    reads.push({ provider, connectionId })
    await route.fulfill({
      json: [{ name: provider === 'codex' ? 'codex-command' : 'claude-command' }]
    })
  })
  const fixedModels = page.waitForResponse(
    (response) =>
      response.ok() &&
      response.url().includes('/settings/ai/catalog?provider=codex') &&
      response.request().postDataJSON().allModels === true
  )
  const namedModels = page.waitForResponse(
    (response) =>
      response.ok() &&
      response.url().endsWith('/settings/ai/profiles/' + namedId + '/catalog') &&
      response.request().postDataJSON().allModels === true
  )
  await page.goto(workbench.url + '/?workspace=testing')
  await expect.poll(() => reads).toEqual([{ provider: 'codex', connectionId: '' }])
  for (const pending of [fixedModels, namedModels]) {
    expect(await (await pending).json()).toMatchObject({
      modelEfforts: {
        'fixture-pro': { efforts: expect.arrayContaining([{ value: 'high', label: '高' }]) }
      }
    })
  }

  const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
  await navigation.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  const power = settings.getByRole('switch', { name: 'Claude Code启用状态' })
  await expect(power).not.toBeChecked()
  const enabledModels = page.waitForResponse(
    (response) =>
      response.ok() &&
      response.url().includes('/settings/ai/catalog?provider=claude') &&
      response.request().postDataJSON().allModels === true
  )
  await power.click()
  await expect(power).toBeChecked()
  await expect
    .poll(() => reads)
    .toEqual([
      { provider: 'codex', connectionId: '' },
      { provider: 'claude', connectionId: '' }
    ])
  expect(await (await enabledModels).json()).toMatchObject({
    modelEfforts: {
      'fixture-pro': { efforts: expect.arrayContaining([{ value: 'fast:burst#2', label: '⚡' }]) }
    }
  })
  await expect(settings).toBeVisible()

  await navigation.getByRole('button', { name: 'Bot', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  for (const [bot, command] of [
    ['固定 Codex 助手', '/codex-command'],
    ['命名 Codex 助手', '/codex-command'],
    ['Claude 助手', '/claude-command']
  ]) {
    await page.getByRole('button', { name: bot, exact: true }).click()
    await expect(input).toBeEditable()
    await input.press('/')
    await expect(chat.getByRole('option', { name: command })).toBeVisible()
    await input.fill('')
  }
  await navigation.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).press('/')
  await expect(agent.getByRole('option', { name: '/codex-command' })).toBeVisible()
  expect(reads).toHaveLength(2)
})

test('正式会话按完整快照替换命令，保留各会话目录并同步品牌缓存', async ({ page, workbench }) => {
  const marker = workbench.eventsPath + '.native-session'
  await writeFile(marker, 'resume')
  await writeFile(marker + '.plan-shown', '')
  await workbench.createBot('动态命令 Bot', 'codex')
  await workbench.createBot('共享目录 Bot', 'codex')
  const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex', workspaceId: '' }
  })
  expect(session.ok()).toBe(true)
  let reads = 0
  await page.route('**/api/v1/settings/ai/commands?provider=codex', async (route) => {
    reads++
    await route.fulfill({
      json: [{ name: 'obsolete' }, { name: 'status', description: '预读状态' }]
    })
  })
  await page.goto(workbench.url)
  const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
  const chat = page.getByRole('region', { name: '历史对话' })
  const botInput = chat.getByRole('textbox', { name: '消息内容' })
  const botCommands = chat.getByRole('listbox', { name: 'CLI 命令' })
  await page.getByRole('button', { name: '动态命令 Bot', exact: true }).click()
  await expect(botInput).toBeEditable()
  await botInput.press('/')
  await expect(botCommands.getByRole('option', { name: '/obsolete' })).toBeVisible()
  await expect(botCommands.getByRole('option', { name: '/status 预读状态' })).toBeVisible()

  const reported = [
    { name: 'status', description: '当前状态', input: { hint: '项目参数' } },
    ...Array.from({ length: 64 }, (_, index) => ({ name: 'project-' + index, description: '' })),
    { name: 'project-final', description: '' }
  ]
  await writeFile(marker + '.commands', JSON.stringify(reported))
  await botInput.fill('开始 CLI 会话')
  await chat.getByRole('button', { name: '发送消息' }).click()
  await expect(chat.getByText('CLI 会话已开始。', { exact: true })).toBeVisible()
  await expect(botInput).toBeEditable()
  await botInput.press('/')
  await expect(
    botCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(66)
  await expect(botCommands.getByRole('option', { name: '/status 项目参数 当前状态' })).toBeVisible()
  await expect(botCommands.getByRole('option', { name: '/obsolete' })).toHaveCount(0)
  await botInput.fill('/project-f')
  await expect(botCommands.getByRole('option', { name: '/project-final' })).toBeVisible()
  await botInput.fill('')

  await page.getByRole('button', { name: '共享目录 Bot', exact: true }).click()
  await expect(botInput).toBeEditable()
  await botInput.press('/')
  await expect(
    botCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(66)
  await botInput.fill('')

  await navigation.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const agentInput = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const agentCommands = agent.getByRole('listbox', { name: 'CLI 命令' })
  await expect(agentInput).toBeEditable()
  await agentInput.press('/')
  await expect(
    agentCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(66)
  await writeFile(marker + '.commands', '[]')
  await agentInput.fill('开始 CLI 会话')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByText('CLI 会话已开始。', { exact: true })).toBeVisible()
  await expect(agentInput).toBeEditable()
  await agentInput.press('/')
  await expect(agent.getByText('当前连接暂未公布 CLI 命令', { exact: true })).toBeVisible()
  await expect(
    agentCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(0)

  await navigation.getByRole('button', { name: 'Bot', exact: true }).click()
  await page.getByRole('button', { name: '共享目录 Bot', exact: true }).click()
  await expect(botInput).toBeEditable()
  await botInput.press('/')
  await expect(chat.getByText('当前连接暂未公布 CLI 命令', { exact: true })).toBeVisible()
  await expect(
    botCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(0)
  await page.getByRole('button', { name: '动态命令 Bot', exact: true }).click()
  await expect(botInput).toBeEditable()
  await botInput.press('/')
  await expect(
    botCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(66)
  expect(reads).toBe(1)
})

test('Bot 和 Agent 预读并原样提交 CLI 公布的 Unicode、命名空间和长命令', async ({
  page,
  workbench
}) => {
  const marker = workbench.eventsPath + '.native-session'
  const projectCommand = '项目/发布+🚀'
  const longCommand = 'plugin:' + 'release-check-'.repeat(7) + 'all'
  await writeFile(marker, 'resume')
  await writeFile(
    marker + '.commands',
    JSON.stringify([
      { name: projectCommand, description: '发布项目' },
      { name: longCommand, description: '检查全部发布参数' }
    ])
  )
  await workbench.createBot('扩展命令 Bot', 'codex')
  const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex' }
  })
  expect(session.ok()).toBe(true)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '扩展命令 Bot', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话' })
  const botInput = bot.getByRole('textbox', { name: '消息内容' })
  const botCommands = bot.getByRole('listbox', { name: 'CLI 命令' })
  await expect(botInput).toBeEditable()
  await botInput.press('/')
  await expect(
    botCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(2)
  await botInput.fill('/项目/')
  await expect(
    botCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(1)
  await botCommands.getByRole('option', { name: /发布项目/ }).click()
  await expect(botInput).toHaveValue('/' + projectCommand)
  await botInput.press('End')
  await botInput.pressSequentially(' production')
  await bot.getByRole('button', { name: '发送消息', exact: true }).click()
  await expect(bot.getByText('CLI 命令已完成。', { exact: true })).toBeVisible()

  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const agentInput = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await expect(agentInput).toBeEditable()
  await agentInput.press('/')
  const agentCommands = agent.getByRole('listbox', { name: 'CLI 命令' })
  await expect(
    agentCommands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' }).getByRole('option')
  ).toHaveCount(2)
  await agentCommands.getByRole('option', { name: /检查全部发布参数/ }).click()
  await expect(agentInput).toHaveValue('/' + longCommand)
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByText('CLI 命令已完成。', { exact: true })).toBeVisible()

  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  expect(
    events.filter((event) => event.method === 'session/prompt').map((event) => event.cliText)
  ).toEqual(['/' + projectCommand + ' production', '/' + longCommand])
})

test('Bot 使用 CLI 公布的命令并跨 Go 重启续接原生会话', async ({ page, workbench }) => {
  const marker = workbench.eventsPath + '.native-session'
  await writeFile(marker, 'resume')
  await workbench.createBot('CLI 状态助手', 'codex')
  const prefetched = page.waitForResponse(
    (response) =>
      response.url().includes('/api/v1/settings/ai/commands?provider=codex') && response.ok()
  )
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'CLI 状态助手', exact: true }).click()
  await (await prefetched).finished()
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const send = chat.getByRole('button', { name: '发送消息' })
  const commands = chat.getByRole('listbox', { name: 'CLI 命令' })
  await expect(chat.getByRole('button', { name: 'CLI 命令', exact: true })).toHaveCount(0)
  await input.fill('请查看 /status')
  await expect(commands).toHaveCount(0)
  await input.fill('')
  await input.press('/')
  await expect(commands.getByRole('option', { name: /\/status/ })).toBeVisible()
  await input.press('Escape')
  await expect(commands).toHaveCount(0)
  await expect(input).toHaveValue('/')
  await input.press('s')
  await expect(commands.getByRole('option', { name: /\/status/ })).toBeVisible()
  await input.press('Enter')
  await expect(input).toHaveValue('/status')
  await expect(commands).toHaveCount(0)
  expect((await workbench.acpEvents()).includes('session/prompt')).toBe(false)
  await input.fill('开始 CLI 会话')
  await send.click()
  await expect(chat.getByRole('region', { name: 'CLI 执行计划' })).toContainText('读取项目配置')
  await expect(chat.getByRole('list', { name: 'CLI 提示' })).toContainText('CLI 已载入项目设置')
  await writeFile(marker + '.plan-shown', '')
  await expect(chat.getByText('CLI 会话已开始。', { exact: true })).toBeVisible()
  await expect(input).toBeEditable()
  await input.press('/')
  await commands.getByRole('option', { name: /\/status/ }).click()
  await expect(input).toHaveValue('/status')
  await expect(input).toBeFocused()
  await send.click()
  await expect(chat.getByText('CLI 命令已完成。', { exact: true })).toBeVisible()
  await expect(input).toBeEditable()

  await workbench.restart()
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'CLI 状态助手', exact: true }).click()
  await expect(chat.getByText('CLI 命令已完成。', { exact: true })).toBeVisible()
  await input.fill('/status')
  await send.click()
  await expect(chat.getByText('CLI 命令已完成。', { exact: true })).toHaveCount(2)

  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  expect(
    events.filter((event) => event.method === 'session/resume').map((event) => event.cliSessionId)
  ).toEqual(['fixture-codex', 'fixture-codex'])
  expect(
    events
      .filter((event) => event.method === 'session/prompt')
      .map((event) => event.cliText)
      .slice(-2)
  ).toEqual(['/status', '/status'])
})

test('Agent 加载 CLI 会话时隔离旧正文，续接失败保持可重试且不发送命令', async ({
  page,
  workbench
}) => {
  const marker = workbench.eventsPath + '.native-session'
  await writeFile(marker, 'load')
  await writeFile(marker + '.plan-shown', '')
  await writeFile(marker + '.large-replay', '')
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'claude', workspaceId: '' }
  })
  expect(created.ok()).toBe(true)
  let inspectionWasBusy = false
  await page.route(
    '**/api/v1/settings/ai/commands?provider=claude',
    async (route) => {
      inspectionWasBusy = true
      await route.fulfill({ status: 409, json: { message: '并发探测暂时占满' } })
    },
    { times: 1 }
  )
  const prefetched = page.waitForResponse(
    (response) =>
      response.url().includes('/api/v1/settings/ai/commands?provider=claude') && response.ok()
  )
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await (await prefetched).finished()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const send = agent.getByRole('button', { name: '发送', exact: true })
  const commands = agent.getByRole('listbox', { name: 'CLI 命令' })
  await expect(agent.getByRole('button', { name: 'CLI 命令', exact: true })).toHaveCount(0)
  await input.press('/')
  await expect(commands.getByRole('option', { name: /\/status/ })).toBeVisible()
  expect(inspectionWasBusy).toBe(true)
  await input.press('ArrowDown')
  await input.press('Enter')
  await expect(input).toHaveValue('/status')
  expect((await workbench.acpEvents()).includes('session/prompt')).toBe(false)
  await input.fill('开始 CLI 会话')
  await send.click()
  await expect(agent.getByText('CLI 会话已开始。', { exact: true })).toBeVisible()
  await expect(send).toBeVisible()
  await input.press('/')
  await commands.getByRole('option', { name: /\/status/ }).click()
  await expect(input).toHaveValue('/status')
  await send.click()
  await expect(agent.getByText('CLI 命令已完成。', { exact: true })).toBeVisible()
  await expect(agent.getByText('夹具旧正文回放', { exact: true })).toHaveCount(0)

  await writeFile(marker + '.missing', '')
  await input.fill('/status')
  await send.click()
  await expect(agent.getByText('工具侧会话无法确认续接，请新建对话', { exact: true })).toBeVisible()
  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  expect(events.filter((event) => event.method === 'session/load')).toHaveLength(2)
  expect(events.filter((event) => event.cliText === '/status')).toHaveLength(1)
})

test('Bot CLI 普通表单可修正、提交或跳过，答复不进入聊天历史', async ({ page, workbench }) => {
  await writeFile(workbench.eventsPath + '.native-session', 'form')
  await workbench.createBot('CLI 表单助手', 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'CLI 表单助手', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const send = chat.getByRole('button', { name: '发送消息' })
  await input.fill('请打开普通表单')
  await send.click()
  const form = chat.getByRole('region', { name: '原生会话操作' })
  await expect(form.getByText('补充构建报告的参数。', { exact: true })).toBeVisible()
  await expect(form.getByRole('spinbutton', { name: '样本数量' })).toHaveValue('3')
  await form.getByRole('textbox', { name: '报告标题' }).fill('短')
  await form.getByLabel('生成摘要').selectOption('1')
  await form.getByRole('button', { name: '提交表单' }).click()
  await expect(form.getByRole('alert')).toContainText('原生对话输入无效')
  await expect(form.getByRole('textbox', { name: '报告标题' })).toHaveValue('短')
  await form.getByRole('textbox', { name: '报告标题' }).fill('项目构建报告')
  await form.getByRole('button', { name: '提交表单' }).click()
  await expect(chat.getByText('表单已收到：项目构建报告 / 3 / true', { exact: true })).toBeVisible()

  await input.fill('请打开普通表单')
  await send.click()
  await form.getByRole('button', { name: '跳过', exact: true }).click()
  await expect(chat.getByText('表单已跳过。', { exact: true })).toBeVisible()
  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  expect(events.some((event) => event.method === 'initialize' && event.cliForm)).toBe(true)
  expect(events.filter((event) => event.method === 'session/prompt').at(-1)?.cliText).not.toContain(
    '生成摘要'
  )
})

test('Bot 和 Agent 网页授权先展示完整地址，明确同意后打开隔离标签', async ({
  context,
  page,
  workbench
}) => {
  const marker = workbench.eventsPath + '.native-session'
  await writeFile(marker, 'url')
  const address = 'https://login.example.test/authorize?client_id=fixture&state=example'
  let navigations = 0
  await context.route(address, async (route) => {
    navigations++
    await route.fulfill({
      contentType: 'text/html; charset=utf-8',
      body: '<title>授权网页夹具</title>'
    })
  })
  const botID = await workbench.createBot('网页授权助手', 'codex')
  const agentID = crypto.randomUUID()
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: agentID, provider: 'claude' }
  })
  expect(created.ok()).toBe(true)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '网页授权助手', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话' })
  const botInput = bot.getByRole('textbox', { name: '消息内容' })
  const botSend = bot.getByRole('button', { name: '发送消息', exact: true })
  const botCard = bot.getByRole('region', { name: '网页授权' })
  await botInput.fill('请打开网页授权')
  await botSend.click()
  await expect(botCard.getByText(address, { exact: true })).toBeVisible()
  await expect(botCard.getByText('login.example.test', { exact: true })).toBeVisible()
  await expect(botCard.getByText('Codex 请求打开授权网页')).toBeVisible()
  expect(navigations).toBe(0)
  expect(context.pages()).toHaveLength(1)
  await botCard.getByRole('button', { name: '拒绝', exact: true }).click()
  await expect(bot.getByText('CLI 已收到拒绝。', { exact: true })).toBeVisible()
  expect(navigations).toBe(0)

  await botInput.fill('请打开无效网页授权')
  await botSend.click()
  await expect(bot.getByText('CLI 收到无效链接错误。', { exact: true })).toBeVisible()
  await expect(botCard).toHaveCount(0)

  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const agentInput = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const agentSend = agent.getByRole('button', { name: '发送', exact: true })
  const agentCard = agent.getByRole('region', { name: '网页授权' })
  await agentInput.fill('请打开网页授权')
  await agentSend.click()
  await expect(agentCard.getByText('Claude Code 请求打开授权网页')).toBeVisible()
  await agentCard.getByRole('button', { name: '取消', exact: true }).click()
  await expect(agent.getByText('CLI 已收到取消。', { exact: true })).toBeVisible()
  expect(context.pages()).toHaveLength(1)

  await agentInput.fill('请打开网页授权')
  await agentSend.click()
  await expect(agentCard.getByText(address, { exact: true })).toBeVisible()
  expect(navigations).toBe(0)
  const opened = context.waitForEvent('page')
  await agentCard.getByRole('button', { name: '打开授权网页', exact: true }).click()
  const tab = await opened
  await expect(tab).toHaveURL(address)
  await expect(tab).toHaveTitle('授权网页夹具')
  expect(
    await tab.evaluate(() => ({ opener: window.opener, referrer: document.referrer }))
  ).toEqual({
    opener: null,
    referrer: ''
  })
  expect(navigations).toBe(1)
  await expect(agent.getByText('CLI 已确认网页授权流程结束', { exact: true })).toHaveCount(1)
  await expect(agent.getByText('CLI 已收到打开网页的同意。', { exact: true })).toBeVisible()
  await writeFile(marker + '.url-finished', '')
  await expect(agent.getByRole('button', { name: '停止', exact: true })).toHaveCount(0)
  await tab.close()

  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  expect(events.some((event) => event.cliURL && event.cliForm)).toBe(true)
  expect(events.filter((event) => event.method === 'fixture/url-reply')).toEqual([
    { method: 'fixture/url-reply', decision: 'decline' },
    { method: 'fixture/url-reply', code: -32602 },
    { method: 'fixture/url-reply', decision: 'cancel' },
    { method: 'fixture/url-reply', decision: 'accept' }
  ])
  const [thread] = await workbench.get(`/api/v1/bots/${botID}/conversations`)
  const botHistory = await workbench.get(
    `/api/v1/bots/${botID}/conversations/${thread.id}/messages`
  )
  const agentHistory = await workbench.get(`/api/v1/agent/sessions/${agentID}/turns`)
  for (const history of [botHistory, agentHistory]) {
    expect(JSON.stringify(history)).not.toContain('login.example.test')
    expect(JSON.stringify(history)).not.toContain('fixture-authorization')
  }
})
