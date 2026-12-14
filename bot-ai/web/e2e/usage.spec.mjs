import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { expect, test } from './workbench.mjs'

/** 在真实页面选择用量筛选，交互通过 Reka 的 Portal 完成。
 * @param {import('@playwright/test').Page} page 浏览器页面。
 * @param {string} name 选择器名称。
 * @param {string} value 选项显示文案。
 * @returns {Promise<void>} 已提交选择并关闭下拉层。
 */
async function filter(page, name, value) {
  await page.getByRole('combobox', { name, exact: true }).click()
  await page.getByRole('option', { name: value, exact: true }).click()
}

/** 在隔离 SQLite 内填入 Figma 同量级的 Bot、Agent 计量和未知费用，供 Go 查询及视觉验收。
 * @param {object} workbench 独占临时目录的本机服务。
 * @returns {Promise<void>} 夹具在同一 SQLite 事务内写入完毕。
 */
async function seedVisualUsage(workbench) {
  const research = await workbench.createBot('产品调研群 · 研究助手', 'codex')
  const writer = await workbench.createBot('发布说明 · 写作伙伴', 'claude')
  const db = new DatabaseSync(join(workbench.directory, 'data', 'server.sqlite'))
  const insertSession = db.prepare(
    'INSERT INTO agent_sessions(id,workspace_id,provider,title,create_time,update_time) VALUES(?,?,?,?,?,?)'
  )
  const insertAgentTurn = db.prepare(`
    INSERT INTO agent_turns(id,session_id,request,state,deadline,provider,model,directory,create_time,update_time,
      input_tokens,output_tokens,cached_tokens,cost_micro_usd,usage_cli)
    VALUES(?,?,'夹具','completed',?,?,'','',?,?,?,?,?,?,?)`)
  const insertConversation = db.prepare(`
    INSERT INTO bot_conversations(id,bot_id,ordinal,configuration_version,active,message_count,create_time,update_time)
    VALUES(?,?,1,1,1,0,?,?)`)
  const insertBotTurn = db.prepare(`
    INSERT INTO bot_chat_turns(id,conversation_id,assistant_id,state,deadline,mode,configuration_version,create_time,update_time)
    VALUES(?,?,?,'completed',?,'cli',1,?,?)`)
  const insertReply = db.prepare(`
    INSERT INTO bot_chat_replies(id,turn_id,responder_id,state,configuration_version,create_time,update_time,
      started_at,provider,input_tokens,output_tokens,cached_tokens,cost_micro_usd)
    VALUES(?,?,?,'completed',1,?,?,?,?,?,?,?,?)`)
  const now = new Date()
  const midnight = new Date(now)
  midnight.setHours(0, 0, 0, 0)
  const weights = [
    12, 19, 28, 38, 55, 72, 16, 10, 32, 46, 64, 50, 27, 24, 40, 76, 58, 36, 20, 17, 43, 65, 72, 54,
    29, 13, 38, 56, 66, 74
  ]
  const weightTotal = weights.reduce((sum, item) => sum + item, 0)
  const sessions = [
    {
      id: 'build',
      title: '修复构建错误 · yqm-bot',
      provider: 'codex',
      cli: '',
      tokens: 1_800_000,
      cost: 7_200_000
    },
    { id: 'research', bot: research, provider: 'codex', tokens: 1_400_000, cost: 5_600_000 },
    {
      id: 'notes',
      title: '接口文档整理 · plan-word',
      provider: 'claude',
      cli: '',
      tokens: 1_010_000,
      cost: 4_540_000
    },
    { id: 'writer', bot: writer, provider: 'claude', tokens: 700_000, cost: 3_140_000 },
    {
      id: 'tree',
      title: '检查项目结构 · yqm-bot',
      provider: 'external',
      cli: 'pi',
      tokens: 410_000,
      cost: null
    }
  ]
  try {
    db.exec('BEGIN')
    for (const row of sessions) {
      if (row.bot) insertConversation.run(row.id, row.bot, midnight.getTime(), midnight.getTime())
      else
        insertSession.run(
          row.id,
          '',
          row.provider,
          row.title,
          midnight.getTime(),
          midnight.getTime()
        )
    }
    for (let index = 0; index < weights.length; index++) {
      const at = new Date(midnight)
      at.setDate(at.getDate() - weights.length + 1 + index)
      const stamp = Math.min(now.getTime(), at.getTime() + 60 * 60 * 1000)
      for (const [rowIndex, row] of sessions.entries()) {
        if (row.cost === null && index !== 27) continue
        const time = stamp - rowIndex
        const id = row.id + index
        const ratio = row.cost === null ? 1 : weights[index] / weightTotal
        const tokens = Math.round(row.tokens * ratio)
        const input = Math.round(tokens * (448 / 532))
        const cost = row.cost === null ? null : Math.round(row.cost * ratio)
        const cached = Math.round(input * 0.75)
        if (row.bot) {
          insertBotTurn.run(id, row.id, id + ':reply', time, time, time)
          insertReply.run(
            id + ':reply',
            id,
            row.bot,
            time,
            time,
            time,
            row.provider,
            input,
            tokens - input,
            cached,
            cost
          )
        } else {
          insertAgentTurn.run(
            id,
            row.id,
            time,
            row.provider,
            time,
            time,
            input,
            tokens - input,
            cached,
            cost,
            row.cli
          )
        }
      }
    }
    db.exec('COMMIT')
  } finally {
    db.close()
  }
}

