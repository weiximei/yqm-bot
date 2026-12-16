import { writeFile } from 'node:fs/promises'
import { expect, test } from './workbench.mjs'
/** 只对隔离工作台配置夹具型号，核验接入、重放及冲突。
 * @param {object} workbench 当前测试的本机服务。
 * @param {object} page 当前 Chromium 页面。
 * @returns {Promise<object>} 已保存的独立设置。
 */
async function configure(workbench, page) {
  const path = '/api/v2/settings/ai/feedback-model'
  const read = path + '?provider=codex'
  await expect.poll(async () => (await workbench.get(read)).status).not.toBe('discovering')
  const before = await workbench.get(read)
  const data = {
    requestId: crypto.randomUUID(),
    provider: 'codex',
    expectedConnectionRevision: before.connectionRevision,
    expectedRevision: before.revision,
    mode: 'manual',
    modelId: 'fixture-pro'
  }
  const response = await page.request.put(workbench.url + path, { data })
  expect(response.status(), await response.text()).toBe(200)
  const view = await response.json()
  expect(view).toMatchObject({ status: 'ready', effectiveModelId: 'fixture-pro', revision: 1 })
  expect(await (await page.request.put(workbench.url + path, { data })).json()).toEqual(view)
  for (const patch of [{ modelId: 'fixture-default' }, { requestId: crypto.randomUUID() }]) {
    expect(
      (await page.request.put(workbench.url + path, { data: { ...data, ...patch } })).status()
    ).toBe(409)
  }
  return view
}
test('轻量设置独立保存，键盘关闭后重启仍生效', async ({ page, workbench }) => {
  await configure(workbench, page)
  await page.goto(workbench.url + '/?workspace=settings')
  const field = page.getByRole('combobox', { name: '轻量模型', exact: true })
  await expect(field).toHaveText('测试模型 Pro')
  await page.setViewportSize({ width: 540, height: 850 })
  await field.focus()
  await page.keyboard.press('Enter')
  const off = page.getByRole('option', { name: '关闭轻量模型' })
  await expect(off).toBeVisible()
  await page.keyboard.press('End')
  await expect(off).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(field).toHaveText('关闭轻量模型')
  await expect(page.getByText('已关闭额外调用，继续使用本地回复。')).toBeVisible()
  await workbench.restart()
  expect(await workbench.get('/api/v2/settings/ai/feedback-model?provider=codex')).toMatchObject({
    mode: 'off',
    revision: 2
  })
})
test('主对话异步受理仅发布一次，重投不重开表达', async ({ page, workbench }) => {
  await configure(workbench, page)
  const endpoint = '/api/v2/conversations/main-bot'
  const data = {
    requestId: crypto.randomUUID(),
    text: '帮我整理轻量回执私有样本',
    modelSelection: {
      provider: 'codex',
      id: '',
      preferences: { model: 'fixture-default', effort: 'high' }
    }
  }
  const response = await page.request.post(workbench.url + endpoint + '/messages', {
    data,
    headers: { 'X-YQM-Feedback': 'async-v1' }
  })
  expect(response.status()).toBe(202)
  const result = await response.json()
  expect(result.feedback?.messageId).toBe(data.requestId + ':ack')
  expect(
    await (await page.request.post(workbench.url + endpoint + '/messages', { data })).json()
  ).toEqual(result)
  await expect
    .poll(async () => (await workbench.get(endpoint + '/snapshot')).messages.map((m) => m.text))
    .toEqual([data.text, '收到，我先梳理一下。', '正式任务完成'])
  expect(await workbench.get('/api/v1/usage/report?days=7&source=bot&cli=codex')).toMatchObject({
    runs: 1,
    ack: 1,
    inputTokens: 5,
    outputTokens: 4,
    costMicroUsd: null
  })
  const calls = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter((m) => m.method === 'session/prompt')
  expect(calls.map((m) => [m.model, m.effort]).sort()).toEqual([
    ['fixture-default', 'high'],
    ['fixture-pro', 'medium']
  ])
})
test('普通 Bot 从会话事件接回回执，正文到达后收起', async ({ page, workbench }) => {
  await configure(workbench, page)
  await workbench.createBot('回执助手', 'codex')
  await page.goto(workbench.url)
  await expect(page.getByRole('complementary', { name: '轻量模型用量说明' })).toBeVisible()
  await page.getByRole('button', { name: '知道了', exact: true }).click()
  await page.getByRole('button', { name: '回执助手', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  await chat.getByRole('textbox', { name: '消息内容' }).fill('帮我整理轻量回执私有样本')
  await chat.getByRole('button', { name: '发送消息' }).click()
  const ack = chat.getByText('收到，我先梳理一下。', { exact: true })
  await expect(ack).toBeVisible()
  await expect(chat.getByText('正式任务完成', { exact: true })).toBeVisible()
  await expect(ack).toHaveCount(0)

  await chat.getByRole('textbox', { name: '消息内容' }).fill('轻量回执私有样本')
  await chat.getByRole('button', { name: '发送消息' }).click()
  const waiting = chat.getByRole('status').filter({ hasText: '正在思考' })
  await expect(waiting).toBeVisible()
  await expect(chat.getByText('正式任务完成', { exact: true })).toHaveCount(2)
  await expect(waiting).toHaveCount(0)
})

test('Agent 文字轮次共用一次受理反馈，正文独立保存', async ({ page, workbench }) => {
  await configure(workbench, page)
  const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex', workspaceId: '' }
  })
  expect(session.status()).toBe(200)
  await page.goto(workbench.url)
  await page
    .getByRole('navigation', { name: '全局悬浮导航' })
    .getByRole('button', { name: 'Agent 工作台', exact: true })
    .click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('帮我整理轻量回执私有样本')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  const ack = agent.getByText('收到，我先梳理一下。', { exact: true })
  await expect(ack).toBeVisible()
  await expect(agent.getByText('正式任务完成', { exact: true })).toBeVisible()
  await expect(ack).toHaveCount(0)
})

