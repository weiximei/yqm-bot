package localprogram

import "bytes"

// Output 以小缓冲读取诊断结果，丢弃剩余输出而不阻塞进程。
type Output struct {
	// buffer 最多保留命令输出的前 16 KiB。
	buffer bytes.Buffer
}

// Write 最多保留 16 KiB 本地诊断内容。
func (output *Output) Write(data []byte) (int, error) {
	if room := 16384 - output.buffer.Len(); room > 0 {
		_, _ = output.buffer.Write(data[:min(room, len(data))])
	}
	return len(data), nil
}

// String 返回捕获的输出前缀。
func (output *Output) String() string { return output.buffer.String() }
