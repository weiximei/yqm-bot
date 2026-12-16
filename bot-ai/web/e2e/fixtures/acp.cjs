/** 使用 ACP v1 标准输入输出模拟文本适配器。专项用例仅访问隔离 Skill 和 MCP 夹具。 */
const { appendFileSync, existsSync, readFileSync, writeFileSync } = require('node:fs')
const { createInterface } = require('node:readline')
const { execFile, execFileSync } = require('node:child_process')
const { basename, dirname, join } = require('node:path')

/** 服务按品牌传入固定启动上下文，外部连接复用通用测试输出。 */
const provider = process.env.CLAUDE_AGENT_ACP_PROTOCOL
  ? 'claude'
  : process.argv.includes('--sandbox')
    ? 'antigravity'
    : 'codex'
/** 进程内使用独立会话 ID，由 Go 按 ACP 返回值关联正文。 */
const sessionId = 'fixture-' + provider
/** 仅专项用例声明 CLI 续接能力，既有夹具覆盖临时会话兼容路径。 */
const nativeMarker = process.env.YQM_E2E_ACP_EVENTS + '.native-session'
/** 按用例声明 resume 或只有 load。 */
const nativeSessionMode = existsSync(nativeMarker) ? readFileSync(nativeMarker, 'utf8') : ''
/** 只有专项用例中的 Codex 握手公布额外目录能力。 */
const skillTest = process.env.YQM_E2E_ACP_EVENTS + '.skill-files'
const supportsVisualizations = process.env.YQM_E2E_VISUALIZE_ENABLED === '1'
const supportsExtraDirectories =
  provider === 'codex' && (existsSync(skillTest) || supportsVisualizations)
/** 会话收到的资源目录 与仍作为默认执行位置的项目目录。 */
let additionalDirectories = []
/** 每次建立临时会话时公布实际测试模型和等级。 */
const options = [
  {
    id: 'model',
    category: 'model',
    type: 'select',
    name: '模型',
    currentValue: 'fixture-default',
    options: [
      { value: 'fixture-default', name: '测试模型标准版' },
      { value: 'fixture-pro', name: '测试模型 Pro' }
    ]
  },
  {
    id: 'effort',
    category: 'thought_level',
    type: 'select',
    name: '思考等级',
    currentValue: 'medium',
    options: [
      { value: 'medium', name: '中' },
      { value: 'high', name: '高' }
    ]
  }
]
// 仅当前工作台的目录变更用例移除测试型号。
if (existsSync(process.env.YQM_E2E_ACP_EVENTS + '.remove-expression')) options[0].options.pop()
// 单独覆盖未公布思考档位的连接，其他品牌仍使用真实目录回执。
if (provider === 'antigravity' && existsSync(process.env.YQM_E2E_ACP_EVENTS + '.no-effort'))
  options.splice(1, 1)
/** Claude 会话模拟从自动模式启动，并按 ACP 配置回执报告已选模式。 */
const approvalMode = {
  id: 'mode',
  category: 'mode',
  type: 'select',
  name: '权限模式',
  currentValue: 'auto',
  options: [
    { value: 'auto', name: '自动审批' },
    { value: 'default', name: '手动审批' }
  ]
}
if (
  (provider === 'claude' || provider === 'antigravity') &&
  !existsSync(process.env.YQM_E2E_ACP_EVENTS + '.no-permissions')
)
  options.push(approvalMode)
/** 需要测试停止的轮次保持活动，收到 session/cancel 后返回终态。 */
let pending
/** 后台切换用例通过隔离目录下的信号文件推进，取消或结束时清理。 */
let backgroundStreamTimer
/** 用于验证许可回执的虚构工具请求 ID，与 Go 的 RPC ID 分开。 */
const permissionID = 'fixture-permission'
/** 当前测试请求是否正在等待用户决定。 */
let awaitingPermission = false
/** 当前会话从 Go 收到的虚构平台 MCP 配置。 */
let sessionMCP = []
/** 独立的普通表单请求及其待结算的用户轮次。 */
const formID = 'fixture-cli-form'
/** 用于验证 URL 模式的虚构 RPC 和流程身份。 */
const urlPromptID = 'fixture-cli-url'
const urlElicitationID = 'fixture-authorization'
/** 外部目录夹具的虚构授权文件，其他 ACP 用例不参与此流程。 */
const authMarker = process.argv[1].endsWith('cli.cjs') ? process.env.YQM_E2E_CATALOG_AUTH_FILE : ''

/** 给 Go 写入一行标准 ACP JSON-RPC。
 * @param {object} message 待发送的无凭据协议对象。
 */
function write(message) {
  process.stdout.write(JSON.stringify({ jsonrpc: '2.0', ...message }) + '\n')
}

/** 向当前会话推送公开的正文增量。
 * @param {string} text 当前正文增量。
 */
function delta(text) {
  write({
    method: 'session/update',
    params: {
      sessionId,
      update: {
        sessionUpdate: 'agent_message_chunk',
        content: { type: 'text', text }
      }
    }
  })
}

/** 向当前 ACP 会话推送测试工具或状态更新。
 * @param {object} update 夹具使用的公开工具字段。
 */
function toolUpdate(update) {
  write({ method: 'session/update', params: { sessionId, update } })
}

/** 读取当前用例提供的完整命令目录。
 * @returns {Array<{name: string, description: string}>} 夹具当前支持的命令。
 */
function nativeCommandList() {
  const snapshot = nativeMarker + '.commands'
  return existsSync(snapshot)
    ? JSON.parse(readFileSync(snapshot, 'utf8'))
    : [{ name: 'status', description: '查看测试会话状态' }]
}

/** 在会话确认前公布真实命令，覆盖工作台按会话身份缓存早到事件的路径。 */
function nativeCommands() {
  toolUpdate({
    sessionUpdate: 'available_commands_update',
    availableCommands: nativeCommandList()
  })
}

/** 复现适配器只提供内部工具名的公开事件，不透传输入。
 * @param {number} index 用例中的独立工具编号。
 */
function javascriptTool(index) {
  const toolCallId = 'agent-js-' + index
  toolUpdate({
    sessionUpdate: 'tool_call',
    toolCallId,
    title: 'node_repl: js',
    status: 'in_progress'
  })
  toolUpdate({
    sessionUpdate: 'tool_call_update',
    toolCallId,
    kind: 'execute',
    status: 'completed',
    content: [
      {
        type: 'content',
        content: { type: 'text', text: '公开工具结果 ' + index }
      }
    ]
  })
}

