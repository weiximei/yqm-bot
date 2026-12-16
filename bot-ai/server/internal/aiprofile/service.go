// Package aiprofile 管理本机命名 AI 连接及一次运行所用的配置快照。
package aiprofile

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localcredential"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"github.com/google/uuid"
)

// Environment 表示一个只写敏感值的连接变量。
type Environment struct {
	// Name 是允许的环境变量名。
	Name string `json:"name"`
	// Stored 表示已保存值，读回时仅返回此标志。
	Stored bool `json:"stored"`
	// Value 为本次明确输入；nil 沿用旧值，空字符串明确保存为空。
	Value *string `json:"value,omitempty"`
}

// Profile 是拥有独立身份的本机 AI 连接。
type Profile struct {
	// ID 是客户端生成的稳定 UUID。
	ID string `json:"id"`
	// Name 是全局唯一的连接名。
	Name string `json:"name"`
	// Provider 是品牌枚举，用于历史展示及适配器选择。
	Provider ai.Provider `json:"provider"`
	// Mode 保存连接的协议值。当前只有 ACP 可用，旧值用于识别需要转换的连接。
	Mode ai.Mode `json:"mode"`
	// Enabled 决定是否允许新建会话和发送。
	Enabled bool `json:"enabled"`
	// Command 是显式路径或空字符串。
	Command string `json:"command"`
	// Args 是外部连接的逐项 argv。
	Args []string `json:"args"`
	// Environment 是连接专属的变量及保存状态。
	Environment []Environment `json:"environment"`
	// Preferences 是模型 ID 与思考等级。
	Preferences ai.Preferences `json:"preferences"`
}

// Settings 是整套命名连接的原子编辑副本。
type Settings struct {
	// Revision 是保存前必须匹配的版本。
	Revision int64 `json:"revision"`
	// DefaultID 是工作台首选连接；空时从可用的内置连接开始选择。
	DefaultID string `json:"defaultId"`
	// Profiles 为用户排列的连接，最多 20 条。
	Profiles []Profile `json:"profiles"`
	// ReservedNames 是只读品牌占用名，新增和改名时不能使用。
	ReservedNames []string `json:"reservedNames,omitempty"`
}

// record 是加密存储格式，HTTP 只使用 Settings 投影。
type record struct {
	// Profile 包含可公开的配置。
	Profile
	// Secrets 是按变量名保存的认证密文。
	Secrets map[string]string `json:"secrets"`
}

// snapshot 是 SQLite 一次提交的命名连接配置。
type snapshot struct {
	// DefaultID 表示命名默认项。
	DefaultID string `json:"defaultId"`
	// Records 保存已配置的连接及密文。
	Records []record `json:"records"`
}

// Service 通过工作台设置 Repository 保存连接和装配运行快照。
type Service struct {
	// onSaved 在服务装配时绑定，提交后淘汰旧目录。
	onSaved func(int64)
	// trustKey 为当前进程的外部启动配置确认签名密钥。
	trustKey [32]byte
	// db 是现有已迁移的本机数据库。
	db *sql.DB
	// secretFile 是权限受限的本机加密密钥路径。
	secretFile string
	// nativeRoot 是当前数据根中的专用工具会话目录。
	nativeRoot string
	// releases 提供目录工具已验证的本机启动入口。
	releases *toolrelease.ToolReleases
	// terminals 持有 Go 管理的原生 CLI 交互授权。
	terminals *terminal.Service
}

// New 创建命名连接服务，读取时不新建密钥。
//
//	profiles := aiprofile.New(db, dataDir)
func New(db *sql.DB, dataDir string, releases ...*toolrelease.ToolReleases) *Service {
	if len(releases) > 0 {
		return NewConfigured(db, dataDir, releases[0], nil)
	}
	return NewConfigured(db, dataDir, nil, nil)
}

// NewConfigured 创建连接服务并接入本机 PTY 偏好。偏好只在新建终端时读取。
//
//	profiles := aiprofile.NewConfigured(db, dataDir, releases, settings.Backend)
func NewConfigured(db *sql.DB, dataDir string, releases *toolrelease.ToolReleases, backend func() terminal.Backend) *Service {
	service := &Service{
		db: db, secretFile: filepath.Join(dataDir, "data", "ai-profile.key"),
		nativeRoot: filepath.Join(dataDir, "data", "native-sessions"), releases: releases,
		terminals: terminal.New(releases, backend),
	}
	_, _ = rand.Read(service.trustKey[:])
	return service
}

