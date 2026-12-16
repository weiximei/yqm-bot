import type { ModelChoice } from '@/components/business/conversation/model-choice'
import type { GroupDispatch, GroupPhase, GroupQueueCause } from '@/services/group-dispatch'
import type { ExecutionRecord } from '@/services/execution-records'
import type { BotImage } from '@/services/bot-images'

/** 当前窗口为一个独立会话明确选中的工具与模型。 */
export type BotModelChoice = ModelChoice

/** 会话归属：独立助手或由多个独立助手组成的群聊。 */
export enum BotKind {
  /** 独立助手，默认类型。 */ Assistant = 'assistant',
  /** 群聊，不复制或修改成员本身配置。 */ Group = 'group'
}

/** AiProvider 领域枚举，协议值显式固定；外部输入仍须校验。 */
export enum AiProvider {
  /** Codex 工具品牌；接入形式单独建模。 */
  Codex = 'codex',
  /** Claude Code。 */
  Claude = 'claude',
  /** Google Antigravity 编码 Agent。 */
  Google = 'antigravity',
  /** 使用 ACP 接入的外部 Agent；每条连接的 ID 区分具体工具。 */
  External = 'external'
}

/** Bot 角色头像的稳定身份；原图裁切由头像注册表维护，不以颜色表达执行状态。 */
export enum BotAvatarKind {
  /** 默认研究头像，蓝团。 */ Research = 'research',
  /** 写作头像，紫云。 */ Writer = 'writer',
  /** 编码头像，绿方。 */ Builder = 'builder',
  /** 规划头像，橙角。 */ Planner = 'planner',
  /** 通用头像，星团。 */ General = 'general',
  /** 扩展头像，月芽。 */ Moon = 'moon',
  /** 扩展头像，蓝岩。 */ Rock = 'rock',
  /** 扩展头像，双峰。 */ Peaks = 'peaks',
  /** 扩展头像，莓滴。 */ Berry = 'berry',
  /** 扩展头像，心动。 */ Heart = 'heart',
  /** 扩展头像，幸运。 */ Clover = 'clover',
  /** 扩展头像，豆豆。 */ Bean = 'bean',
  /** 扩展头像，星芒。 */ Star = 'star',
  /** 扩展头像，拱拱。 */ Arch = 'arch',
  /** 扩展头像，橙钻。 */ Diamond = 'diamond',
  /** 扩展头像，浪尖。 */ Wave = 'wave',
  /** 扩展头像，云团。 */ Cloud = 'cloud',
  /** 手绘头像，研究员。 */ PortraitResearcher = 'portrait-researcher',
  /** 手绘头像，写作者。 */ PortraitWriter = 'portrait-writer',
  /** 手绘头像，开发者。 */ PortraitDeveloper = 'portrait-developer',
  /** 手绘头像，设计师。 */ PortraitDesigner = 'portrait-designer',
  /** 手绘头像，协调机器人。 */ PortraitCoordinator = 'portrait-coordinator',
  /** 手绘头像，顾问。 */ PortraitAdvisor = 'portrait-advisor'
}

/** 搜索结果的附加类型筛选；All 不作为 Bot 的实际类型保存。 */
export enum BotKindFilter {
  /** 所有类型，默认。 */ All = 'all',
  /** 独立助手。 */ Assistant = 'assistant',
  /** 群聊。 */ Group = 'group'
}

/** 工具底座筛选；不表示工具已连接或可执行。 */
export enum BotProviderFilter {
  /** 所有工具，默认。 */ All = 'all',
  /** Codex 助手或含该成员的群聊。 */ Codex = 'codex',
  /** Claude Code 助手或含该成员的群聊。 */ Claude = 'claude',
  /** Google Antigravity 助手或含该成员的群聊。 */ Google = 'antigravity',
  /** 外部 ACP 助手或含该成员的群聊。 */ External = 'external'
}
/** 首页传给 Go 的筛选条件，组合后由服务器应用。 */
export interface BotListFilter {
  /** 空格分隔的搜索词。 */ query: string
  /** 已读条件。 */ unreadOnly: boolean
  /** Bot 或群聊分类。 */ kind: BotKindFilter
  /** 工具筛选。 */ provider: BotProviderFilter
}