/** 从 Go 带历史的协议正文中读取按角色组织的消息。
 * @param {string} value 工具收到的 ACP 文本块。
 * @returns {{role: string, content: string}[]} 解码后的消息，纯文本没有角色消息。
 */
function promptMessages(value) {
  const start = value.indexOf('\n[')
  if (start === -1) return []
  try {
    return JSON.parse(value.slice(start + 1))
  } catch {
    return []
  }
}

/** 响应客户端的握手、配置、发送和取消请求。夹具只接受支持的设置值。
 * @param {string} line 标准输入的一行 ACP JSON-RPC。
 */
function handle(line) {
  const { id, method, params, result, error } = JSON.parse(line)
  if (id === urlPromptID && pending !== undefined) {
    const decision = result?.action
    appendFileSync(
      process.env.YQM_E2E_ACP_EVENTS,
      JSON.stringify({
        method: 'fixture/url-reply',
        decision,
        content: result?.content,
        code: error?.code
      }) + '\n'
    )
    if (decision === 'accept') {
      for (const elicitationId of ['other-authorization', urlElicitationID, urlElicitationID]) {
        write({ method: 'elicitation/complete', params: { elicitationId } })
      }
      delta('CLI 已收到打开网页的同意。')
      const deadline = Date.now() + 10_000
      backgroundStreamTimer = setInterval(() => {
        if (!existsSync(nativeMarker + '.url-finished') && Date.now() < deadline) return
        clearInterval(backgroundStreamTimer)
        write({ id: pending, result: { stopReason: 'end_turn' } })
        pending = undefined
      }, 25)
      return
    }
    if (decision === 'decline') delta('CLI 已收到拒绝。')
    else if (decision === 'cancel') delta('CLI 已收到取消。')
    else delta('CLI 收到无效链接错误。')
    write({ id: pending, result: { stopReason: 'end_turn' } })
    pending = undefined
    return
  }
  if (id === formID && pending !== undefined) {
    const content = result?.content ?? {}
    delta(
      result?.action === 'accept'
        ? `表单已收到：${content.title} / ${content.count} / ${content.summary}`
        : '表单已跳过。'
    )
    write({ id: pending, result: { stopReason: 'end_turn' } })
    pending = undefined
    return
  }
  if (id === permissionID && awaitingPermission) {
    awaitingPermission = false
    const remember = result?.outcome?.optionId === 'remember-test'
    const allowed = remember || result?.outcome?.optionId === 'allow-test'
    if (allowed) {
      write({
        method: 'session/update',
        params: {
          sessionId,
          update: {
            sessionUpdate: 'tool_call',
            toolCallId: 'fixture-tool',
            title: '保存测试报告',
            name: 'save-test-report',
            status: 'in_progress'
          }
        }
      })
      write({
        method: 'session/update',
        params: {
          sessionId,
          update: {
            sessionUpdate: 'tool_call_update',
            toolCallId: 'fixture-tool',
            status: 'failed',
            content: [
              {
                type: 'content',
                content: { type: 'text', text: '模拟写入失败' }
              }
            ]
          }
        }
      })
    }
    delta(remember ? 'CLI 已收到持久授权。' : allowed ? '已收到一次性允许。' : '本次工具未获允许。')
    write({ id: pending, result: { stopReason: 'end_turn' } })
    pending = undefined
    return
  }
  const model = options[0].currentValue
  const effort = options[1].currentValue
  appendFileSync(
    process.env.YQM_E2E_ACP_EVENTS,
    JSON.stringify({
      provider,
      method,
      sampleAt:
        method === 'session/prompt' && params.prompt[0].text.includes('轻量回执私有样本')
          ? Date.now()
          : undefined,
      cwd: method === 'session/new' ? params.cwd : undefined,
      processDirectory: method === 'session/new' ? process.cwd() : undefined,
      model,
      effort,
      permissionMode: approvalMode.currentValue,
      codexMode: process.env.INITIAL_AGENT_MODE,
      cliSessionId: nativeSessionMode ? params?.sessionId : undefined,
      cliText: nativeSessionMode && method === 'session/prompt' ? params.prompt[0].text : undefined,
      cliForm:
        nativeSessionMode && method === 'initialize'
          ? !!params?.clientCapabilities?.elicitation?.form
          : undefined,
      cliURL:
        nativeSessionMode && method === 'initialize'
          ? !!params?.clientCapabilities?.elicitation?.url
          : undefined,
      claudeToolListOverridden:
        method === 'session/new' && provider === 'claude'
          ? Object.hasOwn(params?._meta?.claudeCode?.options ?? {}, 'tools')
          : undefined,
      traceCapabilities:
        existsSync(process.env.YQM_E2E_ACP_EVENTS + '.native-trace') && method === 'initialize'
          ? params.clientCapabilities
          : undefined
    }) + '\n'
  )

  switch (method) {
    case 'initialize':
      return write({
        id,
        result: {
          protocolVersion: 1,
          agentCapabilities: {
            mcpCapabilities: { http: !existsSync(process.env.YQM_E2E_ACP_EVENTS + '.stdio-only') },
            promptCapabilities: { image: true },
            loadSession: nativeSessionMode === 'load',
            sessionCapabilities: {
              ...(nativeSessionMode === 'resume' && { resume: {} }),
              ...(supportsExtraDirectories && { additionalDirectories: {} })
            }
          }
        }
      })
    case 'session/new':
      if (authMarker && !existsSync(authMarker))
        return write({
          id,
          error: { code: -32000, message: 'Fixture auth detail is private' }
        })
      sessionMCP = params.mcpServers ?? []
      additionalDirectories = params.additionalDirectories ?? []
      if (nativeSessionMode) nativeCommands()
      return write({ id, result: { sessionId, configOptions: options } })
    case 'session/load':
    case 'session/resume':
      if (
        (nativeSessionMode !== 'load' && nativeSessionMode !== 'resume') ||
        params.sessionId !== sessionId ||
        existsSync(nativeMarker + '.missing')
      )
        return write({ id, error: { code: -32602, message: '测试会话不存在' } })
      if (method === 'session/load') {
        delta('夹具旧正文回放')
        if (existsSync(nativeMarker + '.large-replay')) {
          for (let index = 0; index < 9; index++) delta('x'.repeat(1024 * 1024))
        }
      }
      nativeCommands()
      sessionMCP = params.mcpServers ?? []
      additionalDirectories = params.additionalDirectories ?? []
      return write({ id, result: { configOptions: options } })
    case 'session/set_config_option': {
      const option = options.find((item) => item.id === params.configId)
      if (!option?.options.some((item) => item.value === params.value)) {
        return write({ id, error: { code: -32602, message: '测试选项无效' } })
      }
      if (option !== approvalMode || !existsSync(process.env.YQM_E2E_ACP_EVENTS + '.refuse-mode'))
        option.currentValue = params.value
      // Claude 的 Pro 模型公开带独立协议 ID 的英文及符号标签。
      if (provider === 'claude' && option === options[0]) {
        const thought = options[1]
        const fast = { value: 'fast:burst#2', name: '⚡' }
        const deep = { value: '🧠:extended+', name: 'Extended analysis / Deep Mode v2' }
        thought.options = thought.options.filter(
          (item) => item.value !== fast.value && item.value !== deep.value
        )
        if (option.currentValue === 'fixture-pro') {
          thought.options.unshift(fast)
          thought.options.push(deep)
        }
        if (!thought.options.some((item) => item.value === thought.currentValue))
          thought.currentValue = 'medium'
      }
      return write({ id, result: { configOptions: options } })
    }
    case 'session/prompt': {
      const prompt = params.prompt[0].text
      if (prompt.includes('你是工作台主 Bot') && prompt.includes('你会什么啊')) {
        delta(JSON.stringify({ reply: '我可以帮你\n\n- 检查代码\n- 梳理需求', steps: [] }))
        delta('\n\n> **Warning:** We are changing auto mode classifier billing.')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('你是工作台主 Bot') && prompt.includes('本轮使用平台技能 weekly')) {
        const target = /([a-f0-9-]{36}) \| 周报助手 \| 撰写本周工作报告/.exec(prompt)
        if (!target || prompt.includes('仅限选定接收者的说明V22'))
          throw new Error('技能规划输入错误')
        delta(JSON.stringify({ reply: '', steps: [{ targetId: target[1], task: '写周报' }] }))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('v22验收任务')) {
        appendFileSync(
          process.env.YQM_E2E_ACP_EVENTS + '.v22',
          JSON.stringify({ provider, prompt }) + '\n'
        )
        delta('验收任务完成')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('只提炼长期偏好')) {
        if (
          !prompt.includes('整理验收') ||
          prompt.includes('敏感样本') ||
          options[0].currentValue !== 'fixture-pro'
        ) {
          throw new Error('提炼输入或型号错误')
        }
        delta(JSON.stringify([{ index: 0, kind: 'preference', statement: '验收项目优先使用中文' }]))
        return write({
          id,
          result: {
            stopReason: 'end_turn',
            usage: { inputTokens: 17, outputTokens: 8, totalTokens: 25 }
          }
        })
      }
      if (prompt.includes('用途 ack，zh-CN')) {
        if (prompt.includes('私有样本')) throw new Error('反馈不应收到原文')
        delta(
          JSON.stringify({
            text: existsSync(process.env.YQM_E2E_ACP_EVENTS + '.invalid-expression')
              ? '虚构进度 90% https://invalid.example'
              : '收到，我先梳理一下。'
          })
        )
        return write({
          id,
          result: {
            stopReason: 'end_turn',
            usage: { inputTokens: 5, outputTokens: 4, totalTokens: 9 }
          }
        })
      }
      if (prompt.includes('轻量回执私有样本')) {
        setTimeout(() => {
          delta(
            prompt.includes('你是工作台主 Bot')
              ? JSON.stringify({ reply: '正式任务完成', steps: [] })
              : '正式任务完成'
          )
          write({ id, result: { stopReason: 'end_turn' } })
        }, 1600)
        return
      }
      const messages = promptMessages(prompt)
      const input = messages.at(-1)?.content ?? prompt
      if (prompt.includes('你是当前群聊的负责人。')) {
        const { message, history = [], members } = JSON.parse(input)
        const research = members.find(({ name }) => name === '研究助手')
        const writer = members.find(({ name }) => name === '写作伙伴')
        let decision
        if (message === '你们是不是很厉害？') {
          decision = { action: 'answer', reply: '得看你想做什么。我们可以先聊聊你的想法。' }
        } else if (message === '你们可以帮我做什么事情啊') {
          decision = {
            action: 'answer',
            reply: `群里有 ${research.name}，可以${research.purpose}；也有${writer.name}，可以${writer.purpose}。`
          }
        } else if (message === '请帮我处理一下') {
          decision = { action: 'clarify', reply: '你想先做竞品对比，还是准备一份产品文案？' }
        } else if (message === '先做前者吧') {
          const hasQuestion = history.some(
            ({ role, content }) =>
              role === 'assistant' && content.includes('你想先做竞品对比，还是准备一份产品文案？')
          )
          decision = hasQuestion
            ? { action: 'assign', steps: [{ memberId: research.id, task: '进行竞品对比' }] }
            : { action: 'clarify', reply: '你指的是哪件事？' }
        } else if (message.includes('最后继续调研')) {
          decision = { action: 'assign', steps: [{ memberId: 'out-of-group', task: '无效分工' }] }
        } else if (message.startsWith('先对比竞品，再写一段产品文案')) {
          decision = {
            action: 'assign',
            steps: [
              { memberId: research.id, task: '先对比竞品' },
              { memberId: writer.id, task: '写一段产品文案' }
            ]
          }
        } else if (message.includes('用于核对不完整的目标')) {
          decision = { action: 'assign', steps: [{ memberId: research.id, task: message }] }
        } else {
          decision = { action: 'clarify', reply: '你想让我安排什么？' }
        }
        delta(JSON.stringify(decision))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('你是工作台浏览器诊断助手')) {
        const diagnostic = JSON.parse(input)
        const safe =
          Object.keys(diagnostic).every((key) => ['issue', 'attempts', 'headed'].includes(key)) &&
          (diagnostic.attempts ?? []).every((attempt) =>
            Object.keys(attempt).every((key) => ['kind', 'issue'].includes(key))
          )
        delta(
          JSON.stringify({
            explanation: safe
              ? '候选浏览器未能启动，可以先修复 Chromium。'
              : '诊断请求包含不需要的字段。',
            suggestions: ['安装或修复 Chromium，然后重新检测。']
          })
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('可视化交互夹具')) {
        const directory = additionalDirectories.find((path) => basename(path).startsWith('turn-'))
        if (!supportsVisualizations || !directory) {
          delta('可视化适配器未启用')
        } else {
          const path = join(directory, 'quarter.html')
          writeFileSync(
            path,
            '<button id="quarter" type="button">第二季度</button><output>一月</output>' +
              '<script>document.querySelector("button").onclick = () => {' +
              'document.querySelector("output").textContent = "四月";' +
              'try { parent.document.body.dataset.visualizationEscaped = "true" } catch {}' +
              '}</script>'
          )
          delta('可视化开始\n')
          delta('\uE200vis')
          delta('ualize\uE202' + JSON.stringify({ path, title: '季度报告' }))
          delta('\uE201\n可视化结束')
        }
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (nativeSessionMode && provider === 'codex' && input.startsWith('$')) {
        const [name] = input.split(/\s+/)
        const valid = prompt === input && nativeCommandList().some((item) => item.name === name)
        delta(valid ? 'Codex 已执行 ' + input : 'Codex 没有收到原生 Skill 调用')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (existsSync(skillTest) && input.includes('完整 Skill 文件夹具')) {
        try {
          const directory = JSON.parse(input.match(/完整目录：(.*)\n/)?.[1] ?? 'null')
          const isSkillDirectory = /^\.yqm-skill-[a-f0-9-]+$/.test(basename(directory))
          const accessible = supportsExtraDirectories
            ? additionalDirectories.includes(directory) && dirname(directory) !== process.cwd()
            : additionalDirectories.length === 0 &&
              dirname(directory) === join(process.cwd(), '.yqm-bot')
          if (!isSkillDirectory || !accessible) throw new Error('目录不可访问')
          const template = readFileSync(join(directory, 'templates', 'report.md'), 'utf8')
          const material = readFileSync(join(directory, 'references', 'data.txt'), 'utf8')
          const script = join(directory, 'scripts', 'summary.cjs')
          const result = (
            process.platform === 'win32'
              ? execFileSync(process.execPath, [script], { encoding: 'utf8' })
              : execFileSync(script, [], { encoding: 'utf8' })
          ).trim()
          appendFileSync(
            skillTest + '.used',
            JSON.stringify({ directory, provider, cwd: process.cwd(), additionalDirectories }) +
              '\n'
          )
          delta(template + ' / ' + material + ' / ' + result)
          if (input.includes('等待停止')) {
            pending = id
            return
          }
        } catch (error) {
          delta('Skill 文件未就绪：' + error.message)
        }
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input.includes('平台 Skill 夹具内容')) {
        delta('已读取平台 Skill。')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input.includes('调用本机工具夹具')) {
        const server = sessionMCP.find((entry) => input.includes(entry.name))
        if (
          server?.args?.[0] !== '--mcp-bridge' ||
          server.env
            .map((v) => v.name)
            .sort()
            .join() !== 'YQM_MCP_TOKEN,YQM_MCP_URL'
        ) {
          delta('代理参数错误。')
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        const bridge = execFile(
          server.command,
          server.args,
          {
            env: {
              ...process.env,
              ...Object.fromEntries(server.env.map(({ name, value }) => [name, value]))
            },
            timeout: 15000
          },
          (error, stdout) => {
            delta(
              error || !stdout
                ? '代理调用失败。'
                : (JSON.parse(stdout).result?.content?.[0]?.text ?? '工具调用失败。')
            )
            write({ id, result: { stopReason: 'end_turn' } })
          }
        )
        bridge.stdin.end(
          JSON.stringify({
            jsonrpc: '2.0',
            id: 1,
            method: 'tools/call',
            params: { name: 'fixture_lookup', arguments: {} }
          }) + '\n'
        )
        return
      }
      if (input.includes('内置验收夹具') && input.includes('testing_run_preview')) {
        const target = /内置验收夹具 (\S+) (\S+) (\S+)/.exec(input)
        const server = sessionMCP.find((entry) => entry.name.startsWith('platform_'))
        if (!server?.url || !target) {
          delta('未收到内置工具或范围。')
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        const [, projectId, environmentId, assetId] = target
        /** 只从受管代理读取真实工具结果。缺少权限或返回结构不符时结束夹具。
         * @param {string} name 工具原名。
         * @param {object} args 当前工具的参数。
         * @returns {Promise<unknown>} 脱敏的领域结果。
         * @throws 代理拒绝或返回错误时中止本轮。
         */
        async function call(name, args) {
          const response = await fetch(server.url, {
            method: 'POST',
            headers: {
              'Content-Type': 'application/json',
              ...Object.fromEntries(server.headers.map(({ name, value }) => [name, value]))
            },
            body: JSON.stringify({
              jsonrpc: '2.0',
              id: 1,
              method: 'tools/call',
              params: { name, arguments: { projectId, ...args } }
            })
          })
          const body = await response.json()
          if (!body.result || body.result.isError) throw new Error(name)
          return JSON.parse(body.result.content[0].text).data
        }
        /** 按项目核对任务、检索、申请草稿、读回修订并预览，结束时由外层结算 ACP。
         * @returns {Promise<void>} 成功后回显草稿身份及提案。
         * @throws 缺少真实项目、用例、生成作业或提案时拒绝继续。
         */
        async function runTesting() {
          const project = await call('testing_project_get', {})
          const assets = await call('testing_case_search', { query: '订单检查' })
          if (!project.linkedTask || !assets.some((item) => item.id === assetId))
            throw new Error('缺少已关联项目或用例')
          const job = await call('testing_case_generate', { goal: '核对订单状态' })
          for (let i = 0; i < 40; i++) {
            const result = await call('testing_job_get', { jobId: job.jobId })
            if (result.status === 'failed') throw new Error('生成失败')
            if (result.status === 'saved') {
              const asset = await call('testing_asset_get', {
                assetId: result.asset.id,
                revision: result.asset.revision
              })
              if (asset.hasCurrent) throw new Error('草稿意外生效')
              const preview = await call('testing_run_preview', {
                environmentId,
                target: { kind: 'case', id: assetId }
              })
              delta('已回读草稿 ' + asset.id + '，提案 ' + preview.proposalId)
              return
            }
            await new Promise((resolve) => setTimeout(resolve, 250))
          }
          throw new Error('等待超时')
        }
        runTesting()
          .catch((error) => delta('内置代理异常 ' + error.message))
          .finally(() => write({ id, result: { stopReason: 'end_turn' } }))
        return
      }
      if (input.includes('调用平台工具夹具')) {
        const server = sessionMCP.find((entry) => input.includes(entry.name))
        if (!server) {
          if (prompt.includes('平台 MCP 已被调用。')) delta('发现未确认的原文。')
          else if (prompt.includes('已核准的周汇总'))
            delta('仅收到用户核准的汇总，没有收到平台 MCP。')
          else delta('没有收到平台 MCP。')
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        fetch(server.url, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            ...Object.fromEntries(server.headers.map(({ name, value }) => [name, value]))
          },
          body: JSON.stringify({
            jsonrpc: '2.0',
            id: 1,
            method: 'tools/call',
            params: { name: 'inspect_document' }
          })
        })
          .then((response) => response.json())
          .then((response) => {
            delta(response.result?.content?.[0]?.text ?? '平台 MCP 调用失败。')
            write({ id, result: { stopReason: 'end_turn' } })
          })
          .catch(() => {
            delta('平台 MCP 调用失败。')
            write({ id, result: { stopReason: 'end_turn' } })
          })
        return
      }
      if (nativeSessionMode && input === '开始 CLI 会话') {
        toolUpdate({ sessionUpdate: 'notice', title: 'CLI 已载入项目设置', severity: 'info' })
        toolUpdate({
          sessionUpdate: 'plan',
          entries: [{ content: '读取项目配置', priority: 'high', status: 'in_progress' }]
        })
        const deadline = Date.now() + 5000
        const wait = setInterval(() => {
          if (!existsSync(nativeMarker + '.plan-shown') && Date.now() < deadline) return
          clearInterval(wait)
          delta('CLI 会话已开始。')
          write({ id, result: { stopReason: 'end_turn' } })
        }, 25)
        return
      }
      if (
        nativeSessionMode &&
        prompt.startsWith('/') &&
        nativeCommandList().some((item) => item.name === prompt.slice(1).split(/\s+/)[0])
      ) {
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (nativeSessionMode && input === '请打开普通表单') {
        pending = id
        return write({
          id: formID,
          method: 'elicitation/create',
          params: {
            mode: 'form',
            sessionId,
            message: '补充构建报告的参数。',
            requestedSchema: {
              type: 'object',
              title: '构建报告',
              required: ['title', 'count', 'summary'],
              properties: {
                title: { type: 'string', title: '报告标题', minLength: 4 },
                count: { type: 'integer', title: '样本数量', default: 3 },
                summary: { type: 'boolean', title: '生成摘要' }
              }
            }
          }
        })
      }
      if (nativeSessionMode && ['请打开网页授权', '请打开无效网页授权'].includes(input)) {
        pending = id
        return write({
          id: urlPromptID,
          method: 'elicitation/create',
          params: {
            mode: 'url',
            sessionId,
            elicitationId: urlElicitationID,
            message: '请在浏览器确认示例服务的授权。',
            url:
              input === '请打开网页授权'
                ? 'https://login.example.test/authorize?client_id=fixture&state=example'
                : 'javascript:alert(1)'
          }
        })
      }
      if (prompt.includes('你正在独立的 Skill 创建会话中')) {
        if (prompt.includes('严格 JSON 对象')) {
          // 延长夹具的生成阶段，浏览器能复测进度条与输入区并存。
          setTimeout(() => {
            delta(
              JSON.stringify({
                id: 'weekly-report',
                files: [
                  {
                    path: 'SKILL.md',
                    text: '# 提交周报\n\n按类型汇总提交，为团队生成可直接发送的 Markdown 周报。\n\n## 执行步骤\n1. 核对要汇总的时间范围。\n2. 用附带的模板生成周报。'
                  },
                  {
                    path: 'references/report-template.md',
                    text: '# 周报模板\n\n- 功能\n- 修复\n- 待跟进'
                  }
                ]
              })
            )
            write({ id, result: { stopReason: 'end_turn' } })
          }, 2200)
          return
        }
        const ready = input.includes('最近 7 天')
        delta(
          ready
            ? 'READY\n当前仓库，最近 7 天。无提交时写「本周暂无变更」。'
            : 'ASK\n统计范围按自然周，还是最近 7 天？'
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('自动修订已失效的 data-testid')) {
        const request = JSON.parse(input)
        const ids = request.candidates.map(({ testId }) => testId)
        const target =
          request.oldTarget === 'order.status.old' &&
          ids.includes('order.status') &&
          !ids.includes('order.not-on-page')
            ? 'order.status'
            : 'order.not-on-page'
        delta(JSON.stringify({ target }))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('判定当前用户是否明确请求运行当前会话关联的测试任务')) {
        const { current } = JSON.parse(input)
        delta(JSON.stringify({ decision: current === '跑一下这个测试' ? 'preview' : 'ignore' }))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('判定当前用户提交对产品验收规则的影响')) {
        const decision = {
          decision: 'ignore',
          evidence: '',
          reference: '',
          expected: '',
          targetId: ''
        }
        if (input.includes('"current":"候选规则：订单详情应显示完整物流状态"')) {
          Object.assign(decision, {
            decision: 'clarify',
            evidence: '候选规则：订单详情应显示完整物流状态',
            expected: '订单详情应显示完整物流状态'
          })
        }
        if (
          input.includes('"current":"确认就按当前方案"') &&
          prompt.includes('订单详情应显示完整物流状态')
        ) {
          Object.assign(decision, {
            decision: 'confirm',
            evidence: '确认就按当前方案',
            expected: '订单详情应显示完整物流状态',
            reference: '订单详情应显示完整物流状态'
          })
        }
        if (input.includes('"current":"确认：退款后订单应保留支付时间"')) {
          Object.assign(decision, {
            decision: 'confirm',
            evidence: '确认：退款后订单应保留支付时间',
            expected: '退款后订单应保留支付时间'
          })
        }
        const payload = JSON.parse(input)
        if (payload.current === '更正：订单详情应显示最新物流状态') {
          const previous = payload.rules.find(
            ({ expected }) => expected === '订单详情应显示旧物流状态'
          )
          Object.assign(decision, {
            decision: 'confirm',
            evidence: payload.current,
            expected: '订单详情应显示最新物流状态',
            targetId: previous?.id ?? ''
          })
        }
        delta(JSON.stringify(decision))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('分析一个需求章节')) {
        const material = JSON.parse(input)
        const marker = process.env.YQM_E2E_ACP_EVENTS + '.requirement-tail-retry'
        const rules = [
          ['检查订单标题', '订单详情应显示订单标题。'],
          ['检查订单编号', '订单详情应显示订单编号。'],
          ['检查已付款状态', '已付款订单应显示已付款。'],
          ['末章退款时点', '退款时点需进一步确认。', '退款应何时完成？']
        ]
        if (material.section === '末章退款' && !existsSync(marker)) {
          writeFileSync(marker, 'attempted')
          delta('本次未收到有效的章节结果。')
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        if (
          material.filename === '订单确认区原型.png' &&
          params.prompt.some(({ type }) => type === 'image')
        ) {
          delta(
            JSON.stringify([
              {
                title: '订单确认区原型规则',
                evidence: '原型包含订单确认区。',
                expected: '订单页显示确认区。',
                clarify: true,
                question: '哪些订单需要显示确认区？'
              }
            ])
          )
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        delta(
          JSON.stringify(
            rules.flatMap(([title, evidence, question]) =>
              material.text.includes(evidence)
                ? [{ title, evidence, expected: evidence, clarify: Boolean(question), question }]
                : []
            )
          )
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('核对用户对指定测试点的这次回答')) {
        const answer = JSON.parse(input).answer
        delta(JSON.stringify({ expected: answer, question: '' }))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('分析用户选择的需求资料')) {
        let findings = []
        const material = JSON.parse(input)
        if (material.current.name === 'materials/rules.md') {
          findings = [
            {
              evidence: '订单取消后保留支付时间。',
              expected: '订单取消后保留支付时间。',
              clarify: false
            }
          ]
        }
        if (
          material.current.name === 'materials/conflict.md' &&
          params.prompt.some(({ type }) => type === 'image')
        ) {
          findings = [
            {
              evidence: '退款期间必须显示关闭按钮。',
              expected: '退款期间必须显示关闭按钮。',
              clarify: true,
              conflictWith: 'materials/prototype.png'
            }
          ]
        }
        if (
          material.current.name.endsWith('.png') &&
          params.prompt.some(({ type }) => type === 'image')
        ) {
          findings = [
            {
              evidence: '原型示意含确认区',
              expected: '是否要求展示确认区？',
              clarify: true
            }
          ]
        }
        delta(JSON.stringify(findings))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input.startsWith('单用例待补项：')) {
        const fields = JSON.parse(input.slice('单用例待补项：'.length))
        delta(
          JSON.stringify({
            updates: fields.map(({ step, field, value }) => ({ step, field, value }))
          })
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input.includes('生成缺项夹具') && prompt.includes('仅输出一个 JSON 对象')) {
        setTimeout(() => {
          delta(
            JSON.stringify({
              name: '待补订单状态用例',
              goal: '核对订单状态',
              steps: [
                { name: '打开订单详情', phase: 'verify', action: 'open', value: '/draft-page' },
                {
                  name: '核对订单状态',
                  phase: 'verify',
                  action: 'text_equals',
                  target: '',
                  value: ''
                }
              ]
            })
          )
          write({ id, result: { stopReason: 'end_turn' } })
        }, 1800)
        return
      }
      if (prompt.includes('仅输出一个 JSON 对象') && prompt.includes('steps')) {
        if (input.includes('订单取消后 24 小时内完成退款。')) {
          const marker = process.env.YQM_E2E_ACP_EVENTS + '.requirement-generation-retry'
          if (!existsSync(marker)) {
            writeFileSync(marker, 'attempted')
            delta('本次未生成有效步骤。')
          } else {
            delta(
              JSON.stringify({
                name: '退款完成时间核对',
                goal: '订单取消后 24 小时内完成退款。',
                steps: [
                  { name: '核对退款状态', phase: 'verify', action: 'text_equals', value: '已退款' }
                ]
              })
            )
          }
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        if (input.includes('导航编排夹具')) {
          const runnable = input.includes('/start') && input.includes('/details')
          const outline = [
            '待补：提供起始页面路径',
            '待补：提供目标按钮名称',
            '待补：提供预期跳转路径'
          ]
          const checks = [
            ['打开起始页面', { action: 'open', value: '/start' }],
            [
              '点击查看详情',
              { action: 'click', target: '查看详情', locator: 'role', role: 'button' }
            ],
            ['核对所在页面', { action: 'url_equals', value: '/details' }]
          ]
          delta(
            JSON.stringify({
              name: '详情导航流程',
              members: outline.map((purpose, index) => {
                if (!runnable) return { id: '', version: 0, purpose }
                const [name, step] = checks[index]
                return {
                  id: '',
                  version: 0,
                  purpose: name,
                  case: { name, steps: [{ name, phase: 'verify', ...step }] }
                }
              })
            })
          )
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        if (input.includes('编排隔离订单')) {
          const context = messages.find(({ role }) => role === 'system')?.content ?? prompt
          const producer = context.match(/ID ([A-Z0-9]+) V(\d+): "创建隔离订单"/)?.slice(1)
          const consumer = context.match(/ID ([A-Z0-9]+) V(\d+): "核对本轮订单"/)?.slice(1)
          const members =
            producer &&
            consumer &&
            context.includes('"outputs":["orderId"]') &&
            context.includes('"inputs":["selectedOrder"]')
              ? [
                  {
                    id: producer[0],
                    version: Number(producer[1]),
                    bindings: {}
                  },
                  {
                    id: consumer[0],
                    version: Number(consumer[1]),
                    bindings: { selectedOrder: '{{orderId}}' }
                  },
                  {
                    id: 'unknown',
                    version: 1,
                    purpose: '补充退款提醒',
                    bindings: {}
                  }
                ]
              : []
          delta(
            JSON.stringify({
              name: '隔离订单流程',
              goal: '检查本轮订单',
              steps: [],
              members
            })
          )
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        const sourceLine = input.match(/关联源码静态定位证据：([^\r\n]+)/)?.[1]
        if (sourceLine) {
          const evidence = JSON.parse(sourceLine)
          const known = evidence.matches.find(
            (item) =>
              item.testId === 'order.status' &&
              item.path === 'src/OrderSummary.vue' &&
              item.line === 3 &&
              item.snippet === 'data-testid="order.status"'
          )
          const leaked = /fixture-secret|hidden-test-id/.test(sourceLine)
          const target =
            known && !leaked && !input.includes('模拟未经证实的定位')
              ? 'order.status'
              : 'unverified.fixture.locator'
          delta(
            JSON.stringify({
              name: '使用源码定位的订单用例',
              goal: '确认订单状态',
              members: [],
              steps: [
                { name: '打开订单首页', phase: 'verify', action: 'open', value: '/' },
                {
                  name: '核对订单状态',
                  phase: 'verify',
                  action: 'text_equals',
                  target,
                  value: '待付款'
                }
              ]
            })
          )
          return write({ id, result: { stopReason: 'end_turn' } })
        }
        const locatorLine = input.match(/已观察的 data-testid：(\[[^\r\n]*?\])/)?.[1]
        const observed =
          locatorLine?.includes('"order.status"') && !input.includes('phase1-fixture-password')
        const opening = {
          name: '打开测试首页',
          phase: 'verify',
          action: 'open',
          target: '',
          scope: '',
          value: observed ? '/draft-page' : '/',
          output: ''
        }
        delta(
          JSON.stringify({
            name: observed ? '使用实测定位的订单用例' : '测试 Agent 建议稿',
            goal: '刷新后保留已取消状态',
            module: '订单管理',
            dependencies: [],
            members: [],
            steps: observed
              ? [
                  opening,
                  {
                    name: '核对真实订单状态',
                    phase: 'verify',
                    action: 'text_equals',
                    target: 'order.status',
                    scope: '',
                    value: '待付款',
                    output: ''
                  }
                ]
              : [opening]
          })
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input?.startsWith('验证原生权限设置')) {
        delta(
          '实际执行模式：' +
            (options.includes(approvalMode) ? approvalMode.currentValue : '沿用工具规则')
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '验证 Claude 审批模式') {
        delta(
          approvalMode.currentValue === 'default'
            ? '已按手动审批提交任务。'
            : '已按工具默认提交任务。'
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '验证正常历史') {
        delta('已保留上一轮有效结论。')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '验证异常工具协议后仍能续接') {
        pending = id
        delta('先收到一段公开进度。\n\n')
        delta('<｜')
        delta('｜DS')
        delta('ML｜｜ calls><｜｜DSML｜｜invoke name="fixture">无效的调用内容')
        return
      }
      if (input === '请继续刚才的任务') {
        const currentIsLast = messages.at(-1)?.role === 'user'
        const hasHistory =
          prompt.includes('已保留上一轮有效结论') && prompt.includes('验证异常工具协议后仍能续接')
        const polluted = /DSML|先收到一段公开进度|无效的调用内容/.test(prompt)
        delta(
          currentIsLast && hasHistory && !polluted
            ? '已接上原任务和有效上下文。'
            : '续接上下文异常。'
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (prompt.includes('群负责人交付核对。仅依据')) {
        delta(prompt.includes('用于核对不完整的目标') ? 'incomplete' : 'complete')
        delta('\n\n> **Warning:** ' + 'A'.repeat(150))
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '请检查这张图') {
        const accepted = params.prompt.some(
          (block) =>
            block.type === 'image' &&
            block.mimeType === 'image/png' &&
            block.data.startsWith('iVBOR')
        )
        delta(accepted ? 'ACP 已收到随本轮发送的 PNG。' : '缺少本轮图片输入。')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '占用测试写作成员') {
        pending = id
        return delta('正在处理独立任务。')
      }
      if (input.startsWith('项目自动采纳验证')) {
        if (!input.includes('仅自述')) {
          for (const index of [1, 2]) {
            const toolCallId = 'adoption-' + index
            toolUpdate({
              sessionUpdate: 'tool_call',
              toolCallId,
              title: 'npm run typecheck',
              kind: 'execute',
              status: 'in_progress'
            })
            const failed = input.includes('失败') && index === 2
            toolUpdate({
              sessionUpdate: 'tool_call_update',
              toolCallId,
              status: failed ? 'failed' : 'completed',
              _meta: { terminal_exit: { terminal_id: toolCallId, exit_code: failed ? 1 : 0 } }
            })
          }
        }
        delta('我认为 npm run typecheck 已通过')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '核对 CLI 原生日志与文件变更') {
        const signal = process.env.YQM_E2E_ACP_EVENTS + '.native-trace.' + provider
        const channel = provider === 'codex' ? 'terminal_output_delta' : 'terminal_output'
        pending = id
        toolUpdate({
          sessionUpdate: 'tool_call',
          toolCallId: 'trace-command',
          title: '运行回归夹具',
          kind: 'execute',
          status: 'in_progress',
          content: [{ type: 'terminal', terminalId: 'trace-command' }]
        })
        for (const data of ['准备验证\r\n\u001b[', '32m正在核对\u001b[0m\n']) {
          toolUpdate({
            sessionUpdate: 'tool_call_update',
            toolCallId: 'trace-command',
            _meta: { [channel]: { terminal_id: 'trace-command', data } }
          })
        }
        backgroundStreamTimer = setInterval(() => {
          if (!existsSync(signal)) return
          clearInterval(backgroundStreamTimer)
          backgroundStreamTimer = undefined
          pending = undefined
          toolUpdate({
            sessionUpdate: 'tool_call_update',
            toolCallId: 'trace-command',
            status: 'completed',
            _meta: {
              [channel]: { terminal_id: 'trace-command', data: '验证已结束\n' },
              terminal_exit: { terminal_id: 'trace-command', exit_code: 0 }
            }
          })
          toolUpdate({
            sessionUpdate: 'tool_call',
            toolCallId: 'trace-file',
            title: '更新回归配置',
            kind: 'edit',
            status: 'completed',
            content: [
              {
                type: 'diff',
                path: join(process.cwd(), 'trace-config.txt'),
                oldText: '共用标题\n旧配置\n共用页脚\n',
                newText: '共用标题\n新配置\n共用页脚\n'
              }
            ]
          })
          delta('原生执行验证完成。')
          write({ id, result: { stopReason: 'end_turn' } })
        }, 20).unref()
        return
      }
      if (input === '验证 Agent 执行过程') {
        const signal = process.env.YQM_E2E_ACP_EVENTS + '.agent-timeline'
        let started = false
        let advanced = false
        pending = id
        backgroundStreamTimer = setInterval(() => {
          if (!started && existsSync(signal + '.start')) {
            started = true
            toolUpdate({
              sessionUpdate: 'tool_call',
              toolCallId: 'agent-read',
              title: '读取项目说明',
              kind: 'read',
              status: 'in_progress'
            })
          }
          if (started && !advanced && existsSync(signal + '.next')) {
            advanced = true
            toolUpdate({
              sessionUpdate: 'tool_call_update',
              toolCallId: 'agent-read',
              status: 'completed'
            })
            delta('读过项目说明 📄，现在检查测试。\n\n')
            javascriptTool(1)
            javascriptTool(2)
            javascriptTool(3)
            delta('找到测试入口，接着核对结果。\n\n')
            javascriptTool(4)
            toolUpdate({
              sessionUpdate: 'tool_call',
              toolCallId: 'agent-test',
              title: '检查测试结果',
              status: 'in_progress'
            })
          }
          if (!advanced || !existsSync(signal + '.finish')) return
          clearInterval(backgroundStreamTimer)
          backgroundStreamTimer = undefined
          pending = undefined
          toolUpdate({
            sessionUpdate: 'tool_call_update',
            toolCallId: 'agent-test',
            status: 'completed'
          })
          delta('**检查已完成。** 项目说明与测试一致。')
          write({ id, result: { stopReason: 'end_turn' } })
        }, 20).unref()
        return
      }
      if (input === '验证 Bot 执行过程') {
        const signal = process.env.YQM_E2E_ACP_EVENTS + '.timeline-finish'
        pending = id
        delta('我先核对项目说明。📄')
        delta('\n\n')
        toolUpdate({
          sessionUpdate: 'tool_call',
          toolCallId: 'timeline-read',
          title: '读取项目说明',
          status: 'in_progress'
        })
        delta('已找到交付标准，接着核对测试结果。\n\n')
        toolUpdate({
          sessionUpdate: 'tool_call_update',
          toolCallId: 'timeline-read',
          status: 'completed'
        })
        toolUpdate({
          sessionUpdate: 'tool_call',
          toolCallId: 'timeline-test',
          title: '核对测试结果',
          status: 'in_progress'
        })
        backgroundStreamTimer = setInterval(() => {
          if (!existsSync(signal)) return
          clearInterval(backgroundStreamTimer)
          backgroundStreamTimer = undefined
          pending = undefined
          toolUpdate({
            sessionUpdate: 'tool_call_update',
            toolCallId: 'timeline-test',
            status: 'completed'
          })
          delta('**核对完成。** 交付符合项目说明。')
          write({ id, result: { stopReason: 'end_turn' } })
        }, 20).unref()
        return
      }
      if (input === '验证后台流式进度') {
        const signal = process.env.YQM_E2E_ACP_EVENTS
        let advanced = false
        pending = id
        delta('后台任务已开始。')
        backgroundStreamTimer = setInterval(() => {
          if (!advanced && existsSync(signal + '.progress')) {
            advanced = true
            delta('\n\n后台任务已推进。')
          }
          if (!existsSync(signal + '.finish')) return
          clearInterval(backgroundStreamTimer)
          backgroundStreamTimer = undefined
          pending = undefined
          delta('\n\n后台任务已完成。')
          write({ id, result: { stopReason: 'end_turn' } })
        }, 20).unref()
        return
      }
      if (input === '先对比竞品，再写一段产品文案，帮我整理') {
        setTimeout(() => {
          delta('成员已交付')
          write({ id, result: { stopReason: 'end_turn' } })
        }, 1100)
        return
      }
      if (input === '先对比竞品，再写一段产品文案') {
        const hasResult = prompt.includes('实测对比结论：产品甲交付用时更短')
        delta(hasResult ? '已依据实测结论整理文案。' : '实测对比结论：产品甲交付用时更短。')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '请核对后台摘要') {
        const found =
          prompt.includes('较早公开消息的压缩摘录') && prompt.includes('全文必须保留原始单位')
        delta(found ? '已读取早期约束' : '缺少早期约束')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input.includes('只测试一次性授权')) {
        pending = id
        awaitingPermission = true
        delta('准备整理本轮测试结果。\n')
        return write({
          id: permissionID,
          method: 'session/request_permission',
          params: {
            sessionId,
            toolCall: {
              toolCallId: 'fixture-tool',
              title: '保存测试报告',
              locations: [{ path: '/example/release-notes.md' }]
            },
            options: [
              {
                optionId: 'allow-test',
                kind: 'allow_once',
                name: 'Allow once'
              },
              {
                optionId: 'reject-test',
                kind: 'reject_once',
                name: 'Deny once'
              },
              ...(input.includes('持久授权夹具')
                ? [
                    {
                      optionId: 'remember-test',
                      kind: 'allow_always',
                      name: '记住保存测试报告的规则'
                    }
                  ]
                : [])
            ]
          }
        })
      }
      if (input === '请引用项目内的 Markdown 产物') {
        delta('已准备 [接口参考](report.md)。')
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input === '验证代码块与 Markdown 格式') {
        delta(
          [
            '## 代码预览',
            '',
            '> 保留引用格式',
            '>',
            '> ```ts',
            '> const subject: string = "<demo>"',
            '> ```',
            '',
            '```example-language',
            '<keep-as-text>',
            '```',
            '',
            '[文档](https://example.com/guide) · <span class="fixture-style" title="提示">原文</span>',
            '',
            '<img alt="外部图片">'
          ].join('\n')
        )
        return write({ id, result: { stopReason: 'end_turn' } })
      }
      if (input.includes('只测试中断')) {
        pending = id
        return delta(`## ACP 测试部分回复 · ${provider}\n`)
      }
      delta(`## ACP 测试回复 · ${provider}\n`)
      delta(`\n模型 ${model}，等级 ${effort}`)
      return write({
        id,
        result: {
          stopReason: 'end_turn',
          usage: { inputTokens: 12, outputTokens: 4, totalTokens: 16 }
        }
      })
    }
    case 'session/cancel':
      if (params.sessionId === sessionId && pending !== undefined) {
        clearInterval(backgroundStreamTimer)
        backgroundStreamTimer = undefined
        write({ id: pending, result: { stopReason: 'cancelled' } })
        pending = undefined
        awaitingPermission = false
      }
      return
    default:
      if (id !== undefined) write({ id, error: { code: -32601, message: '未实现的夹具方法' } })
  }
}

if (authMarker && process.argv[2] === 'login') {
  process.stdout.write('FIXTURE-LOGIN-READY\n')
  const terminal = createInterface({ input: process.stdin })
  terminal.once('line', (line) => {
    if (line === 'fixture-confirm') {
      writeFileSync(authMarker, 'confirmed')
      process.stdout.write('FIXTURE-LOGIN-DONE\n')
    }
    terminal.close()
    process.stdin.pause()
  })
} else {
  createInterface({ input: process.stdin }).on('line', handle)
}
