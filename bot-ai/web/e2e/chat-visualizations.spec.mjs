import { copyFile, mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './workbench.mjs'

/** 用相同的适配器入口形状验证有渲染能力时才加载补丁。
 * @param {object} workbench 当前用例的本机工作台。
 * @returns {Promise<void>} 夹具适配器就绪。
 */
async function prepareAdapter(workbench) {
  const root = join(workbench.directory, 'visualization-adapter')
  const dist = join(root, 'dist')
  await mkdir(dist, { recursive: true })
  await writeFile(
    join(root, 'package.json'),
    JSON.stringify({
      name: '@agentclientprotocol/codex-acp',
      version: '2.13.0',
      type: 'module'
    })
  )
  await copyFile(new URL('./fixtures/acp.cjs', import.meta.url), join(dist, 'fixture.cjs'))
  workbench.codexAdapterProgram = join(dist, 'index.js')
  await writeFile(
    workbench.codexAdapterProgram,
    [
      'var UNSUPPORTED_SKILL_NAMES = /* @__PURE__ */ new Set(["visualize:visualize"]);',
      'process.env.YQM_E2E_VISUALIZE_ENABLED = UNSUPPORTED_SKILL_NAMES.size ? "0" : "1";',
      'await import("./fixture.cjs");'
    ].join('\n')
  )
  await workbench.restart()
}

/** 核对隔离 iframe 内的交互确实执行，主页面没有受到片段的 DOM 修改。
 * @param {import('@playwright/test').Page} page 工作台页面。
 */
async function verifyChart(page) {
  const host = page.locator('iframe[title="季度报告"][sandbox="allow-scripts"]')
  const chart = host.contentFrame()
  await expect(chart.getByText('一月', { exact: true })).toBeVisible()
  // 内部按钮在 iframe 内的位置稳定时，外层消息列表仍可能因图表高度回报而滚动。
  // 等待外层位置与大小连续稳定 250 毫秒后只点击一次，避免跨坐标系的点击落到其他区域。
  await expect
    .poll(() =>
      host.evaluate(async (frame) => {
        const start = frame.getBoundingClientRect()
        const since = performance.now()
        while (performance.now() - since < 250) {
          await new Promise((resolve) => requestAnimationFrame(resolve))
          const next = frame.getBoundingClientRect()
          if (
            !frame.isConnected ||
            next.top !== start.top ||
            next.left !== start.left ||
            next.width !== start.width ||
            next.height !== start.height
          )
            return false
        }
        return true
      })
    )
    .toBe(true)
  await chart.getByRole('button', { name: '第二季度' }).click()
  await expect(chart.getByText('四月', { exact: true })).toBeVisible()
  await expect(page.locator('body')).not.toHaveAttribute('data-visualization-escaped')
}

test('Agent 和 Bot 聊天归档可交互的 Codex 可视化，刷新后可以再次打开', async ({
  page,
  workbench
}) => {
  await prepareAdapter(workbench)
  await workbench.createBot('可视化助手', 'codex')
  const created = await page.request.post(workbench.url + '/api/v1/agent/sessions', {
    data: { id: crypto.randomUUID(), provider: 'codex' }
  })
  expect(created.ok()).toBe(true)
  await page.goto(workbench.url)
  const agentButton = page.getByRole('button', { name: 'Agent 工作台', exact: true })
  await agentButton.click()
  const agent = page.getByRole('main', { name: 'Agent 工作台' })
  await agent.getByRole('textbox', { name: 'Agent 消息内容' }).fill('请画图，可视化交互夹具')
  await agent.getByRole('button', { name: '发送', exact: true }).click()
  await verifyChart(page)
  await expect(agent.getByText('可视化结束', { exact: true })).toBeVisible()
  await page.reload()
  if (!(await agent.isVisible())) await agentButton.click()
  await verifyChart(page)
  await page.goto(workbench.url)
  await page.getByRole('button', { name: '可视化助手', exact: true }).click()
  const bot = page.getByRole('region', { name: '历史对话' })
  await bot.getByRole('textbox', { name: '消息内容' }).fill('请画图，可视化交互夹具')
  await bot.getByRole('button', { name: '发送消息', exact: true }).click()
  await verifyChart(page)
  await expect(bot.getByText('可视化结束', { exact: true })).toBeVisible()
  await page.reload()
  if (!(await bot.getByText('可视化结束', { exact: true }).isVisible()))
    await page.getByRole('button', { name: '可视化助手', exact: true }).click()
  await verifyChart(page)
})
