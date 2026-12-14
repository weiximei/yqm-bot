const readline = require('node:readline')

/** 本地 MCP 夹具只通过标准输入输出处理初始化及列举工具。 */
const lines = readline.createInterface({ input: process.stdin })
lines.on('line', (line) => {
  const request = JSON.parse(line)
  if (request.id === undefined) return
  const result =
    request.method === 'initialize'
      ? {
          protocolVersion: request.params.protocolVersion,
          capabilities: { tools: {} },
          serverInfo: { name: 'fixture', version: '1' }
        }
      : { tools: [{ name: 'fixture_lookup', inputSchema: { type: 'object' } }] }
  process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id: request.id, result }) + '\n')
})
