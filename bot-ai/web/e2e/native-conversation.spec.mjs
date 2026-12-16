import { randomUUID } from 'node:crypto'
import { expect, test } from './workbench.mjs'

test('工作台只提供 CLI，Go 拒绝新增旧方式的连接', async ({ page, workbench }) => {
  const path = workbench.url + '/api/v1/settings/ai/profiles'
  const profile = {
    id: randomUUID(),
    name: '本机 Codex',
    enabled: true,
    command: '',
    args: [],
    environment: [],
    preferences: { model: '', effort: '' }
  }
  for (const [provider, mode] of [
    ['codex', 'app-server'],
    ['claude', 'sdk'],
    ['google', 'sdk']
  ]) {
    const rejected = await page.request.put(path, {
      data: { revision: 0, defaultId: '', profiles: [{ ...profile, provider, mode }] }
    })
    expect(rejected.status(), await rejected.text()).toBe(400)
  }
  const installed = await page.request.post(
    workbench.url + '/api/v1/settings/ai/antigravity-sdk/install',
    { data: { version: '0.1.24' } }
  )
  expect(installed.status(), await installed.text()).toBe(404)

  const saved = await page.request.put(path, {
    data: {
      revision: 0,
      defaultId: profile.id,
      profiles: [{ ...profile, provider: 'codex', mode: 'acp' }]
    }
  })
  expect(saved.status(), await saved.text()).toBe(200)

  await page.goto(workbench.url)
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '管理 本机 Codex', exact: true }).click()
  const mode = settings.getByRole('combobox', { name: '命名连接接入方式' })
  await expect(mode).toHaveText('CLI')
  await expect(mode).toBeDisabled()
  await expect(settings.getByLabel('CLI 可执行文件')).toBeVisible()
})

test('原生 Bot 在工作流中保存受理和真实交付，刷新不会重复写入', async ({ workbench }) => {
  const owner = await workbench.createBot('回执测试', 'codex')
  const id = randomUUID()
  const response = await fetch(workbench.url + '/api/v2/bots/' + owner + '/chat', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id, text: '帮我整理一下这段说明' })
  })
  expect(response.status).toBe(200)
  const [first] = (await response.text())
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line))
  expect(first.acknowledgement).toContain('梳理')
  const path = '/api/v2/conversations/bot:' + owner + ':' + first.conversationId + '/snapshot'
  const snapshot = await workbench.get(path)
  expect(snapshot.tasks[0]).toMatchObject({ taskId: id, phase: 'succeeded' })
  expect(snapshot.messages.map((m) => m.kind)).toEqual(['user', 'ack', 'final'])
  await workbench.restart()
  expect((await workbench.get(path)).messages).toEqual(snapshot.messages)
})
