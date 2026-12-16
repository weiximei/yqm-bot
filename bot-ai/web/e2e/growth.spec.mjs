/** 本机主动消息与项目反馈，使用独立数据根和真实浏览器。 */
import { randomUUID } from 'node:crypto'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { test, expect } from './workbench.mjs'

test('主 Bot 每日主动投递、引用接话、暂停和重启去重', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await main.getByRole('button', { name: '每日主动消息' }).click()
  const modal = page.getByRole('dialog', { name: '每日主动消息' })
  await modal.getByRole('switch', { name: '每天主动给我发消息' }).click()
  for (const label of ['发送时间', '免打扰开始', '免打扰结束'])
    await modal.getByLabel(label).fill('00:00')
  await modal.getByRole('button', { name: '保存日程' }).click()
  await expect(modal).not.toBeVisible()
  const path = '/api/v2/conversations/main-bot'
  await expect.poll(async () => (await workbench.get(path + '/snapshot')).messages.length).toBe(1)
  const bubble = page.getByRole('region', { name: '每日消息' })
  await expect(bubble).toBeVisible()
  const before = await workbench.get(path + '/snapshot')
  expect(before.tasks).toHaveLength(0)
  expect(before.messages[0].taskId).toBeUndefined()
  await expect.poll(async () => (await workbench.get(path + '/proactive')).unread).toBe(false)
  await expect(main.getByRole('button', { name: '移除主动消息引用' })).toBeVisible()
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  await input.fill('继续')
  const submitted = page.waitForRequest(
    (req) => req.url().endsWith(path + '/messages') && req.method() === 'POST'
  )
  await input.press('Enter')
  expect((await submitted).postDataJSON().proactiveMessageId).toBe(before.messages[0].messageId)
  await expect(input).toHaveValue('')
  await workbench.restart()
  await page.goto(workbench.url)
  await expect(bubble).toHaveCount(1)
  await bubble.getByText('暂停每日消息').click()
  await expect.poll(async () => (await workbench.get(path + '/proactive')).plan.enabled).toBe(false)
  await page.setViewportSize({ width: 390, height: 844 })
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await main.getByRole('button', { name: '每日主动消息' }).click()
  await expect(modal.getByRole('button', { name: '保存日程' })).toBeVisible()
  expect(await modal.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
})
test('项目关联、Agent 真实提供、周报评价与撤销', async ({ page, workbench }) => {
  const space = randomUUID(),
    session = randomUUID()
  const root = join(workbench.directory, 'growth')
  await mkdir(root)
  expect(
    (
      await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
        data: { id: space, name: '成长项目', root, version: 0 }
      })
    ).ok()
  ).toBeTruthy()
  expect(
    (
      await page.request.post(workbench.url + '/api/v1/agent/sessions', {
        data: { id: session, provider: 'codex', workspaceId: space }
      })
    ).ok()
  ).toBeTruthy()
  const url = workbench.url + '/?workspace=settings&section=memory'
  await page.goto(url)
  await page.getByLabel('记忆范围', { exact: true }).selectOption({ label: '项目 · 成长项目' })
  await page.getByRole('switch', { name: '读取长期记忆' }).click()
  await page.getByRole('switch', { name: /允许向 CODEX/ }).click()
  await page.getByRole('switch', { name: '在项目对话中提醒我' }).click()
  await expect(page.getByRole('switch', { name: '在项目对话中提醒我' })).toBeChecked()
  for (const title of ['订单', '退款']) {
    await page.getByRole('button', { name: '新增记忆' }).click()
    await page.getByLabel('记忆名称').fill(title)
    await page.getByLabel('记忆内容').fill(title + '金额以分为单位')
    await page.getByRole('button', { name: '保存记忆' }).click()
    await expect(page.getByText(title + '金额以分为单位', { exact: true })).toBeVisible()
  }
  const turn = randomUUID()
  const res = await page.request.post(
    workbench.url + '/api/v1/agent/sessions/' + session + '/turns',
    { data: { id: turn, text: '订单如何存储' } }
  )
  expect(await res.text()).toContain('completed')
  const row = page
    .getByRole('article')
    .filter({ has: page.getByRole('heading', { name: '订单', exact: true }) })
  await row.getByText('依据、关联与使用反馈').click()
  await row.getByText('查找关联记忆').click()
  await row.getByLabel('目标记忆').selectOption({ label: '退款' })
  await row.getByText('确认关联').click()
  await expect(row.getByText('解除关联')).toBeVisible()
  await row.getByRole('button', { name: '有帮助', exact: true }).click()
  await expect(row.getByText('撤销评价')).toBeVisible()
  const report = page.getByRole('region', { name: '每周复用' })
  await report.getByRole('button', { name: '本周', exact: true }).click()
  await expect(report.getByText('撤销评价')).toBeVisible()
  await report.getByText('撤销评价').click()
  await expect(row.getByText('撤销评价')).toHaveCount(0)
  await expect(row.getByRole('button', { name: '有帮助', exact: true })).toHaveAttribute(
    'aria-pressed',
    'false'
  )
  const bot = await workbench.createBot('成长检查助手', 'codex')
  const settingsPath = '/api/v1/bots/' + bot + '/conversation-settings'
  const view = await workbench.get(settingsPath)
  const directory = view.workspaces.find((v) => v.name === '成长项目')?.path
  expect(directory).toBeTruthy()
  const bind = await page.request.put(workbench.url + settingsPath, {
    data: {
      conversationId: view.conversationId,
      version: view.version,
      settings: { ...view.settings, directory }
    }
  })
  const conversationId = (await bind.json()).conversationId
  const id = randomUUID()
  const response = await page.request.post(workbench.url + '/api/v2/bots/' + bot + '/chat', {
    data: { id, conversationId, text: '订单退款金额以什么单位保存' }
  })
  expect(await response.text()).toContain('completed')
  const query = new URLSearchParams({ sessionId: conversationId, sessionKind: 'bot', turnId: id })
  const used = await workbench.get('/api/v1/memory/insights/usage?' + query)
  expect(used.uses).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ title: '订单', revision: 1, origin: 'bot:' + id })
    ])
  )
  await row.getByText('解除关联').click()
  await expect(row.getByText('解除关联')).toHaveCount(0)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '成长检查助手', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  await history
    .getByRole('button', { name: '本次提供了 ' + used.uses.length + ' 条项目记忆' })
    .click()
  await expect(history.getByText('订单 · v1', { exact: true })).toBeVisible()
  await history.getByRole('button', { name: '有帮助', exact: true }).first().click()
  await expect(history.getByText('撤销评价')).toBeVisible()
})

