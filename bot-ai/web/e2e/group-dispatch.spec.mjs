import { randomUUID } from 'node:crypto'
import { writeFile } from 'node:fs/promises'
import { expect, test } from './workbench.mjs'

/** 建立隔离的研究成员、写作成员和实际群聊。
 * @param {object} workbench 当前测试的 Go 实例。
 * @param {string} writerProvider 写作成员使用的连接品牌。
 * @returns {Promise<{writer: string, group: string}>} 可接力的群 ID 与写作成员 ID。
 */
async function createRelayGroup(workbench, writerProvider = 'claude') {
  const research = await workbench.createBot('研究助手', 'codex', '收集资料与竞品对比')
  const writer = await workbench.createBot('写作伙伴', writerProvider, '撰写产品文案')
  const response = await fetch(workbench.url + '/api/v1/bots', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      kind: 'group',
      name: '产品研究群',
      provider: 'codex',
      avatar: 'research',
      members: [research, writer],
      instructions: '',
      directory: ''
    })
  })
  expect(response.status, await response.text()).toBe(204)
  const view = await workbench.get('/api/v1/bots')
  return { writer, group: view.catalog.find((entry) => entry.name === '产品研究群').id }
}

test('自动接力等待忙碌成员，使用上游结果且所有回复引用原文', async ({ page, workbench }, info) => {
  await page.emulateMedia({ colorScheme: 'dark' })
  const { writer, group } = await createRelayGroup(workbench)
  const occupiedId = randomUUID()
  const held = await fetch(workbench.url + `/api/v1/bots/${writer}/chat`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id: occupiedId, text: '占用测试写作成员' }),
    signal: AbortSignal.timeout(20_000)
  })
  expect(held.status).toBe(200)
  const heldCompletion = held.text()
  try {
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '产品研究群', exact: true }).click()
    const history = page.getByRole('region', { name: '历史对话' })
    const input = history.getByRole('textbox', { name: '消息内容' })
    const send = history.getByRole('button', { name: '发送消息' })
    const prompt = '先对比竞品，再写一段产品文案'
    await input.fill(prompt)
    await send.click()
    await expect(history.getByText('写作伙伴忙碌 · 已排队')).toBeVisible()
    const dispatch = history.getByRole('region', { name: '群负责人分配' })
    await expect(dispatch.getByText('已安排接力')).toBeVisible()
    const stopGroup = history.getByRole('button', { name: '停止整轮执行', exact: true })
    await expect(stopGroup.locator('[data-bot-icon="action-stop"]')).toBeVisible()
    await expect(stopGroup).toHaveText('')
    await dispatch.getByRole('button', { name: '分配说明' }).click()
    await expect(dispatch.getByRole('listitem')).toHaveCount(2)
    await expect(history.getByText('实测对比结论：产品甲交付用时更短。')).toBeVisible()
    await page.screenshot({
      path: info.outputPath('group-relay-queued.png'),
      animations: 'disabled'
    })

    await input.fill('请继续调研下一组竞品')
    await send.click()
    const queued = history.getByRole('article', { name: '你' }).filter({
      hasText: '请继续调研下一组竞品'
    })
    await expect(queued.getByText('已排队', { exact: true })).toBeVisible()
    await queued.getByRole('button', { name: '取消排队' }).click()
    await expect(queued).toHaveCount(0)
    const stop = await fetch(
      workbench.url + `/api/v1/bots/${writer}/chat/replies/${occupiedId}:assistant/stop`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}'
      }
    )
    expect(stop.status, await stop.text()).toBe(202)
    await expect(history.getByText('已依据实测结论整理文案。')).toBeVisible()
    await expect(history.getByText('接续研究助手的结果')).toBeVisible()
    await expect(
      history.getByRole('button', { name: '回复你： ' + prompt, exact: true })
    ).toHaveCount(2)
    await expect(
      history.getByRole('region', { name: '群负责人交付核对' }).getByText('本轮已完成')
    ).toBeVisible()
    const [thread] = await workbench.get(`/api/v1/bots/${group}/conversations`)
    const { messages } = await workbench.get(
      `/api/v1/bots/${group}/conversations/${thread.id}/messages`
    )
    expect(messages).toHaveLength(3)
    expect(messages[2].source.id).toBe(messages[0].id)
    expect(messages[0].dispatch.phase).toBe('complete')
    await page.screenshot({
      path: info.outputPath('group-relay-complete.png'),
      animations: 'disabled'
    })
    const writerReply = history.getByRole('article', { name: '写作伙伴', exact: true })
    await writerReply.getByRole('button', { name: '重新处理' }).click()
    await expect(history.getByText('本次重处理已完成')).toBeVisible()
    await expect(history.getByText('已依据实测结论整理文案。')).toHaveCount(2)
    const retried = await workbench.get(`/api/v1/bots/${group}/conversations/${thread.id}/messages`)
    expect(retried.messages).toHaveLength(4)
    expect(retried.messages[3].source.id).toBe(messages[0].id)
    expect(retried.messages[3].retryOf).toBe(messages[2].id)
    expect(retried.messages[0].dispatch.steps).toHaveLength(2)
  } finally {
    await fetch(
      workbench.url + `/api/v1/bots/${writer}/chat/replies/${occupiedId}:assistant/stop`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}'
      }
    ).catch(() => undefined)
    await heldCompletion.catch(() => undefined)
  }
})

