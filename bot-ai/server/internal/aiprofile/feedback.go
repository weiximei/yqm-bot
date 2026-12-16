package aiprofile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	fm "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile/feedbackmodel"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// Feedback 管理本地设置与隔离目录。由 ChatService 创建，宿主调用 Preload，取消宿主上下文结束预读。
//
//	service := aiprofile.NewFeedback(db, runtime, inspect)
//	view, err := service.Get(ctx, aiprofile.Selection{Provider: ai.ProviderCodex})
type Feedback struct {
	// db 为本机服务持有的连接。
	db *sql.DB
	// runtime 复用主任务连接解析及进程额度。
	runtime *Runtime
	// inspect 复用工作台批量探测额度。
	inspect func(context.Context, Selection) (ai.Catalog, error)
	// mu 保护目录代次及同键飞行请求，绝不持锁等待数据库或 CLI。
	mu sync.Mutex
	// catalogs 每条连接最多一份快照。
	catalogs map[string]*discovery
	// refresh 合并后台预读通知，满时留给下一次访问。
	refresh chan Selection
	// slot 对齐全量目录的单个探测额度，等待时可取消。
	slot chan struct{}
	// renewed 标记登录状态变化后尚待工具确认的连接。
	renewed map[string]bool
}

// discovery 表示一次目录预读，完成后结果不可变。
type discovery struct {
	// revision 是有效连接版本。
	revision int64
	// done 关闭时允许等待方读取结果。
	done chan struct{}
	// expires 以单调时钟限制复用时间。
	expires time.Time
	// catalog 只属于对应连接。
	catalog ai.Catalog
	// err 保留本次探测失败。
	err error
	// supported 在探测时确认支持受限模型选择。
	supported bool
	// defaultID 是连接默认型号，空时再核对工具握手值。
	defaultID string
	// generation 防止刷新前的表达结果发布。
	generation int64
}

// NewFeedback 初始化独立目录，不启动生成或后台进程。
func NewFeedback(db *sql.DB, r *Runtime, inspect func(context.Context, Selection) (ai.Catalog, error)) *Feedback {
	f := &Feedback{slot: make(chan struct{}, 1), renewed: map[string]bool{}, db: db, runtime: r, inspect: inspect, catalogs: map[string]*discovery{}, refresh: make(chan Selection, 64)}
	if r.profiles != nil {
		r.profiles.onSaved = f.prune
	}
	return f
}

// Key 以真实 UUID 或固定品牌隔离保存值。
func (s Selection) Key() string {
	if s.ID != "" {
		return "profile/" + s.ID
	}
	return "builtin/" + string(s.Provider)
}

// Invalidate 在授权或连接改变时隔离旧探测回调。
func (f *Feedback) Invalidate(s Selection) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.catalogs, s.Key())
	f.renewed[s.Key()] = true
}

// prune 仅淘汰保存前的命名连接快照，防止较晚的旧回调覆盖新设置。
func (f *Feedback) prune(revision int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, v := range f.catalogs {
		if strings.HasPrefix(key, "profile/") && v.revision < revision {
			delete(f.catalogs, key)
		}
	}
}

// Preload 在单个服务协程中串行读取已启用连接，绝不发送生成提示。
func (f *Feedback) Preload(ctx context.Context) {
	choices, _ := f.runtime.Choices(ctx, f.db, ai.AccessConfigured)
	for _, v := range choices {
		if ctx.Err() != nil {
			return
		}
		_, _ = f.Catalog(ctx, v.Selection, false)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case s := <-f.refresh:
			_, _ = f.Catalog(ctx, s, false)
		}
	}
}