// SettingID 是该领域在工作台设置表中的稳定记录身份。
const SettingID = "workbench-named-ai-profiles"

// errLegacyMode 表示该连接的配置已保留，用户可明确改为 CLI 后继续使用。
var errLegacyMode = fmt.Errorf("%w: 当前仅支持 CLI，请在 AI 设置中改用 CLI", ai.ErrUnavailable)

// view 映射浏览器可读字段并停用旧方式。敏感值只发回存在状态。
func view(value snapshot, revision int64) Settings {
	out := Settings{DefaultID: value.DefaultID, Revision: revision, Profiles: make([]Profile, 0, len(value.Records)), ReservedNames: reservedProfileNames()}
	for _, entry := range value.Records {
		item := entry.Profile
		if item.Mode != ai.ModeACP {
			item.Enabled = false
			if out.DefaultID == item.ID {
				out.DefaultID = ""
			}
		}
		item.Environment = make([]Environment, 0, len(entry.Environment))
		for _, env := range entry.Environment {
			item.Environment = append(item.Environment, Environment{Name: env.Name, Stored: true})
		}
		out.Profiles = append(out.Profiles, item)
	}
	return out
}

// Load 返回不含凭据的连接设置。
func (s *Service) Load(ctx context.Context) (Settings, error) {
	stored, revision, err := read(ctx, s.db)
	return view(stored, revision), err
}

// Find 在同一 SQLite 快照内校验命名连接的品牌及启停状态。
func Find(ctx context.Context, db storage.RowQuerier, id string, provider ai.Provider) error {
	_, _, err := resolve(ctx, db, id, provider)
	return err
}

// resolve 根据稳定 ID 取得同事务内的可用连接。
func resolve(ctx context.Context, db storage.RowQuerier, id string, provider ai.Provider) (record, int64, error) {
	value, revision, err := read(ctx, db)
	if err != nil {
		return record{}, 0, err
	}
	for _, item := range value.Records {
		if item.ID != id || item.Provider != provider {
			continue
		}
		if item.Mode != ai.ModeACP {
			return record{}, 0, errLegacyMode
		}
		if item.Enabled {
			return item, revision, nil
		}
	}
	return record{}, 0, fmt.Errorf("%w: 请启用或重新选择 AI 连接", ai.ErrUnavailable)
}

// conversationStrategy 在受信 Pi 安装上使用原生 RPC，其余连接按统一的 ACP 适配器装配。
func (s *Service) conversationStrategy(item Profile, base ai.Model, environment map[string]string) (ai.Model, error) {
	if runtime, found := s.piRuntime(item); found {
		acp, err := s.profileStrategy(item, base, environment)
		if err != nil {
			return nil, err
		}
		return adapter.PiModel{Runtime: runtime, Preferences: item.Preferences, Environment: environment, ACP: acp}, nil
	}
	return s.profileStrategy(item, base, environment)
}

// piRuntime 使用目录中同一真实安装的适配器与 CLI，拒绝通过自定义参数改变策略。
func (s *Service) piRuntime(item Profile) (ai.PiRuntime, bool) {
	if s.releases == nil || item.Provider != ai.ProviderExternal || item.Mode != ai.ModeACP || len(item.Args) == 0 {
		return ai.PiRuntime{}, false
	}
	tool, _ := ai.FindCatalogTool(ai.CatalogPi)
	program := s.releases.CatalogProgram(tool)
	if program.Command != item.Command || !slices.Equal(program.Args, item.Args) {
		return ai.PiRuntime{}, false
	}
	return s.releases.ResolvePiRuntime(item.Args[0])
}

// buildModel 解密此连接自己的凭据并创建一次配置快照。
func (s *Service) buildModel(item record, base ai.Model) (ai.Model, error) {
	environment, err := s.connectionEnvironment(item)
	if err != nil {
		return nil, err
	}
	return s.profileStrategy(item.Profile, base, environment)
}

