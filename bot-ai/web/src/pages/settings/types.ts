import type { AiProvider } from '@/pages/bot/types'
import type { AIDiagnosticView } from '@/services/workbench-settings'
import { desktopApplication } from '@/services/desktop-updates'

/** 设置页的分类，枚举值用于分类深链接。 */
export enum SettingsTab {
  /** 长期记忆及模型外发权限。 */ Memory = 'memory',
  /** 数据占用与安全清理预览。 */ Storage = 'storage',
  /** AI 连接与新会话偏好，默认分类。 */ Ai = 'ai',
  /** 公共 MCP 服务器。 */ Mcp = 'mcp',
  /** 本机依赖检测及安装进度。 */ Environment = 'environment',
  /** 本机个人技能目录。 */ Skills = 'skills',
  /** 共享空间与目录元数据。 */ Workspace = 'workspace',
  /** 主题、材质和控件尺寸。 */ Appearance = 'appearance',
  /** 主窗口内悬浮导航偏好。 */ Navigation = 'navigation',
  /** AI 测试开发需求收集。 */ Testing = 'testing',
  /** 本机终端配置与服务重启。 */ Server = 'server',
  /** 桌面版本检查与安装。 */ Updates = 'software-update',
  /** 桌面应用名称、作者与版本。 */ About = 'about'
}

/** 浏览器在 Go 诊断结果之外展示的检查进度与请求失败状态。 */
export enum AIInspectionState {
  /** 已发起只读诊断，等待 Go 返回。 */ Checking = 'checking',
  /** 请求无法取得 Go 的检查结果，可重新检查。 */ RequestFailed = 'request-failed'
}

/** 当前可展示的品牌检查状态。缺省表示该品牌尚未检查。 */
export type AIInspectionStates = Partial<Record<AiProvider, AIDiagnosticView | AIInspectionState>>

/** 公共设置原生 16 px 导航素材身份，映射固定导出文件；不参与业务路由。 */
export enum SettingsNavigationIcon {
  /** AI 设置，星光图标。 */ Ai = 'navigationAi',
  /** MCP 服务器，插头图标。 */ Mcp = 'navigationMcp',
  /** 个人技能，打开的书图标。 */ Skills = 'navigationSkills',
  /** 工作空间，文件夹图标。 */ Workspace = 'navigationWorkspace',
  /** AI 测试，靶心图标。 */ Testing = 'navigationTesting',
  /** 外观，叠层图标。 */ Appearance = 'navigationAppearance',
  /** 悬浮栏偏好，滑杆图标。 */ Preferences = 'navigationPreferences'
}

/** 公共设置动作图标身份；对应原稿原生 16px 素材，只控制展示，不触发业务动作。 */
export enum SettingsActionIcon {
  /** 完成并关闭当前设置。 */ Check = 'actionCheck',
  /** 显式保存编辑配置。 */ Save = 'actionSave',
  /** 取消当前编辑副本。 */ Cancel = 'actionCancel',
  /** 展开连接管理。 */ Settings = 'actionSettings',
  /** 收起连接管理。 */ Collapse = 'actionCollapse',
  /** 新增 AI 或工作空间。 */ Plus = 'actionPlus',
  /** 安装选定的官方发行版。 */ Install = 'actionInstall',
  /** 更新已确认的官方发行版。 */ Update = 'actionUpdate',
  /** 重新检查工具连接。 */ Refresh = 'actionRefresh',
  /** 检查外部工具登录。 */ Login = 'actionLogin',
  /** 通用工作空间，不推断目录类型。 */ Folder = 'actionFolder',
  /** 浅色模式。 */ Sun = 'actionSun',
  /** 深色模式。 */ Moon = 'actionMoon',
  /** 跟随系统模式。 */ Monitor = 'actionMonitor',
  /** 外观预览的发送装饰。 */ Send = 'actionSend',
  /** 纯色材质。 */ Square = 'actionSquare',
  /** 毛玻璃材质。 */ Layers = 'actionLayers'
}

