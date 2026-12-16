import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 在隔离的个人库中模拟原有目录，记录相同身份跨入口使用。
 * @param {object} workbench 当前隔离服务。
 * @returns {Promise<object>} 首次发现的平台身份。
 */
async function seed(workbench) {
  const dir = join(workbench.directory, 'skill', 'weekly')
  await mkdir(dir, { recursive: true })
  await writeFile(join(dir, 'SKILL.md'), '# 周报写作\n\n仅限选定接收者的说明V22')
  return (await workbench.get('/api/v2/skills'))[0]
}
/** 解析执行端真正收到的验收输入。
 * @param {object} workbench 当前隔离服务。
 * @returns {Promise<object[]>} ACP 夹具输入。
 */
async function prompts(workbench) {
  return (await readFile(workbench.eventsPath + '.v22', 'utf8')).trim().split('\n').map(JSON.parse)
}
test('主对话指定接收者锁定平台版本，历史只记录引用，重启后保留反馈', async ({
  page,
  workbench
}) => {
  const owner = await workbench.createBot('周报接收者', 'codex')
  const skill = await seed(workbench)
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await expect(main.getByRole('button', { name: '指定技能接收者' })).toHaveCount(0)
  await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('@周报接收者')
  await main.getByRole('option', { name: /周报接收者/ }).click()
  await main.getByLabel('本轮平台技能').selectOption(skill.skillId)
  await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('v22验收任务')
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  await expect
    .poll(async () => (await workbench.get('/api/v2/skills/invocations'))[0]?.phase)
    .toBe('delivered')
  const calls = await prompts(workbench)
  expect(calls).toHaveLength(1)
  expect(calls[0].prompt).toContain('【主 Bot 派发】')
  expect(calls[0].prompt.match(/仅限选定接收者的说明V22/g)).toHaveLength(1)
  expect(
    JSON.stringify(await workbench.get('/api/v2/conversations/main-bot/snapshot'))
  ).not.toContain('仅限选定接收者的说明V22')
  const [u] = await workbench.get('/api/v2/skills/invocations')
  expect(u.target.ownerId).toBe(owner)
  expect(u.reference.versionId).toBe(skill.versionId)
  await page.goto(workbench.url + '/?workspace=settings&section=skills')
  await page.getByRole('button', { name: '查看 周报写作' }).click()
  await page.getByText(/使用与反馈 · 最近 1 次/).click()
  await page.getByRole('button', { name: '采纳', exact: true }).click()
  await expect
    .poll(async () => (await workbench.get('/api/v2/skills/invocations'))[0]?.feedback)
    .toBe('adopted')
  await page.close()
  await workbench.restart()
  await workbench.restart()
  expect((await workbench.get('/api/v2/skills'))[0]).toMatchObject({
    skillId: skill.skillId,
    versionId: skill.versionId
  })
  expect(await workbench.get('/api/v2/skills/invocations')).toMatchObject([{ feedback: 'adopted' }])
  const historyPage = await page.context().newPage()
  await historyPage.goto(workbench.url + '/?workspace=settings&section=skills')
  await historyPage.getByRole('button', { name: '查看 周报写作' }).click()
  await historyPage.getByRole('button', { name: '删除', exact: true }).click()
  await historyPage.getByRole('dialog').getByRole('button', { name: '删除 Skill' }).click()
  await expect(historyPage.getByText('已删除 周报写作')).toBeVisible()
  const replacement = await seed(workbench)
  expect(replacement.skillId).not.toBe(skill.skillId)
  await historyPage.getByRole('button', { name: '待确认与调用记录' }).click()
  const history = historyPage.getByRole('region', { name: '平台技能记录' })
  await expect(history).toContainText('原技能不在当前库')
  await expect(history).toContainText(skill.versionId.slice(0, 8))
  await expect(history).toContainText('已采纳')
  await historyPage.close()
})
test('群内多位回复者只向明确选定的成员交付，重放不会重复交付', async ({ page, workbench }) => {
  const a = await workbench.createBot('接收甲', 'codex')
  const b = await workbench.createBot('接收乙', 'claude')
  const group = await page.request.post(workbench.url + '/api/v1/bots', {
    data: {
      kind: 'group',
      name: '验收群',
      provider: 'codex',
      avatar: 'research',
      members: [a, b],
      instructions: '',
      directory: ''
    }
  })
  expect(group.status()).toBe(204)
  const owner = (await workbench.get('/api/v1/bots')).catalog.find((x) => x.name === '验收群').id
  const { skillId, versionId } = await seed(workbench)
  const data = {
    id: crypto.randomUUID(),
    text: 'v22验收任务',
    memberIds: [a, b],
    skillSelection: {
      mode: 'explicit',
      items: [{ origin: 'platform', memberId: a, skillId, versionId }]
    }
  }
  const url = workbench.url + '/api/v2/bots/' + owner + '/chat'
  const first = await page.request.post(url, { data })
  expect(first.ok(), await first.text()).toBeTruthy()
  const calls = await prompts(workbench)
  expect(calls).toHaveLength(2)
  expect(calls.find((c) => c.provider === 'codex').prompt).toContain('仅限选定接收者的说明V22')
  expect(calls.find((c) => c.provider === 'claude').prompt).not.toContain('仅限选定接收者的说明V22')
  await page.request.post(url, { data })
  expect(await prompts(workbench)).toHaveLength(2)
  const memberPreviews = {}
  for (const memberId of [a, b]) {
    const preview = await page.request.post(workbench.url + '/api/v2/skills/catalog', {
      data: { ownerId: owner, memberId }
    })
    expect(preview.ok()).toBeTruthy()
    memberPreviews[memberId] = (await preview.json()).previewId
  }
  const multi = {
    ...data,
    id: crypto.randomUUID(),
    skillSelection: {
      mode: 'explicit',
      memberPreviews,
      items: [a, b].map((memberId) => ({ origin: 'platform', memberId, skillId, versionId }))
    }
  }
  const second = await page.request.post(url, { data: multi })
  expect(second.ok(), await second.text()).toBeTruthy()
  expect(
    (await prompts(workbench)).slice(2).map((c) => c.prompt.includes('仅限选定接收者的说明V22'))
  ).toEqual([true, true])
  const block = await page.request.put(workbench.url + '/api/v2/skills/bindings', {
    data: {
      target: { ownerId: owner, memberId: b },
      policy: {
        scope: 'group:' + owner + ':' + b,
        revision: '',
        rules: [{ skillId, mode: 'deny' }]
      }
    }
  })
  expect(block.status()).toBe(204)
  const stale = await page.request.post(url, { data: { ...multi, id: crypto.randomUUID() } })
  expect(stale.ok()).toBeFalsy()
  expect(await prompts(workbench)).toHaveLength(4)
})
test('用户默认绑定可清空，Agent 使用独立选择，普通文本与技能身份分离', async ({
  page,
  workbench
}) => {
  const skill = await seed(workbench)
  const id = crypto.randomUUID()
  expect(
    (
      await page.request.post(workbench.url + '/api/v1/agent/sessions', {
        data: { id, provider: 'claude', workspaceId: '' }
      })
    ).ok()
  ).toBeTruthy()
  await page.goto(workbench.url + '/?workspace=settings&section=skills')
  await page.getByRole('button', { name: '查看 周报写作' }).click()
  await page.getByText('范围与默认绑定').click()
  await page.getByLabel('绑定策略').selectOption('default')
  await page.getByRole('button', { name: '保存绑定' }).click()
  await expect(page.getByText('已保存', { exact: true })).toBeVisible()
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const picker = agent.getByLabel('本轮平台技能')
  await expect(picker).toHaveValue(skill.skillId)
  await picker.selectOption('')
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('v22验收任务一')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByText('验收任务完成', { exact: true })).toBeVisible()
  await expect(picker).toHaveValue(skill.skillId)
  await picker.selectOption(skill.skillId)
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('v22验收任务二')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect
    .poll(async () => (await workbench.get('/api/v2/skills/invocations'))[0]?.phase)
    .toBe('delivered')
  const calls = await prompts(workbench)
  expect(calls[0].prompt).not.toContain('仅限选定接收者的说明V22')
  expect(calls[1].prompt).toContain('仅限选定接收者的说明V22')
})