test('接力目标不可用时保留上游，能从交接处重新安排', async ({ page, workbench }) => {
  await createRelayGroup(workbench, 'antigravity')
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const text = '先对比竞品，再写一段产品文案'
  await history.getByRole('textbox', { name: '消息内容' }).fill(text)
  await history.getByRole('button', { name: '发送消息' }).click()
  await expect(history.getByText('实测对比结论：产品甲交付用时更短。')).toBeVisible()
  await expect(history.getByText('写作伙伴暂不可用')).toBeVisible()
  await expect(history.getByRole('region', { name: '群负责人交付核对' })).toContainText(
    '需要重新安排'
  )
  await history.getByRole('button', { name: '请负责人重新安排' }).click()
  await expect(history.getByRole('textbox', { name: '消息内容' })).toHaveAttribute('readonly', '')
  await expect(history.getByRole('article', { name: '你', exact: true })).toContainText(text)
  await expect(history.getByRole('button', { name: '取消重新分配' })).toBeVisible()
})

test('交付核对发现目标未满足时保存结果并进入重新安排', async ({ page, workbench }) => {
  await createRelayGroup(workbench)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  await history.getByRole('textbox', { name: '消息内容' }).fill('对比竞品，用于核对不完整的目标')
  await history.getByRole('button', { name: '发送消息' }).click()
  await expect(history.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  const conclusion = history.getByRole('region', { name: '群负责人交付核对' })
  await expect(conclusion.getByText('需要重新安排', { exact: true })).toBeVisible()
  await expect(conclusion.getByText('交付结果尚未满足本轮要求，已有结果已保留。')).toBeVisible()
  await expect(conclusion.getByRole('button', { name: '重新分配', exact: true })).toBeVisible()
})

test('群负责人用模型聊天、收集目标，并根据前文把任务交给成员', async ({ page, workbench }) => {
  const { group } = await createRelayGroup(workbench)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const input = history.getByRole('textbox', { name: '消息内容' })
  const send = history.getByRole('button', { name: '发送消息' })
  const dispatch = history.getByRole('region', { name: '群负责人分配' })

  await input.fill('你们是不是很厉害？')
  await send.click()
  await expect(dispatch.getByText('得看你想做什么。我们可以先聊聊你的想法。')).toBeVisible()

  await input.fill('你们可以帮我做什么事情啊')
  await send.click()
  await expect(dispatch.getByText('研究助手，可以收集资料与竞品对比')).toBeVisible()
  await expect(dispatch.getByText('写作伙伴，可以撰写产品文案')).toBeVisible()

  await input.fill('请帮我处理一下')
  await send.click()
  await expect(dispatch.getByText('请补充目标', { exact: true })).toBeVisible()
  await expect(dispatch.getByText('你想先做竞品对比，还是准备一份产品文案？')).toBeVisible()
  await expect(dispatch.getByText('需要指定成员', { exact: true })).toHaveCount(0)
  await expect(history.getByRole('button', { name: '@ 指定成员' })).toHaveCount(0)

  await expect
    .poll(async () => {
      const [thread] = await workbench.get(`/api/v1/bots/${group}/conversations`)
      const { messages } = await workbench.get(
        `/api/v1/bots/${group}/conversations/${thread.id}/messages`
      )
      return messages.map(({ dispatch }) => dispatch?.phase)
    })
    .toEqual(['answered', 'answered', 'needs-goal'])

  await page.reload()
  await expect(dispatch.getByText('研究助手，可以收集资料与竞品对比')).toBeVisible()
  await input.fill('先做前者吧')
  await send.click()
  await expect(history.getByRole('article', { name: '研究助手', exact: true })).toBeVisible()
  await expect(
    history.getByRole('region', { name: '群负责人交付核对' }).getByText('本轮已完成')
  ).toBeVisible()
})

test('群消息立即进入对话，未确认时保留气泡和下一条草稿并原样重试', async ({ page, workbench }) => {
  const { group } = await createRelayGroup(workbench)
  const path = `/api/v2/bots/${group}/chat`
  const finishFirst = Promise.withResolvers()
  let first = true
  await page.route('**' + path, async (route) => {
    if (first) {
      first = false
      await finishFirst.promise
      await route.abort('failed')
    } else {
      await route.fallback()
    }
  })

  await page.goto(workbench.url)
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const input = history.getByRole('textbox', { name: '消息内容' })
  const original = '你们是不是很厉害？'
  const message = history.getByRole('article', { name: '你' }).filter({ hasText: original })
  const draft = '这条留在输入框里'
  const firstRequest = page.waitForRequest((request) => new URL(request.url()).pathname === path)
  await input.fill(original)
  await input.press('Enter')
  try {
    await expect(message.getByText('发送中…', { exact: true })).toBeVisible()
    await expect(input).toHaveValue('')
    await expect(input).toBeEditable()
    await input.fill(draft)
  } finally {
    finishFirst.resolve()
  }
  const { id } = (await firstRequest).postDataJSON()
  await expect(message.getByText('待重试', { exact: true })).toBeVisible()
  await expect(input).toHaveValue(draft)
  const retryRequest = page.waitForRequest((request) => new URL(request.url()).pathname === path)
  await history.getByRole('button', { name: '继续发送' }).click()
  expect((await retryRequest).postDataJSON()).toMatchObject({ id, text: original })
  await expect(history.getByText('得看你想做什么。我们可以先聊聊你的想法。')).toBeVisible()
  await expect(message).toHaveCount(1)
  await expect(message.getByText('待重试', { exact: true })).toHaveCount(0)
  await expect(input).toHaveValue(draft)
  const [thread] = await workbench.get(`/api/v1/bots/${group}/conversations`)
  const { messages } = await workbench.get(
    `/api/v1/bots/${group}/conversations/${thread.id}/messages`
  )
  expect(messages.map(({ id }) => id)).toEqual([id + ':user'])
})

test('待指定成员可重新分配，仍使用原始用户消息', async ({ page, workbench }, info) => {
  await page.emulateMedia({ colorScheme: 'light' })
  const { group } = await createRelayGroup(workbench)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置' })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  const light = settings.getByRole('button', { name: '浅色', exact: true })
  await light.click()
  await expect(light).toHaveAttribute('aria-pressed', 'true')
  await page
    .locator('[data-global-navigation]')
    .getByRole('button', { name: 'Bot', exact: true })
    .click()
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const input = history.getByRole('textbox', { name: '消息内容' })
  const send = history.getByRole('button', { name: '发送消息' })
  const prompt = '先调研竞品，再写文案，最后继续调研'
  await input.fill(prompt)
  await send.click()
  await expect(history.getByText('需要指定成员', { exact: true })).toBeVisible()
  await history.getByRole('button', { name: '@ 指定成员' }).click()
  await history.getByRole('option', { name: '研究助手', exact: true }).click()
  await send.click()
  await expect(
    history.getByRole('region', { name: '群负责人交付核对' }).getByText('本轮已完成')
  ).toBeVisible()
  const [thread] = await workbench.get(`/api/v1/bots/${group}/conversations`)
  const { messages } = await workbench.get(
    `/api/v1/bots/${group}/conversations/${thread.id}/messages`
  )
  expect(messages).toHaveLength(2)
  expect(messages[0].body).toBe(prompt)
  expect(messages[1].source.id).toBe(messages[0].id)
  await expect(history.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await page.screenshot({
    path: info.outputPath('group-reassigned-light.png'),
    animations: 'disabled'
  })
})

test('群聊不同成员可以并行处理各自的原消息', async ({ page, workbench }, info) => {
  const { group } = await createRelayGroup(workbench)
  await page.addInitScript(() => localStorage.setItem('yqm-bot.web.color-mode', 'light'))
  await page.goto(workbench.url)
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const input = history.getByRole('textbox', { name: '消息内容' })
  const send = history.getByRole('button', { name: '发送消息' })
  const select = history.getByRole('button', { name: '@ 选择成员' })
  await select.click()
  await history.getByRole('option', { name: '写作伙伴', exact: true }).click()
  await input.fill('验证 Agent 执行过程')
  await send.click()
  const writer = history.getByRole('article', { name: '写作伙伴', exact: true })
  const stopWriter = writer.getByRole('button', { name: '停止 写作伙伴 的回复' })
  await expect(
    history.getByRole('article', { name: '你' }).getByText('验证 Agent 执行过程')
  ).toBeVisible()
  await expect(stopWriter).toHaveCount(0)
  // 指定成员受理后，用已持久化的自然回执替换短暂的等待动画。
  const thinking = history.getByRole('status').filter({ hasText: '我先看看这条消息里的要求。' })
  await expect(thinking).toHaveCount(1)

  await select.click()
  await history.getByRole('option', { name: '研究助手', exact: true }).click()
  await input.fill('并行调研第二条消息')
  await send.click()
  const answer = history.getByRole('article', { name: '研究助手', exact: true })
  await expect(answer.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await expect(answer.getByRole('button', { name: /回复你.*并行调研第二条消息/ })).toBeVisible()
  await expect(thinking).toHaveCount(1)
  await expect(stopWriter).toHaveCount(0)
  await writeFile(workbench.eventsPath + '.agent-timeline.start', '')
  await expect(stopWriter.locator('[data-bot-icon="action-stop"]')).toBeVisible()
  await expect(stopWriter).toHaveText('')
  await writeFile(workbench.eventsPath + '.agent-timeline.next', '')
  await expect(writer.getByText('读过项目说明 📄，现在检查测试。', { exact: true })).toBeVisible()
  await writer.screenshot({
    path: info.outputPath('group-reply-stop-icon.png'),
    animations: 'disabled'
  })
  await stopWriter.click()
  await expect(writer).toContainText('回复已中断')
  await expect(thinking).toHaveCount(0)
  const [thread] = await workbench.get(`/api/v1/bots/${group}/conversations`)
  const { messages } = await workbench.get(
    `/api/v1/bots/${group}/conversations/${thread.id}/messages`
  )
  expect(messages).toHaveLength(4)
  expect(messages[1].source.id).toBe(messages[0].id)
  expect(messages[3].source.id).toBe(messages[2].id)
})

test('群分工显示后仍能看到一次负责人回执，两位接力成员不重复生成', async ({ page, workbench }) => {
  const { group } = await createRelayGroup(workbench)
  const settings = '/api/v2/settings/ai/feedback-model'
  await expect
    .poll(async () => (await workbench.get(settings + '?provider=codex')).status)
    .not.toBe('discovering')
  const initial = await workbench.get(settings + '?provider=codex')
  const configured = await page.request.put(workbench.url + settings, {
    data: {
      provider: 'codex',
      requestId: randomUUID(),
      expectedConnectionRevision: initial.connectionRevision,
      expectedRevision: initial.revision,
      mode: 'manual',
      modelId: 'fixture-pro'
    }
  })
  expect(configured.status(), await configured.text()).toBe(200)
  await page.goto(workbench.url)
  await expect(page.getByRole('complementary', { name: '轻量模型用量说明' })).toBeVisible()
  await page.getByRole('button', { name: '知道了', exact: true }).click()
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  await chat
    .getByRole('textbox', { name: '消息内容' })
    .fill('先对比竞品，再写一段产品文案，帮我整理')
  const chatURL = workbench.url + '/api/v2/bots/' + group + '/chat'
  const hold = Promise.withResolvers()
  await page.route(
    chatURL,
    async (route) => {
      await hold.promise
      await route.continue()
    },
    { times: 1 }
  )
  try {
    await chat.getByRole('button', { name: '发送消息' }).click()
    await expect(
      chat.getByRole('status').filter({ hasText: '正在等待群负责人回复…' })
    ).toBeVisible()
  } catch (error) {
    hold.resolve()
    throw error
  }
  const sent = page.waitForResponse(chatURL)
  hold.resolve()
  const response = await sent
  expect(response.status()).toBe(200)
  const ack = chat.getByRole('status').filter({ hasText: '收到，我先梳理一下。' })
  await expect(chat.getByRole('region', { name: '群负责人分配' })).toBeVisible()
  await expect(ack).toHaveCount(1)
  await expect(chat.getByText('成员已交付').first()).toBeVisible()
  await expect(ack).toHaveCount(0)
  await expect(chat.getByText('成员已交付', { exact: true })).toHaveCount(2)
  await expect(chat.getByRole('region', { name: '群负责人交付核对' })).toContainText('本轮已完成')
  const [thread] = await workbench.get(`/api/v1/bots/${group}/conversations`)
  const snapshot = await workbench.get(`/api/v2/conversations/bot:${group}:${thread.id}/snapshot`)
  const receipts = snapshot.messages.filter((message) => message.kind === 'ack')
  expect(receipts).toHaveLength(1)
  expect(receipts[0].replyTo).toBe(response.request().postDataJSON().id)
  const calls = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter((e) => e.method === 'session/prompt' && e.model === 'fixture-pro')
  expect(calls.map((e) => e.provider)).toEqual(['codex'])
})
