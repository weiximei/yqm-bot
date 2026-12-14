import { defineConfig } from '@playwright/test'

/** 默认使用 Playwright 管理的 Chromium，可显式复用已安装的 Edge 或 Chrome。 */
const channel = process.env.YQM_E2E_BROWSER_CHANNEL || undefined

export default defineConfig({
  testDir: './e2e',
  globalSetup: './e2e/setup.mjs',
  reporter: 'list',
  forbidOnly: !!process.env.CI,
  use: {
    channel,
    viewport: { width: 1440, height: 960 },
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure'
  }
})