test('同品牌双连接独立保存，删除后同名新连接不继承', async ({ page, workbench }) => {
  const endpoint = '/api/v2/settings/ai/feedback-model'
  const profiles = [0, 1].map((i) => ({
    id: crypto.randomUUID(),
    name: '项目连接' + i,
    enabled: true,
    provider: 'codex',
    mode: 'acp',
    command: '',
    args: [],
    environment: [],
    preferences: { model: '', effort: '' }
  }))
  const path = workbench.url + '/api/v1/settings/ai/profiles'
  expect(
    (await page.request.put(path, { data: { revision: 0, defaultId: '', profiles } })).ok()
  ).toBe(true)
  const [a, b] = profiles.map((p) => p.id)
  const first = await workbench.get(endpoint + '?connectionId=' + a)
  const response = await page.request.put(workbench.url + endpoint, {
    data: {
      requestId: crypto.randomUUID(),
      connectionId: a,
      expectedRevision: 0,
      expectedConnectionRevision: first.connectionRevision,
      mode: 'off'
    }
  })
  expect(response.status(), await response.text()).toBe(200)
  expect(await workbench.get(endpoint + '?connectionId=' + a)).toMatchObject({
    mode: 'off',
    revision: 1
  })
  expect(await workbench.get(endpoint + '?connectionId=' + b)).toMatchObject({
    mode: 'auto',
    revision: 0
  })
  profiles[0].id = crypto.randomUUID()
  expect(
    (await page.request.put(path, { data: { revision: 1, defaultId: '', profiles } })).ok()
  ).toBe(true)
  expect((await page.request.get(workbench.url + endpoint + '?connectionId=' + a)).status()).toBe(
    404
  )
  expect(await workbench.get(endpoint + '?connectionId=' + profiles[0].id)).toMatchObject({
    mode: 'auto',
    revision: 0
  })
})

