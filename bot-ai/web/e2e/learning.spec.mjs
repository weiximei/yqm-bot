import { randomUUID } from 'node:crypto'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 通过真实文字会话产生可核验证据。
 * @param {object} workbench 隔离服务。
 * @param {string} path 聊天入口。
 * @param {string} text 用户原文。
 * @param {string} [conversationId] 已绑定工作目录的 Bot 对话。
 * @returns {Promise<void>} 已收到完成事件。
 */
async function send(workbench, path, text, conversationId) {
  const res = await fetch(workbench.url + path, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ id: randomUUID(), text, conversationId })
  })
  expect(await res.text()).toContain('completed')
}

/** 进入当前范围的记忆设置。
 * @param {object} page 浏览器。
 * @param {object} workbench 隔离服务。
 * @param {string} label 服务端目录名称。
 * @returns {Promise<import('@playwright/test').Locator>} 当前范围整理区。
 */
async function open(page, workbench, label) {
  await page.goto(workbench.url + '/?workspace=settings&section=memory')
  await page.getByLabel('记忆范围', { exact: true }).selectOption({ label })
  const panel = page.getByRole('region', { name: '知识提炼与复盘' })
  await expect(panel.getByText('自动整理新内容', { exact: true })).toBeVisible()
  return panel
}

test('本机整理启用、临时隔离、模型预算、确认与重启', async ({ page, workbench }) => {
  const bot = await workbench.createBot('整理助手', 'codex')
  const path = '/api/v2/bots/' + bot + '/chat'
  const label = 'Bot · 整理助手'
  const panel = await open(page, workbench, label)
  await panel.getByRole('switch').click()
  await panel.getByLabel('提炼方式').selectOption({ label: '使用指定模型 · CODEX' })
  await panel.getByLabel('提炼模型 ID').fill('fixture-pro')
  await panel.getByLabel('每日调用上限').fill('1')
  await panel.getByRole('button', { name: '保存整理设置' }).click()
  await expect(panel.getByText('整理设置已保存')).toBeVisible()
  const temporary = page.getByRole('switch', { name: '临时聊天' })
  await temporary.click()
  await expect(panel).toHaveCount(0)
  await send(workbench, path, '以后使用临时内容')
  await temporary.click()
  await expect(panel).toBeVisible()
  await send(workbench, path, '以后整理验收使用中文')
  await send(workbench, path, '以后使用密码 敏感样本')
  await panel.getByText('刷新复盘').click()
  await expect(panel.getByText(/本批 2 条/)).toBeVisible()
  await panel.getByText('立即整理').click()
  await expect(panel.getByText('整理完成')).toBeVisible()
  await expect(panel.getByText('验收项目优先使用中文', { exact: true })).toBeVisible()
  await expect(panel.getByText(/模型提议/)).toBeVisible()
  const period = panel.getByLabel('复盘周期')
  const selected = await period.selectOption({ index: 1 })
  await expect(period).toHaveValue(selected[0])
  await expect(panel.getByText('验收项目优先使用中文', { exact: true })).toBeVisible()
  await panel.getByLabel('候选名称').fill('验收语言')
  await panel.getByText('确认保存记忆').click()
  await expect(panel.getByText(/偏好 · 已保存/)).toBeVisible()
  await workbench.restart()
  await open(page, workbench, label)
  await send(workbench, path, '以后使用完整标题')
  await panel.getByText('刷新复盘').click()
  await panel.getByText('立即整理').click()
  await expect(panel.getByText(/预算不足/)).toBeVisible()
  await panel.getByText('驳回候选').click()
  await expect(panel.getByText('驳回候选')).toHaveCount(0)
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

test('项目回填三次验证后建议 Skill，反例撤下草案，确认后才保存', async ({ page, workbench }) => {
  const root = join(workbench.directory, '提炼项目')
  await mkdir(root)
  const space = randomUUID()
  const setup = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
    data: { id: space, name: '提炼项目', root, version: 0 }
  })
  expect(setup.ok(), await setup.text()).toBe(true)
  const session = randomUUID()
  const res = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: session, provider: 'codex', workspaceId: space }
  })
  expect(res.ok(), await res.text()).toBe(true)
  for (const task of ['订单甲', '订单乙', '订单丙']) {
    await send(
      workbench,
      '/api/v1/agent/sessions/' + session + '/turns',
      task + '先模拟重复回调再核对入账'
    )
  }
  const panel = await open(page, workbench, '项目 · 提炼项目')
  await panel.getByLabel(/回填起始日期/).fill('2020-01-01')
  await panel.getByText('确认回填并整理').click()
  await expect(panel.getByText(/经验 · 待确认/)).toHaveCount(3)
  for (let i = 0; i < 3; i++) {
    await expect(panel.getByText(/候选 Skill/)).toHaveCount(0)
    const card = panel.getByRole('article').filter({ hasText: '经验 · 待确认' }).first()
    await card.getByLabel('候选名称').fill('串行重复回调')
    await card.getByLabel('候选内容').fill('模拟重复回调 → 核对入账')
    await card.getByText('已验证此流程').click()
    await expect(panel.getByText(/经验 · 已验证/)).toHaveCount(i + 1)
  }
  await expect(panel.getByText(/候选 Skill · 待确认/)).toBeVisible()
  await panel.getByText('登记反例').first().click()
  await expect(panel.getByText(/候选 Skill/)).toHaveCount(0)
  await panel.getByText('已核对，重新审核').click()
  await panel.getByText('已验证此流程').click()
  const original = await page.request.post(workbench.url + '/api/v1/settings/skills', {
    data: {
      id: 'existing-review',
      source: 'agent',
      files: [{ path: 'SKILL.md', data: Buffer.from('# 原有流程').toString('base64') }]
    }
  })
  expect(original.ok(), await original.text()).toBe(true)
  const before = await workbench.get('/api/v1/settings/skills')
  expect(JSON.stringify(before)).not.toContain('payment-review')
  await panel.getByLabel('Skill 目录名').fill('existing-review')
  await panel.getByText('确认保存到 Skill 中心').click()
  await expect(panel.getByText(/同名 Skill 已存在/)).toBeVisible()
  expect(await workbench.get('/api/v1/settings/skills')).toEqual(before)
  await panel.getByLabel('Skill 目录名').fill('payment-review')
  await panel.getByText('确认保存到 Skill 中心').click()
  await expect(panel.getByText(/候选 Skill · 已归档/)).toBeVisible()
  const list = await workbench.get('/api/v1/settings/skills')
  expect(JSON.stringify(list)).toContain('payment-review')
})

