import { execFile } from 'node:child_process'
import { access, mkdir, readFile, unlink, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { expect, test } from './workbench.mjs'

/** 在真实 Go 注册表登记测试仓库及任务检出。 */
async function register(workbench, name, root) {
  const response = await fetch(workbench.url + '/api/v1/settings/workspaces', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id: crypto.randomUUID(), version: 0, name, root })
  })
  expect(response.status).toBe(200)
  return response.json()
}

test('Agent 独立 worktree 先待审查，确认后报告冲突并支持重新合并', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(60_000)
  const git = await workbench.get('/api/v1/settings/git')
  test.skip(git.status !== 'available', '本机缺少 Git')
  const into = join(workbench.directory, '原项目')
  const from = join(workbench.directory, '独立任务')
  await mkdir(into)
  const gitCommand = promisify(execFile)
  /** 在此用例的隔离仓库中执行固定 Git 操作。 */
  const run = async (cwd, ...args) =>
    (await gitCommand(git.path, args, { cwd, timeout: 7000 })).stdout.trim()
  /** 写入并提交测试文件。 */
  const commit = async (cwd, text) => {
    await writeFile(join(cwd, 'shared.txt'), text)
    await run(cwd, 'add', '--', 'shared.txt')
    await run(cwd, 'commit', '-qm', 'test content')
  }
  await run(into, 'init', '-q', '--initial-branch=main', '--template=')
  await run(into, 'config', 'user.name', 'Worktree Browser Test')
  await run(into, 'config', 'user.email', 'worktree@example.invalid')
  await run(into, 'config', 'commit.gpgsign', 'false')
  await commit(into, 'base\n')
  await run(into, 'worktree', 'add', '-qb', 'task', from, 'HEAD')
  await commit(from, 'agent result\n')
  await commit(into, 'target result\n')
  const before = await run(into, 'rev-parse', 'HEAD')
  const source = await register(workbench, '独立任务', from)
  const target = await register(workbench, '原项目', into)
  const denied = await page.request.post(
    workbench.url + '/api/v1/settings/workspaces/' + source.id + '/git/merge',
    { headers: { Origin: 'https://example.test' }, data: { targetId: target.id } }
  )
  expect(denied.status()).toBe(403)
  const session = await fetch(workbench.url + '/api/v1/agent/sessions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ id: crypto.randomUUID(), provider: 'codex', workspaceId: source.id })
  })
  expect(session.status).toBe(200)

  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await page.getByRole('button', { name: '审查与合并', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('combobox', { name: '目标工作空间' }).click()
  await page.getByRole('option', { name: /^main\s/ }).click()
  await dialog.getByRole('button', { name: '检查改动', exact: true }).click()
  await expect(dialog.getByText('待审查', { exact: true })).toBeVisible()
  await expect(dialog.getByLabel('已提交的 Git 差异')).toContainText('+agent result')
  await expect(dialog).toHaveCSS('width', '588px')
  await expect(dialog).toHaveCSS('right', '0px')
  const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
  await expect(navigation).toHaveCSS('right', '8px')
  await navigation.getByRole('button', { name: '设置', exact: true }).click({ trial: true })
  await dialog.getByRole('button', { name: '并排', exact: true }).click()
  await expect(dialog.getByLabel('修改前', { exact: true })).toContainText('-base')
  await expect(dialog.getByLabel('修改后', { exact: true })).toContainText('+agent result')
  await dialog.getByRole('button', { name: '行内', exact: true }).click()
  await page.screenshot({ path: info.outputPath('worktree-review-dark.png') })
  await dialog.getByRole('button', { name: '合并到目标分支', exact: true }).click()
  await expect(dialog.getByRole('heading', { name: '确认本地合并', exact: true })).toBeVisible()
  await expect(navigation).toHaveCount(0)
  expect(await run(into, 'rev-parse', 'HEAD')).toBe(before)
  await dialog.getByRole('button', { name: '确认合并', exact: true }).click()
  await expect(dialog.getByText('有合并冲突', { exact: true })).toBeVisible()
  await expect(dialog.getByRole('listitem').getByText('shared.txt', { exact: true })).toBeVisible()
  expect(await run(into, 'rev-parse', 'HEAD')).toBe(before)
  expect(await readFile(join(into, 'shared.txt'), 'utf8')).toBe('target result\n')

  // 在任务目录纳入目标提交并处理冲突，目标目录仍保持原样。
  await expect(run(from, 'merge', '--no-edit', 'main')).rejects.toThrow()
  await commit(from, 'resolved result\n')
  await dialog.getByRole('button', { name: '重新检查', exact: true }).click()
  await expect(dialog.getByText('待审查', { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: '合并到目标分支', exact: true }).click()
  await dialog.getByRole('button', { name: '确认合并', exact: true }).click()
  await expect(dialog.getByText('已合并 · 目标已包含源提交', { exact: true })).toBeVisible()
  expect(await readFile(join(into, 'shared.txt'), 'utf8')).toBe('resolved result\n')
  await page.getByRole('button', { name: '完成', exact: true }).click()
  await page.evaluate(() => {
    localStorage.setItem('yqm-bot.web.theme', 'green')
    localStorage.setItem('yqm-bot.web.color-mode', 'light')
  })
  await page.reload()
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await page.getByRole('button', { name: '审查与合并', exact: true }).click()
  await page.setViewportSize({ width: 540, height: 835 })
  await expect(dialog.getByRole('heading', { name: '变更审查', exact: true })).toBeVisible()
  await expect(dialog).toHaveCSS('width', '540px')
  await expect(dialog).toHaveCSS('right', '0px')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'green')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await dialog.getByRole('combobox', { name: '目标工作空间' }).click()
  await page.getByRole('option', { name: /^main\s/ }).click()
  await dialog.getByRole('button', { name: '检查改动', exact: true }).click()
  await expect(dialog.getByText('已合并 · 目标已包含源提交', { exact: true })).toBeVisible()
  await page.screenshot({ path: info.outputPath('worktree-review-light-narrow.png') })
})