test('两个窗口并发修改时保留草稿，核对后重试', async ({ page, workbench }) => {
  const view = await configure(workbench, page)
  await page.goto(workbench.url + '/?workspace=settings')
  const field = page.getByRole('combobox', { name: '轻量模型', exact: true })
  await expect(field).toHaveText('测试模型 Pro')
  const endpoint = '/api/v2/settings/ai/feedback-model'
  const conflicting = await page.request.put(workbench.url + endpoint, {
    data: {
      requestId: crypto.randomUUID(),
      provider: 'codex',
      expectedRevision: view.revision,
      expectedConnectionRevision: view.connectionRevision,
      mode: 'auto'
    }
  })
  expect(conflicting.ok()).toBe(true)
  await field.click()
  await page.getByRole('option', { name: '关闭轻量模型' }).click()
  await expect(page.getByText(/已保留选择/)).toBeVisible()
  await expect(field).toHaveText('关闭轻量模型')
  expect(await workbench.get(endpoint + '?provider=codex')).toMatchObject({
    mode: 'auto',
    revision: 2
  })
  await page.getByRole('button', { name: '重试保存' }).click()
  await expect(page.getByText('已关闭额外调用，继续使用本地回复。')).toBeVisible()
  expect(await workbench.get(endpoint + '?provider=codex')).toMatchObject({
    mode: 'off',
    revision: 3
  })
})

test('普通 Bot 夹具对照，统计首句可见时间并核对关闭后无额外调用', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(75000)
  const view = await configure(workbench, page)
  await workbench.createBot('测量助手', 'codex')
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '测量助手', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const send = chat.getByRole('button', { name: '发送消息' })
  const data = []
  for (const mode of ['manual', 'off']) {
    if (mode === 'off') {
      const saved = await page.request.put(workbench.url + '/api/v2/settings/ai/feedback-model', {
        data: {
          requestId: crypto.randomUUID(),
          provider: 'codex',
          expectedRevision: view.revision,
          expectedConnectionRevision: view.connectionRevision,
          mode
        }
      })
      expect(saved.ok()).toBe(true)
    }
    for (let i = 0; i < 5; i++) {
      await chat
        .getByRole('textbox', { name: '消息内容' })
        .fill('帮我整理轻量回执私有样本' + data.length)
      await expect(send).toBeEnabled()

      // 在页面内逐帧取首个可见文本，避免把 Playwright 轮询等待计入渲染耗时。
      await send.evaluate((button) =>
        button.addEventListener(
          'click',
          () => {
            const start = performance.now()
            performance.clearMarks('feedback-visible')
            /** 只记录当前页面已渲染的回执，最长观察四秒。 */
            function observe() {
              const body = document.body.innerText
              const model = body.includes('收到，我先梳理一下。')
              if (model || body.includes('好的，我先梳理一下你的要求。')) {
                performance.mark('feedback-visible', {
                  detail: {
                    click: Math.round(performance.timeOrigin + start),
                    first: Math.round(performance.now() - start),
                    model
                  }
                })
              } else if (performance.now() - start < 4000) requestAnimationFrame(observe)
            }
            requestAnimationFrame(observe)
          },
          { once: true, capture: true }
        )
      )
      await send.click()
      const ack = chat.getByText(/^(收到，我先梳理一下。|好的，我先梳理一下你的要求。)$/)
      await page.waitForFunction(() => performance.getEntriesByName('feedback-visible').length > 0)
      const sample = await page.evaluate(
        () => performance.getEntriesByName('feedback-visible')[0].detail
      )
      await expect(chat.getByText('正式任务完成', { exact: true })).toHaveCount(data.length + 1)
      await expect(ack).toHaveCount(0)
      const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
      const prompt = events.filter((e) => e.sampleAt).at(-1)
      data.push({ mode, ...sample, main: prompt.sampleAt - sample.click })
    }
  }
  const prompts = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter((e) => e.method === 'session/prompt')
  expect(prompts.filter((e) => e.model === 'fixture-pro').length).toBeLessThanOrEqual(5)
  expect(prompts.filter((e) => e.model === 'fixture-default')).toHaveLength(10)
  expect(data.filter((s) => s.mode === 'off' && s.model)).toHaveLength(0)
  await info.attach('feedback-timing', {
    body: JSON.stringify(data),
    contentType: 'application/json'
  })
  console.log('feedback-timing', JSON.stringify(data))
})

