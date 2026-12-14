import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 技能设置及同源接口的固定入口。 */
const skillsPage = '/?workspace=settings&section=skills'
const api = '/api/v1/settings/skills'

/** 按 Figma 画板尺寸记录真实浏览器状态。
 * @param {import('@playwright/test').Page} page 工作台页面。
 * @param {string} state 当前截图状态。
 * @returns {Promise<void>} 已写入截图或无需留档。
 */
async function capture(page, state) {
  if (process.env.YQM_SKILL_SCREENSHOTS)
    await page.screenshot({
      path: join(process.env.YQM_SKILL_SCREENSHOTS, state + '.png'),
      animations: 'disabled'
    })
}

test('Skill 多轮创建保持对话直至真实保存，关闭后仍可查看生成进度', async ({ page, workbench }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url + skillsPage)
  await expect(page.getByRole('heading', { name: '还没有个人 Skill' })).toBeVisible()
  await capture(page, '01-empty')
  await page.getByRole('button', { name: '创建 Skill', exact: true }).first().click()
  const dialog = page.getByRole('dialog', { name: '创建 Skill' })
  const chat = dialog.getByRole('log', { name: 'Skill 创建对话' })
  const input = dialog.getByRole('textbox', { name: 'Skill 对话消息' })
  await expect(
    chat.getByText('请告诉我你的 Skill 创意。你希望它做什么，最后输出什么？')
  ).toBeVisible()
  await dialog.getByRole('combobox', { name: '选择 Agent' }).click()
  await page.getByRole('option', { name: 'Codex', exact: true }).click()
  await capture(page, '02-first-question')
  await input.fill('把一周的 Git 提交整理成周报。')
  await input.press('Enter')
  await expect(chat.getByText('统计范围按自然周，还是最近 7 天？')).toBeVisible()
  await expect(dialog.getByText('待回复')).toBeVisible()
  await capture(page, '03-clarify')
  await input.fill('最近 7 天。只记录已经提交的改动。')
  await dialog.getByRole('button', { name: '发送' }).click()
  await expect(dialog.getByRole('listitem').filter({ hasText: '生成 Skill' })).toHaveAttribute(
    'aria-current',
    'step'
  )
  await expect(chat.getByText('当前仓库，最近 7 天。无提交时写「本周暂无变更」。')).toBeVisible()
  await expect(input).toBeVisible()
  await expect(dialog.getByText('已成功创建')).toHaveCount(0)
  await capture(page, '04-generating-chat')
  await dialog.getByRole('button', { name: '关闭', exact: true }).first().click()
  await expect(dialog).toBeHidden()
  await page.getByRole('button', { name: '查看进度' }).click()
  await expect(input).toBeVisible()
  await expect(dialog.getByText('已成功创建')).toBeVisible()
  await expect(chat).toBeHidden()
  await capture(page, '05-saved')
  const directory = join(workbench.directory, 'skill', 'weekly-report')
  expect(await readFile(join(directory, 'SKILL.md'), 'utf8')).toContain('# 提交周报')
  expect(await readFile(join(directory, 'references', 'report-template.md'), 'utf8')).toContain(
    '待跟进'
  )
  await dialog.getByRole('button', { name: '查看 Skill' }).click()
  await expect(
    page
      .locator('.settings-header')
      .getByRole('heading', { name: '提交周报', exact: true, level: 1 })
  ).toBeVisible()
  await expect(page.getByRole('heading', { name: '执行步骤', exact: true })).toBeVisible()
  await capture(page, '06-detail')
  await page.getByRole('button', { name: 'references', exact: true }).click()
  await expect(page.getByRole('button', { name: 'report-template.md' })).toBeHidden()
  await page.getByRole('button', { name: 'references', exact: true }).click()
  await page.getByRole('button', { name: 'report-template.md' }).click()
  await expect(page.getByRole('heading', { name: '周报模板' })).toBeVisible()
  await page
    .getByRole('navigation', { name: '设置分类' })
    .getByRole('button', { name: '我的 Skills' })
    .click()
  await expect(page.getByRole('row', { name: /提交周报/ })).toBeVisible()
  await capture(page, '07-list')
  await workbench.restart()
  await page.goto(workbench.url + skillsPage)
  await expect(page.getByRole('row', { name: /提交周报/ })).toBeVisible()
})

