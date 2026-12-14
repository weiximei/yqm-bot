/** 设置页私有创建任务。持有同窗口中的独立上下文，关闭弹窗或离开设置分类后继续处理在途轮次。 */
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { aiProviderLabels } from '@/pages/bot/data'
import {
  aiConnectionKey,
  AiExecutionAccess,
  readAIRuntimeChoices,
  type AIConnectionChoice
} from '@/services/ai-runtime'
import { LocalRequestError, object } from '@/services/local-request'
import {
  SkillAction,
  SkillSource,
  runSkillTurn,
  previewSkill,
  publishSkill,
  skillFileData,
  type SkillDetail,
  type SkillExchange,
  type SkillPackage
} from '@/services/skills'

/** 与 Figma 进度条一致的任务阶段。 */
export enum SkillStage {
  /** 等待或核对用户想法。 */ Clarify = 'clarify',
  /** Agent 正在编写文件。 */ Generate = 'generate',
  /** Go 校验完整目录。 */ Validate = 'validate',
  /** Go 写入，或等待解决同名。 */ Save = 'save',
  /** 目录已从 Go 返回成功。 */ Saved = 'saved'
}

/** Agent 澄清正文的首行标记。 */
enum Clarification {
  /** 需要一轮新的用户回答。 */ Ask = 'ASK',
  /** 已核对的想法足以生成。 */ Ready = 'READY'
}

/** 创建窗口立刻呈现的固定首句，与 Go 设置的对话历史一致。 */
export const skillOpening = '请告诉我你的 Skill 创意。你希望它做什么，最后输出什么？'

/** 将 Agent 生成的 JSON 转为 Go 可校验的发布结构。
 * @param result 完整的模型输出。
 * @returns 保留 UTF-8 文件原字节的包。
 * @throws JSON 无效或缺少必要的文件字段。
 */
function generatedPackage(result: string): SkillPackage {
  const clean = result.trim().replace(/^```(?:json)?\s*\n([\s\S]*?)\n```$/i, '$1')
  const data = object(JSON.parse(clean))
  if (typeof data?.id !== 'string' || !Array.isArray(data.files))
    throw new Error('Agent 未生成有效的 Skill 目录，请重试生成。')
  const encoder = new TextEncoder()
  return {
    id: data.id,
    source: SkillSource.Agent,
    files: data.files.map((raw) => {
      const file = object(raw)
      if (typeof file?.path !== 'string' || typeof file.text !== 'string')
        throw new Error('Agent 生成的文件不完整，请重试生成。')
      return { path: file.path, data: skillFileData(encoder.encode(file.text)) }
    })
  }
}

/** 显示同源请求或校验的文本错误。
 * @param failure 捕获的请求异常。
 * @returns 可读的失败说明。
 */
function failureText(failure: unknown): string {
  return failure instanceof SyntaxError
    ? 'Agent 未返回有效的生成文件，请重试生成。'
    : failure instanceof Error
      ? failure.message
      : '创建失败，请重试。'
}

/** 组装创建任务状态与单一模型调用链，卸载时取消客户端订阅。
 * @param onSaved 确认保存后同步更新外层列表。
 * @returns 设置窗口读取的任务状态和操作。
 */
