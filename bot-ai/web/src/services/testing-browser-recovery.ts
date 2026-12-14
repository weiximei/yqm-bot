/** AI 测试浏览器维护的传输契约，报告只保存公开诊断和已经验证的本机配置。 */
import type { TestBrowserMode, TestBrowserRuntime, TestBrowserSelection } from './testing-types'

/** 浏览器适配器生成的固定诊断分类。 */
export enum TestBrowserIssue {
  /** Node.js 或 Playwright 不可用。 */ Runtime = 'runtime',
  /** 启动或空白页探测失败。 */ Launch = 'launch',
  /** 浏览器文件缺失。 */ Missing = 'missing',
  /** 系统运行库缺失。 */ Dependencies = 'dependencies',
  /** 本机权限限制。 */ Permission = 'permission',
  /** 启动或检测超时。 */ Timeout = 'timeout',
  /** 浏览器或页面意外退出。 */ Disconnected = 'disconnected',
  /** 浏览器执行驱动失败。 */ Driver = 'driver',
  /** Chromium 下载或安装失败。 */ Download = 'download'
}

/** 报告可以公开的浏览器诊断。 */
export interface TestBrowserFailure {
  /** 故障分类。 */ issue: TestBrowserIssue
  /** 用户可读的安全说明。 */ message: string
  /** 已尝试候选的具体渠道及故障，可空。 */ attempts?: {
    /** 尝试的实际渠道。 */ kind: TestBrowserRuntime['kind']
    /** 候选探测的故障分类。 */ issue: TestBrowserIssue
  }[]
}

/** 业务开始的持久证明，字段缺省代表未知。 */
export enum TestBusinessExecution {
  /** 明确卡在开始业务步骤之前。 */ NotStarted = 'not_started',
  /** 业务步骤可能已经产生副作用。 */ Started = 'started'
}

/** 由用户点击触发的本机维护操作。 */
export enum TestBrowserRecoveryAction {
  /** 安装或修复 Playwright Chromium 后做空白页探测。 */ Install = 'install',
  /** 仅重新检测浏览器。 */ Check = 'check'
}

/** 服务确认的实际维护阶段。 */
export enum TestBrowserRecoveryPhase {
  /** 已受理，等待维护资源。 */ Waiting = 'waiting',
  /** 正在下载并安装 Chromium。 */ Installing = 'installing',
  /** 正在验证空白页和实际版本。 */ Checking = 'checking',
  /** 已检测通过，可以提交复测。 */ Ready = 'ready',
  /** 维护失败或中断。 */ Failed = 'failed'
}

/** 当前报告最近一次维护尝试，终态随原报告持久化。 */
export interface TestBrowserRecovery {
  /** 发起及复测的唯一尝试身份。 */ id: string
  /** 与环境检测共用的 Chromium 安装身份，纯检测和旧报告省略。 */ taskId?: string
  /** 用户选定的维护操作。 */ action: TestBrowserRecoveryAction
  /** 实际阶段。 */ phase: TestBrowserRecoveryPhase
  /** 检测请求的浏览器策略，缺省兼容部署配置。 */ selection?: TestBrowserSelection
  /** 本轮检测的浏览器显示方式，缺省表示后台。 */ mode?: TestBrowserMode
  /** 实际检测成功的浏览器与版本。 */ browser?: TestBrowserRuntime
  /** 失败时的公开诊断。 */ failure?: TestBrowserFailure
  /** 服务要求用户确认业务重跑或运行设置变化。 */ confirm: boolean
}

/** 受限模型生成的纯文本解释和建议。 */
export interface TestBrowserRecoveryAdvice {
  /** 对故障原因的解释。 */ explanation: string
  /** 最多三条供用户判断的建议。 */ suggestions: string[]
}