test('技能导入本机目录，保留冲突原件并支持搜索、编辑和删除', async ({ page, workbench }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(workbench.url + skillsPage)
  const folder = join(workbench.directory, 'release-review')
  await mkdir(join(folder, 'references'), { recursive: true })
  const original =
    '---\nname: release-review\ndescription: 按清单检查发布前的风险、版本和回归结果。\n---\n# 发布前检查\n'
  await writeFile(join(folder, 'SKILL.md'), original)
  await writeFile(join(folder, 'references', 'notes.bin'), Buffer.from([0, 255, 1]))
  const invalid = join(workbench.directory, 'not-a-skill')
  await mkdir(invalid)
  await writeFile(join(invalid, 'README.md'), '# No skill')
  const importButton = page.getByRole('button', { name: '导入 Skill', exact: true }).first()
  const dialog = page.getByRole('dialog', { name: '导入 Skill', exact: true })
  const picker = dialog.locator('input[type=file]')
  await importButton.click()
  await capture(page, '08-import')
  await picker.setInputFiles(invalid)
  await expect(dialog.getByRole('alert')).toContainText('目录缺少 SKILL.md')
  await picker.setInputFiles(folder)
  await expect(dialog.getByText('校验通过')).toBeVisible()
  await expect(await workbench.get(api)).toEqual([])
  await capture(page, '09-import-preview')
  await dialog.getByRole('button', { name: '确认导入' }).click()
  await expect(dialog).toBeHidden()
  const saved = join(workbench.directory, 'skill', 'release-review')
  expect(await readFile(join(saved, 'references', 'notes.bin'))).toEqual(Buffer.from([0, 255, 1]))

  await importButton.click()
  await picker.setInputFiles(folder)
  await dialog.getByRole('button', { name: '确认导入' }).click()
  await expect(dialog.getByRole('alert')).toContainText('同名 Skill 已存在')
  await dialog.getByRole('textbox', { name: '修改目录名称' }).fill('release-review-copy')
  await dialog.getByRole('button', { name: '确认导入' }).click()
  await expect(dialog).toBeHidden()
  expect(await readFile(join(saved, 'SKILL.md'), 'utf8')).toBe(original)

  const query = page.getByRole('searchbox', { name: '搜索' })
  await query.fill('release-review-copy')
  await expect(page.getByRole('row')).toHaveCount(2)
  await page.getByRole('button', { name: '查看 发布前检查' }).click()
  await page.getByRole('button', { name: '编辑 Skill', exact: true }).click()
  const edit = page.getByRole('dialog', { name: '编辑 Skill' })
  await expect(edit.getByRole('textbox')).toHaveValue(original)
  await capture(page, '10-edit')
  await edit.getByRole('textbox').fill('# 发布清单\n\n确认回归结果。')
  await edit.getByRole('button', { name: '保存修改' }).click()
  await expect(
    page.locator('.settings-header').getByRole('heading', { name: '发布清单', level: 1 })
  ).toBeVisible()
  await page.getByRole('button', { name: '删除', exact: true }).click()
  const remove = page.getByRole('dialog', { name: '删除「发布清单」？' })
  await capture(page, '11-delete')
  await remove.getByRole('button', { name: '取消' }).click()
  await expect(
    page.locator('.settings-header').getByRole('heading', { name: '发布清单', level: 1 })
  ).toBeVisible()
  await page.getByRole('button', { name: '删除', exact: true }).click()
  await remove.getByRole('button', { name: '删除 Skill' }).click()
  await expect(page.getByText('已删除 发布清单')).toBeVisible()
  expect((await workbench.get(api)).map(({ id }) => id)).toEqual(['release-review'])

  await page.getByRole('button', { name: '外观', exact: true }).click()
  await page.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await page.getByRole('button', { name: '浅色', exact: true }).click()
  await page.setViewportSize({ width: 390, height: 760 })
  await page.getByRole('button', { name: '我的 Skills', exact: true }).click()
  await page.getByRole('button', { name: '创建 Skill', exact: true }).click()
  await expect(page.getByRole('dialog', { name: '创建 Skill' })).toBeVisible()
  const draft = page.getByRole('textbox', { name: 'Skill 对话消息' })
  await expect(draft).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'light')
  await capture(page, '12-narrow-theme')
  await draft.fill('主题切换期间保留的想法')
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: '外观', exact: true }).click()
  await page.getByRole('button', { name: '深色', exact: true }).click()
  await page.getByRole('button', { name: '我的 Skills', exact: true }).click()
  await page.getByRole('button', { name: '继续核对' }).click()
  await expect(draft).toHaveValue('主题切换期间保留的想法')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-mode', 'dark')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'blue')
})