// connectionEnvironment 只解密当前连接已保存的环境，不向浏览器公开。
func (s *Service) connectionEnvironment(item record) (map[string]string, error) {
	environment := make(map[string]string, len(item.Secrets))
	if len(item.Secrets) > 0 {
		codec, err := credential.Open(s.secretFile, false)
		if err != nil {
			return nil, errors.New("无法读取连接凭据")
		}
		for name, encoded := range item.Secrets {
			raw, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil || len(raw) < codec.NonceSize() {
				return nil, errors.New("无法读取连接凭据")
			}
			value, err := codec.Open(nil, raw[:codec.NonceSize()], raw[codec.NonceSize():], []byte(item.ID+":"+name))
			if err != nil {
				return nil, errors.New("无法读取连接凭据")
			}
			environment[name] = string(value)
			clear(value)
		}
	}
	return environment, nil
}

// LocalModel 为后续会话和诊断选择本机 CLI 或托管组件，解析失败时沿用启动策略。
//
//	model := profiles.LocalModel(ai.ProviderCodex, startupModel)
func (s *Service) LocalModel(provider ai.Provider, base ai.Model) ai.Model {
	if s.releases == nil {
		return base
	}
	return s.releases.InstalledModel(provider, base)
}

// profileStrategy 装配当前开放的 CLI 策略，外部 Pi 连接使用目录提供的可信入口。
func (s *Service) profileStrategy(item Profile, base ai.Model, environment map[string]string) (ai.Model, error) {
	if item.Mode != ai.ModeACP {
		return nil, errLegacyMode
	}
	if s.releases != nil && item.Provider == ai.ProviderExternal && len(item.Args) > 0 {
		pi, _ := ai.FindCatalogTool(ai.CatalogPi)
		if item.ID == catalogProfileID(pi) {
			if command := s.releases.PiCommand(item.Args[0]); command != "" {
				if environment == nil {
					environment = make(map[string]string)
				}
				environment["PI_ACP_PI_COMMAND"] = command
				environment["PI_SKIP_VERSION_CHECK"] = "1"
			}
		}
	}
	return adapter.ProfileModel(base, ai.ProfileLaunch{Provider: item.Provider, Mode: item.Mode, Command: item.Command, NativeRoot: s.nativeRoot,
		Args: item.Args, Environment: environment, Preferences: item.Preferences})
}

// Save 校验整套草稿和修订后，在同一事务提交连接及默认项。
func (s *Service) Save(ctx context.Context, input Settings) (Settings, error) {
	var out Settings
	err := storage.Write(ctx, s.db, func(tx *sql.Tx) error {
		old, revision, err := read(ctx, tx)
		if err != nil {
			return err
		}
		if revision != input.Revision {
			return conversation.ErrSettingsConflict
		}
		value, err := s.prepare(input, old)
		if err != nil {
			return err
		}
		if err = storage.SaveWorkbenchSetting(ctx, tx, SettingID, storage.ModelSettingKind, revision, value); err != nil {
			return err
		}
		if err = forgetRemoved(ctx, tx, old, value); err != nil {
			return err
		}
		out = view(value, revision+1)
		return nil
	})
	if err == nil && s.onSaved != nil {
		s.onSaved(out.Revision)
	}
	return out, err
}

// ValidConnectionID 校验已保存连接使用的规范 UUID 文本，包括目录添加时派生的身份。
// 是否有权使用该连接仍由带品牌的连接查询与启用状态确认。
//
//	valid := aiprofile.ValidConnectionID(connectionID)
func ValidConnectionID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id.String() == value
}

