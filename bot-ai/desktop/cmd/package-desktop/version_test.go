package main

import (
	"io"
	"strings"
	"testing"
)

// TestPromptVersion 验证已发布标签的数值排序、默认确认、手动输入和意外关闭输入。
func TestPromptVersion(t *testing.T) {
	tags := "desktop-v1.9.9\ndesktop-v1.10.6\ndesktop-v2.0.0-beta.1\nweb-v3.0.0"
	suggestion := suggestedVersion(tags)
	if suggestion != "1.10.7" || suggestedVersion("desktop-v2.0.0-beta.1") != "" {
		t.Fatalf("建议版本 %q", suggestion)
	}
	for _, tc := range []struct {
		input, suggestion, want string
	}{
		{"\n", suggestion, "1.10.7"},
		{"2.1.0\n", suggestion, "2.1.0"},
		{"0.1.0\n", "", "0.1.0"},
		{"\n", "", ""},
		{"", suggestion, ""},
		{"02.1.0\n", suggestion, ""},
	} {
		version, err := promptVersion(strings.NewReader(tc.input), io.Discard, tc.suggestion)
		if version != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("输入 %q 得到 %q, %v", tc.input, version, err)
		}
	}
}
