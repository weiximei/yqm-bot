import { randomUUID } from 'node:crypto'
import { writeFile } from 'node:fs/promises'
import { expect, test } from './workbench.mjs'

/** 核对输入框按可见行自动增高，超限后仍可上下浏览完整草稿。
 * @param {import('@playwright/test').Locator} composer 当前对话输入框。
 * @returns {Promise<void>} 验证换行、限高和滚动后清空草稿。
 */
async function checkComposerLayout(composer) {
  await expect(composer).toBeEditable()
  /** @returns {Promise<object>} 正文框宽高、两轴溢出及计算行高，单位为 CSS 像素。 */
  const dimensions = () =>
    composer.evaluate((input) => ({
      width: input.offsetWidth,
      height: input.clientHeight,
      ending: input.scrollHeight - input.clientHeight,
      horizontal: input.scrollWidth - input.clientWidth,
      line: Number.parseFloat(getComputedStyle(input).lineHeight)
    }))
  const initial = await dimensions()
  const digits = '13456456456464'.repeat(30)
  await composer.fill(digits)
  await expect(composer).toHaveValue(digits)
  const wrapped = await dimensions()
  expect(wrapped.width).toBe(initial.width)
  expect(wrapped.height).toBeGreaterThan(initial.height)
  expect(wrapped.horizontal).toBe(0)

  const unbrokenDraft = digits.repeat(6)
  await composer.fill(unbrokenDraft)
  const capped = await dimensions()
  expect(capped).toMatchObject({
    width: initial.width,
    height: 10 * initial.line,
    horizontal: 0
  })
  expect(capped.ending).toBeGreaterThan(0)
  await expect(composer).toHaveValue(unbrokenDraft)

  const lines = Array.from({ length: 15 }, (_, index) => `第 ${index + 1} 行`)
  await composer.fill(lines.slice(0, 10).join('\n'))
  expect(await dimensions()).toMatchObject({ height: 10 * initial.line, ending: 0 })
  const longDraft = lines.join('\n')
  await composer.fill(longDraft)
  expect(await dimensions()).toMatchObject({ height: 10 * initial.line, ending: 5 * initial.line })
  await composer.evaluate((input) => {
    input.scrollTop = 0
  })
  await composer.hover()
  /** @returns {Promise<number>} 输入框距离草稿开头的纵向滚动量，单位为 CSS 像素。 */
  const scrollTop = () => composer.evaluate((input) => input.scrollTop)
  await composer.page().mouse.wheel(0, 200)
  await expect.poll(scrollTop).toBe(5 * initial.line)
  await composer.page().mouse.wheel(0, -200)
  await expect.poll(scrollTop).toBe(0)
  await expect(composer).toHaveValue(longDraft)
  await composer.clear()
  expect((await dimensions()).height).toBe(initial.height)
}

/** 核对原生 textarea 到对话表单的键盘事件传递。
 * @param {import('@playwright/test').Locator} composer 当前对话输入框。
 * @param {string} message 用于后续发送的未提交草稿。
 * @returns {Promise<void>} 换行与输入法确认成功后恢复待发送正文。
 */
async function checkComposerKeyboard(composer, message) {
  await composer.fill(message)
  await composer.press('Shift+Enter')
  await expect(composer).toHaveValue(message + '\n')
  await composer.dispatchEvent('keydown', { key: 'Enter', isComposing: true })
  await expect(composer).toHaveValue(message + '\n')
  await composer.fill(message)
}

test('Bot 发送遇到不可用的 AI 连接时，提示在公共设置检查连接', async ({ page, workbench }) => {
  const name = '连接不可用测试 Bot'
  const bot = await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话', exact: true })
  const composer = history.getByRole('textbox', { name: '消息内容', exact: true })
  const message = '请保留这条还没发出的消息'
  await composer.fill(message)

  const path = '/api/v1/settings/ai/connections'
  const { version } = await workbench.get(path)
  const disabled = await page.request.put(workbench.url + path, {
    headers: { Origin: workbench.url },
    data: { provider: 'codex', enabled: false, version }
  })
  expect(disabled.ok()).toBe(true)

  const sent = page.waitForResponse((response) =>
    new URL(response.url()).pathname.startsWith(`/api/v1/bots/${bot}/chat`)
  )
  await history.getByRole('button', { name: '发送消息', exact: true }).click()
  expect((await sent).status()).toBe(503)
  await expect(history.getByRole('alert')).toHaveText(
    '此 AI 连接暂不可用。请在「设置 → AI 设置」中检查连接后重试。'
  )
  await expect(composer).toHaveValue(message)
  await expect(history.getByRole('status').filter({ hasText: '正在思考' })).toHaveCount(0)
})

