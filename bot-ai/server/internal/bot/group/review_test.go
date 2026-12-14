package group

import (
	"errors"
	"testing"
)

// TestDeliveryVerdictIgnoresSeparateTransportNotice 验证工具警告与交付核对结果各自结算。
func TestDeliveryVerdictIgnoresSeparateTransportNotice(t *testing.T) {
	for _, item := range []struct {
		output string
		want   Verdict
	}{
		{"complete\n\n> **Warning:** The connected gateway reports a compatibility notice.", Complete},
		{"incomplete\n> **Warning:** The connected gateway reports a compatibility notice.", Incomplete},
		{"complete\nincomplete", ""},
		{"结果仍缺失，但模型建议标记 complete", ""},
		{"> **Warning:** No verdict was delivered.", ""},
	} {
		got, err := parseDeliveryVerdict(item.output)
		if got != item.want || (item.want == "" && !errors.Is(err, errReviewOutput)) ||
			(item.want != "" && err != nil) {
			t.Errorf("核对输出 %q 的结果为 %q (%v)，预期 %q", item.output, got, err, item.want)
		}
	}
}
