import { expect, test } from './workbench.mjs'
import branding from '../../brand/brand.json' with { type: 'json' }

test('仅 MyGo 工作台为原生控件留位，并随全屏和工作台外观更新', async ({ page, workbench }) => {
  await page.setViewportSize({ width: 640, height: 480 })
  await page.goto(workbench.url)
  await expect(page).toHaveTitle(branding.name)
  const titlebar = page.locator('.desktop-titlebar')
  const workspace = page.locator('.web-workspace')
  const themeColor = page.locator('meta[name="theme-color"]')
  await expect(workspace).toHaveCSS('height', '480px')
  await expect(titlebar).toHaveCount(0)
  await expect(themeColor).toHaveCount(0)

  const health = await fetch(workbench.url + '/api/v1/health')
  const dataId = health.headers.get('x-yqm-desktop-data-id')
  expect(dataId).toMatch(/^[a-f0-9]{64}$/)
  await page.addInitScript((id) => {
    Object.defineProperty(window, 'yqmDesktopDataId', { value: id })
  }, dataId)
  await page.reload()
  await expect(titlebar).toHaveText(branding.name)
  await page.addInitScript(() => {
    Object.defineProperty(window, 'yqmDesktopAppName', { value: '桌面工作台' })
  })
  await page.reload()
  await expect(titlebar).toHaveText('桌面工作台')
  await expect(page).toHaveTitle('桌面工作台')

  // 用 MyGo 的布局契约模拟左侧、右侧和全屏。系统按钮点击由实际 MyGo 窗口验收。
  for (const [left, right, height, bottom] of [
    [76, 0, 28, 30],
    [0, 138, 36, 36],
    [0, 0, 0, 0]
  ]) {
    await page.evaluate(
      ({ left, right, height, bottom }) => {
        const style = document.documentElement.style
        style.setProperty('--mygo-titlebar-height', `${height}px`)
        style.setProperty('--mygo-titlebar-controls-bottom', `${bottom}px`)
        style.setProperty('--mygo-titlebar-inset-left', `${left}px`)
        style.setProperty('--mygo-titlebar-inset-right', `${right}px`)
      },
      { left, right, height, bottom }
    )
    await expect(titlebar).toHaveCSS('height', `${bottom}px`)
    await expect(titlebar).toHaveCSS('padding-left', `${Math.max(left, right)}px`)
    await expect(titlebar).toHaveCSS('padding-right', `${Math.max(left, right)}px`)
    await expect(workspace).toHaveCSS('height', `${480 - bottom}px`)
  }

  const dark = await themeColor.getAttribute('content')
  expect(dark).toBeTruthy()
  await page.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await settings.getByRole('button', { name: '外观', exact: true }).click()
  await settings.getByRole('button', { name: '雾霭蓝', exact: true }).click()
  await settings.getByRole('button', { name: '浅色', exact: true }).click()
  await expect(themeColor).not.toHaveAttribute('content', dark)
  const light = await themeColor.getAttribute('content')
  expect(light).toBeTruthy()
  await page.reload()
  await expect(themeColor).toHaveAttribute('content', light)
})

