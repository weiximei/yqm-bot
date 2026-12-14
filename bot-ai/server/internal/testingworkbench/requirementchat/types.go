// Package requirementchat 定义需求会话、分段分析和持久测试点。
// 测试域负责保存会话、解析 AI 连接以及安排后台工作；本包不写库，也不持有会话锁。
package requirementchat

import (
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// Progress 表示一次有持久记录的资料或回复处理状态。
type Progress string

const (
	// Queued 表示已保存请求，等待本机服务处理。
	Queued Progress = "queued"
	// Ready 表示处理结果已保存。
	Ready Progress = "ready"
	// Failed 表示当前项失败，可单项重试。
	Failed Progress = "failed"
)

// PointState 区分能确认的建议、尚需澄清的业务规则与已确认的预期。
type PointState string

const (
	// Candidate 表示有可核对的预期，仍需用户确认。
	Candidate PointState = "candidate"
	// Clarify 表示来源有歧义或用户尚未提供明确回答。
	Clarify PointState = "clarify"
	// Confirmed 表示人员确认过预期，可选择生成用例。
	Confirmed PointState = "confirmed"
)

// ResultState 是关联用例的最新产品状态，与规则是否确认独立。
type ResultState string

const (
	// NotGenerated 表示尚未提交生成。
	NotGenerated ResultState = "none"
	// Generating 表示等待用例核对或生成。
	Generating ResultState = "generating"
	// Existing 表示复用现有用例。
	Existing ResultState = "existing"
	// Draft 表示有可编辑的生成草稿。
	Draft ResultState = "draft"
	// Incomplete 表示草稿内容仍待补齐。
	Incomplete ResultState = "incomplete"
	// GenerationFailed 表示用例核对失败，可单项重试。
	GenerationFailed ResultState = "failed"
)

// SourceKind 区分可按行引用的文本与图片证据。
type SourceKind string

const (
	// TextSource 保存 UTF-8 Markdown 或粘贴的正文。
	TextSource SourceKind = "text"
	// ImageSource 保存用户交付的原型图。
	ImageSource SourceKind = "image"
)

// Summary 是列表可读取的会话信息，正文按 ID 独立访问。
type Summary struct {
	ID        string    `json:"id"`               // 稳定会话 ID。
	ProjectID string    `json:"projectId"`        // 测试项目。
	Title     string    `json:"title"`            // 首次资料名、正文摘要或默认标题。
	TaskID    string    `json:"taskId,omitempty"` // 用户选定的共同开发任务，空为独立会话。
	Updated   time.Time `json:"updated"`          // 最近保存会话的 UTC 时间。
}

// Session 持久化用户消息、文件索引、分段进度和规则，文件字节另存。
type Session struct {
	Summary
	ModelSelection           // 最近一次保存时的 AI 选择。
	Revision       int       `json:"revision"` // 会话写入版本，用于核对并发选择。
	Messages       []Message `json:"messages"` // 已提交消息，与回复重试共享 ID。
	Sources        []Source  `json:"sources"`  // 附件与正文索引。
	Sections       []Section `json:"sections"` // 按原文顺序追加的有界分段。
	Points         []Point   `json:"points"`   // 真实分析结果与确认状态。
}

// Message 保存一次用户提交。回复处理结果通过同条测试点展示。
type Message struct {
	ID        string   `json:"id"`                // 客户端提交身份，重复提交可读回。
	Text      string   `json:"text"`              // 完整用户原话。
	ReplyTo   string   `json:"replyTo,omitempty"` // 回复所关联的测试点 ID，空表示提交资料。
	Progress  Progress `json:"progress"`          // 资料登记或回复处理进度。
	Error     string   `json:"error,omitempty"`   // 可公开的失败说明。
	Created   int64    `json:"created"`           // Unix 毫秒。
	SourceIDs []string `json:"sourceIds"`         // 本次登记的资料，回复时为空。
	// Fingerprint 核对重复提交的内容，传输中断后可安全重试。
	Fingerprint    string `json:"fingerprint,omitempty"`
	ModelSelection        // 进入队列时为本条消息保存的 AI 选择。
}

// Source 是已登记的资料，失败文件仍显示逐项原因。
type Source struct {
	ID        string     `json:"id"`              // 会话内资料 ID。
	MessageID string     `json:"messageId"`       // 上传或粘贴所在的消息。
	Name      string     `json:"name"`            // 文件展示名。
	Kind      SourceKind `json:"kind"`            // 正文或原型图。
	Error     string     `json:"error,omitempty"` // 校验失败原因，失败资料没有原件。
	// Size 是有效原件字节数，失败文件为零。
	Size int `json:"size"`
}

// Content 是原件保存记录，读取前核对所属项目和会话。
type Content struct {
	SessionID string `json:"sessionId"` // 归属会话。
	Bytes     []byte `json:"bytes"`     // 完整文件原字节。
	MIME      string `json:"mime"`      // 校验后的媒体类型。
}

// Section 描述一次有界分析的原文范围，失败后自身可独立重试。
type Section struct {
	ID       string   `json:"id"`              // 分段 ID。
	SourceID string   `json:"sourceId"`        // 原件索引。
	Title    string   `json:"title"`           // 标题或正文分段名。
	Start    int      `json:"start"`           // 起始字节，含。
	End      int      `json:"end"`             // 结束字节，不含。
	Line     int      `json:"line"`            // 起始行，从 1 开始，图片为 0。
	Progress Progress `json:"progress"`        // 当前分析状态。
	Error    string   `json:"error,omitempty"` // 可公开的失败原因。
	// Connection 是单次章节重试所选连接，空指针沿用原提交。
	Connection *string `json:"connection,omitempty"`
	// Preferences 是章节重试覆盖的模型和档位，空指针使用重试连接的默认设置。
	Preferences *ai.Preferences `json:"preferences,omitempty"`
}

// Point 是从文件或用户澄清提取的测试点。用例属性由当前任务规则投影。
type Point struct {
	ID                string      `json:"id"`                          // 在需求会话与开发任务中共享的身份。
	SectionID         string      `json:"sectionId"`                   // 原始分析分段。
	Title             string      `json:"title"`                       // 测试点名称。
	Module            string      `json:"module,omitempty"`            // 业务模块，缺省为空。
	Evidence          string      `json:"evidence"`                    // Markdown 的逐字原文，或图上的直接观察。
	Line              int         `json:"line"`                        // 原文起始行，图片为零。
	Expected          string      `json:"expected"`                    // 待确认建议或已确认预期。
	Question          string      `json:"question,omitempty"`          // 当前澄清问题。
	State             PointState  `json:"state"`                       // 规则的当前确认状态。
	ReplyID           string      `json:"replyId,omitempty"`           // 最近回答，空表示无补充。
	ConfirmationID    string      `json:"confirmationId,omitempty"`    // 被明确采纳的回答。
	ConflictPointID   string      `json:"conflictPointId,omitempty"`   // 同会话内出现冲突的证据。
	Result            ResultState `json:"result"`                      // 用例核对与生成状态。
	ResultHint        string      `json:"resultHint,omitempty"`        // 当前结果的可公开说明。
	DraftGaps         []DraftGap  `json:"draftGaps,omitempty"`         // 实际草稿需要补充的字段。
	AssetID           string      `json:"assetId,omitempty"`           // 当前用例或建议稿。
	AssetName         string      `json:"assetName,omitempty"`         // 当前用例显示名。
	PriorAssetID      string      `json:"priorAssetId,omitempty"`      // 规则更正前的用例。
	PriorExpected     string      `json:"priorExpected,omitempty"`     // 本次更正前的业务预期。
	PriorRevision     int         `json:"priorRevision,omitempty"`     // 起草时原用例的草稿修订。
	RuleRevision      int         `json:"ruleRevision,omitempty"`      // 共享任务中的确认版本。
	CorrectionSource  string      `json:"correctionSource,omitempty"`  // 外部确认原话。
	CorrectionKind    string      `json:"correctionKind,omitempty"`    // 外部确认的工作台类型。
	CorrectionSession string      `json:"correctionSession,omitempty"` // 外部确认所在会话。
	CorrectionMessage string      `json:"correctionMessage,omitempty"` // 外部确认所在消息。
}

// DraftGap 传输既有用例校验发现的缺项，字段取值沿用用例草稿契约。
type DraftGap struct {
	Step  int    `json:"step"`  // 从一开始的步骤号，零表示整个用例。
	Field string `json:"field"` // 用例草稿字段的协议值。
}

// Attachment 接收浏览器明确选中的文件字节。
type Attachment struct {
	Name string `json:"name"` // 本地展示文件名。
	Data []byte `json:"data"` // JSON 内使用 Base64。
}

// ModelSelection 是需求会话单次操作的连接及可选偏好，兼容仅提交 connection 的调用方。
//
//	selection := requirementchat.ModelSelection{Connection: "codex", Preferences: &ai.Preferences{Model: "gpt-5"}}
type ModelSelection struct {
	Connection  string          `json:"connection"`            // 固定品牌或命名连接 ID，空使用工作台默认。
	Preferences *ai.Preferences `json:"preferences,omitempty"` // 指定连接上的模型和档位快照，空指针沿用连接偏好。
}

// Submission 是一笔幂等提交，可包含新资料或指向已有规则的自然语言回答。
type Submission struct {
	ID             string       `json:"id"`      // 客户端生成的请求身份。
	Text           string       `json:"text"`    // 用户原话。
	ReplyTo        string       `json:"replyTo"` // 回复的测试点，空为资料。
	ModelSelection              // 受理本次消息的连接和偏好快照。
	Attachments    []Attachment `json:"attachments"` // 明确提交的资料。
}

// Selection 固定用户已经核对的会话版本与测试点范围。
type Selection struct {
	Revision int      `json:"revision"` // 用户看到的会话版本。
	IDs      []string `json:"ids"`      // 选择确认或生成的测试点。
}
