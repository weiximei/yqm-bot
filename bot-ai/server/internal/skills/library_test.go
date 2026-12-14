package skills

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLibraryIsolationAndRevision 覆盖原件保护、嵌套文件、重复发布和陈旧写入。
func TestLibraryIsolationAndRevision(t *testing.T) {
	ctx := context.Background()
	data := t.TempDir()
	library := New(data)
	pack := Package{ID: "weekly-report", Files: []File{
		{Path: MainFile, Data: []byte("---\nname: weekly-report\ndescription: >\n  从已提交的变更生成周报。\n---\n# 提交周报\n\n正文")},
		{Path: "references/template.md", Data: []byte("模板")},
	}}
	preview, err := library.Preview(ctx, pack, SourceAgent)
	if err != nil || preview.Name != "提交周报" || preview.Revision != "" {
		t.Fatalf("预览 = %#v, %v", preview, err)
	}
	if _, err := os.Stat(filepath.Join(data, "skill")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("预览后不应创建目录：%v", err)
	}
	old, err := library.Publish(ctx, pack, SourceAgent)
	if err != nil || old.Revision == "" {
		t.Fatalf("发布结果 = %#v, %v", old, err)
	}
	if _, err := library.Publish(ctx, pack, SourceImported); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("同名必须冲突：%v", err)
	}
	if err := library.Edit(ctx, pack.ID, old.Revision, "# 提交周报\n\n新版正文"); err != nil {
		t.Fatal(err)
	}
	if err := library.Delete(ctx, pack.ID, old.Revision); !errors.Is(err, ErrStale) {
		t.Fatalf("旧修订不得删除：%v", err)
	}
	read, err := library.ReadFile(ctx, pack.ID, "references/template.md")
	if err != nil || string(read) != "模板" {
		t.Fatalf("附带文件 = %q, %v", read, err)
	}
	fresh, err := library.Detail(ctx, pack.ID)
	if err != nil || fresh.Source != SourceAgent {
		t.Fatalf("写入后详情 = %#v, %v", fresh, err)
	}
	if err := library.Delete(ctx, pack.ID, fresh.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := library.ReadFile(ctx, pack.ID, MainFile); !errors.Is(err, ErrMissing) {
		t.Fatalf("删除后主文件必须已移除：%v", err)
	}
}