// prepare 校验身份、参数和只写变量，并保留未编辑的密文。
func (s *Service) prepare(input Settings, old snapshot) (snapshot, error) {
	value := snapshot{DefaultID: input.DefaultID, Records: make([]record, 0, len(input.Profiles))}
	if len(input.Profiles) > 20 {
		return value, bad("最多添加 20 个连接")
	}
	names, ids := map[string]bool{}, map[string]bool{}
	reserved := reservedProfileNames()
	oldByID := map[string]record{}
	for _, entry := range old.Records {
		oldByID[entry.ID] = entry
	}
	validDefault := input.DefaultID == ""
	for _, p := range input.Profiles {
		p.Name = strings.TrimSpace(p.Name)
		name := strings.ToLower(p.Name)
		if !ValidConnectionID(p.ID) || ids[p.ID] || name == "" || len([]rune(name)) > 60 || strings.ContainsFunc(name, unicode.IsControl) || !ai.ValidProfileMode(p.Provider, p.Mode) {
			return value, bad("连接身份、名称或接入方式无效")
		}
		if names[name] {
			return value, bad("连接名称已存在")
		}
		ids[p.ID] = true
		names[name] = true
		previous := oldByID[p.ID]
		if p.Mode != ai.ModeACP {
			if p.Enabled || p.ID == input.DefaultID || previous.ID == "" ||
				p.Mode != previous.Mode || p.Provider != previous.Provider || p.Name != previous.Name {
				return value, bad("当前仅支持 CLI 接入")
			}
			// 保存其他连接时原样保留旧配置及其密文。
			value.Records = append(value.Records, previous)
			continue
		}
		if !strings.EqualFold(previous.Name, p.Name) && slices.ContainsFunc(reserved, func(brand string) bool {
			return strings.EqualFold(brand, p.Name)
		}) {
			return value, bad("此名称已由品牌占用，请为连接另取名称")
		}
		if previous.ID != "" && previous.Provider != p.Provider {
			return value, bad("已有连接不能切换品牌")
		}
		if err := ai.ValidateProfileCommand(p.Provider, p.Mode, p.Command); err != nil {
			return value, bad(err.Error())
		}
		if len(p.Args) > 32 || (len(p.Args) > 0 && p.Provider != ai.ProviderExternal) || len(p.Environment) > 32 ||
			len(p.Preferences.Model) > 160 || strings.TrimSpace(p.Preferences.Model) != p.Preferences.Model || strings.ContainsFunc(p.Preferences.Model, unicode.IsControl) || !ai.ValidEffort(p.Preferences.Effort) {
			return value, bad("启动配置或模型偏好无效")
		}
		for _, arg := range p.Args {
			lowered := strings.ToLower(arg)
			if len(arg) > 2048 || strings.ContainsAny(arg, "\x00\r\n") || strings.Contains(lowered, "permission") || strings.Contains(lowered, "sandbox") || strings.Contains(lowered, "session") {
				return value, bad("启动参数不能覆盖权限或会话")
			}
		}
		entry := record{Profile: p, Secrets: map[string]string{}}
		entry.Environment = nil
		for _, env := range p.Environment {
			if !allowsProfileVariable(env.Name) || entry.Secrets[env.Name] != "" {
				return value, bad("环境变量名不受支持或重复")
			}
			encoded, err := s.encode(p.ID, env, previous.Secrets[env.Name])
			if err != nil {
				return value, err
			}
			entry.Secrets[env.Name] = encoded
			entry.Environment = append(entry.Environment, Environment{Name: env.Name, Stored: true})
		}
		if p.ID == input.DefaultID && p.Enabled {
			validDefault = true
		}
		value.Records = append(value.Records, entry)
	}
	if !validDefault {
		return value, bad("默认连接必须启用")
	}
	return value, nil
}

// bad 将连接编辑校验失败映射到现有 HTTP 输入错误。
func bad(message string) error { return fmt.Errorf("%w: %s", conversation.ErrInput, message) }

// encode 对本次新输入加密，未输入时只允许沿用同名的已保存值。
func (s *Service) encode(id string, input Environment, old string) (string, error) {
	if input.Value == nil {
		if old == "" {
			return "", bad("新变量需要填写值")
		}
		return old, nil
	}
	value := *input.Value
	if len(value) > 8192 || strings.ContainsRune(value, 0) {
		return "", bad("环境变量值无效")
	}
	if input.Name == claudeCustomHeaders {
		headers, err := normalizeGatewayHeaders(value)
		if err != nil {
			return "", err
		}
		value = headers
	}
	if value != "" && strings.HasSuffix(input.Name, "BASE_URL") {
		endpoint, err := url.Parse(value)
		if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
			return "", bad("网关地址必须是有效的 HTTP 或 HTTPS URL")
		}
	}
	codec, err := credential.Open(s.secretFile, true)
	if err != nil {
		return "", errors.New("无法安全保存连接凭据")
	}
	nonce := make([]byte, codec.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(codec.Seal(nonce, nonce, []byte(value), []byte(id+":"+input.Name))), nil
}