test('详情核验工作副本，发布和回滚保留文件，停用后旧快捷词无法调用', async ({
  page,
  workbench
}) => {
  const owner = await workbench.createBot('版本验收', 'codex')
  const first = await seed(workbench)
  const template = join(workbench.directory, 'skill', 'weekly', '模板.md')
  await writeFile(template, '模板新增内容')
  await page.goto(workbench.url + '/?workspace=settings&section=skills')
  await page.getByRole('button', { name: '查看 周报写作' }).click()
  const center = page.getByRole('region', { name: '技能中心' })
  await expect(center.getByText('新增 模板.md')).toBeVisible()
  await center.getByRole('button', { name: '确认发布' }).click()
  await expect(center.getByText(/版本与必需依赖 · 2 版/)).toBeVisible()
  await center.getByText(/版本与必需依赖 · 2 版/).click()
  await center.getByRole('button', { name: '回滚到所选版本' }).click()
  await expect(center.getByText(/版本与必需依赖 · 3 版/)).toBeVisible()
  const [rolled] = await workbench.get('/api/v2/skills')
  expect(rolled.bundleDigest).toBe(first.bundleDigest)
  expect(rolled.versionId).not.toBe(first.versionId)
  expect(await readFile(template, 'utf8')).toBe('模板新增内容')
  await expect(center.getByText(/回滚后保留了工作副本/)).toBeVisible()
  await center.getByRole('button', { name: '确认发布' }).click()
  await expect(center.getByText(/版本与必需依赖 · 4 版/)).toBeVisible()
  const [restored] = await workbench.get('/api/v2/skills')
  expect(restored.bundleDigest).toBe(rolled.retained.bundleDigest)
  expect(restored.retained).toBeUndefined()
  await center.getByRole('button', { name: '停用技能' }).click()
  await expect(center.getByRole('button', { name: '启用技能' })).toBeVisible()
  const denied = await page.request.post(workbench.url + '/api/v2/bots/' + owner + '/chat', {
    data: { id: crypto.randomUUID(), text: '$platform:weekly v22验收任务' }
  })
  expect(denied.ok()).toBeFalsy()
  expect(await workbench.get('/api/v2/skills/invocations')).toEqual([])
})
test('主对话跨主题与窄屏保留选定的技能和正文', async ({ page, workbench }) => {
  const skill = await seed(workbench)
  await workbench.createBot('主题验证', 'codex')
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await expect(main.getByRole('button', { name: '指定技能接收者' })).toHaveCount(0)
  await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('@主题验证')
  await main.getByRole('option', { name: /主题验证/ }).click()
  const picker = main.getByLabel('本轮平台技能')
  await picker.selectOption(skill.skillId)
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  await input.fill('保留技能选择')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'violet')
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await page.setViewportSize({ width: 390, height: 844 })
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(input).toHaveValue('保留技能选择')
  await expect(picker).toHaveValue(skill.skillId)
  await expect(picker).toBeInViewport()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
})