// TestLibraryRejectsInvalidPaths 验证跨平台目录名、路径穿越、元数据覆盖和链接读取限制。
func TestLibraryRejectsInvalidPaths(t *testing.T) {
	ctx := context.Background()
	data := t.TempDir()
	library := New(data)
	for _, name := range []string{"../outside.md", "refs/../../outside.md", "references/CON.txt", ".YQM-SOURCE", `C:\notes.txt`} {
		pack := Package{ID: "test-skill", Files: []File{
			{Path: MainFile, Data: []byte("# 测试\n\n说明")},
			{Path: name, Data: []byte("内容")},
		}}
		if _, err := library.Publish(ctx, pack, SourceImported); !errors.Is(err, ErrInput) {
			t.Fatalf("路径 %q 应拒绝：%v", name, err)
		}
	}
	pack := Package{ID: "test-skill", Files: []File{{Path: MainFile, Data: []byte("# 测试\n\n说明")}}}
	if _, err := library.Publish(ctx, pack, SourceImported); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(data, "outside.md")
	if err := os.WriteFile(external, []byte("独立文件"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(data, "skill", pack.ID, "link.md")); err != nil {
		t.Skipf("当前系统测试用户无法创建链接：%v", err)
	}
	if _, err := library.ReadFile(ctx, pack.ID, "link.md"); !errors.Is(err, ErrInput) {
		t.Fatalf("链接读取应拒绝：%v", err)
	}
	if _, err := library.ChatSkill(ctx, pack.ID); !errors.Is(err, ErrInput) {
		t.Fatalf("聊天快照不得包含外部链接：%v", err)
	}
	project := t.TempDir()
	actual := filepath.Join(project, "existing")
	if err := os.Mkdir(actual, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(actual, filepath.Join(project, ".yqm-bot")); err != nil {
		t.Fatal(err)
	}
	if _, cleanup, err := (&ChatBundle{}).Stage(ctx, project); !errors.Is(err, ErrInput) {
		if cleanup != nil {
			cleanup()
		}
		t.Fatalf("不得经符号链接暂存 Skill：%v", err)
	}
}

// TestChatSkillUsesIsolatedSnapshot 验证完整副本不随源文件变化，清理只删除本轮暂存目录。
func TestChatSkillUsesIsolatedSnapshot(t *testing.T) {
	ctx := t.Context()
	data, project := t.TempDir(), t.TempDir()
	staging := filepath.Join(project, ".yqm-bot")
	if err := os.Mkdir(staging, 0700); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(staging, "existing.txt")
	if err := os.WriteFile(existing, []byte("已有数据"), 0600); err != nil {
		t.Fatal(err)
	}
	ignore := filepath.Join(staging, ".gitignore")
	originalRules := "# 已有规则\n!existing.txt"
	if err := os.WriteFile(ignore, []byte(originalRules), 0600); err != nil {
		t.Fatal(err)
	}
	library := New(data)
	pack := Package{ID: "report-skill", Files: []File{
		{Path: MainFile, Data: []byte("# 项目报告\n\n读取资料并生成报告。")},
		{Path: "reports/input.bin", Data: []byte{0, 1, 255}},
	}}
	// 多条合法深层路径覆盖普通目录数量超过文件上限多倍的情况。
	deepPath := strings.Repeat("a/", 105) + "input.txt"
	for _, top := range []string{"case-a", "case-b", "case-c", "case-d", "case-e"} {
		pack.Files = append(pack.Files, File{Path: top + "/" + deepPath, Data: []byte(top)})
	}
	if _, err := library.Publish(ctx, pack, SourceImported); err != nil {
		t.Fatal(err)
	}
	bundle, err := library.ChatSkill(ctx, pack.ID)
	if err != nil || !bundle.HasAssets() {
		t.Fatalf("读取完整 Skill = %v", err)
	}
	source := filepath.Join(data, "skill", pack.ID, "reports", "input.bin")
	if err := os.WriteFile(source, []byte("新资料"), 0600); err != nil {
		t.Fatal(err)
	}
	folder, cleanup, err := bundle.Stage(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(folder) != staging {
		t.Errorf("副本应放进 %q，实际为 %q", staging, folder)
	}
	if content, err := os.ReadFile(filepath.Join(folder, "case-e", filepath.FromSlash(deepPath))); err != nil || string(content) != "case-e" {
		t.Errorf("深层副本内容 = %q, %v", content, err)
	}
	content, err := os.ReadFile(filepath.Join(folder, "reports", "input.bin"))
	cleanup()
	if err != nil || string(content) != string(pack.Files[1].Data) {
		t.Fatalf("副本内容 = %v, %v", content, err)
	}
	if files, err := os.ReadDir(staging); err != nil || len(files) != 2 || files[0].Name() != ".gitignore" || files[1].Name() != "existing.txt" {
		t.Fatalf("暂存目录应仅保留已有文件：%v, %v", files, err)
	}
	root, err := openChatStageRoot(project)
	if err != nil {
		t.Fatal(err)
	}
	_ = root.Close()
	if rules, err := os.ReadFile(ignore); err != nil || string(rules) != originalRules+workspaceGitIgnoreRules {
		t.Fatalf("忽略规则应保留原内容且只追加一次：%q, %v", rules, err)
	}
	if content, err := os.ReadFile(existing); err != nil || string(content) != "已有数据" {
		t.Fatalf("暂存目录中的已有文件被更改：%q, %v", content, err)
	}
	if content, err := os.ReadFile(source); err != nil || string(content) != "新资料" {
		t.Fatalf("原 Skill 被更改：%q, %v", content, err)
	}
}
