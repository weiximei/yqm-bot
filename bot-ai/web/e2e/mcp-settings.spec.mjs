import { createServer } from 'node:http'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test } from './workbench.mjs'

/** MCP 设置资源及本轮仅供协议测试的认证值。 */
const api = '/api/v1/settings/mcp-servers'
/** 独立夹具的虚构凭据。 */
const token = 'Bearer mcp-fixture-only'

/** 提供回环 Streamable HTTP 夹具，记录请求方法，验证预览无连接副作用。
 * @param {Promise<void>} [replyGate] 可选的响应闸门，便于观察启动状态。
 * @returns {Promise<{url: string, messages: string[], close: () => void}>} 可用地址与清理入口。
 */
async function startMcpFixture(replyGate) {
  const messages = []
  const fixture = createServer(async (request, response) => {
    try {
      const parts = []
      for await (const part of request) parts.push(part)
      const body = JSON.parse(Buffer.concat(parts).toString('utf8'))
      messages.push(body.method)
      await replyGate
      if (request.headers.authorization !== token) {
        response.writeHead(401).end()
        return
      }
      if (body.method === 'notifications/initialized') {
        response.writeHead(202).end()
        return
      }
      const message = { jsonrpc: '2.0', id: body.id }
      switch (body.method) {
        case 'initialize':
          message.result = {
            protocolVersion: body.params.protocolVersion,
            capabilities: { tools: {} },
            serverInfo: { name: 'fixture', version: '1' }
          }
          break
        case 'tools/list':
          message.result = {
            tools: [{ name: 'inspect_document', inputSchema: { type: 'object' } }]
          }
          break
        case 'tools/call':
          if (body.params?.name === 'inspect_document')
            message.result = { content: [{ type: 'text', text: '平台 MCP 已被调用。' }] }
          else message.error = { code: -32602, message: 'Unknown fixture tool' }
          break
        default:
          message.error = { code: -32601, message: 'Method not found' }
      }
      response.writeHead(200, { 'Content-Type': 'application/json' })
      response.end(JSON.stringify(message))
    } catch {
      response.writeHead(400).end()
    }
  })
  await new Promise((resolve, reject) => {
    fixture.once('error', reject)
    fixture.listen(0, '127.0.0.1', resolve)
  })
  return {
    url: `http://127.0.0.1:${fixture.address().port}/mcp`,
    messages,
    close: () => fixture.close()
  }
}

test('平台 Skill 和 MCP 带来源标签并在 Bot 与 Agent 实际交给 CLI', async ({ page, workbench }) => {
  const fixture = await startMcpFixture()
  try {
    const created = await page.request.post(workbench.url + api, {
      data: {
        enabled: true,
        drafts: [
          {
            name: '平台文档工具',
            transport: 'streamable-http',
            url: fixture.url,
            scope: { disabledConnections: [], workspaceIds: [], futureWorkspaces: true },
            secrets: { Authorization: token }
          }
        ]
      }
    })
    expect(created.status(), await created.text()).toBe(201)
    const { mkdir, writeFile } = await import('node:fs/promises')
    const skill = join(workbench.directory, 'skill', 'platform-document')
    await mkdir(skill, { recursive: true })
    await writeFile(
      join(skill, 'SKILL.md'),
      '---\nname: platform-document\ndescription: 平台文档说明\n---\n平台 Skill 夹具内容'
    )
    await workbench.createBot('平台资源 Bot', 'codex')
    const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
      data: { id: crypto.randomUUID(), provider: 'claude', workspaceId: '' }
    })
    expect(session.ok()).toBe(true)
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '平台资源 Bot', exact: true }).click()
    const chat = page.getByRole('region', { name: '历史对话' })
    const botInput = chat.getByRole('textbox', { name: '消息内容' })
    const botSend = chat.getByRole('button', { name: '发送消息' })
    await expect(botInput).toBeEditable()
    await botInput.press('$')
    await chat.getByRole('option', { name: /platform-document.*来源平台/ }).click()
    await expect(botInput).toHaveValue('$platform:platform-document ')
    await botInput.press('End')
    await botInput.pressSequentially('检查文档')
    await botSend.click()
    await expect(chat.getByText('已读取平台 Skill。', { exact: true })).toBeVisible()
    await expect(botInput).toBeEditable()
    await botInput.press('$')
    await chat.getByRole('option', { name: /平台文档工具.*MCP.*来源平台/ }).click()
    const reference = await botInput.inputValue()
    expect(reference).toMatch(/^\$mcp:platform_[a-f0-9]{32} $/)
    await botInput.fill(reference + '调用平台工具夹具')
    await botSend.click()
    await expect(chat.getByText('平台 MCP 已被调用。', { exact: true })).toBeVisible()

    await page
      .getByRole('navigation', { name: '全局悬浮导航' })
      .getByRole('button', { name: 'Agent 工作台', exact: true })
      .click()
    const agent = page.getByRole('main', { name: 'Agent 工作台' })
    const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
    await expect(input).toBeEditable()
    await input.press('$')
    await agent.getByRole('option', { name: /平台文档工具.*MCP.*来源平台/ }).click()
    await input.fill(reference + '调用平台工具夹具')
    await agent.getByRole('button', { name: '发送', exact: true }).click()
    await expect(agent.getByText('平台 MCP 已被调用。', { exact: true })).toBeVisible()
    expect(fixture.messages.filter((method) => method === 'tools/call')).toHaveLength(2)
  } finally {
    fixture.close()
  }
})

