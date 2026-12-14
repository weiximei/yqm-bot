package storage

import "encoding/json"

// EncodeNativeInputs 将工具明确确认的追加文本编码成历史字段。
func EncodeNativeInputs(value []string) string {
	if len(value) == 0 {
		return "[]"
	}
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
