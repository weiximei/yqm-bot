#!/usr/bin/env node
/** 四种原生终端会话记录夹具，通过真实 PTY 提交消息，连续验证同一工作台历史契约。 */
const { appendFileSync, existsSync, mkdirSync, readFileSync } = require('node:fs')
const { basename, dirname, join } = require('node:path')
const { randomUUID } = require('node:crypto')
const readline = require('node:readline')

const program = basename(process.argv[1])
const cwd = process.cwd()
const args = process.argv.slice(2)
const resumeArg = {
  claude: '--resume',
  codex: 'resume',
  agy: '--conversation',
  'pi-terminal.cjs': '--session'
}[program]
const resumed = args.includes(resumeArg) ? argument(resumeArg) : ''
const sessionId = resumed
  ? program === 'pi-terminal.cjs'
    ? basename(resumed, '.jsonl').split('_').at(-1)
    : resumed
  : args.includes('--session-id')
    ? argument('--session-id')
    : randomUUID()
const replyPrefix = '终端公开回复：'

/** 读取服务传给夹具的固定启动参数。 @param {string} name CLI 参数。 @returns {string} 参数值。 */
function argument(name) {
  const index = args.indexOf(name)
  if (index === -1 || !args[index + 1]) throw new Error('缺少参数 ' + name)
  return args[index + 1]
}

/** 向厂商记录追加结构化事件。 @param {string} path 记录路径。 @param {object} value 事件。 */
function record(path, value) {
  appendFileSync(path, JSON.stringify(value) + '\n')
}

/** 构造真实 Claude Code 的项目记录。 @returns {(text: string, respond: boolean) => void} 消息写入器。 */
function claude() {
  const settings = JSON.parse(argument('--settings'))
  if (
    process.env.CLAUDE_CODE_AUTO_CONNECT_IDE !== 'false' ||
    settings.env?.CLAUDE_CODE_AUTO_CONNECT_IDE !== 'false'
  )
    throw new Error('Claude Code 原生终端必须使用独立编辑器上下文')
  const directory = join(process.env.CLAUDE_CONFIG_DIR, 'projects', 'terminal-fixture')
  const path = join(directory, sessionId + '.jsonl')
  if (resumed && !existsSync(path)) throw new Error('恢复的 Claude 会话文件不存在')
  mkdirSync(directory, { recursive: true })
  return (text, respond) => {
    record(path, {
      type: 'user',
      timestamp: new Date().toISOString(),
      sessionId,
      cwd,
      uuid: randomUUID(),
      message: { role: 'user', content: [{ type: 'text', text }] }
    })
    if (!respond) return
    record(path, {
      type: 'assistant',
      sessionId,
      cwd,
      uuid: randomUUID(),
      message: {
        role: 'assistant',
        content: [
          { type: 'thinking', thinking: '不应出现在历史的内部思考' },
          { type: 'tool_use', input: { secret: '不应出现的工具入参' } },
          { type: 'text', text: replyPrefix + text }
        ]
      }
    })
  }
}

/** 构造 Codex 独占启动日志和日历目录里的结构化消息。 @returns {(text: string, respond: boolean) => void} 消息写入器。 */
function codex() {
  const config = args.find((value) => value.startsWith('log_dir='))
  if (!config) throw new Error('缺少 Codex 独占日志目录')
  const log = JSON.parse(config.slice('log_dir='.length))
  appendFileSync(
    join(log, 'codex-tui.log'),
    `2026-01-01T00:00:00Z  INFO session_loop{thread_id=${sessionId}}: codex_core::session: new\n`
  )
  const day = new Date().toISOString().slice(0, 10).split('-')
  const directory = join(process.env.CODEX_HOME, 'sessions', ...day)
  const path = join(directory, 'rollout-' + day.join('-') + 'T00-00-00-' + sessionId + '.jsonl')
  mkdirSync(directory, { recursive: true })
  if (resumed && !existsSync(path)) throw new Error('恢复的 Codex 会话文件不存在')
  if (!resumed)
    record(path, { type: 'session_meta', payload: { id: sessionId, cwd, source: 'cli' } })
  return (text, respond) => {
    const turnId = randomUUID()
    record(path, { type: 'event_msg', payload: { type: 'task_started', turn_id: turnId } })
    record(path, {
      type: 'response_item',
      payload: {
        type: 'message',
        role: 'user',
        content: [{ type: 'input_text', text: '不应归档的模型输入快照' }]
      }
    })
    record(path, {
      type: 'event_msg',
      timestamp: new Date().toISOString(),
      payload: {
        type: 'item_completed',
        turn_id: turnId,
        thread_id: sessionId,
        item: { type: 'UserMessage', id: randomUUID(), content: [{ type: 'text', text }] }
      }
    })
    if (!respond) return
    record(path, {
      type: 'event_msg',
      payload: {
        type: 'item_completed',
        turn_id: turnId,
        thread_id: sessionId,
        item: {
          type: 'AgentMessage',
          id: randomUUID(),
          content: [{ type: 'Text', text: replyPrefix + text }]
        }
      }
    })
  }
}