/** 保留按 1440×900 画板执行时的视觉验收截图。
 * @param {import('@playwright/test').Page} page 已打开的真实工作台。
 * @param {string} name 当前 MCP 状态。
 * @returns {Promise<void>} 保存结束；未配置证据目录时跳过。
 */
async function capture(page, name) {
  if (process.env.YQM_MCP_SCREENSHOTS)
    await page.screenshot({
      path: join(process.env.YQM_MCP_SCREENSHOTS, `${name}.png`),
      animations: 'disabled'
    })
}

test('MCP 设置支持精选目录、批量导入、真实检查、重启读回及删除', async ({ page, workbench }) => {
  const fixture = await startMcpFixture()
  try {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '设置', exact: true }).click()
    const settings = page.getByRole('main', { name: '设置', exact: true })
    await settings.getByRole('navigation').getByRole('button', { name: 'MCP 服务器' }).click()
    await expect(settings.getByRole('heading', { name: '还没有 MCP 服务器' })).toBeVisible()
    await expect(page).toHaveURL(/section=mcp/)
    await capture(page, '01-empty')
    await settings.getByRole('button', { name: '添加服务器' }).first().click()
    await expect(settings.getByRole('heading', { name: 'GitHub', exact: true })).toBeVisible()
    await expect(settings.getByRole('article').locator('[data-mcp-icon]')).toHaveCount(0)
    await capture(page, '02-catalog')
    await settings.getByRole('button', { name: '任务', exact: true }).click()
    await expect(settings.getByRole('heading', { name: 'Linear', exact: true })).toBeVisible()
    await expect(settings.getByRole('heading', { name: 'GitHub', exact: true })).toHaveCount(0)
    await settings.getByRole('searchbox', { name: '搜索' }).fill('没有匹配')
    await expect(settings.getByText('没有匹配的 MCP 服务。')).toBeVisible()
    await settings.getByRole('searchbox', { name: '搜索' }).clear()
    const preview = settings.getByRole('button', { name: '预览 Linear' })
    await preview.click()
    const linear = page.getByRole('dialog', { name: '确认添加 Linear' })
    await expect(linear.getByRole('textbox', { name: /服务器 URL/ })).toHaveValue(
      'https://mcp.linear.app/mcp'
    )
    await expect(linear.getByRole('link', { name: '查看 Linear 官方配置文档' })).toHaveAttribute(
      'href',
      'https://linear.app/docs/mcp'
    )
    await capture(page, '03-catalog-preview')
    await page.keyboard.press('Escape')
    await expect(preview).toBeFocused()

    await settings.getByRole('button', { name: '粘贴配置' }).click()
    const paste = settings.getByRole('textbox', { name: /粘贴现有配置/ })
    const config = JSON.stringify(
      {
        mcpServers: {
          失效配置: { args: [] },
          稍后添加: { url: 'https://example.test/mcp' },
          测试文档: { url: fixture.url, headers: { Authorization: token } }
        }
      },
      null,
      2
    )
    await paste.fill(config)
    await settings.getByRole('button', { name: '解析配置' }).click()
    await expect(settings.getByText('校验失败', { exact: true })).toBeVisible()
    expect(fixture.messages).toEqual([])
    await settings.getByRole('checkbox', { name: '选择 稍后添加' }).uncheck()
    await capture(page, '04-import')
    await settings.getByRole('button', { name: '预览 1 项' }).click()
    const confirm = page.getByRole('dialog', { name: '确认添加 1 个服务器' })
    await expect(confirm).toBeVisible()
    await confirm.getByRole('button', { name: '仅保存' }).click()
    await expect(settings.getByText('已添加 1 个服务器')).toBeVisible()
    const toggle = settings.getByRole('switch', { name: '启用 测试文档' })
    await expect(toggle).not.toBeChecked()
    await toggle.click()
    await expect(toggle).toBeChecked()
    await expect(
      settings.getByRole('row', { name: /测试文档/ }).locator('[data-mcp-icon]')
    ).toHaveCount(0)
    await capture(page, '05-server-list')
    await settings.getByRole('button', { name: '管理 测试文档' }).click()
    await settings.getByRole('button', { name: '检查连接', exact: true }).click()
    await expect(settings.getByText('inspect_document', { exact: true })).toBeVisible()
    expect(fixture.messages).toEqual([
      'server/discover',
      'initialize',
      'notifications/initialized',
      'tools/list'
    ])
    await capture(page, '06-detail')
    const [saved] = await workbench.get(api)
    expect(saved.secretNames).toEqual(['Authorization'])
    expect(JSON.stringify(saved)).not.toContain(token)
    await settings.getByRole('checkbox', { name: '以后新增的工作空间' }).uncheck()
    await settings.getByRole('button', { name: '保存使用范围' }).click()
    await expect(settings.getByText('MCP 设置已保存')).toBeVisible()
    const stale = await page.request.delete(workbench.url + api + '/' + saved.id, {
      data: { revision: saved.revision }
    })
    expect(stale.status()).toBe(409)

    await workbench.restart()
    await page.goto(workbench.url + '/?workspace=settings&section=mcp')
    const restored = await workbench.get(api)
    expect(restored).toHaveLength(1)
    expect(restored[0].scope.futureWorkspaces).toBe(false)
    expect(restored[0].check.tools).toEqual(['inspect_document'])
    expect(restored[0].enabled).toBe(true)
    // 同一份配置重新解析时只能打开已有项目。
    const parsed = await page.request.post(workbench.url + api + '/parse', {
      data: { text: config }
    })
    expect((await parsed.json()).find(({ draft }) => draft.name === '测试文档').existingId).toBe(
      saved.id
    )

    const nav = settings.getByRole('navigation')
    await nav.getByRole('button', { name: '外观', exact: true }).click()
    await settings.getByRole('button', { name: /雾霭蓝/ }).click()
    await settings.getByRole('button', { name: /^浅色/ }).click()
    await nav.getByRole('button', { name: 'MCP 服务器', exact: true }).click()
    await page.reload()
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
    await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
    await settings.getByRole('button', { name: '管理 测试文档' }).click()
    await expect(settings.getByText('inspect_document', { exact: true })).toBeVisible()
    await capture(page, '07-detail-light-blue')
    await page.setViewportSize({ width: 390, height: 844 })
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
    await settings.getByRole('button', { name: '删除服务器', exact: true }).click()
    const remove = page.getByRole('dialog', { name: '删除 测试文档？' })
    await expect(remove).toBeVisible()
    await capture(page, '08-delete-narrow')
    await remove.getByRole('button', { name: '删除服务器' }).click()
    await expect(settings.getByText('还没有 MCP 服务器')).toBeVisible()
    expect(await workbench.get(api)).toEqual([])
  } finally {
    fixture.close()
  }
})