test('非法候选连续三次触发暂停，重启后本地回执不再调用模型', async ({ page, workbench }) => {
  await configure(workbench, page)
  await writeFile(workbench.eventsPath + '.invalid-expression', '1')
  const endpoint = '/api/v2/conversations/main-bot'
  const read = '/api/v2/settings/ai/feedback-model?provider=codex'
  for (let i = 0; i < 4; i++) {
    if (i === 3) {
      await expect.poll(async () => (await workbench.get(read)).status).toBe('cooldown')
      await workbench.restart()
      await expect.poll(async () => (await workbench.get(read)).status).toBe('cooldown')
    }
    const id = crypto.randomUUID()
    const response = await page.request.post(workbench.url + endpoint + '/messages', {
      headers: { 'X-YQM-Feedback': 'async-v1' },
      data: {
        requestId: id,
        text: '帮我整理轻量回执私有样本' + i,
        modelSelection: {
          provider: 'codex',
          id: '',
          preferences: { model: 'fixture-default', effort: 'high' }
        }
      }
    })
    expect(response.status()).toBe(202)
    if (i === 3) expect((await response.json()).feedback).toBeUndefined()
    await expect
      .poll(async () =>
        (await workbench.get(endpoint + '/snapshot')).messages
          .filter((m) => m.taskId === id)
          .map((m) => m.text)
      )
      .toEqual(['帮我整理轻量回执私有样本' + i, '好的，我先梳理一下你的要求。', '正式任务完成'])
  }
  const calls = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .map(JSON.parse)
    .filter((e) => e.method === 'session/prompt')
  expect(calls.filter((e) => e.model === 'fixture-pro')).toHaveLength(3)
  expect(calls.filter((e) => e.model === 'fixture-default')).toHaveLength(4)
})
test('手动型号移除时保留原始选择，刷新目录不触发生成', async ({ page, workbench }) => {
  await configure(workbench, page)
  await writeFile(workbench.eventsPath + '.remove-expression', '1')
  const response = await page.request.post(
    workbench.url + '/api/v1/settings/ai/catalog?provider=codex&refresh=1',
    { data: { model: '', allModels: true } }
  )
  expect(response.status(), await response.text()).toBe(200)
  const view = await workbench.get('/api/v2/settings/ai/feedback-model?provider=codex')
  expect(view).toMatchObject({ mode: 'manual', modelId: 'fixture-pro', status: 'unavailable' })
  expect(view.effectiveModelId).toBeUndefined()
  expect((await workbench.acpEvents()).includes('session/prompt')).toBe(false)
})

test('首次说明尚未展示时正常发送，免除额外额度', async ({ page, workbench }) => {
  await configure(workbench, page)
  await workbench.createBot('说明助手', 'codex')
  const delay = Promise.withResolvers()
  await page.route('**/api/v2/settings/ai/feedback-model?*', async (route) => {
    await delay.promise
    await route.continue()
  })
  try {
    await page.goto(workbench.url)
    await page.getByRole('button', { name: '说明助手', exact: true }).click()
    const chat = page.getByRole('region', { name: '历史对话' })
    await chat.getByRole('textbox', { name: '消息内容' }).fill('帮我整理轻量回执私有样本')
    await chat.getByRole('button', { name: '发送消息' }).click()
    await expect(chat.getByText('好的，我先梳理一下你的要求。', { exact: true })).toBeVisible()
    await expect(chat.getByText('正式任务完成', { exact: true })).toBeVisible()
    const calls = (await workbench.acpEvents())
      .trim()
      .split('\n')
      .map(JSON.parse)
      .filter((e) => e.method === 'session/prompt')
    expect(calls.map((c) => c.model)).toEqual(['fixture-default'])
  } finally {
    delay.resolve()
  }
  await expect(page.getByRole('complementary', { name: '轻量模型用量说明' })).toBeVisible()
})
