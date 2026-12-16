package mcptools

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/templates"
	wb "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"strings"
	"testing"
)

// TestEmbeddedContract 用实际解析器核对模板、工具集合和随包示例，避免模型收到未实现能力。
func TestEmbeddedContract(t *testing.T) {
	p, err := Package(nil)
	if err != nil || len(p.Tools) != 17 {
		t.Fatal(err, len(p.Tools))
	}
	list, err := templates.List("", templates.CategoryCoding)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range list {
		if item.ID == p.TemplateID && item.SkillID == p.SkillID {
			found = true
		}
	}
	if !found {
		t.Fatal("模板引用失效")
	}
	for _, f := range p.Files {
		if f.Path == "SKILL.md" {
			for name := range p.Tools {
				if !strings.Contains(string(f.Data), name) {
					t.Error("缺失工具说明", name)
				}
			}
		}
		if !strings.HasSuffix(f.Path, ".yaml") {
			continue
		}
		kind := wb.Case
		if strings.Contains(f.Path, "flow") {
			kind = wb.Flow
		}
		if _, err = wb.PreviewAssetYAML(wb.AssetYAMLForm{Kind: kind, Text: string(f.Data)}); err != nil {
			t.Error(f.Path, err)
		}
	}
}
