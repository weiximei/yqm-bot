import { execFile } from 'node:child_process'
import { chmod, mkdir, readdir, readFile, realpath, stat, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { expect, test } from './workbench.mjs'

/** 核对弹窗与可见输入框的外边缘平齐，并留在当前视口中。
 * @param {import('@playwright/test').Locator} input 当前工作台的消息输入。
 * @returns {Promise<void>} 弹窗渲染并完成对齐检查。
 */
async function expectAlignedPopover(input) {
  await expect
    .poll(() =>
      input.evaluate((field) => {
        const composer = field.closest('[data-slot="input-group"]')?.getBoundingClientRect()
        const panel = document
          .getElementById(field.getAttribute('aria-controls') ?? '')
          ?.parentElement?.getBoundingClientRect()
        return (
          !!composer &&
          !!panel &&
          Math.abs(panel.left - composer.left) < 1 &&
          Math.abs(panel.right - composer.right) < 1 &&
          panel.left >= 0 &&
          panel.right <= window.innerWidth
        )
      })
    )
    .toBe(true)
}

test('Bot 输入 $ 显示 CLI Skill，筛选并填入 Claude 原生调用', async ({ page, workbench }) => {
  const root = join(workbench.directory, 'isolated-claude', 'skills')
  for (const [name, entry] of [
    ['release-check', 'description: 检查发布'],
    ['write-notes', 'description: 写说明'],
    ['tool-managed', 'description: 由工具调用\nuser-invocable: false']
  ]) {
    await mkdir(join(root, name), { recursive: true })
    await writeFile(join(root, name, 'SKILL.md'), `---\nname: ${name}\n${entry}\n---\n测试内容\n`)
  }
  await workbench.createBot('Skill 助手', 'claude')
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Skill 助手', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const input = chat.getByRole('textbox', { name: '消息内容' })
  const skills = chat.getByRole('listbox', { name: 'CLI Skill' })
  await expect(input).toBeEditable()
  await input.press('$')
  await expect(skills.getByRole('option')).toHaveCount(2)
  await expect(skills).toContainText('检查发布')
  await expectAlignedPopover(input)
  await page.setViewportSize({ width: 375, height: 812 })
  await page.getByRole('button', { name: 'Skill 助手', exact: true }).click()
  await input.fill('')
  await input.press('$')
  await expect(skills.getByRole('option')).toHaveCount(2)
  await expectAlignedPopover(input)
  await input.press('w')
  await expect(skills.getByRole('option')).toHaveCount(1)
  await expect(skills.getByRole('option')).toContainText('$write-notes')
  await input.press('Escape')
  await expect(skills).toHaveCount(0)
  await expect(input).toHaveValue('$w')
  await input.fill('')
  await input.press('$')
  await skills.getByRole('option', { name: /\$release-check/ }).click()
  await expect(input).toHaveValue('/release-check ')
  expect(await workbench.acpEvents()).not.toContain('session/prompt')
})

test('Agent 显示工作区原生 Skill，隐藏禁用项并保留参数', async ({ page, workbench }) => {
  test.skip(process.platform === 'win32', '原生 CLI 夹具使用 POSIX 启动入口')
  const program = join(workbench.directory, 'codex')
  const fixture = await readFile(new URL('./fixtures/app-server.cjs', import.meta.url), 'utf8')
  await writeFile(program, '#!/usr/bin/env node\n' + fixture)
  await chmod(program, 0o700)
  workbench.codexTerminalProgram = program
  await workbench.restart()
  const root = join(workbench.directory, 'Skill 项目')
  await mkdir(root)
  const saved = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
    data: { id: crypto.randomUUID(), version: 0, name: 'Skill 项目', root }
  })
  expect(saved.ok()).toBe(true)
  const workspace = await saved.json()
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex', workspaceId: workspace.id }
  })
  expect(created.ok()).toBe(true)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const input = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  const skills = agent.getByRole('listbox', { name: 'CLI Skill' })
  await input.press('$')
  await expect(skills.getByRole('option')).toHaveCount(3)
  await expect(skills.getByRole('option', { name: /\$project-skill.*来源项目/ })).toBeVisible()
  await expectAlignedPopover(input)
  await page.setViewportSize({ width: 375, height: 812 })
  await expectAlignedPopover(input)
  await input.fill('$rel 发布参数')
  await input.press('Home')
  await input.press('ArrowRight')
  await input.press('ArrowRight')
  await expect(skills.getByRole('option')).toHaveCount(2)
  await input.press('Enter')
  await expect(input).toHaveValue('$release-check 发布参数')
  expect(await workbench.acpEvents()).not.toContain('session/prompt')
})