/** 列表安全投影，无指令或本地目录。 */
export interface BotEntry {
  /** 稳定身份。 */ id: string
  /** 配置名称。 */ name: string
  /** 配置用途。 */ purpose: string
  /** 归属类型。 */ kind: BotKind
  /** 头像标识。 */ avatar: BotAvatarKind
  /** 工具标识。 */ provider: AiProvider
  /** 公开命名连接身份；旧配置和群聊默认省略。 */ connectionId?: string
  /** 有序群成员，单聊为空。 */ members: string[]
  /** 当前配置修订。 */ version: number
  /** 列表活动时间，Unix 毫秒。 */ updatedAt: number
  /** true 时显示未读。 */ unread: boolean
  /** 服务返回的删除限制，空串表示允许。 */ deleteReason: string
  /** 当前记录可读取到历史消息。 */ hasHistory: boolean
  /** 最近对话的公开正文摘要，缺省时使用 Bot 用途。 */ preview?: string
  /** 最近群用户消息的协调结论，普通消息省略。 */ groupPhase?: GroupPhase
}

/** 当前工作台可观察的成员活动。 */
export enum BotActivityState {
  /** 当前没有正在执行的回复。 */ Idle = 'idle',
  /** 已受理，等待该成员开始生成。 */ Queued = 'queued',
  /** 正在生成当前任务。 */ Running = 'running',
  /** 正在等待用户确认或回答。 */ Waiting = 'waiting',
  /** Go 未发现可用连接。 */ Unavailable = 'unavailable'
}

/** 一位成员在当前轮次的临时状态和开始时间。 */
export interface BotMemberActivity {
  /** 排队、运行或等待用户回执。 */ state: BotActivityState
  /** 成员所属轮次的公开任务或分工摘要。 */ task?: string
  /** 实际开始时刻，Unix 毫秒，尚未开始时省略。 */ startedAt?: number
  /** 当前接力排队是成员忙碌还是本机额度不足。 */ queueCause?: GroupQueueCause
}

/** 当前窗口观察到的活动，仅在活动轮次期间保留。 */
export interface BotActivity {
  /** Bot 或群聊稳定身份。 */ owner: string
  /** 当前公开任务内容摘要。 */ task: string
  /** 每位实际被分配的独立助手。 */ members: ReadonlyMap<string, BotMemberActivity>
  /** 自动群聊显示的实时负责人状态。 */ dispatchPhase?: GroupPhase
}

/** Go 返回的可切换会话摘要，历史预览不改变默认会话。 */
export interface BotHistoryConversation {
  /** 原 Desktop 或 Web 会话身份。 */ id: string
  /** 从零开始的会话序号。 */ ordinal: number
  /** 最后活动的 Unix 毫秒，空会话使用创建时间。 */ updatedAt: number
  /** 当前默认会话，首次导入沿用 Desktop。 */ active: boolean
  /** 实际保存的消息数，可为 0。 */ messageCount: number
}

/** Go 历史消息协议中的固定发言角色。 */
export enum BotHistoryRole {
  /** 用户发送的正文。 */ User = 'user',
  /** 助手回复或群助手的发言。 */ Assistant = 'assistant',
  /** 工具的保存结果。 */ Tool = 'tool'
}

/** 独立助手结果的持久化确认状态。 */
export enum BotResultState {
  /** 已完成，等待用户接受。 */ Ready = 'ready',
  /** 用户已接受结果。 */ Accepted = 'accepted'
}

/** 当前 Bot 会话中用于定位和展示的公开消息引用。 */
export interface BotMessageSource {
  /** 当前会话下的消息 ID，来源不可读时为空。 */ id: string
  /** 公开正文摘要，不包含附件或执行记录。 */ summary: string
  /** 历史分页序号；0 表示没有可用的历史定位。 */ sequence: number
}

/** 用户发出新消息时附带的旧消息。 */
export interface BotMessageQuote extends BotMessageSource {
  /** 旧消息的作者显示名，引用失效时为空。 */ author: string
}

/** 已保存的发言正文和可选的结果确认状态。 */
export interface BotHistoryMessage {
  /** 当前消息关联的独立任务。 */ worktreeId?: string
  /** 跨分页稳定的消息 ID。 */ id: string
  /** 同会话中用于定位历史页的正序位置。 */ sequence: number
  /** 原消息的发言者类型。 */ role: BotHistoryRole
  /** 原会话中的发言人名称；未知时为空串。 */ speaker: string
  /** Go 创建的回复者 ID，旧记录可省略。 */ speakerId?: string
  /** 实际执行工具品牌，迁入的旧历史可省略。 */ provider?: AiProvider
  /** 已归档的公开工具与授权记录，普通回复可省略。 */ executionRecords?: ExecutionRecord[]
  /** 自实际开始执行至结算的毫秒数，历史缺少计时数据时省略。 */ elapsedMs?: number
  /** 用户这次主动发送的图片，回复与引用摘要可省略。 */ images?: BotImage[]
  /** 原回复使用的头像身份；未知时为空串。 */ speakerAvatar: BotAvatarKind | ''
  /** 保留空白与换行的正文。 */ body: string
  /** 原生工具确认过的追加指令，旧消息省略。 */ nativeInputs?: string[]
  /** Unix 毫秒时间；旧消息未记录时为 null。 */ sentAt: number | null
  /** Go 生成的助手回复状态；旧历史和用户正文省略。 */ state?: BotTurnState
  /** 显式请求确认的成功回复状态，其他消息省略。 */ result?: BotResultState
  /** 重试对应的首次回复身份；普通回复省略。 */ retryOf?: string
  /** 触发本次处理的原用户消息，无法确定归属的旧记录省略。 */ source?: BotMessageSource
  /** 用户主动引用的旧内容，只在附了引用的用户消息上出现。 */ quote?: BotMessageQuote
  /** 原群消息的负责人记录，用于重启后重建分工和接力。 */ dispatch?: GroupDispatch
  /** 当前单聊已结算的回复是否可用于准备后续草稿。 */ canPrepareFollowup?: boolean
}