test('macOS 的 Bot 与 Agent 在内容区为下移的原生按钮留位', async ({ page, workbench }) => {
  const health = await fetch(workbench.url + '/api/v1/health')
  const dataId = health.headers.get('x-yqm-desktop-data-id')
  expect(dataId).toMatch(/^[a-f0-9]{64}$/)
  await page.addInitScript((id) => {
    Object.defineProperty(window, 'yqmDesktopDataId', { value: id })
    Object.defineProperty(window, 'yqmDesktopInsetTrafficLights', { value: true })
  }, dataId)
  await page.setViewportSize({ width: 1260, height: 820 })
  await page.goto(workbench.url)
  await page.addStyleTag({
    content:
      ':root { --mygo-titlebar-height: 50px; --mygo-titlebar-inset-left: 84px; --mygo-titlebar-controls-bottom: 32px; }'
  })

  await expect(page.locator('.desktop-titlebar')).toHaveCount(0)
  await expect(page.locator('.web-workspace')).toHaveCSS('height', '820px')
  const agentTabs = page.locator('.agent-titlebar')
  const agentSearch = page.getByRole('textbox', { name: '搜索项目或对话' })
  const strip = page.locator('.agent-traffic-light-area')
  await expect(agentTabs).toBeVisible()
  expect((await agentTabs.boundingBox()).y).toBe(0)
  await expect(strip).toHaveCSS('height', '50px')
  expect((await strip.boundingBox()).y).toBe(0)
  expect((await agentSearch.boundingBox()).y).toBeGreaterThan(50)
  await page.getByRole('button', { name: '收起项目侧栏' }).click()
  const expandAgent = page.getByRole('button', { name: '展开项目侧栏' })
  expect((await expandAgent.boundingBox()).x).toBeGreaterThan(84)
  await expandAgent.click()
  await expect(agentSearch).toBeVisible()

  const nav = page.getByRole('navigation', { name: '全局悬浮导航' })
  await nav.getByRole('button', { name: 'Bot', exact: true }).click()
  const botHeader = page.locator('.bot-window-header')
  const botHeading = page.getByRole('heading', { name: '我的 Bot', exact: true })
  const botSearch = page.getByRole('textbox', { name: '搜索 Bot', exact: true })
  await expect(botHeader).toHaveCSS('height', '50px')
  expect((await botHeader.boundingBox()).y).toBe(0)
  await expect(botHeading).toBeVisible()
  expect((await botHeading.boundingBox()).y).toBeGreaterThan(50)
  expect((await botSearch.boundingBox()).y).toBeGreaterThan((await botHeading.boundingBox()).y)
  // MyGo 的 50px 区域在交通灯上下留出等量空间，原生按钮中心在 25px。
  const collapseBot = page.getByRole('button', { name: '收起 Bot 侧栏' })
  const expandedIcon = await collapseBot.locator('[data-bot-icon="collapse"]').boundingBox()
  expect(expandedIcon.y + expandedIcon.height / 2).toBe(25)
  await collapseBot.click()
  const expandBot = page.getByRole('button', { name: '展开 Bot 侧栏' })
  expect((await expandBot.boundingBox()).x).toBeGreaterThan(84)
  const collapsedIcon = await expandBot.locator('[data-bot-icon="collapse"]').boundingBox()
  expect(collapsedIcon.y + collapsedIcon.height / 2).toBe(25)
  await expandBot.click()
  await expect(botSearch).toBeVisible()

  await page.addStyleTag({
    content:
      ':root { --mygo-titlebar-height: 0px; --mygo-titlebar-inset-left: 0px; --mygo-titlebar-controls-bottom: 0px; }'
  })
  await expect(botHeader).toHaveCSS('height', '36px')
  await nav.getByRole('button', { name: 'Agent 工作台' }).click()
  await expect(strip).toHaveCSS('height', '0px')
})

