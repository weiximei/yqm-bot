package testingworkbench

// BrowserIssue 是浏览器运行时可公开的固定诊断分类，不携带进程日志或路径。
type BrowserIssue string

const (
	BrowserIssueRuntime      BrowserIssue = "runtime"      // Node.js 或 Playwright 执行依赖不可用。
	BrowserIssueLaunch       BrowserIssue = "launch"       // 浏览器启动或空白页验证失败。
	BrowserIssueMissing      BrowserIssue = "missing"      // 尝试的浏览器未安装或文件缺失。
	BrowserIssueDependencies BrowserIssue = "dependencies" // 缺少浏览器系统库。
	BrowserIssuePermission   BrowserIssue = "permission"   // 启动权限或组织策略限制。
	BrowserIssueTimeout      BrowserIssue = "timeout"      // 启动或空白页验证超时。
	BrowserIssueDisconnected BrowserIssue = "disconnected" // 已启动浏览器失去连接。
	BrowserIssueDriver       BrowserIssue = "driver"       // 执行子进程意外退出，步骤状态可能未知。
	BrowserIssueDownload     BrowserIssue = "download"     // Chromium 下载或安装失败。
)

// BrowserAttempt 标记已尝试的渠道及公开故障分类。
type BrowserAttempt struct {
	Kind  BrowserSelection `json:"kind"`  // 具体浏览器渠道。
	Issue BrowserIssue     `json:"issue"` // 本次启动失败的分类。
}

// BrowserFailure 是报告可展示的运行时错误，也是恢复流程的入口条件。
type BrowserFailure struct {
	Issue    BrowserIssue     `json:"issue"`              // 故障的总体分类。
	Attempts []BrowserAttempt `json:"attempts,omitempty"` // 自动候选的公开诊断，可空。
	Message  string           `json:"message"`            // 已整理、可面向用户显示的说明。
}

// Error 返回不包含原始进程输出的用户提示。
func (f *BrowserFailure) Error() string { return f.Message }

// BusinessExecution 标记是否有可持久核验的业务步骤起点。省略表示历史记录或状态未知。
type BusinessExecution string

const (
	BusinessNotStarted BusinessExecution = "not_started" // 明确在业务步骤之前受阻。
	BusinessStarted    BusinessExecution = "started"     // 已获准开始执行，可能已经产生业务副作用。
)

// BrowserRecoveryAction 是用户明确发起的本机动作。
type BrowserRecoveryAction string

const (
	BrowserRecoveryInstall BrowserRecoveryAction = "install" // 执行工作台 Chromium 安装或修复，再检测空白页。
	BrowserRecoveryCheck   BrowserRecoveryAction = "check"   // 仅检测浏览器，目标环境不参与。
)

// BrowserRecoveryPhase 是持久化的实际修复阶段，终态可在重启后读回。
type BrowserRecoveryPhase string

const (
	BrowserRecoveryWaiting    BrowserRecoveryPhase = "waiting"    // 已受理，等待安装资源。
	BrowserRecoveryInstalling BrowserRecoveryPhase = "installing" // 官方安装程序正在下载及安装。
	BrowserRecoveryChecking   BrowserRecoveryPhase = "checking"   // 正在验证浏览器能打开隔离空白页。
	BrowserRecoveryReady      BrowserRecoveryPhase = "ready"      // 检测通过，可发起复测。
	BrowserRecoveryFailed     BrowserRecoveryPhase = "failed"     // 安装、检测失败或任务中断。
)

// BrowserRecoveryRequest 只允许安装 Chromium 或按原配置探测，可显式要求检测后台模式。
type BrowserRecoveryRequest struct {
	Action     BrowserRecoveryAction `json:"action"`               // 经用户点击的维护动作。
	Background bool                  `json:"background,omitempty"` // 为 true 时探测和本次复测改用后台模式。
}

// BrowserRecovery 保存一个报告最近一次维护请求的阶段与验证结果。
type BrowserRecovery struct {
	ID        string                `json:"id"`                  // 进度和复测幂等身份。
	TaskID    string                `json:"taskId,omitempty"`    // 报告关联的本机安装任务，纯检测和旧报告省略。
	Action    BrowserRecoveryAction `json:"action"`              // 本轮由用户发起的动作。
	Phase     BrowserRecoveryPhase  `json:"phase"`               // 当前阶段或唯一终态。
	Selection BrowserSelection      `json:"selection,omitempty"` // 探测选择，空值兼容原运行的部署渠道。
	Mode      BrowserMode           `json:"mode,omitempty"`      // 探测模式，空值沿用后台默认。
	Browser   *BrowserRuntime       `json:"browser,omitempty"`   // 空白页检测成功时的实际浏览器和版本。
	Failure   *BrowserFailure       `json:"failure,omitempty"`   // 失败时公开的结构化诊断。
	Confirm   bool                  `json:"confirm"`             // 安全边界或浏览器变化要求重新获得确认。
}

// BrowserRecoveryAdvice 是模型根据固定诊断分类给出的只读解释与下一步建议。
type BrowserRecoveryAdvice struct {
	Explanation string   `json:"explanation"` // 面向用户的原因解释，纯文本。
	Suggestions []string `json:"suggestions"` // 最多三条建议，工作台不会执行这些文字。
}