// Catalog 合并同代次的全量目录调用。显式刷新放弃旧缓存，过期请求不能覆盖新目录。
func (f *Feedback) Catalog(ctx context.Context, s Selection, force bool) (ai.Catalog, error) {
	target, err := f.connection(ctx, f.db, s)
	if err != nil {
		return ai.Catalog{}, err
	}
	k := s.Key()
	f.mu.Lock()
	old := f.catalogs[k]
	if old != nil && old.revision > target.ConnectionRevision {
		f.mu.Unlock()
		return ai.Catalog{}, conversation.ErrSettingsConflict
	}
	renewed := f.renewed[k]
	if old != nil && old.revision == target.ConnectionRevision && (old.expires.IsZero() || !force && time.Now().Before(old.expires)) {
		f.mu.Unlock()
		select {
		case <-ctx.Done():
			return ai.Catalog{}, ctx.Err()
		case <-old.done:
			return old.catalog, old.err
		}
	}
	entry := &discovery{revision: target.ConnectionRevision, done: make(chan struct{}), generation: time.Now().UnixNano()}
	f.catalogs[k] = entry
	f.mu.Unlock()
	resolved, capErr := f.runtime.Resolve(ctx, f.db, target.Selection, ai.AccessRestricted)
	entry.supported = capErr == nil && adapter.SupportsRestrictedTools(resolved.Model)
	entry.defaultID = resolved.DefaultModel
	var catalog ai.Catalog
	select {
	case f.slot <- struct{}{}:
		catalog, err = f.inspect(ctx, target.Selection)
		<-f.slot
	case <-ctx.Done():
		err = ctx.Err()
	}
	current, checkErr := f.connection(ctx, f.db, s)
	if checkErr != nil || current.ConnectionRevision != target.ConnectionRevision {
		err = conversation.ErrSettingsConflict
	}

	if err == nil && s.ID == "" {
		catalog.Source = ai.CatalogToolOptions
	}
	if err == nil && (force || renewed) && catalog.Source == ai.CatalogToolOptions && len(catalog.ModelEfforts) > 0 {
		err = clearDenials(ctx, f.db, k)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.catalogs[k] != entry {
		err = conversation.ErrSettingsConflict
	}
	if err == nil {
		delete(f.renewed, k)
	}
	entry.catalog, entry.err = catalog, err
	entry.expires = time.Now().Add(30 * time.Minute)
	if err != nil {
		entry.expires = time.Now().Add(5 * time.Second)
		// 忙碌、取消与版本冲突属于本次探测，不得让 Web 有界重试继续命中失败。
		if errors.Is(err, conversation.ErrBusy) || errors.Is(err, conversation.ErrSettingsConflict) || ctx.Err() != nil {
			entry.expires = time.Now()
		}
	}
	close(entry.done)
	return catalog, err
}

// FeedbackView 同时用于 HTTP 状态和受理时冻结的内部快照。
type FeedbackView struct {
	// Selection 始终包含已复核品牌，命名连接另带 UUID。
	Selection `json:"-"`
	// Provider 只对固定连接公开。
	Provider ai.Provider `json:"provider,omitempty"`
	// ConnectionID 只对命名连接公开。
	ConnectionID string `json:"connectionId,omitempty"`
	// RuntimeRevision 为原生轮次使用的版本，不含固定品牌启停代次。
	RuntimeRevision int64 `json:"-"`
	// ConnectionRevision 对应用户保存的连接版本。
	ConnectionRevision int64 `json:"connectionRevision"`
	// Revision 是独立设置修订，无记录为零。
	Revision int64 `json:"revision"`
	// Mode 默认为自动。
	Mode fm.Mode `json:"mode"`
	// ModelID 为手动指定时保留的原始 ID。
	ModelID string `json:"modelId,omitempty"`
	// Effective 为本代次确认可尝试的型号。
	Effective string `json:"effectiveModelId,omitempty"`
	// Status 是当前能力投影。
	Status fm.Status `json:"status"`
	// Source 是目录来源，未取得时省略。
	Source ai.CatalogSource `json:"catalogSource,omitempty"`
	// RetryAt 为允许单次重试的 Unix 毫秒。
	RetryAt int64 `json:"retryAt,omitempty"`
}

// Frozen 保存服务内部身份，不将连接配置或密文写入反馈。
type Frozen struct {
	// RuntimeRevision 单独核对原生受理时的模型设置版本。
	RuntimeRevision int64
	// Unsupported 表示适配器不能同时确认型号和禁用工具。
	Unsupported bool
	// Target 是已确认的连接。
	Target Selection
	// View 是当时的选择和能力。
	View FeedbackView
	// Generation 为本进程目录代次。
	Generation int64
}

// HealthKey 将失败状态绑定到实际账号、配置、规则及原始 ID。
func (v Frozen) HealthKey() string {
	return fmt.Sprintf("%s/%s/%d/%d/%s", v.Target.Key(), fm.Version, v.View.ConnectionRevision, v.View.Revision, v.View.Effective)
}

// connection 只按显式身份读取配置版本，不搜索备用连接。
func (f *Feedback) connection(ctx context.Context, q storage.RowQuerier, s Selection) (FeedbackView, error) {
	v := FeedbackView{Selection: s, Mode: fm.Auto, Status: fm.Unavailable}
	if s.ID == "" && s.Provider == "" {
		return v, conversation.ErrMissing
	}
	if s.ID != "" {
		// 不在受理事务内装配命令、解密凭据或读取用户目录。
		state, rev, err := read(ctx, q)
		if err != nil {
			return v, err
		}
		for _, item := range state.Records {
			if item.ID == s.ID && item.Enabled && item.Mode == ai.ModeACP && (s.Provider == "" || s.Provider == item.Provider) {
				v.Selection.Provider = item.Provider
				v.ConnectionID = s.ID
				v.RuntimeRevision, v.ConnectionRevision = rev, rev
				return v, nil
			}
		}
		return v, conversation.ErrMissing
	}
	policy, policyRev, err := storage.ReadConnectionPolicy(ctx, q)
	if err != nil {
		return v, err
	}
	if !ai.ValidProvider(s.Provider) || !policy.Enabled(s.Provider) {
		return v, conversation.ErrMissing
	}
	mode := ai.ModeACP
	if q == f.db {
		base := f.runtime.Base(s.Provider)
		if base == nil {
			return v, conversation.ErrMissing
		}
		mode = base.Mode()
	}
	_, rev, err := storage.ReadModelPreferences(ctx, q, s.Provider, mode)
	if err != nil {
		return v, err
	}
	v.Provider = s.Provider
	v.RuntimeRevision, v.ConnectionRevision = rev, rev+policyRev
	return v, nil
}

// projection 仅读取现有目录或登记异步刷新，避免受理事务等待探测。
func (f *Feedback) projection(ctx context.Context, q storage.RowQuerier, v FeedbackView) (Frozen, error) {
	result := Frozen{RuntimeRevision: v.RuntimeRevision, Target: v.Selection, View: v}
	if v.Mode == fm.Off {
		result.View.Status = fm.Disabled
		return result, nil
	}
	f.mu.Lock()
	entry := f.catalogs[v.Selection.Key()]
	if entry == nil || entry.revision != v.ConnectionRevision || (!entry.expires.IsZero() && !time.Now().Before(entry.expires)) {
		f.mu.Unlock()
		select {
		case f.refresh <- v.Selection:
		default:
		}
		result.View.Status = fm.Discovering
		return result, nil
	}
	if entry.expires.IsZero() {
		f.mu.Unlock()
		result.View.Status = fm.Discovering
		return result, nil
	}
	f.mu.Unlock()
	result.Generation = entry.generation
	if entry.err != nil {
		return result, nil
	}
	result.View.Source = entry.catalog.Source
	if !entry.supported {
		result.Unsupported = true
		return result, nil
	}
	def := entry.defaultID
	if def == "" {
		def = entry.catalog.DefaultModel
	}
	id := fm.Select(v.Selection.Provider, entry.catalog, v.Mode, v.ModelID, def)
	if id == "" {
		return result, nil
	}
	result.View.Effective = id
	retry, err := readRetry(ctx, q, result.HealthKey())
	if err != nil {
		return result, err
	}
	switch {
	case retry < 0:
		result.View.Effective = ""
	case retry > time.Now().UnixMilli():
		result.View.Status = fm.Cooldown
		result.View.RetryAt = retry
	default:
		result.View.Status = fm.Ready
	}
	return result, nil
}

// Freeze 从同一读快照取得当前策略。缺少连接时调用方使用本地表达。
func (f *Feedback) Freeze(ctx context.Context, q storage.RowQuerier, s Selection) (Frozen, error) {
	v, err := f.connection(ctx, q, s)
	if err != nil {
		return Frozen{}, err
	}
	if err = readSetting(ctx, q, &v); err != nil {
		return Frozen{}, err
	}
	return f.projection(ctx, q, v)
}

// GetFrozen 在非事务场景核对活动调用的当前身份。
func (f *Feedback) GetFrozen(ctx context.Context, s Selection) (Frozen, error) {
	return f.Freeze(ctx, f.db, s)
}

// Get 返回指定连接当前保存状态。
func (f *Feedback) Get(ctx context.Context, s Selection) (FeedbackView, error) {
	v, err := f.Freeze(ctx, f.db, s)
	return v.View, err
}

// Matches 要求原连接、设置、目录与型号全部未变。
func (v Frozen) Matches(other Frozen) bool {
	return other.View.Status == fm.Ready && v.Target == other.Target && v.Generation == other.Generation && v.View.Revision == other.View.Revision && v.View.ConnectionRevision == other.View.ConnectionRevision && v.View.Effective == other.View.Effective
}

// Model 仅从同一显式连接派生独立的受限快照，清空主会话档位。
func (f *Feedback) Model(ctx context.Context, v Frozen) (ai.Model, error) {
	now, err := f.Freeze(ctx, f.db, v.Target)
	if err != nil || !v.Matches(now) {
		return nil, ai.ErrUnavailable
	}
	resolved, err := f.runtime.Resolve(ctx, f.db, v.Target, ai.AccessRestricted)
	if err != nil || !adapter.SupportsRestrictedTools(resolved.Model) {
		return nil, ai.ErrRestrictedTools
	}
	if resolved.Revision != v.RuntimeRevision {
		return nil, ai.ErrUnavailable
	}
	model, err := adapter.ExpressionModel(resolved.Model, v.View.Effective)
	if err != nil || model.Name() != v.View.Effective {
		return nil, ai.ErrUnsupportedOption
	}
	return model, nil
}

// Budget 返回表达和业务共同使用的准入锁。
func (f *Feedback) Budget() *conversation.Budget { return f.runtime.Budget() }