test('Bot 单聊只在回复区显示停止按钮，首条执行事件接续思考提示', async ({
  page,
  workbench
}, info) => {
  const name = '项目核对助手'
  await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const send = chat.getByRole('button', { name: '发送消息' })
  const thinking = chat.getByRole('status').filter({ hasText: '正在思考' })
  const reply = chat.getByRole('article', { name, exact: true })
  const stop = chat.getByRole('button', { name: '停止生成', exact: true })
  const signal = workbench.eventsPath + '.agent-timeline'
  const message = '验证 Agent 执行过程'

  await input.fill(message)
  await send.click()
  await expect(chat.getByRole('article', { name: '你' }).getByText(message)).toBeVisible()
  await expect(thinking).toBeVisible()
  await expect(stop).toHaveCount(0)
  await expect(reply).toBeHidden()
  const avatar = thinking.locator('.bot-avatar').first()
  await expect(avatar).toHaveCSS('width', '16px')
  const dots = thinking.locator('span').filter({ hasText: /^。$/ })
  await expect(dots).toHaveCount(4)
  await expect(dots.first()).toHaveCSS('animation-name', /thinking-dot/)
  const indicatorBox = await thinking.boundingBox()
  const composerBox = await chat.locator('[data-conversation-composer]').boundingBox()
  expect(indicatorBox.y + indicatorBox.height).toBeLessThan(composerBox.y)
  await page.screenshot({
    path: info.outputPath('bot-thinking.png'),
    clip: {
      x: composerBox.x - 12,
      y: indicatorBox.y - 12,
      width: composerBox.width + 24,
      height: composerBox.y + composerBox.height - indicatorBox.y + 24
    }
  })

  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(dots.first()).toHaveCSS('animation-name', 'none')

  await writeFile(signal + '.start', '')
  await expect(reply.getByRole('button', { name: /读取项目说明.*执行中/ })).toBeVisible()
  await expect(thinking).toHaveCount(0)
  const replyStop = reply.getByRole('button', { name: '停止生成', exact: true })
  await expect(replyStop.locator('[data-bot-icon="action-stop"]')).toBeVisible()
  await expect(replyStop).toHaveText('')
  await writeFile(signal + '.next', '')
  await writeFile(signal + '.finish', '')
  await expect(reply.getByText('检查已完成。', { exact: true })).toBeVisible()
  await expect(input).toBeEditable()
})

test('Bot 单聊流式发送、停止及 SQLite 重启读回', async ({ page, workbench }) => {
  const name = '自动测试 Bot'
  const botID = await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  const selectBot = page.getByRole('button', { name, exact: true })
  await selectBot.click()
  const history = page.getByRole('region', { name: '历史对话', exact: true })
  const composer = history.getByRole('textbox', { name: '消息内容', exact: true })
  const send = history.getByRole('button', { name: '发送消息', exact: true })
  const full = history.getByRole('heading', { name: 'ACP 测试回复 · codex', exact: true })
  const partial = history.getByRole('heading', { name: 'ACP 测试部分回复 · codex', exact: true })

  await checkComposerLayout(composer)
  await checkComposerKeyboard(composer, '请返回 Bot 正常回复')
  await composer.press('Enter')
  await expect(full).toBeVisible()
  await expect(composer).toBeEditable()

  await composer.fill('只测试中断：Bot 应保存部分回复')
  await send.click()
  await expect(partial).toBeVisible()
  const stopped = page.waitForResponse(
    (response) => response.url().includes('/chat/replies/') && response.url().endsWith('/stop')
  )
  await history.getByRole('button', { name: '停止生成', exact: true }).press('Enter')
  expect((await stopped).status()).toBe(202)
  await expect(history.getByText('回复已中断', { exact: true })).toBeVisible()
  expect(await workbench.acpEvents()).toContain('"provider":"codex","method":"session/cancel"')

  const conversations = await workbench.get(`/api/v1/bots/${botID}/conversations`)
  expect(conversations).toHaveLength(1)
  const original = conversations[0].id
  await workbench.restart()
  await page.goto(workbench.url)
  await selectBot.click()
  await expect(full).toBeVisible()
  await expect(partial).toBeVisible()
  const source = history.getByRole('button', { name: '回复你： 请返回 Bot 正常回复' })
  await source.focus()
  await source.press('Enter')
  await expect(history.getByRole('article', { name: '你', exact: true }).first()).toBeFocused()
  await expect(
    workbench.get(`/api/v1/bots/${botID}/conversations/${original}/messages`)
  ).resolves.toMatchObject({
    messages: [
      { role: 'user', body: '请返回 Bot 正常回复' },
      {
        role: 'assistant',
        state: 'completed',
        body: expect.stringContaining('ACP 测试回复'),
        source: { summary: '请返回 Bot 正常回复' }
      },
      { role: 'user', body: '只测试中断：Bot 应保存部分回复' },
      { role: 'assistant', state: 'interrupted', body: expect.stringContaining('ACP 测试部分回复') }
    ]
  })
})

