/** 离线 Chromium 安装夹具。用例执行仍走真实的 Playwright 浏览器。 */
const assert = require('node:assert/strict')
const fs = require('node:fs')
const { appendFile, writeFile } = require('node:fs/promises')
const { join } = require('node:path')
const { setTimeout: wait } = require('node:timers/promises')
const { originalCache, privateCache, crash, playwright } = require('./fixture.json')

if (require.main === module) {
  /** 确认安装命令只用约定参数及专用缓存，并模拟可观测的下载阶段。
   * @returns {Promise<void>} 夹具浏览器已可用。
   */
  async function install() {
    assert.deepEqual(process.argv.slice(2), ['install', '--force', '--no-remove', 'chromium'])
    assert.equal(
      fs.realpathSync(process.env.PLAYWRIGHT_BROWSERS_PATH),
      fs.realpathSync(privateCache)
    )
    await appendFile(join(privateCache, 'fixture-installations'), 'install\n')
    await wait(1800)
    await writeFile(join(privateCache, 'fixture-installed'), '')
  }
  install().catch(() => {
    process.exitCode = 1
  })
} else {
  exports.chromium = {
    /** 安装完成后启动真实浏览器，按标记模拟一次导航完成后意外退出。
     * @param {object} options 原运行传入的真实启动选项。
     * @returns {Promise<object>} Playwright 浏览器实例。
     */
    async launch(options) {
      const cache = process.env.PLAYWRIGHT_BROWSERS_PATH || ''
      if (!cache || !fs.existsSync(join(cache, 'fixture-installed'))) {
        throw new Error("Executable doesn't exist at /private/fixture-path")
      }
      if (originalCache) process.env.PLAYWRIGHT_BROWSERS_PATH = originalCache
      else delete process.env.PLAYWRIGHT_BROWSERS_PATH
      const browser = await require(playwright).chromium.launch(options)
      const newContext = browser.newContext.bind(browser)
      browser.newContext = async (...args) => {
        const context = await newContext(...args)
        const newPage = context.newPage.bind(context)
        context.newPage = async () => {
          const page = await newPage()
          const goto = page.goto.bind(page)
          page.goto = async (...args) => {
            const result = await goto(...args)
            if (fs.existsSync(crash)) {
              fs.unlinkSync(crash)
              await browser.close()
              throw new Error('浏览器在导航后退出')
            }
            return result
          }
          return page
        }
        return context
      }
      return browser
    }
  }
}