test('用量从真实 Bot 与 Agent 调用读取 Token，支持筛选、分组和失败重试', async ({
  page,
  workbench
}) => {
  const id = await workbench.createBot('统计用量助手', 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '用量', exact: true }).click()
  const usage = page.getByRole('main', { name: '用量工作台' })
  await expect(usage.getByText('此筛选范围内暂无用量记录')).toBeVisible()

  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await page.getByRole('button', { name: '统计用量助手', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话', exact: true })
  await bot
    .getByRole('textbox', { name: '消息内容', exact: true })
    .fill('仅测试真实用量的 Bot 回复')
  await bot.getByRole('button', { name: '发送消息', exact: true }).click()
  await expect(bot.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await expect(bot.getByRole('textbox', { name: '消息内容', exact: true })).toBeEditable()
  expect(await workbench.get('/api/v1/bots/' + id + '/conversations')).toHaveLength(1)

  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('button', { name: '新建对话', exact: true }).click()
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('仅测试真实用量的 Agent 回复')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await expect(agent.getByRole('textbox', { name: 'Agent 消息内容' })).toBeEditable()

  await page.getByRole('button', { name: '用量', exact: true }).click()
  await expect(usage.getByText('Bot 1 · Agent 1')).toBeVisible()
  await expect(usage.getByRole('row', { name: /统计用量助手.*Bot.*Codex.*16.*未知/ })).toBeVisible()
  await expect(
    usage.getByRole('row', { name: /仅测试真实用量的 Agent 回复.*Agent.*Codex.*16/ })
  ).toBeVisible()
  expect(await workbench.get('/api/v1/usage/report?days=7&source=bot&cli=codex')).toMatchObject({
    runs: 1,
    sessions: 1,
    inputTokens: 12,
    outputTokens: 4,
    costMicroUsd: null
  })

  await filter(page, '用量入口', 'Bot')
  await expect(usage.getByText('Bot 1 · Agent 0')).toBeVisible()
  await filter(page, '用量 CLI', 'Codex')
  await filter(page, '用量指标', 'Token')
  await expect(usage.getByRole('heading', { name: '每日Token' })).toBeVisible()
  await filter(page, '用量时间范围', '近 7 天')
  await usage.getByRole('button', { name: '按 CLI', exact: true }).click()
  await expect(usage.getByRole('heading', { name: 'CLI 明细' })).toBeVisible()
  await usage.getByRole('button', { name: '按日期', exact: true }).click()
  await expect(usage.getByRole('heading', { name: '日期明细' })).toBeVisible()

  const daily = usage.getByRole('button', { name: '查看每日数据' })
  await daily.click()
  const dialog = page.getByRole('dialog', { name: '每日数据' })
  await expect(dialog.getByRole('row')).toHaveCount(8)
  await page.keyboard.press('Escape')
  await expect(daily).toBeFocused()

  await page.route(
    '**/api/v1/usage/report?*',
    (route) =>
      route.fulfill({
        status: 503,
        json: { message: '暂时无法读取用量' }
      }),
    { times: 1 }
  )
  await usage.getByRole('button', { name: '刷新用量' }).click()
  await expect(usage.getByRole('alert')).toContainText('暂时无法读取用量')
  await usage.getByRole('button', { name: '重试' }).click()
  await expect(usage.getByRole('alert')).toHaveCount(0)
  await expect(usage.getByRole('row', { name: /Codex.*16/ })).toBeVisible()
})

test('用量在主稿视口、浅色主题和窄屏保留图表、浮层与数值', async ({ page, workbench }, info) => {
  await seedVisualUsage(workbench)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '用量', exact: true }).click()
  const usage = page.getByRole('main', { name: '用量工作台' })
  await expect(usage.getByText('US$20.48', { exact: true })).toBeVisible()
  await expect(usage.getByText('4 / 5 会话 · 已知费用均为 USD', { exact: true })).toBeVisible()
  await expect(usage.getByText('Pi · 费用未知', { exact: true })).toBeVisible()
  await expect(usage.getByRole('button', { name: /^内存占用 \d+%$/ })).toBeVisible()
  await page.screenshot({ path: info.outputPath('usage-dark-1440.png'), animations: 'disabled' })

  await usage.getByRole('button', { name: /^内存占用/ }).focus()
  const memory = page.getByLabel('内存占用详情')
  await expect(memory.getByText('可用内存', { exact: true })).toBeVisible()
  await expect(memory.getByText(/\d+.*\/.*\d+.*[GM]iB/)).toBeVisible()
  const appMemory = memory
    .getByText('本应用（含 CLI）', { exact: true })
    .locator('xpath=following-sibling::dd[1]')
  await expect(appMemory).toHaveText(/^[\d.]+ [GM]iB$/)
  await page.screenshot({ path: info.outputPath('usage-memory-1440.png'), animations: 'disabled' })
  await page.keyboard.press('Escape')
  await expect(memory).toBeHidden()

  await usage.getByRole('button', { name: /^CPU 占用/ }).hover()
  const cpu = page.getByLabel('CPU 占用详情')
  await expect(cpu).toBeVisible()
  await expect(memory).toBeHidden()
  await page.keyboard.press('Escape')
  await expect(cpu).toBeHidden()

  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: '用量', exact: true })
    .click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await expect(usage.getByText('US$20.48', { exact: true })).toBeVisible()
  await usage.getByRole('button', { name: '查看每日数据' }).click()
  const daily = page.getByRole('dialog', { name: '每日数据' })
  await expect(daily.getByRole('row')).toHaveCount(31)
  await page.screenshot({
    path: info.outputPath('usage-daily-light-1440.png'),
    animations: 'disabled'
  })
  await page.keyboard.press('Escape')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await page.getByRole('button', { name: '用量', exact: true }).click()

  await page.setViewportSize({ width: 375, height: 812 })
  await expect(usage.getByText('US$20.48', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(375)
  await page.screenshot({ path: info.outputPath('usage-light-375.png'), animations: 'disabled' })
  await filter(page, '用量 CLI', 'Pi')
  await expect(usage.getByText('暂无费用报告', { exact: false })).toBeVisible()
  await expect(usage.getByRole('row', { name: /检查项目结构.*Pi/ })).toBeVisible()
})
