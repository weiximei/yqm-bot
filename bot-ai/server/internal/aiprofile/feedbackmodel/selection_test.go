package feedbackmodel

import (
	"slices"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestStableSelection 覆盖品牌边界、排序、来源与无法确认的 ID。
func TestStableSelection(t *testing.T) {
	c := ai.Catalog{Source: ai.CatalogToolOptions, ModelEfforts: map[string]ai.ModelEfforts{}}
	for _, id := range []string{"fast", "tiny-mini", "gpt-5-mini-preview", "gpt-5-mini-2026-02-01", "gpt-5-mini", "claude-3-5-haiku-20241022", "gemini-2.5-flash-lite"} {
		c.Models = append(c.Models, ai.Option{Label: "fast nano", Value: id})
		c.ModelEfforts[id] = ai.ModelEfforts{}
	}
	c.Models = append(c.Models, ai.Option{Value: "gpt-5-nano"})
	for range 2 {
		for p, want := range map[ai.Provider]string{ai.ProviderCodex: "gpt-5-mini", ai.ProviderClaude: "claude-3-5-haiku-20241022", ai.ProviderGoogle: "gemini-2.5-flash-lite", ai.ProviderExternal: ""} {
			if id := Select(p, c, Auto, "", "fast"); id != want {
				t.Fatalf("%v 匹配 %q", p, id)
			}
		}
		slices.Reverse(c.Models)
	}
	for _, source := range []ai.CatalogSource{ai.CatalogClaudeAliases, ai.CatalogLocalModels} {
		c.Source = source
		if Select(ai.ProviderClaude, c, Auto, "", "") != "" || Select(ai.ProviderClaude, c, Manual, "fast", "") != "" {
			t.Fatal("不能将别名当成已确认型号")
		}
	}
	c.Source = ai.CatalogToolOptions
	if Select(ai.ProviderCodex, c, Default, "", "fast") != "fast" || Select(ai.ProviderCodex, c, Manual, "removed", "fast") != "" || Select(ai.ProviderCodex, c, Off, "", "fast") != "" {
		t.Fatal("不允许静默改选")
	}
}
