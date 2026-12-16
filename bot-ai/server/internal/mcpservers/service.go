package mcpservers

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	credential "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localcredential"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"github.com/google/uuid"
)

// Service 校验、持久化并按需检查 MCP 配置。密钥和连接并发由同一个实例管理。
type Service struct {
	// providers 仅在启动期写入，不从数据库反序列化可执行处理器。
	providers map[string]builtin.Package
	// Gate 持有短期许可、待确认请求与脱敏记录。
	Gate *gateway.Service
	// Target 由业务域重读实际身份，未装配时禁止执行。
	Target func(context.Context, contract.Target) (contract.Target, error)
	// SkillAvailable 复核原技能在当前范围内仍可用，独立工具无需技能。
	SkillAvailable func(context.Context, contract.Target, contract.Ref) bool
	// Requirements 只读取已发布版本依赖，预览不解包或执行。
	Requirements func(context.Context, *contract.Selection) ([]policy.Requirement, error)
	// Impact 查询依赖当前配置的已发布版本。
	Impact func(context.Context, string) ([]string, error)
	// repo 管理业务配置和最近检查的 SQLite 读写。
	repo repository
	// keyPath 是当前数据目录的 MCP 专用密钥。
	keyPath string
	// keyMu 防止第一次创建密钥期间并发读取半成品。
	keyMu sync.Mutex
	// checkMu 保护同一服务实例的检查占用表。
	checkMu sync.Mutex
	// checks 按服务器 ID 记录在途检查。
	checks map[string]*checkRun
	// startupOnce 让本机服务一轮生命周期只启动一批后台检查。
	startupOnce sync.Once
	// startupChecking 表示启动检查仍有待处理项。
	startupChecking atomic.Bool
	// startupDone 在启动检查释放数据库和连接后关闭。
	startupDone chan struct{}
}

// New 在 SQLite 完成迁移后建立公共 MCP 设置服务，密钥在首次保存凭据时初始化。
//
//	service := mcpservers.New(db, dataDir)
//	servers, err := service.List(ctx)
func New(db *sql.DB, dataDir string) *Service {
	return &Service{
		providers: map[string]builtin.Package{}, Gate: gateway.New(db), repo: repository{db: db}, keyPath: filepath.Join(dataDir, "data", "mcp-server.key"),
		checks: make(map[string]*checkRun), startupDone: make(chan struct{}),
	}
}

// List 返回已保存服务器，凭据只公开键名。
func (s *Service) List(ctx context.Context) ([]Server, error) {
	items, err := s.repo.list(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Server, 0, len(items))
	for _, item := range items {
		if item.Transport == Builtin {
			if _, ok := s.providers[item.ID]; !ok {
				continue
			}
		}
		server, err := s.public(item)
		if err != nil {
			return nil, err
		}
		result = append(result, server)
	}
	return result, nil
}

// Create 原子添加选中的草稿。重名或校验失败时整批保持原样。
func (s *Service) Create(ctx context.Context, drafts []Draft, enabled bool) ([]Server, error) {
	if len(drafts) == 0 || len(drafts) > 30 {
		return nil, ErrInput
	}
	items := make([]row, 0, len(drafts))
	servers := make([]Server, 0, len(drafts))
	for _, input := range drafts {
		draft, err := normalize(input)
		if err != nil {
			return nil, err
		}
		item := row{Server: Server{ID: uuid.NewString(), Revision: 1, Enabled: enabled, Config: draft.Config}}
		if err := s.encode(&item, draft.Secrets); err != nil {
			return nil, err
		}
		items, servers = append(items, item), append(servers, item.Server)
	}
	if err := s.repo.insert(ctx, items); err != nil {
		return nil, err
	}
	return servers, nil
}