test('用户引用旧回复仍生成独立的新消息来源，取消引用不清除草稿', async ({
  page,
  workbench
}, info) => {
  const name = '引用测试 Bot'
  const botID = await workbench.createBot(name, 'codex')
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const composer = history.getByRole('textbox', { name: '消息内容' })
  const send = history.getByRole('button', { name: '发送消息' })
  await composer.fill('请给出最初的建议')
  await send.click()
  const reply = history.getByRole('article', { name, exact: true }).first()
  await expect(reply.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  const quote = reply.getByRole('button', { name: '引用回复' })
  await expect(quote).toBeVisible()
  await composer.fill('请把那条建议改写得更简短')
  await quote.focus()
  await quote.press('Enter')
  await expect(composer).toBeFocused()
  const removeQuote = history.getByRole('button', { name: '取消引用' })
  await page.screenshot({ path: info.outputPath('bot-quote-draft.png'), animations: 'disabled' })
  await removeQuote.click()
  await expect(composer).toHaveValue('请把那条建议改写得更简短')
  await quote.focus()
  await quote.press('Enter')
  await send.click()
  await expect(removeQuote).toBeHidden()
  await expect(
    history.getByRole('button', { name: '回复你： 请把那条建议改写得更简短' })
  ).toBeVisible()
  await expect(composer).toBeEditable()
  const [thread] = await workbench.get(`/api/v1/bots/${botID}/conversations`)
  const { messages } = await workbench.get(
    `/api/v1/bots/${botID}/conversations/${thread.id}/messages`
  )
  expect(messages[2].quote).toMatchObject({ id: messages[1].id, author: name })
  expect(messages[3].source.id).toBe(messages[2].id)
})

test('后台压缩让 Bot 读到早期约束，历史仍显示用户原文', async ({ page, workbench }) => {
  const name = '上下文测试 Bot'
  const botID = await workbench.createBot(name, 'codex')
  const first = '早期背景介绍\n全文必须保留原始单位'
  for (let index = 0; index <= 10; index++) {
    const response = await fetch(`${workbench.url}/api/v1/bots/${botID}/chat`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        id: randomUUID(),
        conversationId: '',
        text: index === 0 ? first : `补充近期正文 ${index}`
      }),
      signal: AbortSignal.timeout(5000)
    })
    expect(response.status, await response.text()).toBe(200)
  }
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  await history.getByRole('textbox', { name: '消息内容' }).fill('请核对后台摘要')
  await history.getByRole('button', { name: '发送消息' }).click()
  await expect(history.getByText('已读取早期约束', { exact: true })).toBeVisible()
  await expect(history.getByRole('textbox', { name: '消息内容' })).toBeEditable()
  await expect(history.getByText('较早公开消息的压缩摘录')).toHaveCount(0)
  await history.getByRole('button', { name: '更早的消息' }).click()
  await expect(
    history.getByRole('article', { name: '你', exact: true }).getByText(first, { exact: true })
  ).toBeVisible()
})

