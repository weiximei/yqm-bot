package aiprofile

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"github.com/google/uuid"
)

// TestLegacyProfilesCanOnlyConvertToCLI 验证旧连接停用后仍可保存其他连接和保留原有配置。
func TestLegacyProfilesCanOnlyConvertToCLI(t *testing.T) {
	ctx, directory := t.Context(), t.TempDir()
	db, err := sqlite.Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := New(db, directory)
	codex := Profile{ID: uuid.NewString(), Name: "旧 Codex", Provider: ai.ProviderCodex, Mode: ai.ModeAppServer, Enabled: true}
	google := Profile{ID: uuid.NewString(), Name: "旧 Google", Provider: ai.ProviderGoogle, Mode: ai.ModeSDK, Enabled: true}
	legacy := snapshot{DefaultID: codex.ID, Records: []record{{Profile: codex}, {Profile: google}}}
	if err := storage.Write(ctx, db, func(tx *sql.Tx) error {
		return storage.SaveWorkbenchSetting(ctx, tx, SettingID, storage.ModelSettingKind, 0, legacy)
	}); err != nil {
		t.Fatal(err)
	}
	if err := Find(ctx, db, codex.ID, codex.Provider); !errors.Is(err, errLegacyMode) {
		t.Fatalf("旧连接应拒绝受理，得到 %v", err)
	}
	if _, err := service.readProfile(ctx, google.ID, google.Provider); !errors.Is(err, errLegacyMode) {
		t.Fatalf("旧连接应拒绝诊断和账号调用，得到 %v", err)
	}
	current, err := service.Load(ctx)
	if err != nil || current.DefaultID != "" || len(current.Profiles) != 2 ||
		current.Profiles[0].Enabled || current.Profiles[1].Enabled {
		t.Fatalf("旧连接应保留但停用，得到 %+v, %v", current, err)
	}
	current.Profiles[0].Enabled = true
	if _, err := service.Save(ctx, current); !errors.Is(err, conversation.ErrInput) {
		t.Fatalf("重新启用旧方式应被拒绝，得到 %v", err)
	}
	current.Profiles[0].Mode = ai.ModeACP
	current.DefaultID = codex.ID
	newSDK := google
	newSDK.ID, newSDK.Name, newSDK.Enabled = uuid.NewString(), "新 SDK", false
	newRequest := current
	newRequest.Profiles = append(slices.Clone(current.Profiles), newSDK)
	if _, err := service.Save(ctx, newRequest); !errors.Is(err, conversation.ErrInput) {
		t.Fatalf("新增未启用的 SDK 连接也应被拒绝，得到 %v", err)
	}
	if _, err := service.Save(ctx, current); err != nil {
		t.Fatal(err)
	}
	if err := Find(ctx, db, codex.ID, codex.Provider); err != nil {
		t.Fatalf("同一连接改用 CLI 后应可受理，得到 %v", err)
	}
	stored, _, err := read(ctx, db)
	if err != nil || len(stored.Records) != 2 || stored.Records[1].Mode != ai.ModeSDK || !stored.Records[1].Enabled {
		t.Fatalf("其他旧配置应原样保留，得到 %+v, %v", stored, err)
	}
}

