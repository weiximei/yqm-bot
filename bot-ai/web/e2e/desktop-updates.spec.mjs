import { expect, test } from './workbench.mjs'

test('软件更新独立展示新版说明，并将已检查版本交给原生确认', async ({ page, workbench }) => {
  const url = workbench.url + '/?workspace=settings'
  await page.goto(url)
  const settings = page.getByRole('main', { name: '设置', exact: true })
  await expect(settings.getByRole('button', { name: 'AI 设置', exact: true })).toBeVisible()
  await expect(settings.getByRole('button', { name: '软件更新', exact: true })).toHaveCount(0)

  const health = await page.request.get(workbench.url + '/api/v1/health')
  await page.addInitScript((dataId) => {
    let state = { phase: 'idle', percent: 0 }
    Object.assign(window, {
      yqmDesktopDataId: dataId,
      yqmDesktopAppName: 'YQM Bot',
      yqmDesktopVersion: '0.2.0',
      yqmDesktopAuthor: '测试作者',
      mygo: {
        async callWith(method, args) {
          if (method === 'DesktopUpdates.Check') {
            state = {
              phase: 'available',
              percent: 0,
              version: '0.2.1',
              date: '2026-12-14T00:00:00Z',
              notes: '### 新增\n\n- 应用内更新。\n\n<h3>原始 HTML</h3>'
            }
          }
          if (method === 'DesktopUpdates.Install') {
            if (args.length !== 1 || args[0] !== state.version) throw new Error('版本不匹配')
            state = { phase: 'installing', percent: 72 }
          }
          return state
        }
      }
    })
  }, health.headers()['x-yqm-desktop-data-id'])
  await page.reload()
  await settings.getByRole('button', { name: '关于', exact: true }).click()
  await expect(settings.getByText('测试作者', { exact: true })).toBeVisible()
  await expect(settings.getByRole('button', { name: '检查更新', exact: true })).toHaveCount(0)
  await settings.getByRole('button', { name: '软件更新', exact: true }).click()
  await settings.getByRole('button', { name: '检查更新', exact: true }).click()
  await expect(settings.getByRole('heading', { name: '版本 0.2.1' })).toBeVisible()
  await expect(settings.getByRole('heading', { name: '新增' })).toBeVisible()
  await expect(settings.getByText('应用内更新。', { exact: true })).toBeVisible()
  await expect(settings.getByText('原始 HTML', { exact: true })).toHaveCount(0)
  await settings.getByRole('button', { name: '稍后', exact: true }).click()
  await expect(settings.getByRole('heading', { name: '版本 0.2.1' })).toHaveCount(0)
  await settings.getByRole('button', { name: '检查更新', exact: true }).click()
  await settings.getByRole('button', { name: '安装并重启', exact: true }).click()
  await expect(settings.getByRole('progressbar', { name: '下载进度' })).toHaveAttribute(
    'value',
    '72'
  )
  await settings.getByRole('button', { name: '环境检测', exact: true }).click()
  const desktop = settings.getByRole('region', { name: '桌面软件更新' })
  await expect(desktop.getByRole('progressbar', { name: '下载进度' })).toHaveAttribute(
    'value',
    '72'
  )
})
