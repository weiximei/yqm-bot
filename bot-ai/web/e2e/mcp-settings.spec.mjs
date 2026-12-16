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
    const disabled = await page.request.post(workbench.url + api, {
      data: {
        enabled: false,
        drafts: [
          {
            name: '停用的服务器',
            transport: 'streamable-http',
            url: fixture.url + '/disabled',
            scope: { disabledConnections: [], workspaceIds: [], futureWorkspaces: true }
          }
        ]
      }
    })
    expect(disabled.status(), await disabled.text()).toBe(201)
    const { mkdir, writeFile } = await import('node:fs/promises')
    const skill = join(workbench.directory, 'skill', 'platform-document')
    await mkdir(skill, { recursive: true })
    await writeFile(
      join(skill, 'SKILL.md'),
      '---\nname: platform-document\ndescription: 平台文档说明\n---\n平台 Skill 夹具内容'
    )
    const bot = await workbench.createBot('平台资源 Bot', 'codex')
    const [server] = await created.json()
    const probe = await page.request.post(workbench.url + api + '/' + server.id + '/check', {
      data: { revision: server.revision }
    })
    expect(probe.ok()).toBe(true)
    const checked = await probe.json()
    const saved = await page.request.put(
      workbench.url + '/api/v2/mcp/servers/' + server.id + '/policy',
      {
        data: {
          expectedRevision: checked.revision,
          rules: {
            inspect_document: {
              digest: checked.check.digests.inspect_document,
              bots: [bot],
              agent: true,
              readOnly: true
            }
          }
        }
      }
    )
    expect(saved.ok(), await saved.text()).toBe(true)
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
    const skillOption = chat.getByRole('option', { name: /platform-document.*来源平台/ })
    await expect(skillOption).toBeVisible()
    await expect(chat.getByRole('option', { name: /平台文档工具/ })).toHaveCount(0)
    await skillOption.click()
    await expect(botInput).toHaveValue('$platform:platform-document ')
    await botInput.press('End')
    await botInput.pressSequentially('检查文档')
    await botSend.click()
    await expect(chat.getByText('已读取平台 Skill。', { exact: true })).toBeVisible()
    await expect(botInput).toBeEditable()
    await expect(chat.getByRole('button', { name: /MCP ·/ })).toHaveCount(0)
    const picker = chat.getByRole('option', { name: 'MCP', exact: true })
    const available = chat.getByRole('option', { name: /平台文档工具.*MCP.*来源平台/ })
    const unavailable = chat.getByRole('option', { name: /停用的服务器.*服务已停用/ })
    await botInput.fill('/')
    await expect(picker).toBeVisible()
    await expect(available).toBeEnabled()
    await expect(unavailable).toBeDisabled()
    const connected = available.getByRole('img', { name: /最近连接检查通过/ })
    const offline = unavailable.getByRole('img', { name: /不可用/ })
    await expect(connected).toHaveCSS('background-color', 'rgb(66, 237, 131)')
    await expect(offline).toHaveCSS('background-color', 'rgb(119, 121, 131)')
    await capture(page, 'slash-servers')
    await botInput.fill('/停用')
    await botInput.press('Enter')
    await expect(botInput).toHaveValue('/停用')
    await botInput.fill('/mcp')
    await botInput.press('Enter')
    const panel = page.getByRole('dialog', { name: '本轮 MCP 工具' })
    await expect(panel.getByRole('img', { name: /最近连接检查通过/ })).toBeVisible()
    await expect(panel.getByRole('img', { name: /不可用/ })).toBeVisible()
    await capture(page, 'slash-tools')
    await panel.getByRole('checkbox', { name: 'inspect_document' }).uncheck()
    await page.keyboard.press('Escape')
    await expect(botInput).toBeFocused()
    await expect(botInput).toHaveValue('')
    await botInput.fill('/mcp')
    await expect(picker).toContainText('本轮关闭')
    await expect(available).toBeDisabled()
    await picker.click()
    await panel.getByRole('checkbox', { name: 'inspect_document' }).check()
    await page.keyboard.press('Escape')
    await botInput.fill('/平台')
    await expect(available).toBeEnabled()
    await botInput.press('Enter')
    const reference = await botInput.inputValue()
    expect(reference).toMatch(/^\$mcp:platform_[a-f0-9]{32} $/)
    await botInput.fill(reference + '调用平台工具夹具')
    await botSend.click()
    await expect(chat.getByText('平台 MCP 已被调用。', { exact: true })).toBeVisible()

    await page.evaluate(() => {
      localStorage.setItem('yqm-bot.web.theme', 'blue')
      localStorage.setItem('yqm-bot.web.color-mode', 'light')
    })
    await page.reload()
    await page
      .getByRole('navigation', { name: '全局悬浮导航' })
      .getByRole('button', { name: 'Agent 工作台', exact: true })
      .click()
    const agent = page.getByRole('main', { name: 'Agent 工作台' })
    const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
    await expect(input).toBeEditable()
    await page.setViewportSize({ width: 375, height: 812 })
    await input.fill('/mcp')
    const serverOption = agent.getByRole('option', { name: /平台文档工具.*MCP.*来源平台/ })
    await expect(serverOption.getByRole('img')).toHaveCSS('background-color', 'rgb(16, 200, 91)')
    await expect(agent.getByRole('img', { name: /不可用 · 服务已停用/ })).toHaveCSS(
      'background-color',
      'rgb(107, 114, 128)'
    )
    await capture(page, 'slash-narrow')
    await serverOption.click()
    await page.setViewportSize({ width: 1440, height: 960 })
    await expect(input).toHaveValue(reference)
    await input.fill(reference + '调用平台工具夹具')
    await agent.getByRole('button', { name: '发送', exact: true }).click()
    await expect(agent.getByText('平台 MCP 已被调用。', { exact: true })).toBeVisible()
    expect(fixture.messages.filter((method) => method === 'tools/call')).toHaveLength(2)
    await agent.getByText('MCP 使用记录', { exact: true }).last().click()
    await expect(agent.getByText(/调用成功/)).toBeVisible()
    const [version] = await workbench.get('/api/v2/skills')
    const release = await page.request.post(
      workbench.url + '/api/v2/skills/' + version.skillId + '/releases',
      {
        data: {
          action: 'publish',
          expected: version.versionId,
          digest: version.bundleDigest,
          requires: { mcp: server.id, tool: 'inspect_document' }
        }
      }
    )
    expect(release.ok(), await release.text()).toBeTruthy()
    const [published] = await workbench.get('/api/v2/skills')
    const dependency = await page.request.post(workbench.url + '/api/v2/mcp/resolve', {
      data: {
        target: { ownerId: bot },
        skillSelection: {
          mode: 'explicit',
          items: [
            { origin: 'platform', skillId: published.skillId, versionId: published.versionId }
          ]
        }
      }
    })
    expect((await dependency.json()).requirements).toEqual([
      { serverId: server.id, tool: 'inspect_document' }
    ])
    const conflict = await page.request.post(workbench.url + '/api/v2/bots/' + bot + '/chat', {
      data: {
        id: crypto.randomUUID(),
        text: '$platform:platform-document 查数',
        mcpSelection: { mode: 'none' }
      }
    })
    expect(conflict.ok()).toBeFalsy()
    const summary = await workbench.get('/api/v2/mcp/servers/' + server.id + '/impact')
    expect(summary.dependencies).toHaveLength(1)
    const target = { ownerId: bot }
    const preview = await page.request.post(workbench.url + '/api/v2/mcp/resolve', {
      data: { target }
    })
    const { previewId } = await preview.json()
    const requestId = crypto.randomUUID()
    const task = {
      requestId,
      target: { ...target, kind: 'bot' },
      text: '调用平台工具夹具 ' + reference.slice(5),
      mcpSelection: {
        mode: 'explicit',
        previewId,
        items: [
          {
            serverId: server.id,
            revision: (await saved.json()).revision,
            tools: ['inspect_document']
          }
        ]
      }
    }
    const path = workbench.url + '/api/v2/conversations/main-bot/messages'
    const accepted = await page.request.post(path, { data: task })
    expect(accepted.ok(), await accepted.text()).toBeTruthy()
    const share = page.getByRole('textbox', { name: '待分享正文' })
    await expect(share).toHaveValue('平台 MCP 已被调用。')
    await share.fill('主任务已批准汇总')
    await page.getByRole('button', { name: '确认分享' }).click()
    await expect
      .poll(async () =>
        JSON.stringify(await workbench.get('/api/v2/conversations/main-bot/snapshot'))
      )
      .toContain('主任务已批准汇总')
    expect(
      JSON.stringify(await workbench.get('/api/v2/conversations/main-bot/snapshot'))
    ).not.toContain('平台 MCP 已被调用。')
    await page.request.post(path, { data: task })
    expect(fixture.messages.filter((method) => method === 'tools/call')).toHaveLength(3)
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '设置', exact: true }).click()
    const settings = page.getByRole('main', { name: '设置', exact: true })
    await settings.getByRole('button', { name: 'MCP 服务器', exact: true }).click()
    const toggle = settings.getByRole('switch', { name: '启用 平台文档工具' })
    await toggle.click()
    const changing = page.getByRole('dialog', { name: '确认变更 平台文档工具' })
    await expect(changing.getByRole('listitem')).toHaveCount(1)
    await page.keyboard.press('Escape')
    await expect(toggle).toBeChecked()
    await toggle.click()
    await changing.getByRole('button', { name: '确认变更' }).click()
    await expect(toggle).not.toBeChecked()
    const revoked = await workbench.get('/api/v2/mcp/calls?server=' + server.id)
    expect(revoked.filter((row) => row.phase === 'succeeded')).toHaveLength(3)
    expect(revoked.every((row) => row.revoked)).toBeTruthy()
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
    await expect(settings.getByRole('button', { name: '管理 AI 自动化测试' })).toBeVisible()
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
    await expect(settings.getByRole('button', { name: '管理 AI 自动化测试' })).toBeVisible()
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
  const [checked] = await workbench.get(api)
  expect(checked.check.state).toBe('available')
  const { writeFile } = await import('node:fs/promises')
  await writeFile(workbench.eventsPath + '.stdio-only', '1')
  const bot = await workbench.createBot('本机工具 Bot', 'codex')
  const result = await page.request.put(workbench.url + api + '/' + saved.id, {
    data: { draft, enabled: true, revision: checked.revision }
  })
  expect(result.ok(), await result.text()).toBeTruthy()
  const enabled = await result.json()
  const grant = await page.request.put(
    workbench.url + '/api/v2/mcp/servers/' + saved.id + '/policy',
    {
      data: {
        expectedRevision: enabled.revision,
        rules: {
          fixture_lookup: {
            digest: checked.check.digests.fixture_lookup,
            bots: [bot],
            readOnly: true
          }
        }
      }
    }
  )
  expect(grant.ok(), await grant.text()).toBeTruthy()
  const sending = await page.request.post(workbench.url + '/api/v2/bots/' + bot + '/chat', {
    data: {
      id: crypto.randomUUID(),
      text: '$mcp:platform_' + saved.id.replaceAll('-', '') + ' 调用本机工具夹具'
    }
  })
  expect(await sending.text()).toContain('本机工具已调用。')
})