// TestProfileSettings 检查同品牌隔离、只写加密字段、默认项校验、旧草稿冲突和移除。
func TestProfileSettings(t *testing.T) {
	ctx, directory := t.Context(), t.TempDir()
	db, err := sqlite.Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := New(db, directory)
	first, second := uuid.NewString(), uuid.NewString()
	secret := "dummy-local-key-for-ciphertext-test"
	input := Settings{DefaultID: first, Profiles: []Profile{
		{ID: first, Name: "Codex Alpha", Provider: ai.ProviderCodex, Mode: ai.ModeACP, Enabled: true, Environment: []Environment{{Name: "OPENAI_API_KEY", Value: &secret}}},
		{ID: second, Name: "Codex Beta", Provider: ai.ProviderCodex, Mode: ai.ModeACP, Enabled: true},
	}}
	saved, err := service.Save(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 1 || saved.Profiles[0].Environment[0].Value != nil || !saved.Profiles[0].Environment[0].Stored {
		t.Fatalf("unexpected projection: %+v", saved)
	}
	var stored string
	if err := db.QueryRowContext(ctx, "SELECT value FROM workbench_settings WHERE id=?", SettingID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(stored), []byte(secret)) {
		t.Fatal("secret persisted in clear text")
	}
	if _, err := os.Stat(filepath.Join(directory, "data", "ai-profile.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Save(ctx, input); !errors.Is(err, conversation.ErrSettingsConflict) {
		t.Fatalf("stale save got %v", err)
	}
	saved.Profiles[0].Enabled = false
	if _, err := service.Save(ctx, saved); !errors.Is(err, conversation.ErrInput) {
		t.Fatalf("disabled default got %v", err)
	}
	saved.DefaultID = second
	saved.Profiles[0].Enabled = true
	saved.Profiles[0].Name = "Codex Alpha renamed"
	if _, err := service.Save(ctx, saved); err != nil {
		t.Fatal(err)
	}
	if err := Find(ctx, db, first, ai.ProviderCodex); err != nil {
		t.Fatal(err)
	}
	if err := Find(ctx, db, first, ai.ProviderClaude); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("provider mismatch got %v", err)
	}
	result, err := service.Load(ctx)
	if err != nil || result.Profiles[0].ID != first || result.Profiles[0].Name != "Codex Alpha renamed" {
		t.Fatalf("unexpected loaded settings %+v, %v", result, err)
	}
	result.Profiles = result.Profiles[1:]
	if _, err := service.Save(ctx, result); err != nil {
		t.Fatal(err)
	}
	if err := Find(ctx, db, first, ai.ProviderCodex); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("removed connection still resolves: %v", err)
	}
}