test('历史话题只在明确关注后进入日程，受限表达最多一次', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  await input.fill('如何比较两种开发工具？')
  await input.press('Enter')
  const path = '/api/v2/conversations/main-bot'
  await expect
    .poll(async () => (await workbench.get(path + '/snapshot')).tasks[0]?.phase)
    .toBe('succeeded')
  await main.getByRole('button', { name: '继续关注' }).click()
  await expect(main.getByRole('button', { name: '取消关注' })).toBeVisible()
  await input.fill('尚未发送的草稿')
  await main.getByRole('button', { name: '每日主动消息' }).click()
  const modal = page.getByRole('dialog', { name: '每日主动消息' })
  await modal.getByRole('switch', { name: '每天主动给我发消息' }).click()
  for (const label of ['发送时间', '免打扰开始', '免打扰结束'])
    await modal.getByLabel(label).fill('00:00')
  await modal.getByLabel('后台表达模型').selectOption({ label: 'CODEX' })
  await modal.getByPlaceholder('受限 ACP 模型标识').fill('fixture-pro')
  await modal.getByRole('button', { name: '保存日程' }).click()
  await expect(modal).not.toBeVisible()
  const bubble = page.getByRole('region', { name: '每日消息' })
  await expect(bubble).toBeVisible({ timeout: 35000 })
  await expect(input).toHaveValue('尚未发送的草稿')
  await expect(main.getByRole('button', { name: '移除主动消息引用' })).toHaveCount(0)
  await bubble.getByText('为什么发给我').click()
  await expect(bubble.getByText('你选择了继续关注')).toBeVisible()
  await bubble.getByText('已解决').click()
  await expect(main.getByRole('button', { name: '取消关注' })).toHaveCount(0)
  const calls = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter((e) => e.method === 'session/prompt' && e.model === 'fixture-pro')
  expect(calls).toHaveLength(1)
  expect(calls[0].codexMode).toBe('read-only')
})