test('MCP 按成员分配、一次审批与汇总确认，不传递未确认的工具正文', async ({ page, workbench }) => {
  const fixture = await startMcpFixture()
  try {
    const dataBot = await workbench.createBot('数据助手', 'codex')
    const writer = await workbench.createBot('撰稿助手', 'claude')
    const group = await page.request.post(workbench.url + '/api/v1/bots', {
      data: {
        kind: 'group',
        name: '销售周报组',
        provider: 'codex',
        avatar: 'research',
        members: [dataBot, writer],
        instructions: '',
        directory: ''
      }
    })
    expect(group.status()).toBe(204)
    const ownerId = (await workbench.get('/api/v1/bots')).catalog.find(
      (x) => x.name === '销售周报组'
    ).id
    const created = await page.request.post(workbench.url + api, {
      data: {
        enabled: true,
        drafts: [
          {
            name: '销售数据',
            url: fixture.url,
            transport: 'streamable-http',
            scope: { futureWorkspaces: true, disabledConnections: [], workspaceIds: [] },
            secrets: { Authorization: token }
          }
        ]
      }
    })
    const [server] = await created.json()
    await page.goto(workbench.url + '/?workspace=settings&section=mcp')
    await page.getByRole('button', { name: '管理 销售数据' }).click()
    await page.getByRole('button', { name: '检查连接', exact: true }).click()
    await page.getByRole('checkbox', { name: '数据助手', exact: true }).check()
    await page.getByRole('button', { name: '保存工具授权' }).click()
    await expect(page.getByText('工具授权已保存')).toBeVisible()
    const resolved = await page.request.post(workbench.url + '/api/v2/mcp/resolve', {
      data: { target: { ownerId }, members: [dataBot, writer] }
    })
    expect(resolved.ok(), await resolved.text()).toBeTruthy()
    const { entries: allEntries, previewId } = await resolved.json()
    const entries = allEntries.filter((entry) => entry.serverId === server.id)
    expect(entries[1].reason).toBe('out_of_scope')
    const selection = {
      mode: 'explicit',
      previewId,
      items: [
        {
          serverId: server.id,
          revision: entries[0].revision,
          tools: ['inspect_document'],
          memberId: dataBot
        }
      ]
    }
    const data = {
      id: crypto.randomUUID(),
      memberIds: [dataBot, writer],
      text: '调用平台工具夹具 platform_' + server.id.replaceAll('-', ''),
      mcpSelection: selection
    }
    const url = workbench.url + '/api/v2/bots/' + ownerId + '/chat'
    const sending = page.request.post(url, { data })
    await page.getByRole('button', { name: '仅允许此次' }).click()
    const share = page.getByRole('textbox', { name: '待分享正文' })
    await expect(share).toHaveValue('平台 MCP 已被调用。')
    await expect(page.getByRole('dialog')).toContainText('撰稿助手')
    await share.fill('已核准的周汇总')
    await page.getByRole('button', { name: '确认分享' }).click()
    const response = await sending
    const raw = await response.text()
    expect(response.ok(), raw).toBeTruthy()
    expect(raw).toContain('已核准的周汇总')
    expect(raw).not.toContain('平台 MCP 已被调用。')
    expect(raw).toContain('仅收到用户核准的汇总，没有收到平台 MCP。')
    expect(raw).not.toContain('发现未确认的原文。')
    expect(fixture.messages.filter((m) => m === 'tools/call')).toHaveLength(1)
    const records = await workbench.get('/api/v2/mcp/calls?turn=' + data.id)
    expect(records.map((x) => x.phase)).toEqual(['succeeded', 'offered', 'selected'])
    expect(JSON.stringify(records)).not.toContain(token)
    expect(records.every((x) => x.memberId === dataBot)).toBeTruthy()
    await page.request.post(url, { data })
    expect(fixture.messages.filter((m) => m === 'tools/call')).toHaveLength(1)
    const again = page.request.post(url, { data: { ...data, id: crypto.randomUUID() } })
    await page.getByRole('button', { name: '仅允许此次' }).click()
    await expect(share).toHaveValue('平台 MCP 已被调用。')
    await page.getByRole('button', { name: '取消分享' }).click()
    const withheld = await (await again).text()
    expect(withheld).not.toContain('平台 MCP 已被调用。')
    expect(withheld).not.toContain('发现未确认的原文。')
    expect(fixture.messages.filter((m) => m === 'tools/call')).toHaveLength(2)
  } finally {
    fixture.close()
  }
})