test('维护授权独立保存，重启后可核对，外部来源不可读', async ({ page, workbench }) => {
  const url = '/?workspace=settings&section=storage'
  await page.goto(workbench.url + url)
  const card = page.getByRole('region', { name: '定期维护' })
  const clean = card.getByRole('switch', { name: '空闲时清理到期上传' })
  await expect(clean).not.toBeChecked()
  await clean.click()
  await card.getByText('保存维护设置').click()
  await expect(card.getByText('维护设置已保存')).toBeVisible()
  await workbench.restart()
  await page.goto(workbench.url + url)
  await expect(clean).toBeChecked()
  await expect(card.getByRole('switch', { name: '每日自动备份' })).not.toBeChecked()
  for (const path of ['maintenance', 'reviews?scope=user%3Alocal']) {
    const response = await page.request.get(workbench.url + '/api/v1/memory/' + path, {
      headers: { Origin: 'https://example.invalid' }
    })
    expect(response.status()).toBe(403)
  }
})

test('主 Bot 直接回答仅登记用户原话，拒绝旧修订与外部写入', async ({ page, workbench }) => {
  const scope = 'session:main'
  const path = '/api/v1/memory/reviews?scope=' + encodeURIComponent(scope) + '&since=1'
  const main = await page.request.post(workbench.url + '/api/v2/conversations/main-bot/messages', {
    data: { requestId: randomUUID(), text: '以后使用中文，你会什么啊' }
  })
  expect(main.status()).toBe(202)
  await expect.poll(async () => (await workbench.get(path)).count).toBe(1)
  const url = workbench.url + '/api/v1/memory/jobs'
  const data = { scope, requestId: randomUUID(), action: 'run', since: 1, version: 0 }
  const blocked = await page.request.post(url, {
    data,
    headers: { origin: 'https://example.invalid' }
  })
  expect(blocked.status()).toBe(403)
  const start = await page.request.post(url, { data })
  expect(start.status(), await start.text()).toBe(202)
  const replay = await page.request.post(url, { data })
  expect(await replay.json()).toEqual(await start.json())
  await expect.poll(async () => (await workbench.get(path)).reviews.length).toBe(1)
  const review = (await workbench.get(path)).reviews[0]
  expect(review.evidence[0].input).toBe('以后使用中文，你会什么啊')
  const conflict = await page.request.post(url, {
    data: {
      scope,
      requestId: randomUUID(),
      id: review.id,
      action: 'reject',
      version: review.version + 1
    }
  })
  expect(conflict.status()).toBe(409)
})

