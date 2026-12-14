/**
 * 对话执行记录的展示映射，使用已验证的工具分类和公开标题。
 * @example const { title, icon } = describeExecution(record)
 */
import type { Component } from 'vue'
import {
  BookOpen,
  Download,
  FilePenLine,
  FolderInput,
  Search,
  Shield,
  Terminal,
  Trash2
} from '@lucide/vue'
import {
  ExecutionKind,
  ExecutionOperation,
  ExecutionState,
  type ExecutionRecord
} from '@/services/execution-records'

/** 摘要和逐条详情共用的展示内容。 */
interface ExecutionPresentation {
  /** 简短标题，优先保留连接给出的具体动作。 */ title: string
  /** 对应公开动作类别的图标。 */ icon: Component
}

/** 公开工具分类在轨迹中的稳定标题和图标。 */
const operations: Record<ExecutionOperation, ExecutionPresentation> = {
  [ExecutionOperation.Read]: { title: '读取文件或数据', icon: BookOpen },
  [ExecutionOperation.Edit]: { title: '编辑内容', icon: FilePenLine },
  [ExecutionOperation.Delete]: { title: '删除内容', icon: Trash2 },
  [ExecutionOperation.Move]: { title: '移动或重命名', icon: FolderInput },
  [ExecutionOperation.Search]: { title: '搜索资料', icon: Search },
  [ExecutionOperation.Run]: { title: '运行命令或代码', icon: Terminal },
  [ExecutionOperation.Fetch]: { title: '获取外部资料', icon: Download }
}

/** 已知连接工具名称的展示别名，支持缺少动作分类的旧记录。 */
const toolAliases = new Map([
  ['node_repl: js', '运行 JavaScript'],
  ['node_repl.js', '运行 JavaScript']
])

/** 与协议值分开维护的展示文案。 */
export const executionStateLabels: Record<ExecutionState, string> = {
  [ExecutionState.Pending]: '等待执行',
  [ExecutionState.Running]: '执行中',
  [ExecutionState.Completed]: '已完成',
  [ExecutionState.Failed]: '执行失败',
  [ExecutionState.Allowed]: '已允许本次操作',
  [ExecutionState.Denied]: '已拒绝本次操作',
  [ExecutionState.Cancelled]: '授权已取消',
  [ExecutionState.Expired]: '授权已过期'
}

/** 统一格式化授权回执和工具详情的更新时间。 */
export const executionTimeFormatter = new Intl.DateTimeFormat('zh-CN', {
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false
})

/** 从原始标题或已知分类生成可读摘要，不从输出推断实际操作。
 * @param record 连接已经公开的动作或授权回执。
 * @returns 展示标题与图标，未知工具保留公开标题。
 */
export function describeExecution(record: ExecutionRecord): ExecutionPresentation {
  if (record.kind === ExecutionKind.Permission) return { title: record.title, icon: Shield }
  const operation = record.operation ? operations[record.operation] : undefined
  const generic = record.title === '工具操作' || record.title === record.detail
  const alias =
    toolAliases.get(record.title.toLowerCase()) ??
    (generic && record.detail ? toolAliases.get(record.detail.toLowerCase()) : undefined)
  return {
    title: alias ?? (generic ? operation?.title : undefined) ?? record.title,
    icon: operation?.icon ?? Terminal
  }
}