test('Bot 消息滚动保留跨页引用和两条会话各自的位置', async ({ page, workbench }, info) => {
  const name = '滚动验证助手'
  const bot = await workbench.createBot(name, 'codex')
  const resource = `${workbench.url}/api/v1/bots/${bot}`

  /** 用真实 Go 入口建立内容足够滚动的独立会话。
   * @param {string} label 用于区别两条会话的正文前缀。
   * @param {number} rounds 要保存的回复轮数。
   * @param {number | undefined} quoteIndex 最后一轮要引用的旧消息序号。
   * @returns {Promise<{ ordinal: number }>} 已保存会话。
   */
  async function seed(label, rounds, quoteIndex) {
    const created = await fetch(`${resource}/conversations`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ requestId: randomUUID() })
    })
    expect(created.ok).toBe(true)
    const conversation = await created.json()
    const ids = Array.from({ length: rounds }, () => randomUUID())
    for (const [index, id] of ids.entries()) {
      const reply = await fetch(`${resource}/chat`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          id,
          conversationId: conversation.id,
          text: `${label} ${index + 1}\n${'这行用于验证滚动位置。\n'.repeat(14)}`,
          quotedMessageId:
            index === rounds - 1 && quoteIndex !== undefined ? ids[quoteIndex] + ':user' : undefined
        }),
        signal: AbortSignal.timeout(8000)
      })
      expect(reply.status, await reply.text()).toBe(200)
    }
    return conversation
  }

  const a = await seed('会话甲', 14, 3)
  const b = await seed('会话乙', 4, undefined)
  await page.goto(workbench.url)
  await page.getByRole('button', { name, exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const viewport = history.getByRole('region', { name: '消息正文' })
  const picker = history.getByRole('combobox', { name: '选择历史会话' })
  const older = history.getByRole('button', { name: '更早的消息' })
  const newer = history.getByRole('button', { name: '较新的消息' })
  const toEnd = history.getByRole('button', { name: '返回本页底部' })
  /** 读取正文当前距页首的 CSS 像素数。 */
  const position = () => viewport.evaluate((element) => element.scrollTop)
  /** 使用原生视口设置一个可精确复测的阅读坐标。
   * @param {number} top CSS 像素偏移。
   */
  async function moveWithinPage(top) {
    await viewport.evaluate((element, offset) => {
      element.dispatchEvent(new WheelEvent('wheel'))
      element.scrollTop = offset
    }, top)
    await expect.poll(position).toBe(top)
  }
  /** 使用同一 Bot 的原生会话选项切换。
   * @param {{ ordinal: number }} conversation 目标会话目录项。
   */
  async function select(conversation) {
    await picker.click()
    await page
      .getByRole('option', { name: `对话 ${conversation.ordinal + 1}`, exact: true })
      .click()
    await expect(picker).toHaveText(`对话 ${conversation.ordinal + 1}`)
  }

  await expect(picker).toHaveText(`对话 ${b.ordinal + 1}`)
  await viewport.press('Home')
  await expect.poll(position).toBe(0)
  await moveWithinPage(240)
  await expect(toEnd).toBeVisible()
  const bPosition = await position()

  await select(a)
  await older.click()
  await expect(newer).toBeVisible()
  await expect.poll(position).toBe(0)
  await newer.click()
  await expect(newer).toHaveCount(0)
  await expect(history.getByText(/会话甲 14/).first()).toBeVisible()
  await history.getByRole('button', { name: /回复你：\s*会话甲 4/ }).click()
  const cited = history
    .getByRole('article', { name: '你', exact: true })
    .filter({ hasText: '会话甲 4' })
  await expect(cited).toBeFocused()
  await expect(cited).toBeInViewport()
  await expect(newer).toBeVisible()
  await moveWithinPage(180)
  const aPosition = await position()

  await select(b)
  await expect(newer).toHaveCount(0)
  await expect.poll(async () => Math.abs((await position()) - bPosition)).toBeLessThan(4)
  await toEnd.click()
  await expect
    .poll(() => viewport.evaluate((el) => el.scrollHeight - el.clientHeight - el.scrollTop))
    .toBeLessThan(4)

  await select(a)
  await expect(newer).toBeVisible()
  await expect(cited).toHaveCount(1)
  await expect.poll(async () => Math.abs((await position()) - aPosition)).toBeLessThan(4)
  await page.screenshot({ path: info.outputPath('bot-history-scroll.png'), animations: 'disabled' })
})

test('Bot 用官方代码块渲染、复制并保留 Markdown 清理边界', async ({
  page,
  context,
  workbench
}, info) => {
  const bot = '代码展示助手'
  await workbench.createBot(bot, 'codex')
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: workbench.url })
  await page.goto(workbench.url)
  const selectBot = page.getByRole('button', { name: bot, exact: true })
  await selectBot.click()
  const chat = page.getByRole('region', { name: '历史对话' })
  await chat.getByRole('textbox', { name: '消息内容' }).fill('验证代码块与 Markdown 格式')
  await chat.getByRole('button', { name: '发送消息' }).click()
  const reply = chat.getByRole('article', { name: bot, exact: true })
  const nestedCode = reply.locator('blockquote pre')
  const source = 'const subject: string = "<demo>"'
  await expect(nestedCode).toHaveText(source)
  await expect(nestedCode.getByText('const', { exact: true })).toBeVisible()
  await expect(nestedCode).toHaveAttribute('data-numbered', 'true')
  await expect(reply.getByText('<keep-as-text>', { exact: true })).toBeVisible()
  await expect(reply.getByRole('link', { name: '文档' })).toHaveAttribute('target', '_blank')
  await expect(reply.getByRole('link', { name: '文档' })).toHaveAttribute(
    'rel',
    'noopener noreferrer'
  )
  await expect(reply.getByText('原文', { exact: true })).toHaveAttribute('title', '提示')
  await expect(reply.locator('.fixture-style')).toHaveCount(0)
  await expect(reply.getByRole('img', { name: '外部图片' })).toHaveCount(0)

  await reply.getByRole('button', { name: '复制代码' }).first().click()
  await expect(reply.getByRole('button', { name: '已复制代码' })).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(source + '\n')
  await page.screenshot({ path: info.outputPath('bot-code-block.png'), animations: 'disabled' })

  const keyword = nestedCode.getByText('const', { exact: true })
  const previousColor = await keyword.evaluate((element) => getComputedStyle(element).color)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  const mode = (await page.locator('html').getAttribute('data-mode')) === 'light' ? 'dark' : 'light'
  await settings
    .getByRole('button', { name: mode === 'light' ? '浅色' : '深色', exact: true })
    .click()
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(page.locator('html')).toHaveAttribute('data-mode', mode)
  await expect(keyword).not.toHaveCSS('color', previousColor)
  await page.screenshot({
    path: info.outputPath('bot-code-block-blue.png'),
    animations: 'disabled'
  })

  await page.reload()
  await selectBot.click()
  await expect(nestedCode).toHaveText(source)
  await expect(keyword).toBeVisible()
})