test('Bot 与 Agent 创建独立工作区并使用真实任务目录', async ({ page, workbench }, info) => {
  test.setTimeout(60_000)
  if (process.platform !== 'win32') {
    workbench.codexTerminalProgram = join(workbench.directory, 'codex-worktree-fixture')
    await writeFile(
      workbench.codexTerminalProgram,
      '#!/bin/sh\nprintf "PTY 工作区: %s\\n" "$PWD"\nread value\n',
      { mode: 0o700 }
    )
    await workbench.restart()
  }
  const git = await workbench.get('/api/v1/settings/git')
  test.skip(git.status !== 'available', '本机缺少 Git')
  const root = join(workbench.directory, '共享原项目')
  await mkdir(root)
  const gitCommand = promisify(execFile)
  /** 在本用例隔离仓库中初始化提交。 */
  const run = async (...args) =>
    (await gitCommand(git.path, args, { cwd: root, timeout: 7000 })).stdout.trim()
  await run('init', '-q', '--initial-branch=main', '--template=')
  await run('config', 'user.name', 'Worktree Browser Test')
  await run('config', 'user.email', 'worktree@example.invalid')
  await run('config', 'commit.gpgsign', 'false')
  await run('commit', '--allow-empty', '-qm', 'benchmark')
  const project = await register(workbench, '共享原项目', root)
  const botId = await workbench.createBot('独立任务助手', 'codex')
  await page.setViewportSize({ width: 1440, height: 938 })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await page.getByRole('button', { name: '新建独立工作区 · 共享原项目', exact: true }).click()
  const agentTask = page.getByRole('dialog', { name: '新建独立工作区', exact: true })
  await agentTask.getByLabel('任务名').fill('Agent 编辑任务')
  await expect(agentTask.getByText('Git 已就绪')).toBeVisible()
  await expect(agentTask.getByRole('combobox', { name: '基准' })).toContainText('main')
  await page.screenshot({ path: info.outputPath('agent-create-dark.png') })
  await agentTask.getByRole('button', { name: '创建并开始聊天' }).click()
  await expect(agentTask).toBeHidden()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('请检查 Agent 独立项目')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByRole('region', { name: '独立工作区', exact: true })).toBeVisible()
  const agentWorkspace = (await workbench.get('/api/v1/settings/workspaces')).find(
    (item) => item.name === 'Agent 编辑任务'
  )
  expect(agentWorkspace.worktree.projectId).toBe(project.id)
  await expect(agent.getByText('当前独立工作区', { exact: true })).toHaveAttribute(
    'title',
    agentWorkspace.name
  )
  await expect
    .poll(async () => (await workbench.acpEvents()).includes(agentWorkspace.root))
    .toBe(true)
  if (workbench.codexTerminalProgram) {
    await agent.getByRole('button', { name: '打开验证终端', exact: true }).click()
    const terminal = agent.getByRole('region', { name: 'Agent 原生 CLI 终端' })
    await expect(terminal.locator('.xterm-accessibility-tree')).toContainText(agentWorkspace.root)
  }

  await page.getByRole('button', { name: 'Bot', exact: true }).click()
  await page.getByRole('button', { name: '独立任务助手', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话' })
  await bot.getByRole('textbox', { name: '消息内容' }).fill('Bot 编辑任务')
  await bot.getByRole('button', { name: '输入功能' }).click()
  await page.getByRole('menuitem', { name: '在独立工作区执行', exact: true }).click()
  const botTask = page.getByRole('dialog', { name: '在独立工作区执行', exact: true })
  await expect(botTask.getByText('Git 已就绪')).toBeVisible()
  await expect(botTask.getByRole('combobox', { name: '基准' })).toContainText('main')
  await page.screenshot({ path: info.outputPath('bot-create-dark.png') })
  await botTask.getByRole('button', { name: '发送并创建' }).click()
  await expect(botTask).toBeHidden()
  await expect(bot.getByRole('region', { name: '独立工作区', exact: true })).toBeVisible()
  const botWorkspace = (await workbench.get('/api/v1/settings/workspaces')).find(
    (item) => item.name === 'Bot 编辑任务'
  )
  expect(botWorkspace.worktree.projectId).toBe(project.id)
  expect(botWorkspace.root).not.toBe(agentWorkspace.root)
  await expect
    .poll(async () => (await workbench.acpEvents()).includes(botWorkspace.root))
    .toBe(true)
  expect(await run('status', '--porcelain')).toBe('')

  // 新消息使用当前任务，显式切换时可交接已由 Agent 创建的目录。
  await page.reload()
  await page.getByRole('button', { name: '独立任务助手', exact: true }).click()
  await expect(bot.getByText('当前独立工作区', { exact: true })).toHaveAttribute(
    'title',
    botWorkspace.name
  )
  await bot.getByRole('textbox', { name: '消息内容' }).fill('继续核对独立项目')
  await bot.getByRole('button', { name: '发送消息' }).click()
  const conversations = await workbench.get(`/api/v1/bots/${botId}/conversations`)
  const messages = `/api/v1/bots/${botId}/conversations/${conversations[0].id}/messages`
  await expect
    .poll(async () => (await workbench.get(messages)).messages.at(-1)?.state)
    .toBe('completed')
  expect((await workbench.get(messages)).messages.at(-1)?.worktreeId).toBe(botWorkspace.id)
  await bot.getByRole('textbox', { name: '消息内容' }).fill('从 Bot 验证已有 Agent 任务')
  await bot.getByRole('button', { name: '输入功能' }).click()
  await page.getByRole('menuitem', { name: '使用已有独立工作区', exact: true }).click()
  const handoff = page.getByRole('dialog', { name: '使用已有独立工作区', exact: true })
  await handoff.getByRole('combobox', { name: '任务工作区' }).click()
  await page.getByRole('option', { name: agentWorkspace.name, exact: true }).click()
  await handoff.getByRole('button', { name: '在此工作区发送' }).click()
  let destination = agentWorkspace
  if (workbench.codexTerminalProgram) {
    const occupied = page.getByRole('dialog', { name: '当前工作区已有 Agent', exact: true })
    await expect(occupied.getByText(agentWorkspace.root, { exact: true })).toBeVisible()
    await occupied.getByRole('button', { name: '取消', exact: true }).click()
    await expect(bot.getByRole('textbox', { name: '消息内容' })).toHaveValue(
      '从 Bot 验证已有 Agent 任务'
    )
    await bot.getByRole('button', { name: '发送消息' }).click()
    await expect(occupied).toBeVisible()
    await occupied.getByLabel('任务名').fill('Bot 从占用任务隔离')
    await occupied.getByRole('button', { name: '确认创建并继续' }).click()
    await expect(occupied).toBeHidden()
    destination = (await workbench.get('/api/v1/settings/workspaces')).find(
      (item) => item.name === 'Bot 从占用任务隔离'
    )
    expect(destination.root).not.toBe(agentWorkspace.root)
  }
  await expect(bot.getByText('当前独立工作区', { exact: true })).toHaveAttribute(
    'title',
    destination.name
  )
  await expect
    .poll(async () => {
      const reply = (await workbench.get(messages)).messages.at(-1)
      return [reply?.state, reply?.worktreeId]
    })
    .toEqual(['completed', destination.id])

  // Agent 能接手 Bot 创建的检出。清理拒绝带未跟踪内容的目录并保留分支。
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await page.getByRole('button', { name: 'Bot 编辑任务 · 独立工作区', exact: true }).click()
  const keep = join(botWorkspace.root, 'keep.txt')
  await writeFile(keep, 'keep')
  await agent.getByRole('button', { name: '独立工作区操作', exact: true }).click()
  await page.getByRole('menuitem', { name: '清理独立工作区', exact: true }).click()
  const remove = page.getByRole('dialog', { name: '清理独立工作区？', exact: true })
  await remove.getByRole('button', { name: '确认清理', exact: true }).click()
  await expect(remove.getByRole('alert')).toContainText('本地文件或改动')
  expect(await readFile(keep, 'utf8')).toBe('keep')
  await unlink(keep)
  await remove.getByRole('button', { name: '确认清理', exact: true }).click()
  await expect(remove).toBeHidden()
  await expect(access(botWorkspace.root)).rejects.toThrow()
  expect(await run('branch', '--list', botWorkspace.worktree.branch)).toContain(
    botWorkspace.worktree.branch
  )
})

test('空闲但仍连接的终端占用目录，取消后重新启动 Agent 仍需确认', async ({
  page,
  workbench
}, info) => {
  test.skip(process.platform === 'win32', '本用例使用 POSIX 终端夹具')
  test.setTimeout(60_000)
  workbench.codexTerminalProgram = join(workbench.directory, 'codex-workspace-lease')
  await writeFile(workbench.codexTerminalProgram, '#!/bin/sh\nprintf "IDLE\n"\nread value\n', {
    mode: 0o700
  })
  await workbench.restart()
  const git = await workbench.get('/api/v1/settings/git')
  test.skip(git.status !== 'available', '本机缺少 Git')
  const root = join(workbench.directory, '占用检查仓库')
  await mkdir(root)
  const exec = promisify(execFile)
  await exec(git.path, ['init', '-q', '--initial-branch=main', '--template='], { cwd: root })
  await exec(
    git.path,
    [
      '-c',
      'user.name=Git Fixture',
      '-c',
      'user.email=test@example.invalid',
      '-c',
      'commit.gpgsign=false',
      'commit',
      '--allow-empty',
      '-qm',
      'base'
    ],
    { cwd: root }
  )
  const workspace = await register(workbench, '占用检查项目', root)
  const originalSession = crypto.randomUUID()
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: originalSession, workspaceId: workspace.id, provider: 'codex' }
  })
  expect(created.ok()).toBe(true)
  await page.setViewportSize({ width: 480, height: 800 })
  await page.addInitScript(() => {
    localStorage.setItem('yqm-bot.web.theme', 'green')
    localStorage.setItem('yqm-bot.web.color-mode', 'light')
  })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台', exact: true })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const task = '在独立路径验证另一轮'
  await input.fill(task)

  const terminalPath = '/api/v1/settings/ai/profiles/codex/terminal/'
  const holder = terminalPath + crypto.randomUUID()
  const start = await page.request.post(workbench.url + holder, {
    data: { workspaceId: workspace.id, recordHistory: true }
  })
  expect(start.ok(), await start.text()).toBe(true)
  await expect.poll(async () => (await workbench.get(holder + '?after=0')).state).toBe('running')
  const replacement = await page.request.post(workbench.url + terminalPath + crypto.randomUUID(), {
    data: { workspaceId: workspace.id, recordHistory: true }
  })
  expect(replacement.status()).toBe(409)
  expect(await replacement.json()).toMatchObject({
    code: 'workspace-occupied',
    workspaceId: workspace.id
  })

  const send = agent.getByRole('button', { name: '发送', exact: true })
  const confirm = page.getByRole('dialog', { name: '当前工作区已有 Agent', exact: true })
  await send.click()
  await expect(confirm).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'green')
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await expect(confirm.getByRole('button', { name: '确认创建并继续' })).toBeEnabled()
  await page.screenshot({
    path: info.outputPath('occupied-light-narrow.png'),
    animations: 'disabled'
  })
  await confirm.getByRole('button', { name: '取消', exact: true }).click()
  await expect(input).toHaveValue(task)
  await expect(confirm).toBeHidden()
  expect(await workbench.get('/api/v1/settings/workspaces')).toHaveLength(1)
  expect(await workbench.get(`/api/v1/agent/sessions/${originalSession}/turns`)).toEqual([])

  await send.click()
  await expect(confirm).toBeVisible()
  await confirm.getByLabel('任务名').fill('Agent 从占用目录隔离')
  await confirm.getByRole('button', { name: '确认创建并继续' }).click()
  await expect(confirm).toBeHidden()
  await expect(agent.getByRole('region', { name: '独立工作区', exact: true })).toBeVisible()
  const independent = (await workbench.get('/api/v1/settings/workspaces')).find(
    (item) => item.name === 'Agent 从占用目录隔离'
  )
  expect(independent.root).not.toBe(workspace.root)
  await expect.poll(async () => (await workbench.acpEvents()).includes(independent.root)).toBe(true)
  expect((await workbench.get(holder + '?after=0')).state).toBe('running')

  const stop = await page.request.post(workbench.url + holder + '/stop', { data: {} })
  expect(stop.ok()).toBe(true)
  const later = await page.request.post(
    workbench.url + `/api/v1/agent/sessions/${originalSession}/turns`,
    {
      data: { id: crypto.randomUUID(), text: '原终端退出后继续原项目' }
    }
  )
  expect(later.ok(), await later.text()).toBe(true)
  expect(await later.text()).toContain('"completed"')
})