export function useSkillAuthor(onSaved: (skill: SkillDetail) => Promise<void>) {
  /** 单一创建任务的稳定 ID，空值表示尚未发起。 */
  const task = ref('')
  /** 当前任务展示阶段。 */ const stage = ref(SkillStage.Clarify)
  /** 连接读取或当前对话运行期间阻止重复提交。 */ const busy = ref(false)
  /** Go 返回的可用于后台生成的连接。 */ const connections = shallowRef<AIConnectionChoice[]>([])
  /** 当前创建任务的连接键，未选时为空。 */ const connectionKey = ref('')
  /** 对应已选连接，首轮提交后冻结选择。 */
  const connection = computed(() =>
    connections.value.find((item) => aiConnectionKey(item) === connectionKey.value)
  )
  /** 待发送的创意或补充要求。 */ const draft = ref('')
  /** 已发送到独立上下文的用户输入与已确认回复。 */ const history = ref<SkillExchange[]>([])
  /** 当前轮的部分澄清正文，协议首行已剥离。 */ const live = ref('')
  /** 最新失败，可从原想法重试。 */ const error = ref('')
  /** 同名时保留生成的文件，允许修改目录名后重试。 */ const conflict = ref(false)
  /** 最近一次有效生成结果，文件未修改时可直接重试保存。 */ const candidate =
    shallowRef<SkillPackage>()
  /** 保存阶段显示的目录名称草稿。 */ const name = ref('')
  /** Go 确认已经发布的技能。 */ const saved = shallowRef<SkillDetail>()
  /** 作为生成中的列表标题和进度说明。 */
  const idea = computed(() => history.value[0]?.input ?? '')
  /** 当前 Agent 的已配置连接名或品牌，未解析时使用通用称呼。 */
  const label = computed(
    () =>
      connection.value?.name ||
      (connection.value ? aiProviderLabels[connection.value.provider] : 'Agent')
  )
  /** 与设置页面同寿命，隐藏弹窗时保留任务。 */ const lifetime = new AbortController()
  onScopeDispose(() => lifetime.abort())

  /** 重新加载可用 Agent，优先当前窗口的 Agent，然后使用默认设置。
   * @param preferred 当前 Agent 连接键，空值使用设置默认偏好。
   * @returns 连接读取已结算。
   */
  async function load(preferred: string): Promise<void> {
    if (busy.value) return
    busy.value = true
    error.value = ''
    try {
      const all = await readAIRuntimeChoices(lifetime.signal, AiExecutionAccess.Restricted)
      if (lifetime.signal.aborted) return
      connections.value = all
      const found = all.find((item) => aiConnectionKey(item) === preferred) ?? all[0]
      connectionKey.value = found ? aiConnectionKey(found) : ''
      if (!found) error.value = '请先在 AI 设置中配置并启用一个 Agent。'
    } catch (failure) {
      if (!lifetime.signal.aborted) error.value = failureText(failure)
    } finally {
      if (!lifetime.signal.aborted) busy.value = false
    }
  }

  /** 开始新的独立任务并立即显示首条提问。
   * @param preferred 当前工作台 Agent 的连接键。
   * @returns 已尝试选择一个可用 Agent。
   */
  async function start(preferred: string): Promise<void> {
    if (busy.value) return
    task.value = crypto.randomUUID()
    stage.value = SkillStage.Clarify
    history.value = []
    draft.value = live.value = error.value = name.value = ''
    candidate.value = saved.value = undefined
    conflict.value = false
    await load(preferred)
  }

  /** 持久化已校验目录。冲突时保留原文件并允许用户改名。
   * @param pack 新生成目录，或使用用户修改的替代名。
   * @returns 写入已结束。
   */
  async function save(pack: SkillPackage): Promise<void> {
    stage.value = SkillStage.Save
    conflict.value = false
    try {
      const item = await publishSkill(pack, lifetime.signal)
      if (lifetime.signal.aborted) return
      saved.value = item
      stage.value = SkillStage.Saved
      await onSaved(item)
    } catch (failure) {
      if (lifetime.signal.aborted) return
      conflict.value = failure instanceof LocalRequestError && failure.status === 409
      throw failure
    }
  }

  /** 按已核对历史生成目录并通过 Go 验证，再发布到个人库。
   * @param selected 已冻结的 Agent 连接。
   * @returns 生成、校验和发布已尝试完成。
   */
  async function generate(selected: AIConnectionChoice): Promise<void> {
    stage.value = SkillStage.Generate
    const result = await runSkillTurn(
      task.value,
      selected,
      SkillAction.Generate,
      history.value,
      lifetime.signal
    )
    if (lifetime.signal.aborted) return
    stage.value = SkillStage.Validate
    const pack = generatedPackage(result)
    const checked = await previewSkill(pack, lifetime.signal)
    if (lifetime.signal.aborted) return
    name.value = checked.id
    candidate.value = pack
    await save(pack)
  }

  /** 运行当前可重试阶段，保留已提交的创意及澄清历史。
   * @returns 当前操作已结算。
   */
  async function run(): Promise<void> {
    const selected = connection.value
    if (!selected || busy.value) return
    busy.value = true
    error.value = ''
    try {
      if (stage.value === SkillStage.Clarify) {
        live.value = ''
        const result = await runSkillTurn(
          task.value,
          selected,
          SkillAction.Clarify,
          history.value,
          lifetime.signal,
          (text) => {
            const split = text.indexOf('\n')
            if (split >= 0 && !lifetime.signal.aborted)
              live.value = text.slice(split + 1).trimStart()
          }
        )
        if (lifetime.signal.aborted) return
        const split = result.indexOf('\n')
        const mode = result.slice(0, split).trim()
        const reply = result.slice(split + 1).trim()
        if (split < 0 || !reply || (mode !== Clarification.Ask && mode !== Clarification.Ready))
          throw new Error('Agent 的核对回复格式无效，请重试本轮。')
        const current = history.value.at(-1)
        if (current) current.reply = reply
        if (mode === Clarification.Ready) await generate(selected)
      } else if (stage.value === SkillStage.Save && candidate.value) {
        await save({ ...candidate.value, id: name.value.trim() })
      } else if (stage.value !== SkillStage.Saved) {
        await generate(selected)
      }
    } catch (failure) {
      if (!lifetime.signal.aborted) error.value = failureText(failure)
    } finally {
      if (!lifetime.signal.aborted) {
        live.value = ''
        busy.value = false
      }
    }
  }

  /** 提交新澄清回答。错误时要求先确认重试既有输入。
   * @returns 当前轮及自动启动的生成已尝试结算。
   */
  async function send(): Promise<void> {
    const text = draft.value.trim()
    if (
      !text ||
      !connection.value ||
      busy.value ||
      (history.value.length && !history.value.at(-1)?.reply)
    )
      return
    history.value.push({ input: text, reply: '' })
    draft.value = ''
    await run()
  }

  /** 丢弃浏览器尚未完成的创建任务，已启动时由后台任务继续。
   * @returns 是否已释放当前未运行任务。
   */
  function discard(): boolean {
    if (busy.value) return false
    task.value = ''
    return true
  }

  return {
    task,
    stage,
    busy,
    connections,
    connectionKey,
    connection,
    draft,
    history,
    live,
    error,
    conflict,
    name,
    saved,
    idea,
    label,
    start,
    load,
    run,
    send,
    discard
  }
}
