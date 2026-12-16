package testingworkbench

// ProjectKind 决定项目接入方式。空值兼容一期自研项目。
type ProjectKind string

const (
	// ProjectManaged 表示团队可维护测试标识的 Web 项目。
	ProjectManaged ProjectKind = "managed_web"
	// ProjectExternal 表示只能通过获准的浏览器界面操作的项目。
	ProjectExternal ProjectKind = "external_web"
)

// BrowserLogin 决定是否需要在受控浏览器建立登录会话。
type BrowserLogin string

const (
	// LoginNone 适用于无需登录的测试环境，空值同此行为。
	LoginNone BrowserLogin = "none"
	// LoginManual 由人员正常填写并确认登录。
	LoginManual BrowserLogin = "manual"
	// LoginReference 允许人员显式填入同源账号引用，再按站点流程登录。
	LoginReference BrowserLogin = "credential"
)

// RecordingMode 区分生成新用例和仅核对某个目标的操作。
type RecordingMode string

const (
	// RecordCase 允许录制动作并保存结构化草稿。
	RecordCase RecordingMode = "record"
	// RecordLocator 只为已有步骤核对候选，不保存操作草稿。
	RecordLocator RecordingMode = "locator"
)

// RecordingState 是有生命周期的受控浏览器会话状态。
type RecordingState string

const (
	// RecordOpening 正在启动本机浏览器并加载环境。
	RecordOpening RecordingState = "opening"
	// RecordLogin 等待人员建立或刷新会话。
	RecordLogin RecordingState = "awaiting_login"
	// RecordActive 录制业务动作或辅助点选。
	RecordActive RecordingState = "recording"
	// RecordPaused 暂停收集动作，浏览器仍可操作。
	RecordPaused RecordingState = "paused"
	// RecordComplete 浏览器已结束录制。
	RecordComplete RecordingState = "completed"
	// RecordFailed 浏览器打开或执行发生不可恢复错误。
	RecordFailed RecordingState = "failed"
)

// RecordingAction 限定页面可调用的真实浏览器控制。
type RecordingAction string

const (
	// RecordNavigate 打开用户提供的站内相对路径。
	RecordNavigate RecordingAction = "navigate"
	// RecordClick 在已显示的视口坐标点击。
	RecordClick RecordingAction = "click"
	// RecordInput 在已选输入控件填入本次值。
	RecordInput RecordingAction = "input"
	// RecordScroll 在本轮视口滚动指定像素。
	RecordScroll RecordingAction = "scroll"
	// RecordScan 只读扫描当前视口，不触发真实点击。
	RecordScan RecordingAction = "scan"
	// RecordPick 只点选候选，不向页面提交点击。
	RecordPick RecordingAction = "pick"
	// RecordInspect 使用与执行器相同的规则检查候选。
	RecordInspect RecordingAction = "inspect"
	// RecordAssert 将人员确认的断言追加到草稿。
	RecordAssert RecordingAction = "assert"
	// RecordPause 暂停收集。
	RecordPause RecordingAction = "pause"
	// RecordResume 恢复收集。
	RecordResume RecordingAction = "resume"
	// RecordCredential 只向登录页填入当前环境的账号引用。
	RecordCredential RecordingAction = "credential"
	// RecordConfirmLogin 确认正常登录完成并隔离保存会话。
	RecordConfirmLogin RecordingAction = "confirm_login"
	// RecordFinish 结束会话，录制模式随后保存草稿。
	RecordFinish RecordingAction = "finish"
)

// LocatorIssue 暴露可区分的失败类型，历史步骤可能没有结构化原因。
type LocatorIssue string

const (
	// LocatorMissing 当前范围内没有匹配目标。
	LocatorMissing LocatorIssue = "not_found"
	// LocatorMultiple 当前范围内匹配多个目标。
	LocatorMultiple LocatorIssue = "multiple"
	// LocatorUnusable 唯一目标无法完成请求的操作。
	LocatorUnusable LocatorIssue = "not_actionable"
	// LocatorMismatch 已定位的目标未达到断言。
	LocatorMismatch LocatorIssue = "assertion_failed"
	// LocatorLogin 当前环境需要建立或重新确认登录。
	LocatorLogin LocatorIssue = "login_required"
)