test('Bot 和 Agent 显示 Codex ACP 完整 Skill 并原样调用，包含续接', async ({ page, workbench }) => {
  const marker = workbench.eventsPath + '.native-session'
  await writeFile(marker, 'resume')
  await writeFile(
    marker + '.commands',
    JSON.stringify([
      { name: 'status', description: '状态' },
      { name: '$plugin.example:项目检查', description: '插件 Skill' },
      ...Array.from({ length: 62 }, (_, index) => ({
        name: '$skill-' + (index + 1),
        description: '原生 Skill ' + (index + 1)
      }))
    ])
  )
  await workbench.createBot('Codex Skill 助手', 'codex')
  const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex' }
  })
  expect(session.ok()).toBe(true)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: 'Codex Skill 助手', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话' })
  const botInput = bot.getByRole('textbox', { name: '消息内容' })
  const botSkills = bot.getByRole('listbox', { name: 'CLI Skill' })
  const first = '$plugin.example:项目检查 Bot 参数'
  const second = '$skill-62 续接参数'
  await expect(botInput).toBeEditable()
  await botInput.press('$')
  await expect(botSkills.getByRole('option')).toHaveCount(63)
  await botSkills.getByRole('option', { name: /插件 Skill/ }).click()
  await expect(botInput).toHaveValue('$plugin.example:项目检查 ')
  await botInput.fill(first)
  await bot.getByRole('button', { name: '发送消息' }).click()
  await expect(bot.getByText('Codex 已执行 ' + first, { exact: true })).toBeVisible()
  await expect(botInput).toBeEditable()
  await botInput.press('/')
  const slash = bot
    .getByRole('listbox', { name: 'CLI 命令' })
    .getByRole('group', { name: 'CLI 原生命令 · 当前连接' })
  await expect(slash.getByRole('option')).toHaveCount(1)
  await expect(slash.getByRole('option')).toContainText('/status')
  await botInput.fill('')
  await botInput.press('$')
  await expect(botSkills.getByRole('option')).toHaveCount(63)
  await botSkills.getByRole('option', { name: /\$skill-62 / }).click()
  await botInput.fill(second)
  await bot.getByRole('button', { name: '发送消息' }).click()
  await expect(bot.getByText('Codex 已执行 ' + second, { exact: true })).toBeVisible()

  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const agentInput = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await expect(agentInput).toBeEditable()
  await agentInput.press('$')
  const agentSkills = agent.getByRole('listbox', { name: 'CLI Skill' })
  await expect(agentSkills.getByRole('option')).toHaveCount(63)
  await agentSkills.getByRole('option', { name: /插件 Skill/ }).click()
  const third = '$plugin.example:项目检查 Agent 参数'
  await agentInput.fill(third)
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByText('Codex 已执行 ' + third, { exact: true })).toBeVisible()

  const events = (await workbench.acpEvents()).trim().split('\n').map(JSON.parse)
  const methods = events.filter((event) => event.method === 'session/prompt')
  expect(methods.map((event) => event.cliText)).toEqual([first, second, third])
  const beforeSecond = events.slice(events.indexOf(methods[0]), events.indexOf(methods[1]))
  expect(beforeSecond.some((event) => event.method === 'session/resume')).toBe(true)
})

