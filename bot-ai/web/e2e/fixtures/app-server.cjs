/** 文本 App Server 协议夹具，阻塞在原生问答与追加以核对真实 Go 控制。 */
const { createInterface } = require('node:readline')

/** 测试稳定原生线程地址，不对应真实账号或工具。 */
const threadId = 'fixture-native-thread'
/** 工具确认开始后不受其他机器上的真实会话影响。 */
const turnId = 'fixture-native-turn'
/** 当前测试轮次是否通过 SQLite 指针续接。 */
let resumed = false
/** 初始原生问题答复完成后才接受需要核验的追加。 */
let answered = false

/** 输出符合 App Server stdout 的一条消息。
 * @param {object} value 当前有限协议事件。
 */
function emit(value) {
  process.stdout.write(JSON.stringify(value) + '\n')
}

/** 生成明确归属于当前轮次的正文和终态。
 * @param {string} text 测试正文。
 */
function finish(text) {
  emit({ method: 'item/agentMessage/delta', params: { threadId, turnId, delta: text } })
  emit({
    method: 'turn/completed',
    params: { threadId, turn: { id: turnId, status: 'completed' } }
  })
}

createInterface({ input: process.stdin }).on('line', (line) => {
  const input = JSON.parse(line)
  const { id, method, params } = input
  switch (method) {
    case 'initialize':
      emit({ id, result: {} })
      break
    case 'model/list':
      emit({
        id,
        result: {
          data: [
            {
              model: 'fixture-app-model',
              displayName: 'App Server 测试模型',
              isDefault: true,
              supportedReasoningEfforts: [{ reasoningEffort: 'medium' }]
            }
          ]
        }
      })
      break
    case 'skills/list':
      emit({
        id,
        result: {
          data: params.cwds.map((cwd) => ({
            cwd,
            skills: [
              { name: 'release-check', description: '检查发布工作区', enabled: true },
              { name: 'review-notes', description: '整理审查说明', enabled: true },
              { name: 'disabled-skill', description: '未启用', enabled: false },
              ...(cwd.endsWith('Skill 项目')
                ? [
                    {
                      name: 'project-skill',
                      description: '当前项目提供',
                      enabled: true,
                      scope: 'repo'
                    }
                  ]
                : [])
            ]
          }))
        }
      })
      break
    case 'thread/start':
      emit({ id, result: { thread: { id: 'fixture-native-thread' } } })
      break
    case 'thread/resume':
      resumed = params.threadId === threadId
      emit(resumed ? { id, result: { thread: { id: threadId } } } : { id, error: { code: -32602 } })
      break
    case 'turn/start':
      emit({ id, result: { turn: { id: turnId } } })
      if (resumed) finish('已确认原生线程续接')
      else
        emit({
          id: 'fixture-question',
          method: 'item/tool/requestUserInput',
          params: {
            threadId,
            turnId,
            questions: [
              {
                id: 'choice',
                header: '原生选择',
                question: '请选择处理方式',
                options: [{ label: '快速' }, { label: '详细' }]
              }
            ]
          }
        })
      break
    case 'turn/steer':
      if (answered && params.expectedTurnId === turnId && params.input[0]?.text === '请继续整理') {
        emit({ id, result: { turnId } })
        finish('工具已收到补充指令')
      } else emit({ id, error: { code: -32602 } })
      break
    default:
      if (id === 'fixture-question' && input.result?.answers?.choice?.answers?.[0] === '详细') {
        answered = true
      }
  }
})
