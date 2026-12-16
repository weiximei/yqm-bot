import { mkdir, realpath, symlink, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 准备含同名文件及长路径的独立目录，并登记到当前测试服务。
 * @param {import('@playwright/test').APIRequestContext} request 测试请求。
 * @param {object} workbench 本用例的隔离实例。
 * @returns {Promise<object>} 保存后的工作区。
 */
async function project(request, workbench) {
  const root = join(await realpath(workbench.directory), '登录工作区')
  for (const directory of ['docs/auth', 'archive', '.private'])
    await mkdir(join(root, directory), { recursive: true })
  await writeFile(join(root, 'docs/auth/登录需求.md'), '# 登录需求\n核对登录状态。')
  await writeFile(join(root, 'archive/登录需求.md'), '# 历史登录需求\n历史版本。')
  await writeFile(
    join(root, 'docs/auth/第三方登录改版及异常场景与生产环境多端兼容验收说明.md'),
    '# 长文件名'
  )
  await writeFile(join(root, '.private/登录索引.md'), '隐藏文件')
  if (process.platform !== 'win32')
    await symlink(join(root, 'archive/登录需求.md'), join(root, '登录链接.md'))
  const response = await request.put(workbench.url + '/api/v1/settings/workspaces', {
    data: { id: crypto.randomUUID(), version: 0, name: '登录工作区', root }
  })
  expect(response.status(), await response.text()).toBe(200)
  return response.json()
}

/** 创建配置了工作区的独立 Bot 或群组。
 * @param {import('@playwright/test').APIRequestContext} request 测试请求。
 * @param {object} workbench 本用例的隔离实例。
 * @param {string} name 可见名称。
 * @param {string} directory 默认目录，群聊为空。
 * @param {string[]} [members] 群成员 ID。
 * @returns {Promise<string>} 实际业务 ID。
 */
async function bot(request, workbench, name, directory, members) {
  const response = await request.post(workbench.url + '/api/v1/bots', {
    data: {
      kind: members ? 'group' : 'assistant',
      name,
      directory,
      members,
      provider: 'codex',
      avatar: 'general',
      instructions: members ? '' : '返回虚构的附件分析。'
    }
  })
  expect(response.status(), await response.text()).toBe(204)
  const view = await workbench.get('/api/v1/bots')
  return view.catalog.find((item) => item.name === name).id
}

test('工作区文件在 Bot 单聊中去重、检测源文件变化并保留草稿', async ({
  page,
  request,
  workbench
}, info) => {
  const workspace = await project(request, workbench)
  const id = await bot(request, workbench, '登录助手', workspace.root)
  const scope = { owner: 'bot', id }
  const endpoint = workbench.url + '/api/v1/chat/workspace-files'
  const searchResult = await request.post(endpoint + '/search', {
    data: { ...scope, query: 'DOCS/auth 登录' }
  })
  expect(searchResult.ok()).toBe(true)
  const { scope: token, files } = await searchResult.json()
  expect(files).toHaveLength(2)
  expect(files.every(({ path }) => path.startsWith('docs/auth/'))).toBe(true)
  for (const path of ['../outside.md', '.private/登录索引.md', '登录链接.md']) {
    const denied = await request.post(endpoint + '/read', {
      data: { ...scope, scope: token, path }
    })
    expect(denied.status()).toBe(404)
  }
  const foreign = await request.post(endpoint + '/search', {
    headers: { Origin: 'https://example.invalid' },
    data: { ...scope, query: '登录' }
  })
  expect(foreign.status()).toBe(403)
  await page.route('**/api/v1/settings/ai/commands?provider=codex', (route) =>
    route.fulfill({
      json: [{ name: 'help' }, { name: 'attach', hint: '参数', description: '原生附件指令' }]
    })
  )
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '登录助手', exact: true }).click()
  const region = page.getByRole('region', { name: '历史对话' })
  const draft = region.getByRole('textbox', { name: '消息内容' })
  const send = region.getByRole('button', { name: '发送消息' })
  const list = page.getByRole('listbox', { name: '项目文件' })
  const actions = region.getByRole('button', { name: '输入功能', exact: true })
  const commands = region.getByRole('listbox', { name: 'CLI 命令' })
  const search = page.getByRole('textbox', { name: '搜索当前项目文件' })
  await draft.fill('/')
  await expect(commands.getByRole('group').first()).toHaveAttribute('aria-label', '工作台命令')
  const native = commands.getByRole('group', { name: 'CLI 原生命令 · 当前连接' })
  await expect(native.getByRole('option', { name: '/help' })).toBeVisible()
  await page.screenshot({ path: info.outputPath('slash-command.png'), animations: 'disabled' })
  await draft.fill('/attach')
  await expect(commands.getByRole('option', { name: '附件', exact: true })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  await native.getByRole('option', { name: '/attach 参数 原生附件指令' }).click()
  await expect(draft).toHaveValue('/attach ')
  await expect(search).toBeHidden()
  await draft.fill('/attach')
  await draft.press('Enter')
  await expect(search).toBeFocused()
  await search.press('Escape')
  await expect(draft).toHaveValue('/attach')
  await expect(draft).toBeFocused()
  // 菜单打开会给对话区域设置 aria-hidden，按可见性排除保留挂载的主 Bot 输入框。
  const surface = page.locator('.bot-composer-surface:visible')
  await actions.click()
  const menu = page.getByRole('menu', { name: '输入功能' })
  await expect(menu.getByRole('menuitem').first()).toHaveAccessibleName('附件')
  await expect
    .poll(async () => {
      const panel = await menu.boundingBox()
      const composer = await surface.boundingBox()
      return !!panel && !!composer && panel.y + panel.height <= composer.y
    })
    .toBe(true)
  await page.screenshot({
    path: info.outputPath('conversation-extensions.png'),
    animations: 'disabled'
  })
  await menu.getByRole('menuitem', { name: '附件', exact: true }).click()
  await expect(search).toBeFocused()
  await search.fill('登录')
  await expect(list.getByRole('option')).toHaveCount(3)
  const chooser = page.waitForEvent('filechooser')
  await region.getByRole('button', { name: '浏览本机…' }).click()
  await chooser
  await region.locator('input[type=file]').dispatchEvent('cancel')
  await expect(search).toHaveValue('登录')
  await expect(search).toBeFocused()
  await search.press('Escape')
  await expect(actions).toBeFocused()
  await expect(draft).toHaveValue('/attach')
  await draft.fill('联系 qa@example.com')
  await expect(list).toBeHidden()
  await draft.fill('请核对 ＠file 登录')
  await expect(list.getByRole('option')).toHaveCount(3)
  const opts = list.getByRole('option')
  await expect(opts.filter({ hasText: 'docs/auth/登录需求.md' })).toBeVisible()
  await expect(opts.filter({ hasText: 'archive/登录需求.md' })).toBeVisible()
  await expect(opts.filter({ hasText: '登录链接.md' })).toHaveCount(0)
  await expect(opts.filter({ hasText: '登录索引.md' })).toHaveCount(0)
  const popup = list.locator('..')
  expect((await surface.boundingBox()).width).toBe((await popup.boundingBox()).width)
  await page.screenshot({ path: info.outputPath('violet-dark-search.png'), animations: 'disabled' })
  await draft.press('ArrowDown')
  await expect(opts.nth(1)).toHaveAttribute('aria-selected', 'true')
  await draft.press('Escape')
  await expect(draft).toHaveValue('请核对 ＠file 登录')
  await expect(list).toBeHidden()
  await draft.fill('请核对 @file docs/auth/登录需求.md')
  await expect(opts).toHaveCount(1)
  await draft.press('Enter')
  await expect(draft).toHaveValue('请核对 登录需求.md')
  const card = region.getByText('docs/auth/登录需求.md', { exact: true })
  await expect(card).toBeVisible()
  expect(await workbench.get(`/api/v1/bots/${id}/conversations`)).toHaveLength(0)
  await actions.click()
  await page.getByRole('menuitem', { name: '附件', exact: true }).click()
  await search.fill('docs/auth/登录需求.md')
  await expect(opts).toHaveCount(1)
  await search.press('Enter')
  await expect(card).toHaveCount(1)
  await expect(page.locator('[id^=workspace-attachment-]')).toBeFocused()
  await expect(region.getByText('已添加', { exact: true })).toBeVisible()

  await writeFile(join(workspace.root, 'docs/auth/登录需求.md'), '# 登录需求\n更新后的登录状态。')
  await send.click()
  await expect(region.getByText('文件或工作区已更新，请重新选择', { exact: true })).toBeVisible()
  await expect(draft).toHaveValue('请核对 登录需求.md')
  await region.getByRole('button', { name: '重新选择', exact: true }).click()
  await expect(opts).toHaveCount(1)
  await search.press('Enter')
  await expect(card).toBeVisible()
  await draft.clear()
  await send.click()
  await expect(region.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  const [thread] = await workbench.get(`/api/v1/bots/${id}/conversations`)
  const { messages } = await workbench.get(`/api/v1/bots/${id}/conversations/${thread.id}/messages`)
  expect(messages[0].body).toContain('更新后的登录状态。')

  for (const [theme, mode] of [
    ['violet', 'light'],
    ['blue', 'dark']
  ]) {
    await page.evaluate(
      ([theme, mode]) => {
        localStorage.setItem('yqm-bot.web.theme', theme)
        localStorage.setItem('yqm-bot.web.color-mode', mode)
      },
      [theme, mode]
    )
    await page.reload()
    await page.getByRole('button', { name: '登录助手', exact: true }).click()
    await draft.fill('@file 登录')
    await expect(opts).toHaveCount(3)
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
    await expect(page.locator('html')).toHaveAttribute('data-mode', mode)
    expect((await surface.boundingBox()).width).toBe((await popup.boundingBox()).width)
    await page.screenshot({
      path: info.outputPath(theme + '-' + mode + '-search.png'),
      animations: 'disabled'
    })
  }
})

test('群聊的文件入口保留受众，范围不同的群可退回系统选择器', async ({
  page,
  request,
  workbench
}, info) => {
  const workspace = await project(request, workbench)
  const member = await bot(request, workbench, 'file', workspace.root)
  const shared = await bot(request, workbench, '研究助手', workspace.root)
  const outside = await bot(request, workbench, '其他助手', '')
  await bot(request, workbench, '文件协作群', '', [member, shared])
  const mixed = await bot(request, workbench, '多目录协作群', '', [member, outside])
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '文件协作群', exact: true }).click()
  const draft = page.getByRole('textbox', { name: '消息内容' })
  const group = page.getByRole('listbox', { name: '选择 @ 成员' })
  await draft.fill('@研究')
  await group.getByRole('option', { name: '研究助手', exact: true }).click()
  await draft.fill('请看 @f')
  await expect(group.getByRole('option', { name: 'file', exact: true })).toBeVisible()
  await expect(group.getByRole('option', { name: '附件 @file' })).toBeVisible()
  await page.screenshot({ path: info.outputPath('group-mention.png'), animations: 'disabled' })
  await group.getByRole('option', { name: '附件 @file' }).click()
  const search = page.getByRole('textbox', { name: '搜索当前项目文件' })
  await search.fill('docs/auth/登录需求.md')
  await expect(page.getByRole('option', { name: /docs\/auth\/登录需求/ })).toBeVisible()
  await search.press('Enter')
  await expect(draft).toHaveValue('请看 登录需求.md')
  await expect(page.getByRole('button', { name: '移除 @研究助手' })).toBeVisible()
  await draft.fill('请看 @file 登录')
  await expect(page.getByRole('listbox', { name: '项目文件' }).getByRole('option')).toHaveCount(3)
  await expect(group).toBeHidden()
  await draft.press('Escape')
  await expect(draft).toHaveValue('请看 @file 登录')
  await page.getByRole('button', { name: '@ 选择成员', exact: true }).click()
  await expect(group.getByRole('option', { name: '全员', exact: true })).toBeVisible()
  await expect(group.getByRole('option', { name: '附件 @file' })).toHaveCount(0)
  await group.getByRole('option', { name: 'file', exact: true }).click()
  await expect(page.getByRole('button', { name: '移除 @file', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '移除 @研究助手' })).toBeVisible()
  await expect(draft).toHaveValue('请看 @file 登录')

  const answer = await request.post(workbench.url + '/api/v1/chat/workspace-files/search', {
    data: { owner: 'bot', id: mixed, query: '登录' }
  })
  expect(await answer.json()).toEqual({ workspace: '', scope: '', files: [] })
  await page.getByRole('button', { name: '多目录协作群', exact: true }).click()
  await page.getByRole('button', { name: '输入功能', exact: true }).click()
  await page.getByRole('menuitem', { name: '附件', exact: true }).click()
  await expect(page.getByText('当前对话未关联工作区')).toBeVisible()
  await search.press('Tab')
  const browse = page.getByRole('button', { name: '浏览本机…' })
  await expect(browse).toBeFocused()
  const chooser = page.waitForEvent('filechooser')
  await browse.press('Enter')
  await (
    await chooser
  ).setFiles({ name: '本机备注.md', mimeType: 'text/markdown', buffer: Buffer.from('# 备注') })
  await expect(page.getByText('本机备注.md')).toBeVisible()
})