test('平台 Skill 在支持和不支持额外目录的 CLI 均可读取并运行附带文件', async ({
  page,
  workbench
}) => {
  const marker = workbench.eventsPath + '.skill-files'
  const root = join(workbench.directory, '平台 Skill 项目')
  const library = join(workbench.directory, 'skill', 'skill-with-files')
  await mkdir(root)
  const execGit = promisify(execFile)
  await execGit('git', ['init', '--quiet'], { cwd: root })
  await writeFile(join(root, 'project.txt'), '原项目文件')
  for (const folder of ['templates', 'references', 'scripts'])
    await mkdir(join(library, folder), { recursive: true })
  await writeFile(marker, '')
  await writeFile(
    join(library, 'SKILL.md'),
    '# 平台周报\n\n使用 templates/report.md、references/data.txt 和 scripts/summary.cjs。'
  )
  await writeFile(join(library, 'templates', 'report.md'), '模板已读取')
  await writeFile(join(library, 'references', 'data.txt'), '资料已读取')
  await writeFile(
    join(library, 'scripts', 'summary.cjs'),
    '#!/usr/bin/env node\nconsole.log("脚本已运行")\n'
  )
  const saved = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
    data: { id: crypto.randomUUID(), version: 0, name: '平台 Skill 项目', root }
  })
  expect(saved.ok()).toBe(true)
  const workspace = await saved.json()
  await workbench.createBot('完整 Skill Bot', 'codex')
  const session = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'claude', workspaceId: workspace.id }
  })
  expect(session.ok()).toBe(true)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '完整 Skill Bot', exact: true }).click()
  const chat = page.getByRole('region', { name: '历史对话' })
  const botInput = chat.getByRole('textbox', { name: '消息内容' })
  await expect(botInput).toBeEditable()
  await botInput.press('$')
  await chat.getByRole('option', { name: /平台周报.*来源平台/ }).click()
  await botInput.fill((await botInput.inputValue()) + '完整 Skill 文件夹具')
  await chat.getByRole('button', { name: '发送消息' }).click()
  const output = '模板已读取 / 资料已读取 / 脚本已运行'
  await expect(chat.getByText(output, { exact: true })).toBeVisible()
  await expect(botInput).toBeEditable()

  await page.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  const agentInput = agent.getByRole('textbox', { name: 'Agent 消息内容' })
  await expect(agentInput).toBeEditable()
  await agentInput.press('$')
  await agent.getByRole('option', { name: /平台周报.*来源平台/ }).click()
  await agentInput.fill((await agentInput.inputValue()) + '完整 Skill 文件夹具 等待停止')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await expect(agent.getByText(output, { exact: true })).toBeVisible()
  const uses = (await readFile(marker + '.used', 'utf8')).trim().split('\n').map(JSON.parse)
  expect(uses).toHaveLength(2)
  expect(uses[0]).toMatchObject({ provider: 'codex', additionalDirectories: [uses[0].directory] })
  expect(uses[1]).toMatchObject({
    provider: 'claude',
    cwd: await realpath(root),
    additionalDirectories: []
  })
  await expect
    .poll(() => readFile(join(uses[1].directory, 'templates', 'report.md'), 'utf8'))
    .toBe('模板已读取')
  await execGit('git', ['add', '-A'], { cwd: root })
  const { stdout: staged } = await execGit('git', ['diff', '--cached', '--name-only'], {
    cwd: root
  })
  expect(staged.trim()).toBe('project.txt')
  await agent.getByRole('button', { name: '停止', exact: true }).click()
  for (const { directory } of uses) {
    await expect.poll(() => stat(directory).catch((error) => error.code)).toBe('ENOENT')
  }
  expect(await readdir(join(root, '.yqm-bot'))).toEqual(['.gitignore'])
  expect(await readFile(join(root, 'project.txt'), 'utf8')).toBe('原项目文件')
  expect(await readFile(join(library, 'references', 'data.txt'), 'utf8')).toBe('资料已读取')
})
