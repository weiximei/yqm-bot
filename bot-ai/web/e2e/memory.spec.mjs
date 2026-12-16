import { mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { randomUUID } from 'node:crypto'
import { expect, test } from './workbench.mjs'

/** 只在此用例的夹具中启用原生续接并检查真实提示。
 * @param {object} workbench 独立服务。
 */
async function native(workbench) {
  const path = workbench.eventsPath + '.native-session'
  await writeFile(path, 'resume')
  await writeFile(path + '.plan-shown', '')
}

/** 读取夹具记录的最后一次原生输入。
 * @param {object} workbench 隔离服务。
 * @returns {Promise<string>} 最后一条提示。
 */
async function prompt(workbench) {
  const rows = (await workbench.acpEvents())
    .trim()
    .split('\n')
    .filter(Boolean)
    .map((line) => JSON.parse(line))
  return rows.filter((r) => r.cliText).at(-1)?.cliText ?? ''
}

/** 通过真实接口提交一轮模型请求。
 * @param {object} workbench 独立服务。
 * @param {string} path 聊天或会话路径。
 * @param {string} text 原始消息。
 * @returns {Promise<string>} 适配器收到的提示。
 */
async function send(workbench, path, text) {
  const response = await fetch(workbench.url + path, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ id: randomUUID(), text })
  })
  const body = await response.text()
  expect(response.status, body).toBe(200)
  expect(body).toContain('completed')
  return prompt(workbench)
}

test('记忆中心保存、真实提供、纠正、临时聊天、来源与彻底遗忘', async ({ page, workbench }) => {
  await native(workbench)
  const bot = await workbench.createBot('记忆验收', 'codex')
  const chat = '/api/v2/bots/' + bot + '/chat'
  const url = '/?workspace=settings&section=memory'
  await page.goto(workbench.url + url)
  const panel = page.getByRole('main', { name: '设置' })
  /** 仅操作设置内的同名动作。
   * @param {string} name 按钮名。
   * @returns {Promise<void>} 点击完成。
   */
  const click = async (name) => panel.getByRole('button', { name, exact: true }).click()
  await click('新增记忆')
  await panel.getByLabel('记忆名称').fill('订单')
  await panel.getByLabel('记忆内容').fill('金额规则 MEMORY-A23')
  await click('保存记忆')
  await expect(panel.getByText('金额规则 MEMORY-A23', { exact: true })).toBeVisible()
  expect(await send(workbench, chat, '订单初次')).not.toContain('MEMORY-A23')
  await panel.getByRole('switch', { name: '读取长期记忆' }).click()
  await panel.getByRole('switch', { name: /允许向 CODEX/ }).click()
  await expect(panel.getByRole('switch', { name: /允许向 CODEX/ })).toBeChecked()
  await workbench.restart()
  await page.goto(workbench.url + url)
  const provided = await send(workbench, chat, '订单如何存储')
  expect(provided.match(/MEMORY-A23/g)).toHaveLength(1)
  await click('来源与记录')
  await expect(panel.getByText(/已提供 · v1/)).toBeVisible()
  await click('纠正')
  await panel.getByLabel('记忆内容').fill('新规则 MEMORY-B23')
  await click('保存记忆')
  await expect(panel.getByText('新规则 MEMORY-B23', { exact: true })).toBeVisible()
  const changed = await send(workbench, chat, '订单调整')
  expect(changed).toContain('MEMORY-B23')
  expect(changed).not.toContain('MEMORY-A23')
  const scopeSwitch = panel.getByRole('switch', { name: '允许读取此范围的记忆' })
  await scopeSwitch.click()
  await expect(scopeSwitch).not.toBeChecked()
  expect(await send(workbench, chat, '订单暂停范围')).not.toContain('MEMORY-B23')
  await scopeSwitch.click()
  await expect(scopeSwitch).toBeChecked()
  await click('固定')
  await expect(panel.getByText(/已固定/)).toBeVisible()
  expect(await send(workbench, chat, '简短回答')).toContain('MEMORY-B23')
  await panel.getByRole('switch', { name: '临时聊天' }).click()
  await expect(panel.getByRole('switch', { name: '临时聊天' })).toBeChecked()
  expect(await send(workbench, chat, '临时订单')).not.toContain('MEMORY-B23')
  await panel.getByRole('switch', { name: '临时聊天' }).click()
  await expect(panel.getByRole('switch', { name: '临时聊天' })).not.toBeChecked()
  await click('遗忘')
  await click('确认遗忘')
  await expect(panel.getByText(/已遗忘/)).toBeVisible()
  expect(await send(workbench, chat, '订单再次检查')).not.toContain('MEMORY-B23')
  await click('新增记忆')
  await click('从最近发言选择')
  await expect(panel.getByLabel('来源发言')).toBeVisible()
  await panel.getByLabel('来源发言').selectOption({ index: 1 })
  await expect(panel.getByLabel('记忆内容')).toHaveValue('订单再次检查')
  await panel.getByLabel('记忆名称').fill('来源核验')
  await click('保存记忆')
  await expect(panel.getByText('订单再次检查', { exact: true })).toBeVisible()
  await click('来源与记录')
  await expect(panel.getByText(/来源 · 订单再次检查/)).toBeVisible()
  await click('暂停')
  await expect(panel.getByText(/已暂停 · v2/)).toBeVisible()
  await click('恢复')
  await expect(panel.getByText('v3', { exact: true })).toBeVisible()
  await click('外观')
  await click('雾霭蓝')
  await click('浅色')
  await click('记忆中心')
  await expect(panel.getByRole('switch', { name: '读取长期记忆' })).toBeChecked()
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
  await expect(panel.getByRole('switch', { name: /允许向 CODEX/ })).toBeChecked()
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.goto(workbench.url + '/?workspace=settings&section=storage')
  await expect(panel.getByText('SQLite 数据库')).toBeVisible()
})

