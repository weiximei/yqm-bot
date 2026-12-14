import { expect, test } from './workbench.mjs'

test('外观预览随雾霭蓝切换，窄屏的发送保持单行', async ({ page, workbench }, info) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(workbench.url)
  const open = page.getByRole('button', { name: '设置', exact: true })
  const settings = page.getByRole('main', { name: '设置', exact: true })
  const appearance = settings.getByRole('button', { name: '外观', exact: true })
  const preview = settings.getByLabel('材质效果预览', { exact: true })
  const glow = preview.locator('img')
  const blue = settings.getByRole('button', { name: '雾霭蓝', exact: true })
  const violet = settings.getByRole('button', { name: '鸢尾紫', exact: true })
  const light = settings.getByRole('button', { name: '浅色', exact: true })
  const send = preview.getByText('发送', { exact: true })
  await open.click()
  await appearance.click()
  await expect(glow).toHaveJSProperty('naturalWidth', 520)
  expect(await settings.boundingBox()).toMatchObject({ x: 0, y: 0, width: 1440, height: 900 })
  expect((await settings.locator('.settings-body').boundingBox()).width).toBe(930)
  await expect(open).toHaveAttribute('aria-current', 'page')
  await page.screenshot({
    path: info.outputPath('appearance-violet-dark.png'),
    animations: 'disabled'
  })
  const violetGlow = await glow.getAttribute('src')

  await blue.click()
  await expect(glow).not.toHaveAttribute('src', violetGlow)
  await expect(glow).toHaveJSProperty('naturalWidth', 520)
  const blueGlow = await glow.getAttribute('src')
  await light.click()
  await expect(glow).toHaveAttribute('src', blueGlow)
  await page.screenshot({
    path: info.outputPath('appearance-blue-light.png'),
    animations: 'disabled'
  })
  await violet.click()
  await expect(glow).not.toHaveAttribute('src', blueGlow)
  await blue.click()
  await expect(glow).toHaveAttribute('src', blueGlow)

  for (const width of [375, 320]) {
    await page.setViewportSize({ width, height: 812 })
    await expect(preview).toBeVisible()
    await expect(send).toHaveCSS('height', '28px')
    expect(
      await send.evaluate((element) => {
        const box = element.getBoundingClientRect()
        const row = element.parentElement.getBoundingClientRect()
        const label = document.createRange()
        label.selectNodeContents(element.lastChild)
        return {
          fits: box.left >= row.left && box.right <= row.right,
          lines: label.getClientRects().length
        }
      })
    ).toEqual({ fits: true, lines: 1 })
  }

  await page.reload()
  await expect(appearance).toHaveAttribute('aria-current', 'page')
  await expect(blue).toHaveAttribute('aria-pressed', 'true')
  await expect(light).toHaveAttribute('aria-pressed', 'true')
  await expect(glow).toHaveAttribute('src', blueGlow)
})

test('悬浮栏停靠与关闭即时预览，偏好保存后使用顶部备用入口', async ({ page, workbench }, info) => {
  await page.setViewportSize({ width: 1260, height: 820 })
  await page.goto(workbench.url)
  const floating = page.getByRole('navigation', { name: '全局悬浮导航', exact: true })
  const brand = floating.getByRole('img', { name: 'Yqmtoat', exact: true })
  const open = floating.getByRole('button', { name: '设置', exact: true })
  const settings = page.getByRole('main', { name: '设置', exact: true })
  const dock = settings.getByRole('combobox', { name: '停靠位置', exact: true })
  const show = settings.getByRole('combobox', { name: '悬浮导航', exact: true })
  const startup = settings.getByRole('combobox', { name: '下次启动入口', exact: true })
  const sidebar = settings.getByRole('button', { name: '悬浮栏', exact: true })
  await expect(brand).toBeVisible()
  const position = await floating.boundingBox()
  await open.click()
  await expect(settings).toBeVisible()
  await expect(brand).toBeVisible()
  expect(await floating.boundingBox()).toEqual(position)
  await sidebar.click()
  await expect(settings.getByText('在窗口右侧，随时切换工作台')).toBeVisible()
  await page.screenshot({ path: info.outputPath('navigation-right.png'), animations: 'disabled' })
  await dock.click()
  await page.getByRole('option', { name: '左侧', exact: true }).click()
  await expect(settings.getByText('在窗口左侧，随时切换工作台')).toBeVisible()
  await expect(brand).toBeVisible()
  await expect(floating).toHaveCSS('left', '8px')
  await startup.click()
  await page.getByRole('option', { name: 'Agent 工作台', exact: true }).click()
  await show.click()
  await page.getByRole('option', { name: '关闭悬浮导航', exact: true }).click()
  await expect(settings.getByText('使用顶部导航切换工作台')).toBeVisible()
  const fallback = page.getByRole('navigation', { name: '备用导航', exact: true })
  await expect(fallback.getByRole('button', { name: '设置', exact: true })).toHaveAttribute(
    'aria-current',
    'page'
  )
  await fallback.getByRole('button', { name: 'Bot', exact: true }).click()
  await page.reload()
  await expect(page.getByRole('main', { name: 'Agent 工作台', exact: true })).toBeVisible()
  await fallback.getByRole('button', { name: '设置', exact: true }).click()
  await sidebar.click()
  await expect(dock).toHaveText('左侧')
  await expect(show).toHaveText('关闭悬浮导航')
  await expect(startup).toHaveText('Agent 工作台')
})

test('设置分类可深链接，前进后退保持工作台和未保存的空间草稿', async ({ page, workbench }) => {
  await page.goto(workbench.url)
  const navigation = page.locator('[data-global-navigation]')
  await navigation.getByRole('button', { name: 'Agent 工作台', exact: true }).click()
  await navigation.getByRole('button', { name: '设置', exact: true }).click()
  const settings = page.getByRole('main', { name: '设置', exact: true })
  const sidebar = settings.getByRole('navigation', { name: '设置分类' })
  const workspace = sidebar.getByRole('button', { name: '工作空间', exact: true })
  await workspace.click()
  await expect(page).toHaveURL(/workspace=settings&section=workspace/)
  await settings.getByRole('button', { name: '新增空间' }).click()
  const name = settings.getByRole('textbox', { name: '空间名称' })
  await name.fill('尚未保存的空间')
  await sidebar.getByRole('button', { name: '外观', exact: true }).click()
  await page.goBack()
  await expect(name).toHaveValue('尚未保存的空间')
  await page.goBack()
  await expect(settings.getByRole('heading', { name: 'AI 设置', exact: true })).toBeFocused()
  await page.goBack()
  await expect(page.getByRole('main', { name: 'Agent 工作台', exact: true })).toBeVisible()
  await page.goForward()
  await page.goForward()
  await expect(name).toHaveValue('尚未保存的空间')
  await page.reload()
  await expect(workspace).toHaveAttribute('aria-current', 'page')
})