test('主 Bot 自动安排平台技能，多个助手中按用途选一个并核对版本', async ({ page, workbench }) => {
  await workbench.createBot('开发助手', 'claude')
  const owner = await workbench.createBot('周报助手', 'codex', '撰写本周工作报告')
  const skill = await seed(workbench)
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  await input.fill('$wee')
  await expect(
    main.getByRole('listbox', { name: '平台技能' }).getByRole('option', { name: /weekly/ })
  ).toBeVisible()
  await input.press('Enter')
  await expect(input).toHaveValue('$platform:weekly ')
  await input.pressSequentially('v22验收任务，撰写本周工作报告')
  await input.press('Enter')
  await expect(main.getByRole('region', { name: '周报助手 的任务' })).toContainText('已完成', {
    timeout: 15000
  })
  const calls = await prompts(workbench)
  expect(calls).toHaveLength(1)
  expect(calls[0].prompt).toContain('仅限选定接收者的说明V22')
  expect(calls[0].prompt).not.toContain('$platform:weekly')
  const uses = await workbench.get('/api/v2/skills/invocations')
  expect(uses).toHaveLength(1)
  expect(uses[0].target.ownerId).toBe(owner)
  expect(uses[0].reference.versionId).toBe(skill.versionId)

  const block = await page.request.put(workbench.url + '/api/v2/skills/bindings', {
    data: {
      target: { ownerId: owner },
      policy: {
        scope: 'bot:' + owner,
        revision: '',
        rules: [{ skillId: skill.skillId, mode: 'deny' }]
      }
    }
  })
  expect(block.status()).toBe(204)
  await input.fill('$platform:weekly v22验收任务，重新撰写本周工作报告')
  await input.press('Enter')
  await expect(main).toContainText('当前助手无法使用所选技能', { timeout: 15000 })
  expect(await prompts(workbench)).toHaveLength(1)
  expect(await workbench.get('/api/v2/skills/invocations')).toHaveLength(1)
})

