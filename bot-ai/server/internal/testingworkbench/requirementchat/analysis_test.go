package requirementchat

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestSplitRetainsTailAndLineNumbers 核对超过旧限制的 UTF-8 文档没有被截断，并保留末章行号。
func TestSplitRetainsTailAndLineNumbers(t *testing.T) {
	body := "# 第一章\n" + strings.Repeat("不换行的中文段落", 3700) +
		"\n```md\n# 围栏中的符号\n```\n# 最后一章\n确认退款时点。"
	sections := Split(body, "完整需求")
	if len(body) <= 24000 || len(sections) < 3 {
		t.Fatal("夹具必须覆盖多段 UTF-8 文本")
	}
	var restored strings.Builder
	for _, part := range sections {
		piece := body[part.Start:part.End]
		if !utf8.ValidString(piece) || len(piece) > SectionBudget {
			t.Fatalf("章节预算无效: %+v", part)
		}
		if part.Title == "围栏中的符号" {
			t.Fatal("围栏内的标题不应切分 Markdown 章节")
		}
		restored.WriteString(piece)
	}
	if restored.String() != body {
		t.Fatal("切分丢失了原文")
	}
	tail := sections[len(sections)-1]
	if tail.Title != "最后一章" || tail.Line != 6 || !strings.HasSuffix(body[tail.Start:tail.End], "确认退款时点。") {
		t.Fatalf("末章及原文行号应完整保留: %+v", tail)
	}
}