// Update 保存指定修订的配置。凭据从省略的输入保留，地址或传输改变时清除。
func (s *Service) Update(ctx context.Context, id string, revision int64, input Draft, enabled bool) (Server, error) {
	item, err := s.repo.get(ctx, id)
	if err != nil {
		return Server{}, err
	}
	if item.Revision != revision {
		return Server{}, ErrConflict
	}
	if item.Transport == Builtin {
		if input.Transport != Builtin || input.Name != item.Name || input.URL != "" || input.Command != "" || len(input.Args)+len(input.Secrets) > 0 || len(input.Scope.DisabledConnections) > 200 || len(input.Scope.WorkspaceIDs) > 200 {
			return Server{}, ErrInput
		}
		item.Scope, item.Enabled, item.Revision = input.Scope, enabled, revision+1
		if err = s.encode(&item, nil); err != nil {
			return Server{}, err
		}
		err = s.Gate.Change(id, func() error { return s.repo.replace(ctx, item, false) })
		return item.Server, err
	}
	draft, err := normalize(input)
	if err != nil {
		return Server{}, err
	}

	old := item.Config
	targetChanged := old.Transport != draft.Transport || old.URL != draft.URL ||
		old.Command != draft.Command || !slices.Equal(old.Args, draft.Args)
	previous, err := s.open(item)
	if err != nil {
		return Server{}, err
	}
	values := draft.Secrets
	if values == nil && !targetChanged {
		values = previous
	}
	reset := targetChanged || !reflect.DeepEqual(previous, values)
	item.Config, item.Enabled, item.Revision = draft.Config, enabled, revision+1
	// 来源由首次保存确定，编辑配置仅变更连接字段。
	item.CatalogID = old.CatalogID
	if reset {
		item.Rules = nil
	}
	if err := s.encode(&item, values); err != nil {
		return Server{}, err
	}
	if err := s.Gate.Change(id, func() error { return s.repo.replace(ctx, item, reset) }); err != nil {
		return Server{}, err
	}
	latest, err := s.repo.get(ctx, id)
	if err != nil {
		return Server{}, err
	}
	return s.public(latest)
}

// Remove 删除指定修订的配置及其加密凭据。
func (s *Service) Remove(ctx context.Context, id string, revision int64) error {
	if item, err := s.repo.get(ctx, id); err != nil {
		return err
	} else if item.Transport == Builtin {
		return ErrInput
	}
	return s.Gate.Change(id, func() error { return s.repo.remove(ctx, id, revision) })
}

// public 解开凭据以提取键名，不将值输出到响应。
func (s *Service) public(item row) (Server, error) {
	secrets, err := s.open(item)
	item.SecretNames = names(secrets)
	return item.Server, err
}

// names 排序并返回配置的全部凭据键名。
func names(secrets map[string]string) []string {
	keys := make([]string, 0, len(secrets))
	for key := range secrets {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// encode 序列化公开配置，并在存在凭据时使用配置 ID 绑定认证密文。
func (s *Service) encode(item *row, secrets map[string]string) error {
	config, err := json.Marshal(struct {
		Config
		Rules policy.Rules `json:"rules,omitempty"`
	}{item.Config, item.Rules})
	if err != nil {
		return err
	}
	item.config, item.secret, item.SecretNames = string(config), nil, names(secrets)
	if len(secrets) == 0 {
		return nil
	}
	raw, err := json.Marshal(secrets)
	if err != nil {
		return err
	}
	defer clear(raw)
	s.keyMu.Lock()
	codec, err := credential.Open(s.keyPath, true)
	s.keyMu.Unlock()
	if err != nil {
		return err
	}
	nonce := make([]byte, codec.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	item.secret = codec.Seal(nonce, nonce, raw, []byte(item.ID))
	return nil
}

// open 校验密文的记录归属并在内存中还原凭据。
func (s *Service) open(item row) (map[string]string, error) {
	if len(item.secret) == 0 {
		return nil, nil
	}
	s.keyMu.Lock()
	codec, err := credential.Open(s.keyPath, false)
	s.keyMu.Unlock()
	if err != nil {
		return nil, err
	}
	n := codec.NonceSize()
	if len(item.secret) < n {
		return nil, errors.New("MCP 凭据格式无效")
	}
	raw, err := codec.Open(nil, item.secret[:n], item.secret[n:], []byte(item.ID))
	if err != nil {
		return nil, fmt.Errorf("读取 MCP 凭据: %w", err)
	}
	defer clear(raw)
	var result map[string]string
	err = json.Unmarshal(raw, &result)
	return result, err
}
