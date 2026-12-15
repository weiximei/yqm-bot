/** 验证内置主对话使用真实 Go 服务和原生 ACP 授权协议。 */
import { expect, test } from './workbench.mjs'

test('置顶品牌入口可改名，派发后自动审批并在主对话收回结果', async ({ page, workbench }, info) => {
  const name = '报告助手'
  const targetID = await workbench.createBot(name, 'codex')
  // 目录派生的命名连接使用 UUID v5，同样可以用于主对话。
  const connectionId = 'f0b8641a-32ec-54a1-9626-16c179633d42'
  const connectionName = 'Claude 验证连接'
  const configured = await page.request.put(workbench.url + '/api/v1/settings/ai/profiles', {
    data: {
      revision: 0,
      defaultId: '',
      profiles: [
        {
          id: connectionId,
          name: connectionName,
          provider: 'claude',
          mode: 'acp',
          enabled: true,
          preferences: { model: 'fixture-default', effort: '' }
        }
      ]
    }
  })
  expect(configured.ok()).toBe(true)
  await page.goto(workbench.url)
  const sidebar = page.getByRole('complementary', { name: '我的 Bot' })
  const entry = sidebar.getByRole('button', { name: 'YQM Bot', exact: true })
  const filters = sidebar.getByRole('group', { name: 'Bot 筛选' })
  const all = filters.getByRole('button', { name: /^全部/ })
  await expect(entry.locator('..').locator('img')).toBeVisible()
  const target = sidebar.getByRole('button', { name, exact: true })
  const filterBox = await filters.boundingBox()
  expect((await entry.boundingBox()).y).toBeGreaterThanOrEqual(filterBox.y + filterBox.height)
  expect((await entry.boundingBox()).y).toBeLessThan((await target.boundingBox()).y)
  await expect(entry.locator('..')).toHaveClass(/bot-list-item/)
  await expect(target.locator('..')).toHaveClass(/bot-list-item/)
  await expect(target.locator('..')).toContainText(/Codex\s*·\s*可用/)
  await expect(entry.locator('..')).toHaveText('YQM Bot')

  await filters.getByRole('button', { name: /^未读/ }).click()
  await expect(target).toHaveCount(0)
  await expect(entry).toBeVisible()
  await all.click()
  await expect(target).toBeVisible()
  const search = sidebar.getByRole('textbox', { name: '搜索 Bot' })
  await search.fill('没有匹配的助手')
  await expect(target).toHaveCount(0)
  await expect(entry).toBeVisible()
  await search.clear()
  await expect(target).toBeVisible()

  await entry.click()
  const main = page.getByRole('main', { name: '主 Bot 对话' })
  await expect(main.getByRole('heading', { name: 'YQM Bot', exact: true })).toBeVisible()
  await expect(main.getByRole('combobox', { name: /派发目标|目标会话/ })).toHaveCount(0)

  await sidebar.getByRole('button', { name: '主 Bot 更多操作' }).click()
  await page.getByRole('menuitem', { name: '编辑名称' }).click()
  await page.getByRole('textbox', { name: '主 Bot 名称' }).fill('工作室助手')
  await page.getByRole('button', { name: '保存名称' }).click()
  await expect(main.getByRole('heading', { name: '工作室助手', exact: true })).toBeVisible()
  await page.reload()
  await sidebar.getByRole('button', { name: '工作室助手', exact: true }).click()
  await expect(main.getByRole('heading', { name: '工作室助手', exact: true })).toBeVisible()
  await sidebar.getByRole('button', { name: '主 Bot 更多操作' }).click()
  await page.getByRole('menuitem', { name: '编辑名称' }).click()
  await page.getByRole('textbox', { name: '主 Bot 名称' }).fill('YQM Bot')
  await page.getByRole('button', { name: '保存名称' }).click()
  await expect(main.getByRole('heading', { name: 'YQM Bot', exact: true })).toBeVisible()

  const model = main.getByRole('button', { name: '模型与思考等级' })
  const menu = page.getByRole('dialog', { name: '模型与思考等级' })
  await model.click()
  await menu.getByRole('button', { name: connectionName, exact: true }).click()
  await menu.getByRole('button', { name: '测试模型 Pro', exact: true }).click()
  const effort = menu.getByRole('slider', { name: '思考等级' })
  await expect(effort).toHaveAttribute('aria-valuemax', '3')
  await effort.focus()
  await page.keyboard.press('End')
  await page.keyboard.press('Escape')
  await expect(model).toContainText('测试模型 Pro')

  const composer = main.getByRole('textbox', { name: '给主 Bot 发消息' })
  const send = main.getByRole('button', { name: '发送消息', exact: true })
  const sent = page.waitForRequest(
    (request) => request.method() === 'POST' && request.url().endsWith('/main-bot/messages')
  )
  const continueSend = Promise.withResolvers()
  await page.route('**/api/v1/main-bot/messages', async (route) => {
    if (route.request().method() === 'POST') await continueSend.promise
    await route.fallback()
  })
  await composer.fill('请介绍你自己。')
  await send.click()
  const thinking = main.getByRole('status').filter({ hasText: '正在思考' })
  try {
    await expect(thinking).toBeVisible()
    await expect(thinking.locator('img')).toHaveCSS('width', '16px')
    await expect(main.getByRole('button', { name: '停止任务', exact: true })).toHaveCount(0)
  } finally {
    continueSend.resolve()
  }
  expect((await sent).postDataJSON().modelSelection).toEqual({
    id: connectionId,
    provider: 'claude',
    preferences: { model: 'fixture-pro', effort: '🧠:extended+' }
  })
  await expect(main.getByText('模型 fixture-pro，等级 🧠:extended+', { exact: true })).toBeVisible()
  await expect(thinking).toHaveCount(0)
  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  expect(events).toContainEqual(
    expect.objectContaining({
      provider: 'claude',
      method: 'session/new',
      claudeToolListOverridden: true
    })
  )

  const text = `让${name} 另开新对话，只测试一次性授权：请整理回归测试报告。`
  await composer.fill(text)
  await send.click()
  await expect(main.locator('[data-slot="bubble-content"]').getByText(text)).toBeVisible()
  const task = main.getByRole('region', { name: name + ' 的任务' })
  await expect(task.getByText('已完成', { exact: true })).toBeVisible({ timeout: 20_000 })
  await expect(task.getByText(/已收到一次性允许/)).toBeVisible()
  await task.getByText('审批记录 · 1').click()
  await expect(task.getByText(/主 Bot 已提交允许/)).toBeVisible()
  await expect(main).not.toContainText('自动审批')
  await expect(entry.locator('..')).toHaveText(
    /^[\s]*YQM Bot\s*任务已完成，结果和审批记录见下方。\s*$/
  )
  await page.screenshot({
    path: process.env.YQM_MAIN_BOT_SCREENSHOT || info.outputPath('yqm-bot.png')
  })

  await task.getByRole('button', { name: '打开原对话' }).click()
  const source = page.getByRole('region', { name: '历史对话' })
  await expect(source.getByRole('article', { name: '你' }).getByText(/主 Bot 派发/)).toBeVisible()
  await expect(source.getByText(/已收到一次性允许/)).toBeVisible()
  await workbench.restart()
  const persisted = await workbench.get('/api/v1/main-bot/messages')
  expect(persisted.turns[0]?.steps[0]?.targetId).toBe(targetID)
  expect(persisted.turns[0]?.steps[0]?.approvals[0]?.submitted).toBe(true)
})

