package bot

// MessageRole 是归档发言角色，存储和 HTTP 值保持一致。
type MessageRole string

const (
	// MessageUser 表示用户发送的正文。
	MessageUser MessageRole = "user"
	// MessageAssistant 表示助手或群聊助手的回复。
	MessageAssistant MessageRole = "assistant"
	// MessageTool 表示旧库明确标为工具的正文。
	MessageTool MessageRole = "tool"
)

// ValidMessageRole 拒绝未知来源角色。
func ValidMessageRole(role MessageRole) bool {
	return role == MessageUser || role == MessageAssistant || role == MessageTool
}

// ResultState 是经过 Go 确认的独立助手结果状态。
type ResultState string

const (
	// ResultReady 表示用户显式要求的结果已保存，等待审核。
	ResultReady ResultState = "ready"
	// ResultAccepted 表示用户已经接受，不再展示接受操作。
	ResultAccepted ResultState = "accepted"
)

// ChatImage 是消息页中可展示和下载的图片信息，原图从受控端点读取。
type ChatImage struct {
	// ID 是当前 Bot 下稳定的附件地址。
	ID string `json:"id"`
	// Name 是去掉目录与控制字符后的基础文件名。
	Name string `json:"name"`
	// MediaType 是 Go 复核过的 MIME 类型。
	MediaType string `json:"mediaType"`
	// Size 是原始文件字节数。
	Size int `json:"size"`
}
