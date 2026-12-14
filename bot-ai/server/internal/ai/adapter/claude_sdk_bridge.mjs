import { randomUUID } from 'node:crypto'
import { createInterface } from 'node:readline'
import { pathToFileURL } from 'node:url'

/** Claude 的官方 SDK 和 CLI 路径由 Go 装配，子进程无浏览器接口。 */
const [sdkModule, claude] = process.argv.slice(1)
/** 此进程只处理一轮初始请求和该轮的原生控制。 */
const reader = createInterface({ input: process.stdin, crlfDelay: Infinity })

/** 仅输出约定的结构化事件，不输出凭据或 SDK 日志。
 * @param {object} value 公开事件。
 */
function emit(value) {
  process.stdout.write(JSON.stringify(value) + '\n')
}

/** 将用户文本映射为官方输入消息。
 * @param {string} content 当前输入。
 * @param {string} session 已确认的 SDK 会话地址。
 * @param {string} uuid 此次输入身份。
 * @param {boolean} steer 是否提交到正在运行的轮次。
 * @returns {object} SDK 流式输入对象。
 */
function userMessage(content, session, uuid, steer = false) {
  return {
    type: 'user', parent_tool_use_id: null, session_id: session, uuid,
    ...(steer && { priority: 'now' }), message: { role: 'user', content }
  }
}

try {
  const initial = await new Promise((resolve) => reader.once('line', resolve))
  const request = JSON.parse(initial)
  const { query } = await import(pathToFileURL(sdkModule).href)
  /** 只允许一条追加处于未确认状态。 */
  let pending
  /** 当前等待被消费的 SDK 输入。 */
  let queued
  /** 唤醒尚未读取输入的 SDK 迭代器。 */
  let wake
  /** 当前待回答问题的桥接资源。 */
  let question
  /** CLI 必须先确认持久化地址才能交互。 */
  let sessionID = request.resume || ''
  /** 避免结束后仍发出新的输入。 */
  let closed = false
  /** 每轮独立取消由 Go 关闭进程或输入触发。 */
  const abort = new AbortController()

  /** 接收同一子进程管道中的受控回答和追加。 */
  reader.on('line', (line) => {
    try {
      const action = JSON.parse(line)
      if (action.kind === 'answer' && question?.id === action.id) {
        question.resolve(action.answer)
      } else if (action.kind === 'steer') {
        if (closed || pending || typeof action.text !== 'string' || !sessionID) {
          emit({ kind: 'steered', accepted: false })
          return
        }
        pending = randomUUID()
        queued = userMessage(action.text, sessionID, pending, true)
        wake?.()
      }
    } catch {
      abort.abort()
    }
  })
  reader.on('close', () => {
    closed = true
    wake?.()
    question?.resolve({ cancel: true })
    abort.abort()
  })

  /** 经 SDK 的输入生成器把追加提交到同一活动轮次。
   * @returns {AsyncGenerator<object>} 官方用户消息流。
   */
  async function* input() {
    yield userMessage(request.prompt, sessionID, randomUUID())
    while (!closed) {
      if (queued) {
        const message = queued
        queued = undefined
        yield message
      } else await new Promise((resolve) => { wake = resolve })
    }
  }

  /** 仅允许原生问答，其余工具统一拒绝。
   * @param {string} name 工具名称。
   * @param {object} params 已由 SDK 解析的工具参数。
   * @returns {Promise<object>} 问答的本轮决定。
   */
  async function canUseTool(name, params) {
    const deny = { behavior: 'deny', message: '当前连接仅接受用户明确回答的问答工具。' }
    if (!request.interactive || name !== 'AskUserQuestion' || !sessionID || !Array.isArray(params.questions) ||
        params.questions.length === 0 || params.questions.length > 10) return deny
    const answers = Object.create(null)
    for (const item of params.questions) {
      if (closed || question || typeof item.question !== 'string' || Object.hasOwn(answers, item.question)) return deny
      const options = Array.isArray(item.options) ? item.options : []
      const id = randomUUID()
      const answer = await new Promise((resolve) => {
        question = { id, resolve }
        emit({ kind: 'question', id, question: {
          prompt: item.question, title: item.header, options: options.map(({ label, description }) => ({ label, description })),
          multiple: item.multiSelect === true, other: true, sensitive: false
        } })
      })
      question = undefined
      if (!answer || answer.cancel || closed) return deny
      answers[item.question] = [...(answer.selected ?? []).map((index) => options[index].label),
        ...(answer.text ? [answer.text] : [])].join(', ')
    }
    return { behavior: 'allow', updatedInput: { ...params, answers } }
  }

  const options = {
    cwd: process.cwd(),
    pathToClaudeCodeExecutable: claude,
    settingSources: [],
    plugins: [],
    mcpServers: {},
    strictMcpConfig: true,
    persistSession: request.persistent === true,
    verbatimPrompts: request.interactive === true,
    abortController: abort,
    includePartialMessages: true,
    tools: request.interactive ? ['AskUserQuestion'] : [],
    allowedTools: [],
    canUseTool,
    settings: { disableAllHooks: true, disableClaudeAiConnectors: true },
    maxTurns: request.interactive ? 12 : 1,
    ...(request.resume && { resume: request.resume }),
    ...(request.instructions && { systemPrompt: request.instructions }),
    ...(request.model && { model: request.model }),
    ...(request.effort && { effort: request.effort })
  }
  const session = query({ options, prompt: request.interactive ? input() : request.prompt })
  let streamed = false
  let ready = false
  let result
  try {
    for await (const message of session) {
      if (message.type === 'system' && message.subtype === 'init') {
        if (!message.session_id || (request.resume && message.session_id !== request.resume)) throw new Error('session')
        sessionID = message.session_id
        emit({ kind: 'session', session: sessionID })
        if (request.interactive && !ready) {
          ready = true
          emit({ kind: 'ready' })
        }
      }
      if (pending && ['assistant', 'result', 'stream_event'].includes(message.type) &&
          (message.user_message_uuid === pending || message.user_message_uuids?.includes(pending))) {
        pending = undefined
        emit({ kind: 'steered', accepted: true })
      }
      if (message.type === 'stream_event' && !message.parent_tool_use_id) {
        const event = message.event
        if (event.type === 'content_block_delta' && event.delta.type === 'text_delta') {
          streamed = true
          emit({ kind: 'text', text: event.delta.text })
        }
      } else if (message.type === 'result') {
        if (message.subtype !== 'success' || message.is_error ||
            (request.persistent && message.session_id !== sessionID)) throw new Error('result')
        if (!streamed && message.result) emit({ kind: 'text', text: message.result })
        streamed = false
        if (pending) continue
        result = { kind: 'complete', session: sessionID, usage: {
          // Claude 的输入字段分开报告普通、缓存读取和缓存写入 Token。
          input_tokens: message.usage.input_tokens
            + (message.usage.cache_read_input_tokens ?? 0)
            + (message.usage.cache_creation_input_tokens ?? 0),
          output_tokens: message.usage.output_tokens,
          cached_input_tokens: message.usage.cache_read_input_tokens,
          cost_usd: message.total_cost_usd
        } }
        break
      }
    }
  } finally {
    closed = true
    wake?.()
    question?.resolve({ cancel: true })
    session.close()
  }
  emit(result ?? { kind: 'failed' })
} catch {
  emit({ kind: 'failed' })
} finally {
  reader.close()
  process.stdin.pause()
}