test('主 Bot 回复使用停止图标，触发后显示任务已停止', async ({ page, workbench }) => {
  const name = '待停止任务的助手'
  await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'YQM Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: '主 Bot 对话' })
  await main
    .getByRole('textbox', { name: '给主 Bot 发消息' })
    .fill(`让${name} 只测试中断：等待主 Bot 停止。`)
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  const reply = main.getByRole('article', { name: 'YQM Bot', exact: true })
  const stop = reply.getByRole('button', { name: '停止任务', exact: true })
  await expect(stop.locator('[data-bot-icon="action-stop"]')).toBeVisible()
  await expect(stop).toHaveText('')
  await stop.click()
  await expect(reply.getByText('任务已停止，已取得的结果仍可查看。')).toBeVisible()
})

test('主 Bot 在窄屏和两套主题下维持置顶且切换外观保留输入', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  const sidebar = page.getByRole('complementary', { name: '我的 Bot' })
  const entry = sidebar.getByRole('button', { name: 'YQM Bot', exact: true })
  const main = page.getByRole('main', { name: '主 Bot 对话' })
  const input = main.getByRole('textbox', { name: '给主 Bot 发消息' })
  const root = page.locator('html')
  await expect(main.getByRole('button', { name: '新建 Bot', exact: true })).toBeVisible()
  await entry.click()
  await expect(root).toHaveAttribute('data-theme', 'violet')
  await expect(root).toHaveAttribute('data-mode', 'dark')
  await input.fill('保留未发送的任务要求')
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await expect(root).toHaveAttribute('data-theme', 'blue')
  await expect(root).toHaveAttribute('data-mode', 'light')
  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await expect(input).toHaveValue('保留未发送的任务要求')
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(entry.locator('..').locator('img')).toBeVisible()
  await entry.click()
  await expect(sidebar).toBeHidden()
  await expect(input).toHaveValue('保留未发送的任务要求')
  await main.getByRole('button', { name: '模型与思考等级' }).click()
  await expect(page.getByRole('dialog', { name: '模型与思考等级' })).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: '展开 Bot 侧栏' }).click()
  await expect(entry).toHaveAttribute('aria-current', 'true')
})
