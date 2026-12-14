import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

test('工作台左侧列表在侧栏右缘滚动，窄屏测试导航仍可横向滚动', async ({ page, workbench }) => {
  for (let index = 1; index <= 14; index++) {
    const name = `滚动验证项目 ${index}`
    const root = join(workbench.directory, `project-${index}`)
    await mkdir(root)
    const workspace = await page.request.put(workbench.url + '/api/v1/settings/workspaces', {
      data: { id: crypto.randomUUID(), version: 0, name, root, createTestingProject: true }
    })
    expect(workspace.ok(), await workspace.text()).toBe(true)
    await workbench.createBot(`滚动验证 Bot ${index}`, 'codex')
  }

  await page.setViewportSize({ width: 1260, height: 480 })
  await page.goto(workbench.url)
  const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
  const testingNav = page.getByRole('navigation', { name: 'AI 测试导航' })
  const sidebars = [
    ['Bot', page.getByRole('complementary', { name: '我的 Bot' })],
    ['Agent 工作台', page.getByRole('complementary', { name: 'Agent 项目' })],
    ['AI 测试', page.locator('aside').filter({ has: testingNav })]
  ]

  for (const [tab, sidebar] of sidebars) {
    await navigation.getByRole('button', { name: tab, exact: true }).click()
    const list = sidebar.locator('.sidebar-scroll')
    await expect(list).toBeVisible()
    await expect
      .poll(() => list.evaluate(({ scrollHeight, clientHeight }) => scrollHeight - clientHeight))
      .toBeGreaterThan(0)
    const panelBox = await sidebar.boundingBox()
    const listBox = await list.boundingBox()
    expect(listBox.x).toBeGreaterThan(panelBox.x)
    expect(listBox.x + listBox.width).toBe(panelBox.x + panelBox.width)
    await page.mouse.move(listBox.x + listBox.width / 2, listBox.y + 24)
    await page.mouse.wheel(0, 220)
    await expect.poll(() => list.evaluate((element) => element.scrollTop)).toBeGreaterThan(0)
  }

  await page.setViewportSize({ width: 390, height: 640 })
  await expect
    .poll(() => testingNav.evaluate(({ scrollWidth, clientWidth }) => scrollWidth - clientWidth))
    .toBeGreaterThan(0)
  const navBox = await testingNav.boundingBox()
  await page.mouse.move(navBox.x + navBox.width / 2, navBox.y + navBox.height / 2)
  await page.mouse.wheel(250, 0)
  await expect.poll(() => testingNav.evaluate((element) => element.scrollLeft)).toBeGreaterThan(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})
