import { execFile } from 'node:child_process'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

/** 测试构建沿用项目中实际的本机 Go 模块。 */
const serverDirectory = fileURLToPath(new URL('../../server/', import.meta.url))

/** 构建供所有 Playwright worker 共用的临时 Go 二进制。
 * @returns 所有用例结束后删除运行目录的异步回调。
 * @throws Go 工具链缺失或构建失败时终止本轮测试。
 */
export default async function setup() {
  const directory = await mkdtemp(join(tmpdir(), 'yqm-bot-web-e2e-'))
  const binary = join(directory, process.platform === 'win32' ? 'yqm-bot.exe' : 'yqm-bot')
  try {
    await promisify(execFile)('go', ['build', '-o', binary, './cmd/yqm-bot'], {
      cwd: serverDirectory,
      timeout: 120_000,
      windowsHide: true
    })
  } catch (error) {
    await rm(directory, { recursive: true, force: true, maxRetries: 5 })
    throw error
  }
  process.env.YQM_E2E_DIRECTORY = directory
  process.env.YQM_E2E_BINARY = binary
  return async () => rm(directory, { recursive: true, force: true, maxRetries: 5 })
}