/** 构造 Antigravity 本进程启动日志和已知会话的完整轨迹。 @returns {(text: string, respond: boolean) => void} 消息写入器。 */
function antigravity() {
  const logPath = argument('--log-file')
  const data = join(process.env.YQM_E2E_CLAUDE_CONFIG, 'antigravity-cli')
  const path = join(data, 'brain', sessionId, '.system_generated', 'logs', 'transcript_full.jsonl')
  mkdirSync(dirname(path), { recursive: true })
  appendFileSync(
    logPath,
    'I1210 12:34:56.000000 1 common.go:217] CLI app data directory: ' + data + '\n'
  )
  appendFileSync(
    logPath,
    `I1210 12:34:56.000000 1 server.go:1270] Created conversation ${sessionId} (backend=BACKEND_TYPE_UNSPECIFIED)\n`
  )
  let step = resumed ? readFileSync(path, 'utf8').trim().split('\n').length : 0
  return (text, respond) => {
    record(path, {
      step_index: step++,
      type: 'USER_INPUT',
      source: 'USER_EXPLICIT',
      status: 'DONE',
      content:
        '<USER_REQUEST>\n' +
        text +
        '\n</USER_REQUEST>\n<ADDITIONAL_METADATA>不应归档的元数据</ADDITIONAL_METADATA>'
    })
    if (!respond) return
    record(path, {
      step_index: step++,
      type: 'RUN_COMMAND',
      source: 'MODEL',
      content: '不应归档的工具参数'
    })
    record(path, {
      step_index: step++,
      type: 'PLANNER_RESPONSE',
      source: 'MODEL',
      status: 'DONE',
      content: replyPrefix + text
    })
  }
}

/** 构造 Pi 原生文件头和公开消息。 @returns {(text: string, respond: boolean) => void} 消息写入器。 */
function pi() {
  const slug = cwd.replace(/^[/\\]/, '').replace(/[/\\:]/g, '-')
  const directory = join(process.env.HOME, '.pi', 'agent', 'sessions', '--' + slug + '--')
  const path = resumed || join(directory, 'date_' + sessionId + '.jsonl')
  mkdirSync(directory, { recursive: true })
  if (resumed && !existsSync(path)) throw new Error('恢复的 Pi 会话文件不存在')
  if (!resumed) record(path, { type: 'session', id: sessionId, cwd, version: 3 })
  return (text, respond) => {
    record(path, { type: 'message', id: randomUUID(), message: { role: 'user', content: text } })
    if (!respond) return
    record(path, {
      type: 'message',
      id: randomUUID(),
      message: {
        role: 'assistant',
        content: [
          { type: 'thinking', thinking: '不应归档的思考' },
          { type: 'text', text: replyPrefix + text }
        ]
      }
    })
  }
}

const writers = { claude, codex, agy: antigravity, 'pi-terminal.cjs': pi }
const write = writers[program]()
const statusApp = {
  claude: 'claude-code',
  codex: 'codex',
  agy: 'antigravity',
  'pi-terminal.cjs': 'pi'
}[program]

/** 通过真实 PTY 发送厂商使用的程序状态报告。 @param {string} status OSC 状态和可选类别。 */
function report(status) {
  process.stdout.write('\x1b]7501;state=' + status + ':app=' + statusApp + '\x1b\\')
}

console.log(program + ' history fixture: ' + cwd)
if (resumed) console.log('fixture resumed native conversation')
report('idle')
readline.createInterface({ input: process.stdin }).on('line', (text) => {
  switch (text) {
    case 'fixture permission':
      report('blocked:kind=permission')
      return
    case 'fixture question':
      report('blocked:kind=question')
      return
    case 'fixture resume':
      report('working')
      return
    case 'fixture finish':
      report('done')
      return
  }
  report('working')
  const respond = !text.startsWith('terminal history pending question')
  write(text, respond)
  if (respond) console.log('fixture answered: ' + text)
})
