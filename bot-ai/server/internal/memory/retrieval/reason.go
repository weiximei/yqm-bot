package retrieval

// Reason 是记忆召回、使用记录和逐次反馈共用的选择原因。
type Reason string

const (
	// Pinned 表示用户固定的有效记忆。
	Pinned Reason = "pinned"
	// Keyword 表示通过查询词命中的记忆。
	Keyword Reason = "keyword"
)