// TestProfileNames 验证预留名、去重以及目录新增时从 1 寻找可用编号。
func TestProfileNames(t *testing.T) {
	ctx, directory := t.Context(), t.TempDir()
	db, err := sqlite.Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := New(db, directory)
	input := Settings{Profiles: []Profile{
		{ID: uuid.NewString(), Name: "Claude 1", Provider: ai.ProviderClaude, Mode: ai.ModeACP},
		{ID: uuid.NewString(), Provider: ai.ProviderClaude, Mode: ai.ModeACP},
	}}
	for _, tc := range []struct{ name, message string }{
		{" claude 1 ", "连接名称已存在"},
		{" CLAUDE ", "品牌占用"},
		{"Claude Code", "品牌占用"},
		{"Kimi Code CLI", "品牌占用"},
	} {
		input.Profiles[1].Name = tc.name
		if _, err := service.Save(ctx, input); !errors.Is(err, conversation.ErrInput) || !strings.Contains(err.Error(), tc.message) {
			t.Errorf("save %q: %v", tc.name, err)
		}
	}
	if got := catalogProfileName(Settings{}, "OpenCode"); got != "OpenCode 1" {
		t.Fatalf("first name = %q", got)
	}
	if got := catalogProfileName(input, "Claude"); got != "Claude 2" {
		t.Fatalf("second name = %q", got)
	}
	input.Profiles[1].Name = " Claude 网关 "
	saved, err := service.Save(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Profiles[1].Name != "Claude 网关" || !slices.Contains(saved.ReservedNames, "Claude Code") {
		t.Fatalf("unexpected profile names: %+v", saved)
	}
}

// TestProfileGatewayEnvironment 验证网关请求头和自定义变量依次经过格式校验、授权、加密和运行回读。
func TestProfileGatewayEnvironment(t *testing.T) {
	ctx, directory := t.Context(), t.TempDir()
	db, err := sqlite.Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := New(db, directory)
	tool, _ := ai.FindCatalogTool(ai.CatalogClaude)
	profile := service.CatalogDraft(tool)
	profile.ID, profile.Name = uuid.NewString(), "Claude 1"
	header, value := "X-Route: api\r\nX-Token: fixture-secret", "fixture-custom-value"
	profile.Environment = []Environment{{Name: claudeCustomHeaders, Value: &header}, {Name: "MY_CUSTOM_VALUE", Value: &value}}
	input := Settings{Profiles: []Profile{profile}}
	_, review, err := service.SaveUser(ctx, input, "")
	if err != nil || review == nil || !slices.Equal(review.Launches[0].Variables, []string{"MY_CUSTOM_VALUE"}) {
		t.Fatalf("unexpected review: %+v %v", review, err)
	}
	input.Profiles[0].Environment[1].Name = "NODE_OPTIONS"
	if _, review, err := service.SaveUser(ctx, input, ""); review != nil || !errors.Is(err, conversation.ErrInput) {
		t.Fatalf("runtime override accepted: %v", err)
	}
	input.Profiles[0].Environment[1].Name = "MY_CUSTOM_VALUE"
	header = "X-Route: api\nX-ROUTE: duplicate"
	if _, err := service.Save(ctx, input); !errors.Is(err, conversation.ErrInput) {
		t.Fatalf("duplicate request header accepted: %v", err)
	}
	header = "X-Route: api\r\nX-Token: fixture-secret"
	saved, again, err := service.SaveUser(ctx, input, review.Token)
	if err != nil || again != nil || saved.Profiles[0].Environment[0].Value != nil {
		t.Fatalf("unexpected saved projection: %+v %v", saved, err)
	}
	entry, _, err := resolve(ctx, db, profile.ID, ai.ProviderClaude)
	if err != nil {
		t.Fatal(err)
	}
	env, err := service.connectionEnvironment(entry)
	if err != nil || env[claudeCustomHeaders] != "X-Route: api\nX-Token: fixture-secret" || env["MY_CUSTOM_VALUE"] != value {
		t.Fatalf("execution environment mismatch: %v", err)
	}
}

// TestSaveUserTrustBindsLaunch 验证外部 CLI 只有在确认完全相同的草稿后才能保存。
func TestSaveUserTrustBindsLaunch(t *testing.T) {
	ctx, directory := t.Context(), t.TempDir()
	db, err := sqlite.Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	profiles := New(db, directory)
	input := Settings{Profiles: []Profile{{
		ID: uuid.NewString(), Name: "本地工具", Provider: ai.ProviderExternal, Mode: ai.ModeACP,
		Enabled: true, Command: filepath.Join(directory, "agent.exe"), Args: []string{"acp"},
	}}}
	_, challenge, err := profiles.SaveUser(ctx, input, "")
	if err != nil || challenge == nil || len(challenge.Launches) != 1 {
		t.Fatalf("missing trust challenge: %+v %v", challenge, err)
	}
	input.Profiles[0].Args = []string{"--acp"}
	_, changed, err := profiles.SaveUser(ctx, input, challenge.Token)
	if err != nil || changed == nil || changed.Token == challenge.Token {
		t.Fatalf("accepted trust for changed args: %+v %v", changed, err)
	}
	empty, err := profiles.Load(ctx)
	if err != nil || empty.Revision != 0 || len(empty.Profiles) != 0 {
		t.Fatalf("unconfirmed save changed settings: %+v %v", empty, err)
	}
	saved, next, err := profiles.SaveUser(ctx, input, changed.Token)
	if err != nil || next != nil || saved.Revision != 1 {
		t.Fatalf("confirmed save did not commit: %+v %+v %v", saved, next, err)
	}
	saved.Profiles[0].Name = "本地工具改名"
	if _, next, err := profiles.SaveUser(ctx, saved, ""); err != nil || next != nil {
		t.Fatalf("unchanged launch required trust: %+v %v", next, err)
	}
}
