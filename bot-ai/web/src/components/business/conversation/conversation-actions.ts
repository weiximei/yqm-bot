/** 聊天扩展操作契约。各输入区按会话状态组装操作，工具栏和斜杠补全使用同一组描述与回调。
 * @example
 * import { attachmentAction } from '@/components/business/conversation/conversation-actions'
 * const actions = [attachmentAction((range) => picker.openSearch('', range))]
 */

/** 当前工作台已实现的对话操作。 */
export enum ConversationActionId {
  /** 进入附件面板。 */ Attachment = 'attachment',
  /** 从当前项目新建独立检出。 */ Worktree = 'worktree',
  /** 切换到已登记的独立检出。 */ ExistingWorktree = 'existing-worktree',
  /** 把焦点交还当前独立任务的正文。 */ ContinueWorktree = 'continue-worktree',
  /** 要求当前 Bot 处理到结果确认。 */ FinishTask = 'finish-task',
  /** 打开独立助手的指令设置。 */ Teach = 'teach',
  /** 保存当前 Agent 的正文草稿。 */ SaveDraft = 'save-draft'
}

/** 正文中的触发片段，位置按 UTF-16 计算。 */
export interface ConversationTextRange {
  /** 跟踪时的完整正文。 */ body: string
  /** 含触发符的起始位置。 */ start: number
  /** 触发内容后的结束位置。 */ end: number
}

/** 可被工具栏和命令菜单执行的工作台操作。 */
export interface ConversationAction {
  /** 稳定操作身份，也决定图标。 */ id: ConversationActionId
  /** 可见名称。 */ label: string
  /** 简短说明，没有说明时只展示名称。 */ description?: string
  /** 该操作在斜杠列表显示的快捷命令，包含斜杠。 */ shortcut?: string
  /** 在斜杠列表展示此工作台操作。 */ commandMenu?: boolean
  /** 进入另一个选择面板时显示箭头。 */ submenu?: boolean
  /** 当会话状态暂时不允许执行时禁用。 */ disabled?: boolean
  /** 当前输入区执行实际操作，正文命令可传入触发位置。 */ select: (
    range?: ConversationTextRange
  ) => void | Promise<void>
}

/** 创建统一的附件操作，由当前输入区注入面板回调。
 * @param select 打开当前会话附件面板；未传片段时来自工具栏。
 * @returns 两个入口共用的附件定义。
 */
export function attachmentAction(select: ConversationAction['select']): ConversationAction {
  return {
    id: ConversationActionId.Attachment,
    label: '附件',
    description: '选择项目文件或浏览本机',
    shortcut: '/attach',
    commandMenu: true,
    submenu: true,
    select
  }
}
