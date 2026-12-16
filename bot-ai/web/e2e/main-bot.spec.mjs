/** 验证内置主对话使用真实 Go 服务和原生 ACP 授权协议。 */
import { fileURLToPath } from 'node:url'
import { expect, test } from './workbench.mjs'

test('置顶笑脸入口可改名，派发后自动审批并在主对话收回结果', async ({ page, workbench }, info) => {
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
  const entry = sidebar.getByRole('button', { name: 'Bot', exact: true })
  const filters = sidebar.getByRole('group', { name: 'Bot 筛选' })
  const all = filters.getByRole('button', { name: /^全部/ })
  await expect(entry.locator('..').locator('.profile-face')).toBeVisible()
  const target = sidebar.getByRole('button', { name, exact: true })
  const filterBox = await filters.boundingBox()
  expect((await entry.boundingBox()).y).toBeGreaterThanOrEqual(filterBox.y + filterBox.height)
  expect((await entry.boundingBox()).y).toBeLessThan((await target.boundingBox()).y)
  await expect(entry.locator('..')).toHaveClass(/bot-list-item/)
  await expect(target.locator('..')).toHaveClass(/bot-list-item/)
  await expect(target.locator('..')).toContainText(/Codex\s*·\s*可用/)
  await expect(entry.locator('..')).toHaveText('Bot')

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
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await expect(main.getByRole('heading', { name: 'Bot', exact: true })).toBeVisible()
  await expect(main.getByRole('combobox', { name: /派发目标|目标会话/ })).toHaveCount(0)

  await sidebar.getByRole('button', { name: 'Bot 更多操作' }).click()
  await page.getByRole('menuitem', { name: '编辑名称' }).click()
  await page.getByRole('textbox', { name: 'Bot 名称' }).fill('工作室助手')
  await page.getByRole('button', { name: '保存名称' }).click()
  await expect(main.getByRole('heading', { name: '工作室助手', exact: true })).toBeVisible()
  await page.reload()
  await sidebar.getByRole('button', { name: '工作室助手', exact: true }).click()
  await expect(main.getByRole('heading', { name: '工作室助手', exact: true })).toBeVisible()
  await sidebar.getByRole('button', { name: 'Bot 更多操作' }).click()
  await page.getByRole('menuitem', { name: '编辑名称' }).click()
  await page.getByRole('textbox', { name: 'Bot 名称' }).fill('Bot')
  await page.getByRole('button', { name: '保存名称' }).click()
  await expect(main.getByRole('heading', { name: 'Bot', exact: true })).toBeVisible()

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

  const composer = main.getByRole('textbox', { name: '给 Bot 发消息' })
  const send = main.getByRole('button', { name: '发送消息', exact: true })
  const sent = page.waitForRequest(
    (request) => request.method() === 'POST' && request.url().endsWith('/main-bot/messages')
  )
  const continueSend = Promise.withResolvers()
  await page.route('**/api/v2/conversations/main-bot/messages', async (route) => {
    if (route.request().method() === 'POST') await continueSend.promise
    await route.fallback()
  })
  await composer.fill('请介绍你自己。')
  await send.click()
  const thinking = main.getByRole('status').filter({ hasText: '正在思考' })
  try {
    await expect(thinking).toBeVisible()
    const dots = thinking.locator('span').filter({ hasText: /^。$/ })
    await expect(dots).toHaveCount(3)
    await expect(dots.first()).toHaveCSS('animation-name', /thinking-dot/)
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await expect(dots.first()).toHaveCSS('animation-name', 'none')
    await page.emulateMedia({ reducedMotion: 'no-preference' })
    await expect(thinking.locator('.profile-face')).toHaveCSS('width', '16px')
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
  await expect(
    main.getByRole('article', { name: 'Bot', exact: true }).locator('.profile-face')
  ).toHaveCSS('width', '40px')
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
  await expect(task.getByText(/Bot 已提交允许/)).toBeVisible()
  await expect(main).not.toContainText('自动审批')
  await expect(entry.locator('..')).toHaveText(/^[\s]*Bot\s*任务已完成，结果和审批记录见下方。\s*$/)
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
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await main
    .getByRole('textbox', { name: '给 Bot 发消息' })
    .fill(`让${name} 只测试中断：等待主 Bot 停止。`)
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  const reply = main.getByRole('article', { name: 'Bot', exact: true })
  const stop = reply.getByRole('button', { name: '停止任务', exact: true })
  await expect(stop.locator('[data-bot-icon="action-stop"]')).toBeVisible()
  await expect(stop).toHaveText('')
  await stop.click()
  await expect(reply.getByText('任务已停止，已取得的结果仍可查看。')).toBeVisible()
})

test('主 Bot 在窄屏和两套主题下维持置顶且切换外观保留输入', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  const sidebar = page.getByRole('complementary', { name: '我的 Bot' })
  const entry = sidebar.getByRole('button', { name: 'Bot', exact: true })
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  const root = page.locator('html')
  await expect(main.getByRole('button', { name: '新建 Bot', exact: true })).toBeVisible()
  await expect(root).toHaveAttribute('data-theme', 'violet')
  await expect(root).toHaveAttribute('data-mode', 'dark')
  const smile = entry.locator('..').locator('.profile-face')
  const menuSmile = page.getByRole('button', { name: '个人菜单' }).locator('.face-base')
  await expect(smile).toHaveCSS('width', '40px')
  await expect
    .poll(() =>
      smile
        .locator('.eye-left')
        .evaluate((eye) => eye.getAnimations()[0]?.effect?.getTiming().iterations)
    )
    .toBe(Infinity)
  const smileColor = await menuSmile.evaluate((face) => getComputedStyle(face).backgroundColor)
  await expect(smile.locator('.face-base')).toHaveCSS('background-color', smileColor)
  await entry.hover()
  await expect
    .poll(() => smile.evaluate((face) => face.getAnimations()[0]?.effect?.getTiming().duration))
    .toBe(240)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect.poll(() => smile.evaluate((face) => face.getAnimations().length)).toBe(0)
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
  const lightSmileColor = await menuSmile.evaluate((face) => getComputedStyle(face).backgroundColor)
  expect(lightSmileColor).not.toBe(smileColor)
  await expect(smile.locator('.face-base')).toHaveCSS('background-color', lightSmileColor)
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(entry.locator('..').locator('.profile-face')).toBeVisible()
  await entry.click()
  await expect(sidebar).toBeHidden()
  await expect(input).toHaveValue('保留未发送的任务要求')
  await main.getByRole('button', { name: '模型与思考等级' }).click()
  await expect(page.getByRole('dialog', { name: '模型与思考等级' })).toBeVisible()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: '展开 Bot 侧栏' }).click()
  await expect(entry).toHaveAttribute('aria-current', 'true')
})