/** 创建一个有真实添加、删除、空格路径及两个提交的受管测试任务。 */
async function commentRepository(page, workbench) {
  const git = await workbench.get('/api/v1/settings/git')
  test.skip(git.status !== 'available', '本机缺少 Git')
  const root = join(workbench.directory, '批注仓库')
  await mkdir(root)
  const gitCommand = promisify(execFile)
  const run = async (cwd, ...args) =>
    (await gitCommand(git.path, args, { cwd, timeout: 7000 })).stdout.trim()
  await run(root, 'init', '-q', '--initial-branch=main', '--template=')
  await run(root, 'config', 'user.name', 'Review Browser')
  await run(root, 'config', 'user.email', 'review@example.invalid')
  await run(root, 'config', 'commit.gpgsign', 'false')
  await writeFile(join(root, 'orders file.txt'), 'start\nold code\nfinish\n')
  await run(root, 'add', '.')
  await run(root, 'commit', '-qm', 'base')
  const target = await register(workbench, '批注仓库', root)
  const created = await page.request.post(
    workbench.url + '/api/v1/settings/workspaces/' + target.id + '/git/worktrees',
    {
      data: {
        id: crypto.randomUUID(),
        name: '批注任务',
        base: await run(root, 'rev-parse', 'HEAD')
      }
    }
  )
  expect(created.ok(), await created.text()).toBe(true)
  const source = await created.json()
  await writeFile(join(source.root, 'orders file.txt'), 'start\nnew code\nfinish\n')
  await writeFile(join(source.root, 'other.txt'), 'different file\n')
  await run(source.root, 'add', '.')
  await run(source.root, 'commit', '-qm', 'first review')
  const path = '/api/v1/settings/workspaces/' + source.id + '/git/'
  return { source, target, run, path, query: '?targetId=' + target.id }
}