test('Agent 与需求转测试按各自工作区检索，窄屏可见长文件与移除按钮', async ({
  page,
  request,
  workbench
}, info) => {
  const workspace = await project(request, workbench)
  const agent = await request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), workspaceId: workspace.id, provider: 'codex' }
  })
  expect(agent.status(), await agent.text()).toBe(200)
  const testing = await request.put(workbench.url + '/api/v1/testing/projects', {
    data: { id: '', revision: 0, name: '订单测试项目', workspaceId: workspace.id, environments: [] }
  })
  expect(testing.status(), await testing.text()).toBe(200)
  const testingProject = await testing.json()
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agentDraft = page.getByRole('textbox', { name: 'Agent 消息内容' })
  const files = page.getByRole('listbox', { name: '项目文件' })
  await agentDraft.fill('/attach')
  await agentDraft.press('Enter')
  const search = page.getByRole('textbox', { name: '搜索当前项目文件' })
  await search.fill('archive/登录需求.md')
  await expect(files.getByRole('option')).toHaveCount(1)
  await search.press('Enter')
  await expect(page.getByText('archive/登录需求.md', { exact: true })).toBeVisible()
  await expect(agentDraft).toHaveValue('登录需求.md')
  await page.getByRole('button', { name: '发送', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()

  await page.evaluate(() => {
    localStorage.setItem('yqm-bot.web.theme', 'blue')
    localStorage.setItem('yqm-bot.web.color-mode', 'light')
  })
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto(
    workbench.url + '/?workspace=testing&section=requirements&project=' + testingProject.id
  )
  const requirement = page.getByRole('textbox', { name: '需求对话输入' })
  const composer = page
    .getByRole('region', { name: '需求转测试', exact: true })
    .locator('[data-conversation-composer]')
  await requirement.fill('请参考项目附件')
  await page.getByRole('button', { name: '输入功能', exact: true }).click()
  await page.getByRole('menuitem', { name: '附件', exact: true }).click()
  await search.fill('登录')
  await expect(files.getByRole('option')).toHaveCount(3)
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  const bounds = await files.locator('..').boundingBox()
  const card = await composer.boundingBox()
  expect(bounds.width).toBe(card.width)
  expect(bounds.x + bounds.width).toBeLessThanOrEqual(390)
  await page.screenshot({
    path: info.outputPath('blue-light-narrow-search.png'),
    animations: 'disabled'
  })
  const title = '第三方登录改版及异常场景与生产环境多端兼容验收说明.md'
  await files.getByRole('option', { name: new RegExp(title) }).click()
  await expect(requirement).toHaveValue('请参考项目附件')
  const remove = page.getByRole('button', { name: '移除 ' + title })
  await expect(remove).toBeInViewport({ ratio: 1 })
  await expect(page.getByRole('button', { name: '发送', exact: true })).toBeInViewport({ ratio: 1 })
  expect(await composer.evaluate((element) => element.scrollWidth)).toBeLessThanOrEqual(
    Math.floor(card.width)
  )
  await page.screenshot({
    path: info.outputPath('blue-light-narrow-attachment.png'),
    animations: 'disabled'
  })
  await requirement.clear()
  const submitted = page.waitForResponse(
    (response) =>
      response.request().method() === 'POST' &&
      /\/requirement-chats\/[^/]+\/messages$/.test(response.url())
  )
  await requirement.press('Control+Enter')
  expect(await (await submitted).json()).toMatchObject({ sources: [{ name: title }] })
})