test('v2 缺资料先追问，同一请求只保存一次，补交文档后继续原任务', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const base = workbench.url + '/api/v2/conversations/main-bot'
  const data = { requestId: crypto.randomUUID(), text: '请帮我分析这份文档' }
  const original = await page.request.post(base + '/messages', { data })
  expect(original.status()).toBe(202)
  const result = await original.json()
  expect(result.task.reason).toBe('material')
  expect(result.messages).toHaveLength(2)
  const replay = await page.request.post(base + '/messages', { data })
  expect(await replay.json()).toEqual(result)
  expect(
    (
      await page.request.post(base + '/messages', { data: { ...data, text: '换一个问题' } })
    ).status()
  ).toBe(409)
  await expect(main.getByText('可以，把文档发给我吧。', { exact: false })).toBeVisible()
  await main.getByLabel('选择文本资料').setInputFiles({
    name: '需求.md',
    mimeType: 'text/markdown',
    buffer: Buffer.from('需求一：支持按名称查找。')
  })
  await expect(main.getByText('需求.md', { exact: false })).toBeVisible()
  const accepted = page.waitForResponse(
    (r) => r.url() === base + '/messages' && r.request().method() === 'POST'
  )
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  const response = await accepted
  expect(response.status(), await response.text()).toBe(202)
  expect((await response.json()).task.taskId).toBe(result.task.taskId)
  await expect
    .poll(
      async () =>
        (
          await (
            await page.request.get(workbench.url + '/api/v2/tasks/' + result.task.taskId)
          ).json()
        ).phase
    )
    .toBe('succeeded')
  await page.reload()
  const snapshot = await (await page.request.get(base + '/snapshot')).json()
  expect(snapshot.messages.filter((m) => m.text === data.text)).toHaveLength(1)
  expect(snapshot.messages.filter((m) => m.kind === 'final')).toHaveLength(1)
})