test('行内批注按前后侧保存，刷新与并排定位后交回原 Agent，新提交保留原片段', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(75_000)
  const { source, run, path, query } = await commentRepository(page, workbench)
  const id = crypto.randomUUID()
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id, workspaceId: source.id, provider: 'codex', draft: '保持原有草稿' }
  })
  expect(created.ok()).toBe(true)
  await page.setViewportSize({ width: 1440, height: 960 })
  const open = async () => {
    await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
    await page.getByRole('button', { name: '审查与合并', exact: true }).click()
    return page.getByRole('dialog')
  }
  await page.goto(workbench.url)
  const dialog = await open()
  const after = dialog.getByRole('button', { name: /orders file.txt · 修改后第 2 行/ })
  const before = dialog.getByRole('button', { name: /orders file.txt · 修改前第 2 行/ })
  const editor = dialog.getByRole('textbox', { name: '批注正文' })
  await after.focus()
  await after.press('Enter')
  await expect(editor).toBeFocused()
  await dialog.getByRole('button', { name: '保存批注', exact: true }).click()
  await expect(dialog.getByRole('alert')).toContainText('请填写批注正文')
  await editor.fill('新增行需要边界测试')
  await dialog.getByRole('button', { name: '重新保存', exact: true }).click()
  await expect(after).toBeFocused()
  await expect(dialog.getByText('新增行需要边界测试', { exact: true })).toBeVisible()
  await before.focus()
  await before.press('Enter')
  await editor.fill('删除侧需要补充说明')
  await dialog.getByRole('button', { name: '保存批注', exact: true }).click()
  await expect(before).toBeFocused()
  await dialog.getByRole('button', { name: /other.txt/ }).click()
  await dialog.getByRole('button', { name: /other.txt · 修改后第 1 行/ }).focus()
  await page.keyboard.press('Enter')
  await editor.fill('请同步另一份文件')
  await dialog.getByRole('button', { name: '保存批注', exact: true }).click()
  await expect(dialog.getByRole('button', { name: '查看批注（3）' })).toBeVisible()

  await page.reload()
  await open()
  await dialog.getByRole('button', { name: '并排', exact: true }).click()
  await dialog.getByRole('button', { name: '查看批注（3）' }).click()
  await expect(dialog.getByRole('checkbox')).toHaveCount(3)
  const removed = dialog.getByRole('article').filter({ hasText: '删除侧需要补充说明' })
  await removed.getByRole('button', { name: '定位', exact: true }).click()
  await expect(dialog.getByLabel('修改前', { exact: true })).toContainText('删除侧需要补充说明')
  await expect(before).toBeFocused()
  await page.screenshot({ path: info.outputPath('review-comments-split-dark.png') })
  await dialog.getByRole('button', { name: '查看批注（3）' }).click()
  await dialog
    .getByRole('article')
    .filter({ hasText: '请同步另一份文件' })
    .getByRole('checkbox')
    .click()
  await dialog.getByRole('button', { name: '预览交接（2）' }).click()
  await expect(dialog.getByRole('heading', { name: '预览交接 · Agent 聊天' })).toBeVisible()
  await expect(
    dialog.getByRole('article').getByText('删除侧需要补充说明', { exact: true })
  ).toBeVisible()
  await expect(
    dialog.getByRole('article').getByText('请同步另一份文件', { exact: true })
  ).toHaveCount(0)
  await page.screenshot({ path: info.outputPath('review-comments-agent-preview.png') })
  await dialog.getByRole('button', { name: '发送给原 Agent', exact: true }).click()
  await expect(dialog.getByText(/已发送 · 原会话已受理 2 条批注/)).toBeVisible()
  const stored = await workbench.get(path + 'comments' + query)
  const receipt = stored.items.find((item) => item.text === '删除侧需要补充说明').receipt
  expect(receipt.recipient.id).toBe(id)
  const repeated = await page.request.post(
    workbench.url + path + 'comments/' + receipt.batchId + '/send' + query
  )
  expect(repeated.ok(), await repeated.text()).toBe(true)
  expect(await repeated.json()).toEqual(receipt)
  await dialog.getByRole('button', { name: '查看会话', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('textbox', { name: 'Agent 消息内容' })).toHaveValue('保持原有草稿')
  const sent = await workbench.get(`/api/v1/agent/sessions/${id}/turns`)
  expect(sent).toHaveLength(1)
  expect(sent[0].request).toContain('新增行需要边界测试')

  await writeFile(join(source.root, 'orders file.txt'), 'inserted\nstart\nfollow-up code\nfinish\n')
  await run(source.root, 'add', '.')
  await run(source.root, 'commit', '-qm', 'follow-up revision')
  await page.getByRole('button', { name: '查看改动', exact: true }).click()
  await dialog.getByRole('button', { name: '查看批注（0）' }).click()
  await expect(dialog.getByRole('button', { name: '旧版本 3' })).toHaveAttribute(
    'aria-pressed',
    'true'
  )
  const historical = dialog.getByRole('article').filter({ hasText: '新增行需要边界测试' })
  await expect(historical.getByText('new code', { exact: true })).toBeVisible()
  await historical.getByRole('button', { name: '标记已解决', exact: true }).click()
  await historical.getByRole('button', { name: '重新打开', exact: true }).click()
  await historical.getByRole('button', { name: '复制到新版本', exact: true }).click()
  await dialog.getByRole('button', { name: /orders file.txt · 修改后第 3 行/ }).focus()
  await page.keyboard.press('Enter')
  await expect(editor).toHaveValue('新增行需要边界测试')
  await dialog.getByRole('button', { name: '保存批注', exact: true }).click()
  await expect(dialog.getByRole('button', { name: '查看批注（1）' })).toBeVisible()
})