test('列表批量检查已保存的 MCP，启动时只自动检查已启用的 HTTP', async ({ page, workbench }) => {
  const { promise: gate, resolve: release } = Promise.withResolvers()
  const fixture = await startMcpFixture(gate)
  try {
    const stdio = fileURLToPath(new URL('./fixtures/mcp-stdio.cjs', import.meta.url))
    const scope = { disabledConnections: [], workspaceIds: [], futureWorkspaces: true }
    const enabled = await page.request.post(workbench.url + api, {
      data: {
        enabled: true,
        drafts: [
          {
            name: '启动 HTTP',
            transport: 'streamable-http',
            url: fixture.url,
            scope,
            secrets: { Authorization: token }
          },
          {
            name: '本地 stdio',
            transport: 'stdio',
            command: process.execPath,
            args: [stdio],
            scope
          }
        ]
      }
    })
    expect(enabled.status()).toBe(201)
    const disabled = await page.request.post(workbench.url + api, {
      data: {
        enabled: false,
        drafts: [{ name: '停用 HTTP', transport: 'streamable-http', url: fixture.url, scope }]
      }
    })
    expect(disabled.status()).toBe(201)
    expect(fixture.messages).toEqual([])

    await workbench.restart()
    await page.goto(workbench.url + '/?workspace=settings&section=mcp')
    const settings = page.getByRole('main', { name: '设置', exact: true })
    const startup = settings.getByText('本机服务正在检查已启用的 HTTP MCP 服务器…')
    await expect(startup).toBeVisible()
    await expect(settings.getByRole('row', { name: /本地 stdio/ })).toContainText('未检查')
    await expect(settings.getByRole('row', { name: /停用 HTTP/ })).toContainText('未检查')
    await capture(page, '12-mcp-startup-check')
    const check = settings.getByRole('button', { name: '检查连接', exact: true })
    await check.click()
    const confirm = page.getByRole('dialog', { name: '批量检查 MCP 连接' })
    await expect(confirm).toContainText('将检查 3 个服务器')
    await expect(confirm).toContainText(stdio)
    await confirm.getByRole('button', { name: '取消' }).click()
    expect((await workbench.get(api)).every(({ check }) => !check)).toBe(true)

    release()
    await expect(startup).toBeHidden()
    await expect(settings.getByRole('row', { name: /启动 HTTP/ })).toContainText('可用')
    await expect(settings.getByRole('row', { name: /本地 stdio/ })).toContainText('未检查')
    await expect(settings.getByRole('row', { name: /停用 HTTP/ })).toContainText('未检查')
    await check.click()
    await confirm.getByRole('button', { name: '开始检查' }).click()
    await expect(settings.getByText('检查完成 · 可用 2 · 需认证 1 · 不可用 0')).toBeVisible()
    await expect(settings.getByRole('row', { name: /本地 stdio/ })).toContainText('可用')
    await expect(settings.getByRole('row', { name: /停用 HTTP/ })).toContainText('需认证')
    await capture(page, '13-mcp-bulk-check')
  } finally {
    release()
    fixture.close()
  }
})