test('主对话、私聊和群聊只向当前范围提供记忆', async ({ page, workbench }) => {
  await native(workbench)
  const a = await workbench.createBot('助手甲', 'codex')
  const b = await workbench.createBot('助手乙', 'claude')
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
  const team = (await workbench.get('/api/v1/bots')).catalog.find((v) => v.name === '验收群').id
  const view = await workbench.get('/api/v1/memory/settings')
  const policy = { ...view.policy, enabled: true, connections: view.connections.map((v) => v.id) }
  const saved = await page.request.put(workbench.url + '/api/v1/memory/settings', {
    data: { action: 'configure', requestId: randomUUID(), version: policy.version, policy }
  })
  expect(saved.ok(), await saved.text()).toBe(true)
  for (const [label, token] of [
    ['个人通用', 'PERSONAL23'],
    ['主 Bot', 'MAIN23'],
    ['Bot · 助手甲', 'PRIVATE23'],
    ['群聊 · 验收群', 'GROUP23']
  ]) {
    const scope = view.scopes.find((v) => v.label === label).id
    const res = await page.request.post(workbench.url + '/api/v1/memories', {
      data: {
        action: 'create',
        requestId: randomUUID(),
        title: token,
        statement: '主题 ' + token,
        scope
      }
    })
    expect(res.ok(), await res.text()).toBe(true)
  }
  const direct = await send(workbench, '/api/v2/bots/' + a + '/chat', '主题怎么选')
  expect(direct).toContain('PRIVATE23')
  expect(direct).toContain('PERSONAL23')
  expect(direct).not.toMatch(/MAIN23|GROUP23/)
  const reply = await page.request.post(workbench.url + '/api/v2/bots/' + team + '/chat', {
    data: { id: randomUUID(), text: '主题群聊', memberIds: [a] }
  })
  expect(reply.ok(), await reply.text()).toBe(true)
  const shared = await prompt(workbench)
  expect(shared).toContain('GROUP23')
  expect(shared).not.toMatch(/PERSONAL23|PRIVATE23|MAIN23/)
  const oldScope = view.scopes.find((v) => v.label === '群聊 · 验收群').id
  const third = await workbench.createBot('助手丙', 'codex')
  const path = '/api/v1/bots/' + team
  const form = await workbench.get(path)
  const update = await page.request.put(workbench.url + path, {
    data: { ...form, members: [a, third] }
  })
  expect(update.status(), await update.text()).toBe(204)
  const hidden = await page.request.get(
    workbench.url + '/api/v1/memories?scope=' + encodeURIComponent(oldScope)
  )
  expect(hidden.status()).toBe(404)
  const after = await page.request.post(workbench.url + '/api/v2/bots/' + team + '/chat', {
    data: { id: randomUUID(), text: '主题变更', memberIds: [a] }
  })
  expect(after.ok(), await after.text()).toBe(true)
  expect(await prompt(workbench)).not.toMatch(/PRIVATE23|PERSONAL23|GROUP23/)
  const foreign = await page.request.get(workbench.url + '/api/v1/memory/settings', {
    headers: { Origin: 'https://example.invalid' }
  })
  expect(foreign.status()).toBe(403)
  const main = await page.request.post(workbench.url + '/api/v2/conversations/main-bot/messages', {
    data: { requestId: randomUUID(), text: '主题你会什么啊' }
  })
  expect(main.status()).toBe(202)
  await expect.poll(() => prompt(workbench)).toContain('MAIN23')
  expect(await prompt(workbench)).not.toMatch(/PRIVATE23|GROUP23/)
})

test('同项目 Agent 换会话与连接继承，跨项目及未授权连接不可见', async ({ page, workbench }) => {
  await native(workbench)
  const spaces = []
  for (const name of ['项目甲', '项目乙']) {
    const root = join(workbench.directory, name)
    await mkdir(root)
    const res = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
      data: { id: randomUUID(), name, root, version: 0 }
    })
    expect(res.ok(), await res.text()).toBe(true)
    spaces.push(await res.json())
  }
  const data = await workbench.get('/api/v1/memory/settings')
  const scope = data.scopes.find((v) => v.label.includes('项目甲')).id
  const created = await page.request.post(workbench.url + '/api/v1/memories', {
    data: {
      action: 'create',
      scope,
      title: '会话',
      statement: '独立条件 PROJECT-A23',
      requestId: randomUUID()
    }
  })
  expect(created.ok(), await created.text()).toBe(true)
  for (const [index, provider, grants, hit] of [
    [0, 'codex', ['CODEX'], true],
    [0, 'claude', ['CODEX'], false],
    [0, 'claude', ['CODEX', 'CLAUDE'], true],
    [1, 'codex', ['CODEX', 'CLAUDE'], false]
  ]) {
    const current = await workbench.get('/api/v1/memory/settings')
    const policy = {
      ...current.policy,
      enabled: true,
      connections: current.connections.filter((c) => grants.includes(c.label)).map((c) => c.id)
    }
    const saved = await page.request.put(workbench.url + '/api/v1/memory/settings', {
      data: { policy, requestId: randomUUID(), action: 'configure', version: policy.version }
    })
    expect(saved.ok(), await saved.text()).toBe(true)
    const id = randomUUID()
    const res = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
      data: { id, provider, workspaceId: spaces[index].id }
    })
    expect(res.ok(), await res.text()).toBe(true)
    const path = '/api/v1/agent/sessions/' + id + '/turns'
    const text = await send(workbench, path, '会话检查')
    expect(text.includes('PROJECT-A23'), text).toBe(hit)
    expect((await workbench.get(path))[0].request).toBe('会话检查')
  }
})