test('v2 多任务歧义只追问，停止校验运行和版本，重放沿用原回执', async ({ page, workbench }) => {
  const base = workbench.url + '/api/v2/conversations/main-bot'
  const tasks = []
  for (const text of ['分析这个文档', '检查这份文档']) {
    const response = await page.request.post(base + '/messages', {
      data: { requestId: crypto.randomUUID(), text }
    })
    expect(response.status()).toBe(202)
    tasks.push((await response.json()).task)
  }
  const choose = await page.request.post(base + '/messages', {
    data: { requestId: crypto.randomUUID(), text: '先停一下' }
  })
  expect((await choose.json()).messages.at(-1).text).toContain('选择')
  for (const task of tasks) {
    const path = workbench.url + '/api/v2/tasks/' + task.taskId + '/actions'
    const data = {
      requestId: crypto.randomUUID(),
      action: 'stop',
      expectedTaskVersion: task.taskVersion,
      runId: task.runId
    }
    const stale = await page.request.post(path, { data: { ...data, runId: crypto.randomUUID() } })
    expect(stale.status()).toBe(409)
    const stopped = await page.request.post(path, { data })
    const result = await stopped.json()
    expect(result.task.phase).toBe('cancelled')
    expect(await (await page.request.post(path, { data })).json()).toEqual(result)
  }
})

test('回复偏好跨刷新保存，简洁回执先于慢任务结束显示', async ({ page, workbench }) => {
  const name = '偏好助手'
  await workbench.createBot(name, 'codex')
  await page.goto(workbench.url)
  const entry = page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
  await entry.click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await main.getByRole('button', { name: '回复偏好' }).click()
  const dialog = page.getByRole('dialog', { name: '回复偏好' })
  await dialog.getByRole('button', { name: '简洁' }).click()
  await dialog.getByRole('button', { name: '保存偏好' }).click()
  await expect(dialog).toBeHidden()
  await page.reload()
  await entry.click()
  await main
    .getByRole('textbox', { name: '给 Bot 发消息' })
    .fill('让' + name + ' 只测试中断：等待主 Bot 停止。')
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  await expect(main.getByText('收到，我来处理。', { exact: true })).toBeVisible()
  await main.getByRole('button', { name: '停止任务', exact: true }).click()
  await expect(main.getByText('任务已停止，已取得的结果仍可查看。')).toBeVisible()
})

test('主 Bot 通过受限连接读取原始图片，图片内容不进入公开任务', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await main
    .getByLabel('选择文本资料或图片')
    .setInputFiles(
      fileURLToPath(new URL('../src/assets/bot/portraits/researcher.png', import.meta.url))
    )
  await expect(main.getByText('researcher.png', { exact: false })).toBeVisible()
  await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('请检查这张图')
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  await expect(main.getByText('ACP 已收到随本轮发送的 PNG。')).toBeVisible()
  const pageData = await workbench.get('/api/v2/conversations/main-bot/snapshot')
  expect(JSON.stringify(pageData)).not.toContain('iVBOR')
})

test('四个模型席位占满时主 Bot 仍可即时受理、查询和停止', async ({ page, workbench }) => {
  const pending = []
  try {
    for (let i = 0; i < 4; i++) {
      const owner = await workbench.createBot('占用席位' + i, 'codex')
      const id = crypto.randomUUID()
      const response = await fetch(workbench.url + '/api/v2/bots/' + owner + '/chat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id, text: '只测试中断：保持模型席位' }),
        signal: AbortSignal.timeout(25000)
      })
      expect(response.status).toBe(200)
      pending.push({ owner, id, response })
    }
    await page.goto(workbench.url)
    await page
      .getByRole('complementary', { name: '我的 Bot' })
      .getByRole('button', { name: 'Bot', exact: true })
      .click()
    const main = page.getByRole('main', { name: 'Bot 对话' })
    await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('帮我梳理最新需求')
    await main.getByRole('button', { name: '发送消息', exact: true }).click()
    await expect(main.getByText('好的，我先梳理一下你的要求。', { exact: true })).toBeVisible()
    const endpoint = workbench.url + '/api/v2/conversations/main-bot/messages'
    const query = await page.request.post(endpoint, {
      data: { requestId: crypto.randomUUID(), text: '做到哪了' }
    })
    expect((await query.json()).messages.at(-1).text).toContain('帮我梳理最新需求')
    await main.getByRole('button', { name: '停止任务', exact: true }).click()
    await expect(main.getByText('任务已停止，已取得的结果仍可查看。')).toBeVisible()
  } finally {
    await Promise.all(
      pending.map(async ({ id, owner, response }) => {
        await page.request.post(
          workbench.url + '/api/v1/bots/' + owner + '/chat/replies/' + id + ':assistant/stop',
          { data: {} }
        )
        await response.text()
      })
    )
  }
})