test('内置技能副本与同名个人技能隔离，禁用后重启仍保留个人文件', async ({ page, workbench }) => {
  const dir = join(workbench.directory, 'skill', 'yqm-testing')
  await mkdir(dir, { recursive: true })
  await writeFile(join(dir, 'SKILL.md'), '# 个人测试\n\n原始内容')
  await page.setViewportSize({ width: 1024, height: 800 })
  await page.goto(workbench.url + '/?workspace=settings&section=skills')
  const pack = page.locator('details').filter({ hasText: '系统内置 · AI 自动化测试' })
  await expect(pack).toHaveCount(1)
  await pack.locator('summary').first().click()
  await pack.getByLabel('个人副本目录').fill('testing-copy')
  await pack.getByRole('button', { name: '复制为个人技能' }).click()
  await expect(pack.getByText('已保存', { exact: true })).toBeVisible()
  await pack.getByRole('button', { name: '停用技能' }).click()
  await expect(pack.getByRole('button', { name: '启用技能' })).toBeVisible()
  const before = await workbench.get('/api/v2/skills')
  await workbench.restart()
  const after = await workbench.get('/api/v2/skills')
  expect(after.map((x) => x.versionId)).toEqual(before.map((x) => x.versionId))
  expect(after.filter((x) => x.origin === 'builtin')).toMatchObject([
    { enabled: false, slug: 'yqm-testing' }
  ])
  expect(
    after
      .filter((x) => x.origin === 'platform')
      .map((x) => x.slug)
      .sort()
  ).toEqual(['testing-copy', 'yqm-testing'])
  expect(await readFile(join(dir, 'SKILL.md'), 'utf8')).toBe('# 个人测试\n\n原始内容')
})

test('内置测试包模板创建普通 Bot，仅绑定系统技能，工具仍需独立授权', async ({
  page,
  workbench
}) => {
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '新增 Bot' }).click()
  await page.getByRole('menuitem', { name: '从模板新建 Bot' }).click()
  const templates = page.getByRole('dialog', { name: 'Bot 模板' })
  await templates.getByLabel('搜索模板').fill('AI 测试工程师')
  await templates.locator('.bot-template-row').filter({ hasText: 'AI 测试工程师' }).click()
  await templates.getByRole('button', { name: '使用模板' }).click()
  const create = page.getByRole('dialog', { name: '新建 Bot' })
  await create.getByRole('textbox', { name: 'Bot 名称' }).fill('验证模板助手')
  await create.getByRole('button', { name: '创建 Bot', exact: true }).click()
  await expect(page.getByRole('button', { name: '验证模板助手', exact: true })).toBeVisible()
  const { catalog } = await workbench.get('/api/v1/bots')
  const bot = catalog.find((item) => item.name === '验证模板助手')
  const skills = await workbench.get('/api/v2/skills')
  const bindings = await workbench.get('/api/v2/skills/bindings')
  const skill = skills.find((item) => item.origin === 'builtin' && item.slug === 'yqm-testing')
  expect(bindings.find((item) => item.scope === 'bot:' + bot.id)?.rules).toMatchObject([
    { skillId: skill.skillId, mode: 'default' }
  ])
  const { servers } = await workbench.get('/api/v1/settings/mcp-servers/overview')
  expect(servers.find((item) => item.transport === 'builtin').rules).toBeUndefined()
})