test('Agent 独立会话使用已保存的模型，支持图标停止与重启读回', async ({
  page,
  workbench
}, info) => {
  const prefs = await fetch(workbench.url + '/api/v1/settings/ai?provider=claude', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      mode: 'acp',
      version: 0,
      preferences: { model: 'fixture-pro', effort: 'high' }
    })
  })
  expect(prefs.status, await prefs.text()).toBe(200)

  await page.goto(workbench.url)
  const openAgent = page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Agent 工作台', exact: true })
  await openAgent.click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('combobox', { name: 'CLI 连接', exact: true }).click()
  await page.getByRole('option', { name: 'Claude Code', exact: true }).click()
  await agent.getByRole('button', { name: '新建对话', exact: true }).click()
  const composer = agent.getByRole('textbox', { name: 'Agent 消息内容', exact: true })
  const full = agent.getByRole('heading', { name: 'ACP 测试回复 · claude', exact: true })
  const partial = agent.getByRole('heading', { name: 'ACP 测试部分回复 · claude', exact: true })

  await checkComposerKeyboard(composer, '请返回 Agent 正常任务回复')
  await composer.press('Enter')
  await expect(full).toBeVisible()
  await expect(agent.getByText('模型 fixture-pro，等级 high', { exact: true })).toBeVisible()
  await expect(agent.getByRole('button', { name: '发送', exact: true })).toBeVisible()
  await checkComposerLayout(composer)

  await composer.fill('只测试中断：Agent 应保存部分回复')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(partial).toBeVisible()
  const stop = agent.getByRole('button', { name: '停止', exact: true })
  await expect(stop.locator('svg')).toBeVisible()
  await expect(stop).toHaveText('')
  await agent.locator('[data-conversation-composer]:visible').screenshot({
    path: info.outputPath('agent-chat-stop-icon.png'),
    animations: 'disabled'
  })
  const stopped = page.waitForResponse(
    (response) => response.url().includes('/agent/turns/') && response.url().endsWith('/stop')
  )
  await stop.click()
  expect((await stopped).status()).toBe(202)
  await expect(agent.getByText('已中断', { exact: true })).toBeVisible()
  expect(await workbench.acpEvents()).toContain('"provider":"claude","method":"session/cancel"')
  await page.getByRole('button', { name: '代理对话历史', exact: true }).click()
  await page
    .getByRole('dialog', { name: '代理对话历史' })
    .getByRole('button', { name: '请返回 Agent 正常任务回复', exact: true })
    .click()
  await expect(
    page
      .getByRole('dialog', { name: '请返回 Agent 正常任务回复' })
      .getByText('已中断', { exact: true })
  ).toBeVisible()

  const sessions = await workbench.get('/api/v1/agent/sessions')
  expect(sessions).toHaveLength(1)
  expect(sessions[0].provider).toBe('claude')
  await workbench.restart()
  await page.goto(workbench.url)
  await openAgent.click()
  await expect(full).toBeVisible()
  await expect(partial).toBeVisible()
  await expect(
    workbench.get(`/api/v1/agent/sessions/${sessions[0].id}/turns`)
  ).resolves.toMatchObject([
    { state: 'completed', reply: expect.stringContaining('ACP 测试回复') },
    { state: 'interrupted', reply: expect.stringContaining('ACP 测试部分回复') }
  ])
  await expect(workbench.get('/api/v1/bots')).resolves.toMatchObject({ catalog: [] })
})