test('连续二十次从点击发送到看到资料追问的 P95 小于一秒', async ({ page, workbench }, info) => {
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const timings = []
  for (let i = 0; i < 20; i++) {
    await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('帮我分析这个文档 ' + i)
    const start = performance.now()
    await main.getByRole('button', { name: '发送消息', exact: true }).click()
    await expect(main.getByText('可以，把文档发给我吧。', { exact: false }).nth(i)).toBeVisible()
    timings.push(Math.round(performance.now() - start))
  }
  const p95 = timings.toSorted((a, b) => a - b)[18]
  console.log('Bot v2 资料追问 P95', p95, 'ms')
  await info.attach('receipt-timings.json', {
    body: JSON.stringify({ timings, p95 }),
    contentType: 'application/json'
  })
  expect(p95).toBeLessThan(1000)
})

test('明确选择接收对话后才派发，错误的等待标识不能消费选择', async ({ page, workbench }) => {
  const target = await workbench.createBot('指定接收人', 'codex')
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await main.getByRole('textbox', { name: '给 Bot 发消息' }).fill('@Bot 请整理这份说明')
  await main.getByRole('button', { name: '发送消息', exact: true }).click()
  await expect(main.getByText('请选一个接收任务的对话。确认后我再发送。')).toBeVisible()
  const {
    tasks: [task]
  } = await workbench.get('/api/v2/conversations/main-bot/snapshot')
  expect(task.reason).toBe('target')
  const attempt = await page.request.post(
    workbench.url + '/api/v2/tasks/' + task.taskId + '/actions',
    {
      data: {
        action: 'select_target',
        requestId: crypto.randomUUID(),
        runId: task.runId,
        expectedTaskVersion: task.taskVersion,
        questionId: 'expired',
        target: { kind: 'bot', ownerId: target }
      }
    }
  )
  expect(attempt.status()).toBe(409)
  await main.getByRole('button', { name: '指定接收人', exact: true }).click()
  await expect(main.getByText('任务已完成，结果和审批记录见下方。')).toBeVisible()
  expect((await workbench.get('/api/v2/tasks/' + task.taskId)).steps).toMatchObject([
    { targetId: target, phase: 'succeeded' }
  ])
})
test('接管活动轮次时拒绝重复管理，停止后主对话与原 Bot 均确认退出', async ({ page, workbench }) => {
  const owner = await workbench.createBot('接管目标', 'codex')
  const turnId = crypto.randomUUID()
  const held = await fetch(workbench.url + '/api/v2/bots/' + owner + '/chat', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id: turnId, text: '只测试中断：等待接管' }),
    signal: AbortSignal.timeout(20000)
  })
  expect(held.status).toBe(200)
  const source = await workbench.get('/api/v2/tasks/' + turnId)
  const target = { kind: 'bot', ownerId: owner, conversationId: source.steps[0].conversationId }
  const path = workbench.url + '/api/v2/conversations/main-bot/adoptions'
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  await main.getByRole('button', { name: '接管对话' }).click()
  const response = page.waitForResponse((r) => r.url() === path && r.request().method() === 'POST')
  await page
    .getByRole('dialog', { name: '接管对话' })
    .getByRole('button', { name: /接管目标/ })
    .click()
  const accepted = await response
  expect(accepted.status(), await accepted.text()).toBe(202)
  const data = accepted.request().postDataJSON()
  expect(data).toMatchObject({ turnId, target })
  await expect(main.getByText('已接管这轮对话，会继续跟进原来的任务。')).toBeVisible()
  expect(await workbench.get('/api/v2/conversations/main-bot/adoptions')).toEqual([])
  expect(await (await page.request.post(path, { data })).json()).toEqual(await accepted.json())
  const duplicate = await page.request.post(path, {
    data: { ...data, requestId: crypto.randomUUID() }
  })
  expect(duplicate.status()).toBe(409)
  const task = await workbench.get('/api/v2/tasks/' + data.requestId)
  await expect(main.getByRole('button', { name: '暂停任务' })).toHaveCount(0)
  const stopResponse = page.waitForResponse((r) =>
    r.url().endsWith('/tasks/' + task.taskId + '/actions')
  )
  await main.getByRole('button', { name: '停止任务' }).click()
  const stopped = await stopResponse
  expect(stopped.status(), await stopped.text()).toBe(202)
  await held.text()
  await expect
    .poll(async () => (await workbench.get('/api/v2/tasks/' + task.taskId)).phase)
    .toBe('cancelled')
  expect((await workbench.get('/api/v2/tasks/' + turnId)).phase).toBe('cancelled')
})