test('Bot 单聊与群成员从自己的回复交接，旧快照或跨会话回复无法发送', async ({
  page,
  workbench
}, info) => {
  test.setTimeout(75_000)
  const { source, run, path, query } = await commentRepository(page, workbench)
  const first = await workbench.createBot('批注原执行者', 'codex')
  const second = await workbench.createBot('其他群成员', 'claude')
  const groupResponse = await page.request.post(workbench.url + '/api/v1/bots', {
    data: {
      kind: 'group',
      name: '批注协作群',
      provider: 'codex',
      avatar: 'research',
      members: [first, second],
      instructions: '',
      directory: ''
    }
  })
  expect(groupResponse.ok(), await groupResponse.text()).toBe(true)
  const group = (await workbench.get('/api/v1/bots')).catalog.find(
    (item) => item.name === '批注协作群'
  )
  expect(group?.id).toBeTruthy()
  const chatPath = (id) => '/api/v1/bots/' + id
  const reply = async (bot, memberId) => {
    const original = await page.request.post(workbench.url + chatPath(bot) + '/chat', {
      data: { id: crypto.randomUUID(), worktreeId: source.id, text: '原始执行任务', memberId }
    })
    expect(original.ok(), await original.text()).toBe(true)
    const conversation = (await workbench.get(chatPath(bot) + '/conversations'))[0]
    const messages = chatPath(bot) + '/conversations/' + conversation.id + '/messages'
    const history = await workbench.get(messages)
    return { conversation, messages, reply: history.messages.at(-1) }
  }
  const single = await reply(first)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '批注原执行者', exact: true }).click()
  const input = page.getByRole('textbox', { name: '消息内容' })
  await input.fill('保留 Bot 草稿')
  await page.getByRole('button', { name: '查看改动', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: /orders file.txt · 修改前第 2 行/ }).focus()
  await page.keyboard.press('Enter')
  await dialog.getByRole('textbox', { name: '批注正文' }).fill('请核对删除条件')
  await dialog.getByRole('button', { name: '保存批注', exact: true }).click()
  await dialog.getByRole('button', { name: '查看批注（1）' }).click()
  await dialog.getByRole('button', { name: '预览交接（1）' }).click()
  await expect(dialog.getByText('批注原执行者', { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: '发送给原 Bot', exact: true }).click()
  await expect(dialog.getByText(/已发送 · 原会话已受理 1 条批注/)).toBeVisible()
  await dialog.getByRole('button', { name: '查看会话', exact: true }).click()
  await expect(input).toHaveValue('保留 Bot 草稿')
  await expect
    .poll(async () => (await workbench.get(single.messages)).messages.at(-1)?.state)
    .toBe('completed')
  expect((await workbench.get(single.messages)).messages.at(-1)?.worktreeId).toBe(source.id)

  const crossSession = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), workspaceId: source.id, provider: 'codex' }
  })
  expect(crossSession.ok()).toBe(true)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await page.getByRole('button', { name: '审查与合并', exact: true }).click()
  await dialog.getByRole('button', { name: '查看批注（1）' }).click()
  await expect(
    dialog.getByRole('article').getByText('请核对删除条件', { exact: true })
  ).toBeVisible()
  await dialog.getByRole('button', { name: '查看会话', exact: true }).click()
  await expect(page.getByRole('region', { name: '历史对话' })).toBeVisible()
  await expect(input).toHaveValue('保留 Bot 草稿')

  const grouped = await reply(group.id, second)
  const review = await workbench.get(path + 'review' + query)
  const version = {
    key: review.key,
    sourceCommit: review.source.commit,
    targetCommit: review.target.commit,
    baseCommit: review.baseCommit
  }
  const {
    path: linePath,
    side,
    line
  } = review.lines.find((entry) => entry.side === 'after' && entry.path === 'orders file.txt')
  const anchor = { path: linePath, side, line }
  const next = await page.request.post(workbench.url + path + 'comments' + query, {
    data: {
      id: crypto.randomUUID(),
      revision: 0,
      action: 'save',
      version,
      anchor,
      text: '只发给原群成员'
    }
  })
  expect(next.ok(), await next.text()).toBe(true)
  const { id, revision } = await next.json()
  const destination = {
    kind: 'bot',
    id: group.id,
    conversationId: grouped.conversation.id,
    replyId: grouped.reply.id
  }
  const wrong = await page.request.post(workbench.url + path + 'comments/preview' + query, {
    data: {
      id: crypto.randomUUID(),
      version,
      entries: [{ id, revision }],
      recipient: { ...destination, replyId: single.reply.id }
    }
  })
  expect(wrong.status()).toBe(404)
  await page.getByRole('button', { name: '批注协作群', exact: true }).click()
  await page.getByRole('button', { name: '查看改动', exact: true }).click()
  await dialog.getByRole('button', { name: '查看批注（2）' }).click()
  await dialog.getByRole('button', { name: '预览交接（1）' }).click()
  await expect(dialog.getByText('@其他群成员', { exact: true })).toBeVisible()
  await page.screenshot({ path: info.outputPath('review-comments-bot-preview.png') })
  await dialog.getByRole('button', { name: '发送给原 Bot', exact: true }).click()
  await expect(dialog.getByText(/已发送 · 原会话已受理 1 条批注/)).toBeVisible()
  await expect
    .poll(async () => (await workbench.get(grouped.messages)).messages.at(-1)?.state)
    .toBe('completed')
  const result = (await workbench.get(grouped.messages)).messages.slice(-2)
  expect(result[0].body).toContain('只发给原群成员')
  expect(result[1].speakerId).toBe(second)
  expect(result[1].worktreeId).toBe(source.id)

  const staleComment = await page.request.post(workbench.url + path + 'comments' + query, {
    data: {
      id: crypto.randomUUID(),
      revision: 0,
      action: 'save',
      version,
      anchor,
      text: '提交后应阻止发送'
    }
  })
  expect(staleComment.ok(), await staleComment.text()).toBe(true)
  const stale = await staleComment.json()
  const staleBatch = crypto.randomUUID()
  const preview = await page.request.post(workbench.url + path + 'comments/preview' + query, {
    data: {
      id: staleBatch,
      version,
      entries: [{ id: stale.id, revision: stale.revision }],
      recipient: destination
    }
  })
  expect(preview.ok(), await preview.text()).toBe(true)
  await run(source.root, 'commit', '--allow-empty', '-qm', 'new review snapshot')
  expect(
    (
      await page.request.post(workbench.url + path + 'comments/' + staleBatch + '/send' + query)
    ).status()
  ).toBe(409)
  const preserved = (await workbench.get(path + 'comments' + query)).items.find(
    (item) => item.id === stale.id
  )
  expect(preserved.text).toBe('提交后应阻止发送')
  expect(preserved.receipt).toBeUndefined()

  const removed = await page.request.post(workbench.url + path + 'remove', { data: {} })
  expect(removed.ok(), await removed.text()).toBe(true)
  await page.reload()
  await page.getByRole('button', { name: '批注协作群', exact: true }).click()
  await page.getByRole('button', { name: '查看历史批注', exact: true }).click()
  await expect(dialog.getByRole('heading', { name: '历史批注', exact: true })).toBeVisible()
  await expect(dialog.getByText('提交后应阻止发送', { exact: true })).toBeVisible()
})