test('设计目录显示 Figma 云服务和已保存的桌面端条目', async ({ page, workbench }) => {
  await page.goto(workbench.url + '/?workspace=settings&section=mcp')
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '添加服务器' }).first().click()
  await settings
    .getByRole('group', { name: '服务分类' })
    .getByRole('button', { name: '设计', exact: true })
    .click()
  const catalog = settings.getByRole('region', { name: '精选目录' })
  await expect(catalog.getByRole('heading', { name: 'Figma', exact: true })).toBeVisible()
  await expect(catalog.getByRole('heading', { name: 'GitHub', exact: true })).toHaveCount(0)
  await catalog.getByRole('button', { name: '预览 Figma 云服务', exact: true }).click()
  const cloud = page.getByRole('dialog', { name: '预览 Figma 云服务' })
  await expect(cloud.getByRole('textbox', { name: /服务器 URL/ })).toHaveValue(
    'https://mcp.figma.com/mcp'
  )
  await expect(cloud.getByText(/当前工作台暂不可直接连接/)).toBeVisible()
  await expect(cloud.getByRole('link', { name: '查看 Figma 云服务 连接文档' })).toHaveAttribute(
    'href',
    'https://developers.figma.com/docs/figma-mcp-server/remote-server-installation/'
  )
  await expect(cloud.getByRole('button', { name: /保存/ })).toHaveCount(0)
  await capture(page, '10-figma-cloud-preview')
  await page.keyboard.press('Escape')
  await expect(cloud).toBeHidden()
  expect(await workbench.get(api)).toEqual([])
  await catalog.getByRole('button', { name: '预览 Figma', exact: true }).click()
  const preview = page.getByRole('dialog', { name: '确认添加 Figma' })
  const address = 'http://127.0.0.1:3845/mcp'
  await expect(preview.getByRole('textbox', { name: /服务器 URL/ })).toHaveValue(address)
  const setup = preview.getByRole('region', { name: '启用 Figma 桌面端 MCP' })
  await expect(setup.getByText(/macOS 按 ⌘K，Windows 按 Ctrl\+K/)).toBeVisible()
  await expect(setup.getByText(/Enable desktop MCP server/)).toBeVisible()
  await expect(setup.getByRole('link', { name: '查看 Figma 桌面端配置文档' })).toHaveAttribute(
    'href',
    'https://developers.figma.com/docs/figma-mcp-server/local-server-installation/'
  )
  await expect(preview.getByRole('button', { name: '添加认证头' })).toHaveCount(0)
  await capture(page, '09-figma-preview')
  await preview.getByRole('button', { name: '仅保存' }).click()
  await settings.getByRole('button', { name: '管理 Figma' }).click()
  const savedSetup = settings.getByRole('region', { name: '启用 Figma 桌面端 MCP' })
  await expect(savedSetup.getByRole('listitem')).toHaveCount(3)
  await expect(savedSetup.getByText(/Enable desktop MCP server/)).toBeVisible()
  await capture(page, '11-figma-setup-detail')
  expect(await workbench.get(api)).toMatchObject([
    {
      name: 'Figma',
      catalogId: 'figma',
      url: address,
      transport: 'streamable-http',
      enabled: false,
      secretNames: []
    }
  ])
  await settings.getByRole('button', { name: '返回 MCP 服务器' }).click()
  await expect(settings.getByRole('button', { name: '管理 Figma', exact: true })).toBeVisible()
  await settings.getByRole('button', { name: '添加服务器', exact: true }).click()
  await settings
    .getByRole('group', { name: '服务分类' })
    .getByRole('button', { name: '设计', exact: true })
    .click()
  await catalog.getByRole('searchbox', { name: '搜索' }).fill('Figma')
  await expect(catalog.getByRole('heading', { name: 'Figma', exact: true })).toBeVisible()
  await expect(catalog.getByRole('heading', { name: 'Figma 云服务', exact: true })).toBeVisible()
  await expect(catalog.getByText('已添加', { exact: true })).toBeVisible()
  await capture(page, '14-mcp-complete-catalog')
  await catalog.getByRole('button', { name: '详情 Figma', exact: true }).click()
  await expect(savedSetup).toBeVisible()
  expect((await workbench.get(api))[0].url).toBe(address)
})

test('stdio 保存和解析不会运行程序，确认后可读取工具清单', async ({ page, workbench }) => {
  const stdio = fileURLToPath(new URL('./fixtures/mcp-stdio.cjs', import.meta.url))
  const parsed = await page.request.post(workbench.url + api + '/parse', {
    data: { text: `codex mcp add local-test -- "${process.execPath}" "${stdio}"` }
  })
  expect(parsed.ok()).toBe(true)
  const [{ draft }] = await parsed.json()
  const response = await page.request.post(workbench.url + api, {
    data: { drafts: [draft], enabled: false }
  })
  expect(response.status()).toBe(201)
  const [saved] = await response.json()
  expect(saved.check).toBeUndefined()
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: 'MCP 服务器', exact: true }).click()
  await settings.getByRole('button', { name: '管理 local-test' }).click()
  await settings.getByRole('button', { name: '检查连接', exact: true }).click()
  const confirm = page.getByRole('dialog', { name: '检查本地 MCP 连接' })
  await expect(confirm).toContainText(stdio)
  await confirm.getByRole('button', { name: '开始检查' }).click()
  await expect(settings.getByText('fixture_lookup', { exact: true })).toBeVisible()
  expect((await workbench.get(api))[0].check.state).toBe('available')
})
