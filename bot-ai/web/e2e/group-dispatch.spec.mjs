import { randomUUID } from 'node:crypto'
import { expect, test } from './workbench.mjs'

/** 建立隔离的研究成员、写作成员和实际群聊。
 * @param {object} workbench 当前测试的 Go 实例。
 * @param {string} writerProvider 写作成员使用的连接品牌。
 * @returns {Promise<{writer: string, group: string}>} 可接力的群 ID 与写作成员 ID。
 */
async function createRelayGroup(workbench, writerProvider = 'claude') {
  const research = await workbench.createBot('研究助手', 'codex')
  const writer = await workbench.createBot('写作伙伴', writerProvider)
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
    await dispatch.getByRole('button', { name: '分配说明' }).click()
    await expect(dispatch.getByRole('listitem')).toHaveCount(2)
    await expect(history.getByText('实测对比结论：产品甲交付用时更短。')).toBeVisible()
    await page.screenshot({
      path: info.outputPath('group-relay-queued.png'),
      animations: 'disabled'
    })

    await input.fill('请继续调研下一组竞品')
    await send.click()
    await expect(history.getByRole('region', { name: '待发送群消息' })).toContainText(
      '请继续调研下一组竞品'
    )
    await history.getByRole('button', { name: '取消排队' }).click()
    await expect(history.getByRole('region', { name: '待发送群消息' })).toHaveCount(0)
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
  const prompt = '请帮我处理一下'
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

test('群聊不同成员可以并行处理各自的原消息', async ({ page, workbench }) => {
  const { group } = await createRelayGroup(workbench)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '产品研究群', exact: true }).click()
  const history = page.getByRole('region', { name: '历史对话' })
  const input = history.getByRole('textbox', { name: '消息内容' })
  const send = history.getByRole('button', { name: '发送消息' })
  const select = history.getByRole('button', { name: '@ 选择成员' })
  await select.click()
  await history.getByRole('option', { name: '写作伙伴', exact: true }).click()
  await input.fill('占用测试写作成员')
  await send.click()
  const stopWriter = history.getByRole('button', { name: '停止 写作伙伴 的回复' })
  await expect(stopWriter).toBeVisible()

  await select.click()
  await history.getByRole('option', { name: '研究助手', exact: true }).click()
  await input.fill('并行调研第二条消息')
  await send.click()
  const answer = history.getByRole('article', { name: '研究助手', exact: true })
  await expect(answer.getByRole('heading', { name: 'ACP 测试回复 · codex' })).toBeVisible()
  await expect(answer.getByRole('button', { name: /回复你.*并行调研第二条消息/ })).toBeVisible()
  await expect(stopWriter).toBeVisible()
  await stopWriter.click()
  await expect(history.getByRole('article', { name: '写作伙伴', exact: true })).toContainText(
    '回复已中断'
  )
  const [thread] = await workbench.get(`/api/v1/bots/${group}/conversations`)
  const { messages } = await workbench.get(
    `/api/v1/bots/${group}/conversations/${thread.id}/messages`
  )
  expect(messages).toHaveLength(4)
  expect(messages[1].source.id).toBe(messages[0].id)
  expect(messages[3].source.id).toBe(messages[2].id)
})