test('主对话 @ 可键盘选择并取消，直接回答只显示 Markdown，刷新后保留', async ({
  page,
  workbench
}) => {
  await workbench.createBot('开发伙伴', 'codex')
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  const list = main.getByRole('listbox', { name: '选择 @ 对话' })
  await input.fill('me@example.com')
  await expect(list).toHaveCount(0)
  await input.fill('请核对＠开发')
  await expect(list.getByRole('option', { name: /开发伙伴/ })).toBeVisible()
  await input.press('Enter')
  await expect(input).toHaveValue('请核对')
  await expect(main.getByRole('button', { name: '取消提及' })).toContainText('开发伙伴')
  await main.getByRole('button', { name: '取消提及' }).click()
  await main.getByRole('button', { name: '@ 选择对话' }).click()
  await expect(list.getByRole('option', { name: /添加文档/ })).toBeVisible()
  await input.press('ArrowDown')
  await input.press('Escape')
  await expect(list).toHaveCount(0)
  await expect(input).toHaveValue('请核对')
  await input.fill('请核对@file')
  const chooser = page.waitForEvent('filechooser')
  await list.getByRole('option', { name: /添加文档/ }).click()
  await (await chooser).setFiles([])
  await expect(input).toHaveValue('请核对')
  await input.fill('你会什么啊')
  await input.press('Enter')
  const reply = main.getByRole('article', { name: 'Bot', exact: true })
  await expect(reply.getByRole('listitem')).toHaveCount(2)
  await expect(reply).not.toContainText(/"reply"|"steps"|Warning|classifier billing/)
  const snapshot = await workbench.get('/api/v2/conversations/main-bot/snapshot')
  expect(snapshot.messages.map((m) => m.text)).toEqual([
    '你会什么啊',
    '我可以帮你\n\n- 检查代码\n- 梳理需求'
  ])
  await page.reload()
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await expect(reply.getByRole('listitem')).toHaveCount(2)
})

test('主对话 @ 区分已有和新 Agent、群聊与群成员，选成员后只派到该成员', async ({
  page,
  workbench
}) => {
  const first = await workbench.createBot('写作伙伴', 'codex')
  const second = await workbench.createBot('检查伙伴', 'claude')
  const created = await page.request.post(workbench.url + '/api/v1/bots', {
    data: {
      kind: 'group',
      name: '合作小组',
      provider: 'codex',
      avatar: 'research',
      members: [first, second],
      instructions: '',
      directory: ''
    }
  })
  expect(created.status()).toBe(204)
  const group = (await workbench.get('/api/v1/bots')).catalog.find(
    (item) => item.name === '合作小组'
  )
  const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex', workspaceId: '' }
  })
  expect(session.ok()).toBeTruthy()
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  const list = main.getByRole('listbox', { name: '选择 @ 对话' })
  await input.fill('@')
  await expect(list.getByText('群聊', { exact: true })).toBeVisible()
  await expect(list.getByText('Agent', { exact: true })).toBeVisible()
  await list.getByText('新Agent', { exact: true }).click()
  await expect(main.getByRole('button', { name: '取消提及' })).toContainText('新Agent')
  await main.getByRole('button', { name: '取消提及' }).click()
  await input.fill('@群成员')
  await expect(list.getByRole('option')).toHaveCount(2)
  await list.getByRole('option', { name: /合作小组 · 写作伙伴/ }).click()
  await input.fill('请整理要点')
  const accepted = page.waitForResponse(
    (r) => r.request().method() === 'POST' && r.url().endsWith('/main-bot/messages')
  )
  await input.press('Enter')
  const response = await accepted
  expect(response.ok(), await response.text()).toBeTruthy()
  expect(response.request().postDataJSON().target).toEqual({
    kind: 'group',
    ownerId: group.id,
    memberIds: [first]
  })
  await expect(input).toBeFocused()
  await expect(main.getByRole('region', { name: '合作小组 的任务' })).toContainText('已完成', {
    timeout: 15000
  })
})

