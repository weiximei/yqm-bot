/** 模拟 Pi 的原生 RPC 确认，只有确认后才在当前隔离目录写入测试文件。 */
const { readFileSync, writeFileSync } = require('node:fs')
const { basename, dirname, join } = require('node:path')
const { createInterface } = require('node:readline')

if (!process.argv.includes('rpc')) process.exit(1)

/** 向 Go 输出单条 Pi RPC 事件。 @param {object} event 公开测试事件。 */
function send(event) {
  process.stdout.write(JSON.stringify(event) + '\n')
}

createInterface({ input: process.stdin }).on('line', (line) => {
  const request = JSON.parse(line)
  if (request.type === 'prompt') {
    send({ type: 'response', id: request.id, success: true })
    if (request.message.includes('Pi Skill 附件夹具')) {
      const start = request.message.indexOf('\n[')
      const prompt =
        start >= 0 ? JSON.parse(request.message.slice(start + 1)).at(-1).content : request.message
      const directory = JSON.parse(prompt.match(/完整目录：(.*)\n/)?.[1] ?? 'null')
      const template =
        directory &&
        /^\.yqm-skill-[a-f0-9-]+$/.test(basename(directory)) &&
        dirname(directory) === join(process.cwd(), '.yqm-bot')
          ? readFileSync(join(directory, 'templates', 'payload.md'), 'utf8')
          : 'Pi 未收到附件'
      send({
        type: 'message_update',
        assistantMessageEvent: { type: 'text_delta', delta: template }
      })
      send({ type: 'message_end', message: { role: 'assistant', stopReason: 'stop' } })
      send({ type: 'agent_settled' })
      return
    }
    send({
      type: 'extension_ui_request',
      id: 'fixture-confirm',
      method: 'confirm',
      title: '确认写入测试文件'
    })
  } else if (request.type === 'extension_ui_response' && request.id === 'fixture-confirm') {
    const toolCallId = 'fixture-write'
    if (request.confirmed) {
      send({ type: 'tool_execution_start', toolCallId, toolName: 'write' })
      writeFileSync('pi-tool-fixture.txt', 'confirmed')
      send({ type: 'tool_execution_end', toolCallId, isError: false })
    }
    send({
      type: 'message_update',
      assistantMessageEvent: {
        type: 'text_delta',
        delta: request.confirmed ? '已写入 Pi 测试文件。' : '已拒绝 Pi 写入。'
      }
    })
    send({ type: 'message_end', message: { role: 'assistant', stopReason: 'stop' } })
    send({ type: 'agent_settled' })
  }
})
