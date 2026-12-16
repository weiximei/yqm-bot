package feedback

import "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"

// Outcome 记录脱敏结局，禁止存储厂商错误文本。
type Outcome string

const (
	// Unknown 领取后没有收到明确结局。
	Unknown Outcome = "unknown"
	// Success 截止前收到合格表达。
	Success Outcome = "success"
	// Timeout 已达到候选截止点。
	Timeout Outcome = "timeout"
	// Invalid 非法模型输出。
	Invalid Outcome = "invalid"
	// Error 适配器失败。
	Error Outcome = "error"
	// Denied 授权或型号已失效。
	Denied Outcome = "denied"
	// Cancelled 业务优先或关服取消。
	Cancelled Outcome = "cancelled"
	// Busy 无空闲额度。
	Busy Outcome = "busy"
	// Disabled 关闭额外调用。
	Disabled Outcome = "off"
	// NoModel 无可确认的匹配。
	NoModel Outcome = "unmatched"
	// Restricted 缺少受限能力。
	Restricted Outcome = "unsupported"
	// Paused 连续失败暂停。
	Paused Outcome = "cooldown"
	// Legacy 旧协议直接返回。
	Legacy Outcome = "legacy"
	// Changed 连接或人格已变更。
	Changed Outcome = "changed"
	// Superseded 被后续输入、终态或控制动作取代。
	Superseded Outcome = "superseded"
	// Expired 事实不再有效。
	Expired Outcome = "expired"
	// Recovered 启动恢复只发模板。
	Recovered Outcome = "recovered"
	// Merged 合并新事实，不再生成。
	Merged Outcome = "merged"
)

// Receipt 仅在受限调用实际返回后用于结算。
type Receipt struct {
	// ID 是唯一调用身份。
	ID string
	// Duration 是调用总毫秒数。
	Duration int64
	// Cleanup 为取消后实际退出毫秒，正常返回为空。
	Cleanup *int64
	// Candidate 为合格候选返回的 Unix 毫秒，未生成时为空。
	Candidate *int64
	// Usage 是厂商上报值，未提供时为空。
	Usage *ai.Usage
	// Outcome 是本次调用结局。
	Outcome Outcome
}