test('主 Bot 受理后继续在输入框上方闪烁，首条正文到达才展示回复', async ({
  page,
  workbench
}, info) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto(workbench.url)
  await page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  const message = '我应该怎么用啊？详情说明下？轻量回执私有样本'
  await input.fill(message)
  const accepted = page.waitForResponse(
    (r) => r.request().method() === 'POST' && r.url().endsWith('/main-bot/messages')
  )
  await input.press('Enter')
  expect((await accepted).status()).toBe(202)
  await expect(main.getByRole('article', { name: '你' }).getByText(message)).toBeVisible()
  const thinking = main.getByRole('status').filter({ hasText: '正在思考' })
  await expect(thinking).toHaveCount(1)
  await expect(thinking.locator('.profile-face')).toHaveCSS('width', '16px')
  const dots = thinking.locator('span').filter({ hasText: /^。$/ })
  await expect(dots).toHaveCount(3)
  await expect(dots.first()).toHaveCSS('animation-name', /thinking-dot/)
  await expect(main.getByRole('article', { name: 'Bot', exact: true })).toHaveCount(0)
  await expect(main.getByText('处理中', { exact: true })).toHaveCount(0)
  await expect(main.getByRole('button', { name: '停止任务' })).toBeVisible()
  const row = await thinking.boundingBox()
  const box = await main.locator('[data-conversation-composer]').boundingBox()
  expect(row.y + row.height).toBeLessThan(box.y)
  expect(box.y - row.y - row.height).toBeLessThan(32)
  await page.screenshot({
    path: info.outputPath('main-waiting.png'),
    clip: {
      x: box.x - 12,
      y: row.y - 12,
      width: box.width + 24,
      height: box.y + box.height - row.y + 24
    }
  })
  await expect(main.getByText('正式任务完成', { exact: true })).toBeVisible()
  await expect(thinking).toHaveCount(0)
  await expect(main.getByRole('button', { name: '停止任务' })).toHaveCount(0)
})

test('主 Bot 规划期间刷新后仍有等待行，可以直接停止且不会留下空回复', async ({
  page,
  workbench
}) => {
  await page.goto(workbench.url)
  const entry = page
    .getByRole('complementary', { name: '我的 Bot' })
    .getByRole('button', { name: 'Bot', exact: true })
  await entry.click()
  const main = page.getByRole('main', { name: 'Bot 对话' })
  const input = main.getByRole('textbox', { name: '给 Bot 发消息' })
  const thinking = main.getByRole('status').filter({ hasText: '正在思考' })
  const stop = main.getByRole('button', { name: '停止任务', exact: true })
  await input.fill('只测试中断，等待主对话停止')
  await input.press('Enter')
  await expect(stop).toBeVisible()
  await expect(thinking).toBeVisible()
  await page.reload()
  await entry.click()
  await expect(thinking).toHaveCount(1)
  await expect(main.getByRole('article', { name: 'Bot', exact: true })).toHaveCount(0)
  await stop.click()
  await expect(main.getByText('任务已停止，已取得的结果仍可查看。')).toBeVisible()
  await expect(thinking).toHaveCount(0)
  await expect(stop).toHaveCount(0)
  await expect(input).toBeEditable()
})