test('项目自动采纳只认独立工具回执，重启可追踪，反例停用且不自动恢复', async ({
  page,
  workbench
}) => {
  const root = join(workbench.directory, '检查项目')
  await mkdir(root)
  const space = randomUUID()
  const setup = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
    data: { id: space, name: '检查项目', root, version: 0 }
  })
  expect(setup.ok(), await setup.text()).toBe(true)
  const session = randomUUID()
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: session, provider: 'codex', workspaceId: space }
  })
  expect(created.ok(), await created.text()).toBe(true)
  const bot = await workbench.createBot('项目检查助手', 'codex')
  const settingsPath = '/api/v1/bots/' + bot + '/conversation-settings'
  const view = await workbench.get(settingsPath)
  const directory = view.workspaces.find((item) => item.name === '检查项目')?.path
  expect(directory).toBeTruthy()
  const bound = await page.request.put(workbench.url + settingsPath, {
    data: {
      conversationId: view.conversationId,
      version: view.version,
      settings: { ...view.settings, directory }
    }
  })
  expect(bound.ok(), await bound.text()).toBe(true)
  const conversation = (await bound.json()).conversationId
  const label = '项目 · 检查项目'
  const panel = await open(page, workbench, label)
  const adoption = panel.getByRole('switch', { name: '自动采纳低风险经验' })
  await expect(adoption).not.toBeChecked()
  await adoption.click()
  await panel.getByRole('switch', { name: '自动整理新内容' }).click()
  await panel.getByRole('button', { name: '保存整理设置' }).click()
  await expect(panel.getByText('整理设置已保存')).toBeVisible()
  /** 真实会话结算后提交批次并等待后台任务终态。
   * @param {string} name 夹具输入标记。
   * @param {number} count 预期完成的批次数。
   * @param {boolean} [useBot] 使用已保存项目设置的 Bot 会话，默认发送给 Agent。
   * @returns {Promise<void>} 批次结算完成。
   */
  async function run(name, count, useBot = false) {
    const path = useBot
      ? '/api/v2/bots/' + bot + '/chat'
      : '/api/v1/agent/sessions/' + session + '/turns'
    await send(workbench, path, '项目自动采纳验证' + name, useBot ? conversation : undefined)
    await panel.getByText('刷新复盘').click()
    await panel.getByRole('button', { name: '立即整理' }).click()
    await expect(panel.getByText('整理完成', { exact: true })).toHaveCount(count)
  }
  const heading = page.getByRole('heading', { name: '类型检查 · npm run typecheck' })
  await run('仅自述', 1)
  await run('任务甲', 2)
  await expect(heading).toHaveCount(0)
  await run('任务乙', 3, true)
  await expect(heading).toBeVisible()
  await expect(panel.getByText('经验 · 已自动采纳')).toBeVisible()
  await page.getByRole('button', { name: '来源与记录' }).click()
  await expect(page.getByText('来源 · 项目自动采纳验证任务乙', { exact: true })).toBeVisible()
  await workbench.restart()
  await open(page, workbench, label)
  await expect(adoption).toBeChecked()
  await expect(heading).toBeVisible()
  await run('任务丙失败', 4)
  await expect(panel.getByText('经验 · 自动记忆已暂停')).toBeVisible()
  await expect(page.getByText('已暂停 · v2', { exact: true })).toBeVisible()
  const inbox = page.getByRole('region', { name: '项目待核对' })
  await inbox.getByText('刷新待办').click()
  await inbox.getByText('忽略本次').click()
  await inbox.getByText('撤销隐藏').click()
  await inbox.getByText('查看依据').click()
  const dialog = page.getByRole('dialog', { name: '核对项目经验' })
  await expect(dialog.getByText('纠正', { exact: true })).toBeVisible()
  await dialog.getByText('已核对反例').click()
  await expect(dialog).not.toBeVisible()
  await expect(panel.getByText('已核对反例')).toHaveCount(0)
  await expect(page.getByText('已暂停 · v2', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '恢复', exact: true }).click()
  await expect(page.getByText('v3', { exact: true })).toBeVisible()
  await expect(panel.getByText('经验 · 已自动采纳')).toBeVisible()
  await adoption.click()
  await panel.getByRole('button', { name: '保存整理设置' }).click()
  await expect(page.getByText('已暂停 · v4', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '遗忘', exact: true }).click()
  await page.getByRole('button', { name: '确认遗忘' }).click()
  await expect(heading).toHaveCount(0)
  await expect(panel.getByText('经验 · 自动记忆已暂停')).toHaveCount(0)
})