test('主任务输入 MCP 快捷词时先指定接收者，保留原文且不自动派发', async ({ page, workbench }) => {
  await workbench.createBot('接收助手', 'codex')
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  const text = '$mcp:platform_' + crypto.randomUUID().replaceAll('-', '') + ' 查周汇总'
  await input.fill(text)
  await input.press('Enter')
  await expect(main.getByRole('alert').filter({ hasText: '请在新任务中使用 @' })).toBeVisible()
  await expect(input).toHaveValue(text)
  await main.getByRole('button', { name: '@ 选择对话' }).click()
  await main.getByRole('option', { name: /接收助手/ }).click()
  await expect(input).toHaveValue(text)
  await expect(main.getByRole('button', { name: '取消提及' })).toContainText('接收助手')
  await input.fill('/mcp')
  await input.press('Enter')
  const empty = page.getByText('请先在设置中添加 MCP 服务器。')
  await expect(empty).toBeVisible()
  const refresh = page.getByRole('button', { name: '重新检查范围' })
  await page.route('**/api/v2/mcp/resolve', (route) => route.fulfill({ status: 503 }), { times: 1 })
  await refresh.click()
  await expect(page.getByText(/暂时无法读取 MCP/)).toBeVisible()
  await refresh.click()
  await expect(empty).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(input).toBeFocused()
})
