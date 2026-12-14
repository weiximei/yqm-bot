package httpmodel

import (
	"strings"
	"testing"
)

// TestHTTPStreamRequiresTerminal 验证兼容服务的增量、明确结束和截断失败。
func TestHTTPStreamRequiresTerminal(t *testing.T) {
	const first = "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"中文\"}}]}\r\n\r\n"
	var output strings.Builder
	appendText := func(text string) error { _, err := output.WriteString(text); return err }
	if err := readHTTPStream(strings.NewReader(first+"data: {\"choices\":[{\"index\":0,\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"), appendText); err != nil || output.String() != "中文" {
		t.Fatalf("HTTP 流得到 %q (%v)", output.String(), err)
	}
	if err := readHTTPStream(strings.NewReader(first), appendText); err == nil {
		t.Fatal("HTTP 截断流被当作正常结束")
	}
}
