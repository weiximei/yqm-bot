/** Bot 新增／编辑表单共用的私有帮助文案，按字段枚举穷尽映射；只说明输入，不填充或保存示例。
 * BotFieldHelp 内按 field 读取，无初始化、共享可变状态、I/O 或清理责任。
 * @example
 * import { BotConfigurationField } from '@/pages/bot/types'
 * import { configurationHelp } from '@/pages/bot/blocks/overlays/configuration-help'
 * const nameHelp = configurationHelp[BotConfigurationField.Name]
 */
import { BotConfigurationField } from '../../types'

/** 一项字段帮助的展示契约；纯文本不包含 HTML、链接操作或可执行配置。 */
interface ConfigurationHelp {
  /** 触发器可访问名称中的字段名，不含必填标记。 */ label: string
  /** 标题，标明字段及设计指定的必填／可选性。 */ title: string
  /** 字段用途解释。 */ body: string
  /** 参考示例或前置设置说明，不自动写入表单。 */ example: string
  /** 作用边界或权限说明。 */ note: string
}

/** 与最新 Figma 五个字段一致的文案；增加字段时必须补齐内容，不静默复用其他字段。 */
export const configurationHelp: Readonly<Record<BotConfigurationField, ConfigurationHelp>> = {
  [BotConfigurationField.Name]: {
    label: '名称',
    title: '名称 · 必填',
    body: '给 Bot 起一个容易识别的名字，用于左侧列表与对话。',
    example: '示例：研究助手、PR 评审',
    note: '名称用于识别；具体工作方式在「指令」里设置。'
  },
  [BotConfigurationField.Purpose]: {
    label: '用途',
    title: '用途 · 可选',
    body: '用一句话说明 Bot 擅长做什么。左侧列表显示用途，群聊自动分配也会参考它。',
    example: '示例：审查 Git 改动，指出合并风险并给出验证建议。',
    note: '这是用途描述，不会替代「指令」。'
  },
  [BotConfigurationField.Instructions]: {
    label: '指令',
    title: '指令 · 必填',
    body: '告诉 Bot 它的角色、任务、处理规则和期望的输出。',
    example: '示例：你是研究助手。先核对资料，再用要点总结；区分事实与推断，并标注待核实信息。',
    note: '长期工作方式写在这里，具体任务在创建后的对话中发送。'
  },
  [BotConfigurationField.Connection]: {
    label: '共享工具连接',
    title: '共享工具连接',
    body: '选择运行这个 Bot 的工具，例如 Codex 或 Claude Code；复用设置里的登录与连接状态。',
    example: '没有可用工具？前往「设置 → AI 设置」完成连接。',
    note: '这里选择已有连接，无需重新填写密钥。'
  },
  [BotConfigurationField.Directory]: {
    label: '默认工作目录',
    title: '默认工作目录 · 可选',
    body: '选择这个 Bot 默认处理本地文件的目录。',
    example: '可以先留空，在需要访问文件的对话中再选择。',
    note: '选择目录不会自动授予文件访问权限。'
  }
}
