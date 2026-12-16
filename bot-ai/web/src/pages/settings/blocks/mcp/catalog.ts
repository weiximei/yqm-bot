/** 和工作台一同发布的精选目录。浏览及预览时不请求外部服务。 */
import { McpTransport, type McpDraft } from '@/services/mcp-servers'

/** 精选目录分类，仅用于本地筛选。 */
export enum McpCategory {
  /** 不限制分类。 */ All = 'all',
  /** 代码与仓库。 */ Development = 'development',
  /** 设计与原型。 */ Design = 'design',
  /** 任务与计划。 */ Tasks = 'tasks',
  /** 可观测性。 */ Monitoring = 'monitoring',
  /** 应用部署。 */ Deployment = 'deployment',
  /** 知识与文档。 */ Docs = 'docs'
}

/** 导航所处的 MCP 视图。 */
export enum McpView {
  /** 服务器总览。 */ List = 'list',
  /** 内置目录。 */ Catalog = 'catalog',
  /** 粘贴及解析结果。 */ Import = 'import',
  /** 已保存服务器。 */ Detail = 'detail'
}

/** 可打开此表单的业务目的。 */
export enum McpEditorMode {
  /** 从精选目录确认添加。 */ Catalog = 'catalog',
  /** 修改已经保存的连接。 */ Server = 'server',
  /** 编辑导入结果的单个草稿。 */ Import = 'import'
}

/** 目录条目的授权方式，供卡片与预览选择适用的配置操作。 */
export enum McpCatalogAuth {
  /** 工作台允许填写认证头，保存后可主动检查。 */ Manual = 'manual',
  /** 同机桌面应用提供已启动的 MCP 接口，使用其账号上下文。 */ Desktop = 'desktop',
  /** 厂商要求浏览器 OAuth，当前条目提供官方配置说明。 */ OAuth = 'oauth'
}

/** 可按稳定 ID 配对已保存服务器的目录条目。 */
export interface McpCatalogEntry {
  /** 稳定目录身份。 */ id: string
  /** 厂商显示名称。 */ name: string
  /** 服务的主要用途，供目录展示和搜索。 */ description: string
  /** 本地筛选分类。 */ category: McpCategory
  /** 厂商公布的 Streamable HTTP 地址。 */ url: string
  /** 厂商官方连接文档。 */ docs: string
  /** 厂商要求的授权方式。 */ auth: McpCatalogAuth
  /** 厂商桌面应用的开启步骤，按用户操作顺序展示。 */ desktopSetupSteps?: readonly string[]
  /** 厂商额外的 OAuth 客户端准入要求，缺省时显示通用说明。 */ oauthNotice?: string
}

/** 随工作台发布的固定目录，端点与授权方式以厂商文档为准。 */
export const mcpCatalog: McpCatalogEntry[] = [
  {
    id: 'github',
    name: 'GitHub',
    description: '浏览仓库、Issue 和拉取请求',
    category: McpCategory.Development,
    url: 'https://api.githubcopilot.com/mcp/',
    docs: 'https://github.com/github/github-mcp-server#remote-mcp-server',
    auth: McpCatalogAuth.Manual
  },
  {
    id: 'figma',
    name: 'Figma',
    description: '读取设计稿、组件和图层信息',
    category: McpCategory.Design,
    url: 'http://127.0.0.1:3845/mcp',
    docs: 'https://developers.figma.com/docs/figma-mcp-server/local-server-installation/',
    auth: McpCatalogAuth.Desktop,
    desktopSetupSteps: [
      '在运行 YQM 本机服务的电脑上，打开 Figma 桌面应用和一个设计文件，切换到 Dev Mode。',
      '打开命令面板（macOS 按 ⌘K，Windows 按 Ctrl+K），搜索 MCP。',
      '开启 Enable desktop MCP server，然后回到 YQM 的 Figma 详情点击「检查连接」。'
    ]
  },
  {
    id: 'figma-cloud',
    name: 'Figma 云服务',
    description: '通过 Figma 账号访问云端设计文件',
    category: McpCategory.Design,
    url: 'https://mcp.figma.com/mcp',
    docs: 'https://developers.figma.com/docs/figma-mcp-server/remote-server-installation/',
    auth: McpCatalogAuth.OAuth,
    oauthNotice:
      '首次连接需要登录 Figma。云服务仅向 Figma 官方目录中的客户端开放，当前工作台暂不可直接连接。'
  },
  {
    id: 'linear',
    name: 'Linear',
    description: '查询项目、任务与进展',
    category: McpCategory.Tasks,
    url: 'https://mcp.linear.app/mcp',
    docs: 'https://linear.app/docs/mcp',
    auth: McpCatalogAuth.Manual
  },
  {
    id: 'sentry',
    name: 'Sentry',
    description: '查看错误事件和排查上下文',
    category: McpCategory.Monitoring,
    url: 'https://mcp.sentry.dev/mcp',
    docs: 'https://mcp.sentry.dev/',
    auth: McpCatalogAuth.OAuth
  },
  {
    id: 'vercel',
    name: 'Vercel',
    description: '查询部署、域名和项目状态',
    category: McpCategory.Deployment,
    url: 'https://mcp.vercel.com',
    docs: 'https://vercel.com/docs/agent-resources/vercel-mcp',
    auth: McpCatalogAuth.OAuth
  },
  {
    id: 'notion',
    name: 'Notion',
    description: '在工作区中查找页面和文档',
    category: McpCategory.Docs,
    url: 'https://mcp.notion.com/mcp',
    docs: 'https://developers.notion.com/guides/mcp/get-started-with-mcp',
    auth: McpCatalogAuth.OAuth
  }
]

/** 将目录项转换成与手动导入相同的添加草稿。
 * @param entry 用户选中的目录项。
 * @returns 等待用户确认的 HTTP 配置草稿。
 */
export function catalogDraft(entry: McpCatalogEntry): McpDraft {
  return {
    name: entry.name,
    catalogId: entry.id,
    transport: McpTransport.Http,
    url: entry.url,
    scope: { disabledConnections: [], workspaceIds: [], futureWorkspaces: true }
  }
}

/** 连接方式对应的界面文案。 */
export const transportLabels: Record<McpTransport, string> = {
  [McpTransport.Builtin]: '系统内置',
  [McpTransport.Http]: 'Streamable HTTP',
  [McpTransport.Stdio]: 'stdio'
}

/** 卡片展示的授权来源，与保存的配置字段分开。 */
export const catalogAuthLabels: Record<McpCatalogAuth, string> = {
  [McpCatalogAuth.Manual]: '服务商 · 手动认证',
  [McpCatalogAuth.Desktop]: '本机 · 桌面端',
  [McpCatalogAuth.OAuth]: '服务商 · 需要 OAuth'
}