/** Go 持久化的对话轮次状态。 */
export enum BotTurnState {
  /** 本轮已受理，等待该成员开始生成。 */ Queued = 'queued',
  /** 尚未收到本轮终态。 */ Running = 'running',
  /** 原生终端已提交消息且仍在等待首段回复。 */ WaitingReply = 'waiting_reply',
  /** 回复已完整持久化。 */ Completed = 'completed',
  /** 回复失败，可能有部分正文。 */ Failed = 'failed',
  /** 连接已中断，未确认模型完成。 */ Interrupted = 'interrupted'
}

/** 服务器返回一页正序历史。 */
export interface BotHistoryPage {
  /** 会话新一轮使用的独立任务身份，空字符串表示未绑定。 */ worktreeId?: string
  /** 当前页消息。 */ messages: BotHistoryMessage[]
  /** 更早一页的排他序号，0 表示没有更早消息。 */ before: number
}

/** 当前过滤结果及关联记录，共同来自一次服务器读操作。 */
export interface BotView {
  /** 可见集合的完整轻量目录。 */ catalog: BotEntry[]
  /** 服务端过滤后的身份顺序。 */ visibleIds: string[]
  /** 当前选中项；空串表示无选择。 */ selectedId: string
  /** 服务端计算的总未读数。 */ unreadCount: number
}

/** 新建或编辑的配置数据；版本用于检测过期提交。 */
export interface BotConfiguration {
  /** 仅新建助手时可指定随程序交付的默认技能。 */ templateSkillId?: string
  /** 类型，编辑时保持不变。 */ kind: BotKind
  /** 显示名称。 */ name: string
  /** 用途说明。 */ purpose: string
  /** 助手指令。 */ instructions: string
  /** 头像标识。 */ avatar: BotAvatarKind
  /** 工具标识。 */ provider: AiProvider
  /** 更细的命名连接 UUID，缺省为旧品牌连接。 */ connectionId?: string
  /** 用户输入的目录文本。 */ directory: string
  /** 群聊有序成员。 */ members: string[]
  /** 编辑时的配置修订；新建为 0。 */ version: number
}

/** 首页的互斥管理模态。 */
export enum BotDialogKind {
  /** 新建独立助手。 */ Create = 'create',
  /** 编辑独立助手。 */ Configure = 'configure',
  /** 从内置模板开始。 */ Templates = 'templates',
  /** 新建群聊。 */ Group = 'group',
  /** 编辑群聊。 */ EditGroup = 'edit-group',
  /** 确认软删除。 */ Delete = 'delete'
}

/** Bot 配置表单的字段身份，仅用于填写帮助映射，不改变持久化字段或必填规则。 */
export enum BotConfigurationField {
  /** 必填的列表与会话识别名称。 */ Name = 'name',
  /** 可选的列表用途描述。 */ Purpose = 'purpose',
  /** 必填的长期工作指令。 */ Instructions = 'instructions',
  /** 复用公共 AI 设置的工具连接选择。 */ Connection = 'connection',
  /** 可选的默认工作目录元数据，不授予文件权限。 */ Directory = 'directory'
}

/** 模板的有限业务分类，All 只用于筛选。 */
export enum BotTemplateCategory {
  /** 显示所有模板。 */ All = 'all',
  /** 编码与代码审查。 */ Coding = 'coding',
  /** 资料研究。 */ Research = 'research',
  /** 写作与发布说明。 */ Writing = 'writing',
  /** 日常事务。 */ Personal = 'personal'
}

/** 本机服务发布的内置模板。 */
export interface BotTemplate {
  /** 创建成功后绑定的官方技能 ID，不含授权。 */ skillId?: string
  /** 模板身份。 */ id: string
  /** 业务分类。 */ category: BotTemplateCategory
  /** 简述。 */ description: string
  /** 预览条目。 */ abilities: string[]
  /** 待填入新建表单的初始配置。 */ configuration: BotConfiguration
}