/** 分类导航和标题共用的固定展示契约，不包含请求或执行状态。 */
export interface SettingsCategory {
  /** 写入设置页查询参数的稳定分类身份。 */
  id: SettingsTab
  /** 左侧导航与右侧标题的中文名称。 */
  label: string
  /** 标题下的说明文案。 */
  description: string
  /** 对应原稿导航素材，服务入口复用设备图标。 */
  icon: SettingsNavigationIcon | SettingsActionIcon.Monitor | SettingsActionIcon.Update
}

/** 只有支持更新桥接的桌面壳显示这两个入口。 */
const desktopCategories: readonly SettingsCategory[] = [
  {
    id: SettingsTab.Updates,
    label: '软件更新',
    description: '查看新版内容并安装更新。',
    icon: SettingsActionIcon.Update
  },
  {
    id: SettingsTab.About,
    label: '关于',
    description: '查看应用和版本信息。',
    icon: SettingsActionIcon.Monitor
  }
]

/** 从上到下排列的公共分类，默认进入 AI 设置。 */
export const settingsCategories: readonly SettingsCategory[] = [
  {
    id: SettingsTab.Ai,
    label: 'AI 设置',
    description: '管理本机 AI 连接与新会话默认配置。',
    icon: SettingsNavigationIcon.Ai
  },
  {
    id: SettingsTab.Mcp,
    label: 'MCP 服务器',
    description: '管理工具服务的连接、登录和使用范围。',
    icon: SettingsNavigationIcon.Mcp
  },
  {
    id: SettingsTab.Skills,
    label: '我的 Skills',
    description: '创建、导入和整理保存在本机的个人 Skills。',
    icon: SettingsNavigationIcon.Skills
  },
  {
    id: SettingsTab.Memory,
    label: '记忆中心',
    description: '保存长期偏好与项目规则，管理哪些对话和连接可以读取。',
    icon: SettingsNavigationIcon.Skills
  },
  {
    id: SettingsTab.Storage,
    label: '数据与存储',
    description: '查看本机数据占用与可复用空间。',
    icon: SettingsNavigationIcon.Workspace
  },
  {
    id: SettingsTab.Workspace,
    label: '工作空间',
    description: '登记项目目录，管理文件访问范围与 Git 能力。',
    icon: SettingsNavigationIcon.Workspace
  },
  {
    id: SettingsTab.Environment,
    label: '环境检测',
    description: '检查本机依赖，查看安装进度并修复缺项。',
    icon: SettingsActionIcon.Monitor
  },
  {
    id: SettingsTab.Testing,
    label: 'AI 测试',
    description: '设置 Bot 和 Agent 聊天中的需求收集。',
    icon: SettingsNavigationIcon.Testing
  },
  {
    id: SettingsTab.Appearance,
    label: '外观',
    description: '调整工作台的主题模式、主题色和材质。',
    icon: SettingsNavigationIcon.Appearance
  },
  {
    id: SettingsTab.Navigation,
    label: '悬浮栏',
    description: '调整跨工作台的快捷入口与启动位置。',
    icon: SettingsNavigationIcon.Preferences
  },
  {
    id: SettingsTab.Server,
    label: '本机服务',
    description: '管理原生运行方式和本机服务。',
    icon: SettingsActionIcon.Monitor
  },
  ...(desktopApplication() ? desktopCategories : [])
]

/** AI 分类内部导航，共享设置页的标题栏与滚动区。 */
export enum AISettingsView {
  /** 已添加的连接与默认配置。 */ Overview = 'overview',
  /** 搜索和筛选支持的 Agent。 */ Directory = 'directory',
  /** 查看安装或更新详情。 */ Release = 'release'
}

/** 由实际查询及安装请求推进的发行版页面状态。 */
export enum AIReleasePhase {
  /** 等待 Go 确认可用稳定版。 */ Loading = 'loading',
  /** 版本已确认，等待用户授权。 */ Confirm = 'confirm',
  /** Go 已受理，等待已有模型调用结束。 */ Waiting = 'waiting',
  /** 已提交安装命令，等待 Go 返回。 */ Running = 'running',
  /** Go 已发布安装包。 */ Done = 'done',
  /** 查询或安装失败，可重试。 */ Failed = 'failed'
}