// LocatorDiagnostic 描述某个候选或本轮冻结步骤匹配到的情况。
type LocatorDiagnostic struct {
	Issue      LocatorIssue `json:"issue,omitempty"` // 无错误时为空。
	Count      int          `json:"count"`           // 当前范围实时匹配数量。
	Actionable bool         `json:"actionable"`      // 是否能完成目标动作所需的检查。
}

// RecordingRequest 由已登记项目开启录制或定位修订。
type RecordingRequest struct {
	ProjectID     string        `json:"projectId"`        // 录制所归属的项目。
	EnvironmentID string        `json:"environmentId"`    // 项目中已登记的环境。
	Viewport      Viewport      `json:"viewport"`         // 空值使用环境默认视口。
	Mode          RecordingMode `json:"mode"`             // 新录用例或只修订定位。
	TaskID        string        `json:"taskId,omitempty"` // 可选同项目开发任务。
	RuleID        string        `json:"ruleId,omitempty"` // 可选已确认规则，用作草稿目标。
}

// RecordingTarget 包含一点所观察到的固定候选和实际范围。
type RecordingTarget struct {
	Alternatives []ElementLocator  `json:"alternatives,omitempty"` // 扫描中确认与首选定位命中同一控件的候选，点选时为空。
	Step         Step              `json:"step"`                   // 可交给现有编辑器的定位信息。
	Diagnostic   LocatorDiagnostic `json:"diagnostic"`             // 使用执行策略得到的真实结果。
}

// RecordingSnapshot 是本机工作台可读的即时状态，永不包含会话秘密。
type RecordingSnapshot struct {
	ID            string            `json:"id"`              // 浏览器会话身份。
	State         RecordingState    `json:"state"`           // 当前录制阶段。
	ProjectID     string            `json:"projectId"`       // 归属项目。
	EnvironmentID string            `json:"environmentId"`   // 本轮环境。
	Path          string            `json:"path"`            // 当前的公开站内路径。
	Viewport      Viewport          `json:"viewport"`        // 真实浏览器视口。
	Frame         *LiveFrame        `json:"frame,omitempty"` // 最近即时画面，仅内存使用。
	Steps         []Step            `json:"steps"`           // 已录制的有序操作及已确认断言。
	Targets       []RecordingTarget `json:"targets"`         // 当前可选定位与诊断。
	Error         string            `json:"error,omitempty"` // 可复核且不含输入值的反馈。
	Asset         *Asset            `json:"asset,omitempty"` // 完成录制后保存的用例草稿。
}

// RecordingControl 是来自工作台的单个有界操作。输入值只通过私有 pipe 交给浏览器。
type RecordingControl struct {
	ID     string          `json:"id,omitempty"`    // 服务生成的命令身份。
	Action RecordingAction `json:"action"`          // 操作枚举。
	X      int             `json:"x,omitempty"`     // 已显示视口左上角起算的横坐标。
	Y      int             `json:"y,omitempty"`     // 已显示视口左上角起算的纵坐标。
	Delta  int             `json:"delta,omitempty"` // 纵向滚动像素，正值向下。
	Text   string          `json:"text,omitempty"`  // 站内相对路径或一次性现场输入。
	Step   *Step           `json:"step,omitempty"`  // 由人员选定的定位或断言。
}

// RecordingSpec 传入固定适配器，地址和登录来自已登记环境。
type RecordingSpec struct {
	RecordingRequest
	Environment Environment `json:"environment"` // 当前环境的公开配置。
}

// RecordingUpdate 是浏览器进程的即时更新及串行命令回执。
type RecordingUpdate struct {
	RecordingSnapshot
	Reply string `json:"reply"` // 已完成的控制命令 ID，画面更新时为空。
}