test('独立终端批注复制并打开原 PTY，未确认空白输入时保留输入现场', async ({
  page,
  workbench
}, info) => {
  test.skip(process.platform === 'win32', '使用 POSIX PTY 夹具')
  const submitted = join(workbench.directory, 'terminal-submitted.txt')
  workbench.codexTerminalProgram = join(workbench.directory, 'codex-review-fixture')
  await writeFile(
    workbench.codexTerminalProgram,
    '#!/bin/sh\nprintf "原 PTY 输入状态未知\\n"\nIFS= read -r value\nprintf "%s" "$value" > "' +
      submitted +
      '"\n',
    { mode: 0o700 }
  )
  await workbench.restart()
  const { source } = await commentRepository(page, workbench)
  const id = crypto.randomUUID()
  const endpoint = '/api/v1/settings/ai/profiles/codex/terminal/' + id
  const started = await page.request.post(workbench.url + endpoint, {
    data: { workspaceId: source.id, recordHistory: true }
  })
  expect(started.ok(), await started.text()).toBe(true)
  await expect.poll(async () => (await workbench.get(endpoint + '?after=0')).state).toBe('running')
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.setViewportSize({ width: 540, height: 900 })
  await page.addInitScript(() => {
    localStorage.setItem('yqm-bot.web.theme', 'green')
    localStorage.setItem('yqm-bot.web.color-mode', 'light')
  })
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const terminal = page.getByRole('region', { name: 'Agent 原生 CLI 终端' })
  await expect(terminal.locator('.xterm-accessibility-tree')).toContainText('原 PTY 输入状态未知')
  await page.getByRole('button', { name: '审查与合并', exact: true }).click()
  const dialog = page.getByRole('dialog')
  // 明确给行按钮点击能力，与依靠鼠标悬停的桌面路径独立。
  await dialog.getByRole('button', { name: /orders file.txt · 修改后第 2 行/ }).focus()
  await page.keyboard.press('Enter')
  await dialog.getByRole('textbox', { name: '批注正文' }).fill('终端后续检查')
  await dialog.getByRole('button', { name: '保存批注', exact: true }).click()
  await dialog.getByRole('button', { name: '查看批注（1）' }).click()
  await dialog.getByRole('button', { name: '预览交接（1）' }).click()
  await expect(dialog.getByRole('heading', { name: '带到原终端' })).toBeVisible()
  await expect(dialog.getByText('原终端输入状态未确认')).toBeVisible()
  await expect(dialog.getByRole('button', { name: '粘贴到输入框', exact: true })).toHaveCount(0)
  await expect(dialog).toHaveCSS('width', '540px')
  await page.screenshot({ path: info.outputPath('review-comments-terminal-light.png') })
  await dialog.getByRole('button', { name: '复制批注', exact: true }).click()
  await expect(dialog.getByRole('status')).toHaveText('已复制批注')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('终端后续检查')
  await dialog.getByRole('button', { name: '查看原终端', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(terminal).toBeVisible()
  expect((await workbench.get(endpoint + '?after=0')).state).toBe('running')
  await expect(access(submitted)).rejects.toThrow()
})