for (const platform of ['macOS', 'Windows']) {
  test(`${platform} AI 测试将原生控件留在工作台顶部并支持侧栏折叠`, async ({ page, workbench }) => {
    const health = await fetch(workbench.url + '/api/v1/health')
    const dataId = health.headers.get('x-yqm-desktop-data-id')
    expect(dataId).toMatch(/^[a-f0-9]{64}$/)
    const windows = platform === 'Windows'
    await page.addInitScript(
      ({ id, right }) => {
        Object.defineProperties(window, {
          yqmDesktopDataId: { value: id },
          yqmDesktopInsetTrafficLights: { value: !right },
          yqmDesktopRightWindowControls: { value: right }
        })
      },
      { id: dataId, right: windows }
    )
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(workbench.url)
    await page.addStyleTag({
      content: `:root { --mygo-titlebar-height: ${windows ? 52 : 50}px;
        --mygo-titlebar-inset-left: ${windows ? 0 : 84}px;
        --mygo-titlebar-inset-right: ${windows ? 138 : 0}px; }`
    })
    const navigation = page.getByRole('navigation', { name: '全局悬浮导航' })
    await navigation.getByRole('button', { name: 'AI 测试', exact: true }).click()
    await expect(page.locator('.desktop-titlebar')).toHaveCount(0)
    const toolbar = page.locator('.testing-toolbar')
    await expect(toolbar).toBeVisible()
    expect(await toolbar.boundingBox()).toMatchObject({ x: 288, y: 0, width: 1128, height: 52 })
    const sidebar = page.locator('.testing-sidebar')
    const sidebarNav = sidebar.getByRole('navigation', { name: 'AI 测试导航' })
    expect((await sidebarNav.boundingBox()).y).toBe(62)
    await expect(sidebarNav.getByRole('button', { name: '总览', exact: true })).toHaveAttribute(
      'aria-current',
      'page'
    )
    const sidebarTitle = sidebar.getByRole('heading', { name: 'AI 测试', exact: true })
    const collapse = sidebar.getByRole('button', { name: '收起 AI 测试侧栏' })
    if (windows) {
      await expect(sidebarTitle).toBeVisible()
      const usage = await toolbar.locator('.testing-system-usage').boundingBox()
      expect(usage.x + usage.width).toBeLessThan(1302)
      await expect(page.locator('meta[name="theme-color"]')).toHaveCount(1)
    } else {
      await expect(sidebarTitle).toHaveCount(0)
      await expect(sidebar.locator('.testing-sidebar-heading')).toHaveCSS('--app-region', 'drag')
      expect(await collapse.boundingBox()).toMatchObject({ x: 216, y: 12, width: 28, height: 28 })
    }
    await collapse.click()
    const expand = sidebar.getByRole('button', { name: '展开 AI 测试侧栏' })
    await expect(expand).toHaveAttribute('aria-expanded', 'false')
    await expect(expand).toBeFocused()
    await expect(sidebarNav).toBeHidden()
    expect((await page.getByRole('main', { name: 'AI 测试工作台' }).boundingBox()).width).toBe(1440)
    const toggle = await expand.boundingBox()
    expect((await toolbar.locator('div').first().boundingBox()).x).toBeGreaterThan(
      toggle.x + toggle.width
    )
    await expand.press('Enter')
    await expect(sidebarNav).toBeVisible()
    await sidebar.getByRole('button', { name: '新建测试项目', exact: true }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('Escape')
    await navigation.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
    await expect(page.locator('.desktop-titlebar')).toHaveCount(windows ? 1 : 0)
  })
}

for (const platform of ['macOS', 'Windows']) {
  test(`${platform} 独立设置页避让无边框窗口控件`, async ({ page, workbench }, info) => {
    const health = await fetch(workbench.url + '/api/v1/health')
    const dataId = health.headers.get('x-yqm-desktop-data-id')
    await page.addInitScript(
      ({ id, windows }) => {
        Object.defineProperties(window, {
          yqmDesktopDataId: { value: id },
          yqmDesktopInsetTrafficLights: { value: !windows },
          yqmDesktopRightWindowControls: { value: windows }
        })
      },
      { id: dataId, windows: platform === 'Windows' }
    )
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(workbench.url + '/?workspace=settings&section=ai')
    const windows = platform === 'Windows'
    const height = windows ? 52 : 50
    const controlsBottom = windows ? 52 : 32
    const leftInset = windows ? 0 : 84
    await page.addStyleTag({
      content: `:root { --mygo-titlebar-height: ${height}px; --mygo-titlebar-controls-bottom: ${controlsBottom}px;
        --mygo-titlebar-inset-left: ${leftInset}px; --mygo-titlebar-inset-right: ${windows ? 138 : 0}px; }`
    })
    const settings = page.getByRole('main', { name: '设置', exact: true })
    const title = settings.getByRole('heading', { name: 'AI 设置', exact: true })
    const sidebar = settings.locator('.settings-sidebar')
    const sidebarTitle = sidebar.getByText('设置', { exact: true })
    const sidebarHeading = sidebar.locator('.sidebar-heading')
    const close = settings.getByRole('button', { name: '收起设置侧栏' })
    const expand = settings.getByRole('button', { name: '展开设置侧栏' })
    const add = settings.getByRole('button', { name: '添加 AI', exact: true })
    await expect(title).toBeVisible()
    await expect(
      page.getByRole('navigation', { name: '全局悬浮导航' }).getByRole('img', { name: 'Yqmtoat' })
    ).toBeVisible()
    await expect(page.locator('.desktop-titlebar')).toHaveCount(0)
    await expect(settings.locator('.settings-header')).toHaveCSS('--app-region', 'drag')
    await expect(close).toHaveCSS('--app-region', 'no-drag')
    await expect(add).toHaveCSS('--app-region', 'no-drag')
    const toggleBox = await close.boundingBox()
    expect(toggleBox.x).toBeGreaterThan(84)
    const expandedTitle = await title.boundingBox()
    if (!windows) {
      const label = await sidebarTitle.boundingBox()
      expect(label.x).toBeGreaterThan(leftInset)
      expect(label.y + label.height / 2).toBeCloseTo(height / 2)
      expect(toggleBox.y + toggleBox.height / 2).toBeCloseTo(height / 2)
      await expect(sidebarHeading).toHaveCSS('--app-region', 'drag')
      await expect(sidebar.locator('.sidebar-gear-slot')).toBeHidden()
      await expect(settings.getByRole('region', { name: '新会话默认设置' })).toBeVisible()
      await page.screenshot({
        path: info.outputPath('settings-expanded.png'),
        animations: 'disabled'
      })
    } else {
      await expect(settings.locator('.settings-header')).toHaveCSS('padding-right', '150px')
    }
    await close.click()
    await expect(expand).toBeFocused()
    if (!windows) {
      expect((await expand.boundingBox()).y).toBeGreaterThanOrEqual(controlsBottom)
      await expect(sidebar).toHaveCSS('width', '56px')
      const rail = await sidebar.evaluate((element) => {
        const top = getComputedStyle(element, '::before')
        const line = getComputedStyle(element, '::after')
        return {
          drag: top.getPropertyValue('--app-region').trim(),
          height: top.height,
          y: line.top
        }
      })
      expect(rail).toEqual({ drag: 'drag', height: '42px', y: '42px' })
      await expect(sidebar).toHaveCSS('background-image', /linear-gradient.*42px/)
      expect((await title.boundingBox()).y).toBe(expandedTitle.y)
      await page.screenshot({
        path: info.outputPath('settings-collapsed.png'),
        animations: 'disabled'
      })
      await page.addStyleTag({ content: ':root { --mygo-titlebar-controls-bottom: 50px; }' })
      await expect(expand).toHaveCSS('--app-region', 'no-drag')
      expect((await expand.boundingBox()).y).toBeGreaterThan(50)
      await page.addStyleTag({
        content: `:root { --mygo-titlebar-controls-bottom: ${controlsBottom}px; }`
      })
    }
    await expand.press('Enter')

    await page.setViewportSize({ width: 375, height: 812 })
    const navigation = page.locator('[data-global-navigation]')
    const box = await navigation.boundingBox()
    expect(box.y).toBeGreaterThanOrEqual(height)
    expect(box.x).toBeGreaterThanOrEqual(0)
    await navigation.getByRole('button', { name: '设置', exact: true }).hover()
    await expect(title).toBeVisible()
    if (!windows) {
      const label = await sidebarTitle.boundingBox()
      expect(label.x + label.width).toBeLessThan((await close.boundingBox()).x)
      await close.click()
      expect((await title.boundingBox()).x).toBeGreaterThan(leftInset)
      await settings.getByRole('button', { name: '外观', exact: true }).click()
      await expect(settings.getByRole('heading', { name: '外观', exact: true })).toBeVisible()
    }
    await page.screenshot({
      path: info.outputPath('settings-frameless.png'),
      animations: 'disabled'
    })
  })
}
