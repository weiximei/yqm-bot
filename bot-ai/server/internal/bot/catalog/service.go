// Package catalog 管理 Bot 配置目录、列表筛选、选择与未读状态。
package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
)

// Service 校验目录输入并编排创建、配置更新和删除事务。
type Service struct {
	// repository 执行目录读写，并保留同一事务内的一致快照。
	repository repository
}

// New 绑定已迁移的 SQLite 连接池，连接由调用方关闭。
//
//	service := catalog.New(db)
//	view, err := service.List(ctx, catalog.Query{Unread: true})
func New(db *sql.DB) *Service { return &Service{repository: repository{db: db}} }

// List 读取 SQLite 后在 Go 内应用组合筛选，筛选不会改写选择和未读。
func (service *Service) List(ctx context.Context, query Query) (View, error) {
	if displaytext.Length(query.Search) > 100 || (query.Kind != "" && query.Kind != FilterAll && !bot.ValidKind(query.Kind)) ||
		(query.Provider != "" && query.Provider != FilterAll && !bot.ValidProvider(query.Provider)) {
		return View{}, fmt.Errorf("%w: 搜索或筛选条件无效", bot.ErrInput)
	}
	items, err := service.repository.readCatalog(ctx)
	if err != nil {
		return View{}, err
	}
	view := View{Catalog: items, VisibleIDs: make([]string, 0)}
	index := make(map[string]Item, len(items))
	for _, item := range items {
		index[item.ID] = item
		if item.Selected {
			view.SelectedID = item.ID
		}
		if item.Unread {
			view.UnreadCount++
		}
	}
	for _, parent := range items {
		for _, member := range parent.Members {
			referenced := index[member]
			referenced.DeleteReason = "仍有群聊使用这个助手"
			index[member] = referenced
		}
	}
	for i := range view.Catalog {
		view.Catalog[i].DeleteReason = index[view.Catalog[i].ID].DeleteReason
	}
	terms := strings.Fields(displaytext.Fold(query.Search))
	for _, item := range items {
		if matches(item, index, query, terms) {
			view.VisibleIDs = append(view.VisibleIDs, item.ID)
		}
	}
	return view, nil
}

// providerLabel 返回与列表匹配使用的工具展示名。
func providerLabel(provider bot.Provider) string {
	switch provider {
	case bot.ProviderCodex:
		return "Codex"
	case bot.ProviderClaude:
		return "Claude Code"
	case bot.ProviderGoogle:
		return "Google Antigravity"
	case bot.ProviderExternal:
		return "外部 Agent ACP"
	}
	return ""
}

// matches 同时检查已读、归属、工具与多词搜索；群聊按实际成员匹配工具。
func matches(item Item, index map[string]Item, query Query, terms []string) bool {
	if (query.Unread && !item.Unread) || (query.Kind != "" && query.Kind != FilterAll && query.Kind != item.Kind) {
		return false
	}
	labels := []string{item.Name, item.Purpose}
	var providers []bot.Provider
	if item.Kind == bot.KindAssistant {
		providers = append(providers, item.Provider)
	}
	for _, id := range item.Members {
		if member, ok := index[id]; ok {
			labels = append(labels, member.Name)
			providers = append(providers, member.Provider)
		}
	}
	if query.Provider != "" && query.Provider != FilterAll && !slices.Contains(providers, query.Provider) {
		return false
	}
	for _, provider := range providers {
		labels = append(labels, providerLabel(provider))
	}
	text := displaytext.Fold(strings.Join(labels, " "))
	for _, term := range terms {
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
}

// Detail 仅在打开特定 Bot 的配置时读取指令、目录与当前版本。
func (service *Service) Detail(ctx context.Context, id string) (Form, error) {
	return service.repository.detail(ctx, id)
}

// Select 切换当前记录并标已读。
func (service *Service) Select(ctx context.Context, id string) error {
	return service.repository.write(ctx, func(tx catalogTransaction) error { return tx.selectBot(ctx, id) })
}

// SetUnread 只改未读标记，保留选择与活动顺序。
func (service *Service) SetUnread(ctx context.Context, id string, unread bool) error {
	return service.repository.setUnread(ctx, id, unread)
}

// ValidateFormSettings 校验 Web 表单与导入复用的配置字段。
func ValidateFormSettings(form Form) error {
	if strings.TrimSpace(form.Name) == "" || displaytext.Length(form.Name) > 40 || displaytext.Length(form.Purpose) > 500 ||
		displaytext.Length(form.Instructions) > 20000 || displaytext.Length(form.Directory) > 2000 || !bot.ValidKind(form.Kind) ||
		!bot.ValidAvatar(form.Avatar) || !bot.ValidProvider(form.Provider) {
		return fmt.Errorf("%w: 请检查名称、字段长度、类型、工具和头像", bot.ErrInput)
	}
	if form.Kind == bot.KindAssistant {
		if strings.TrimSpace(form.Instructions) == "" || len(form.Members) != 0 {
			return fmt.Errorf("%w: 独立助手须填写指令，且不能包含群聊成员", bot.ErrInput)
		}
		return nil
	}
	if len(form.Members) < 2 || len(form.Members) > bot.MaxGroupMembers {
		return fmt.Errorf("%w: 群聊需要 2–20 位独立助手", bot.ErrInput)
	}
	return nil
}

// validateForm 校验新写入的配置和当前目录可引用的成员。
func validateForm(form *Form, items []Item) error {
	form.Name = strings.TrimSpace(form.Name)
	if form.Members == nil {
		form.Members = []string{}
	}
	if err := ValidateFormSettings(*form); err != nil || form.Kind != bot.KindGroup {
		return err
	}
	available := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Kind == bot.KindAssistant {
			available[item.ID] = true
		}
	}
	for _, id := range form.Members {
		if !available[id] {
			return fmt.Errorf("%w: 成员必须是有效且不同的独立助手", bot.ErrInput)
		}
		delete(available, id)
	}
	return nil
}

// Save 创建助手或群聊，或在当前版本匹配时保存配置。创建后选中新记录。
func (service *Service) Save(ctx context.Context, id string, form Form) error {
	return service.repository.write(ctx, func(tx catalogTransaction) error {
		if form.TemplateSkillID != "" && (id != "" || form.Kind != bot.KindAssistant) {
			return bot.ErrInput
		}
		items, err := tx.readCatalog(ctx)
		if err != nil {
			return err
		}
		if err := validateForm(&form, items); err != nil {
			return err
		}
		if form.ConnectionID != "" {
			if form.Kind != bot.KindAssistant {
				return fmt.Errorf("%w: 群聊使用成员各自的连接", bot.ErrInput)
			}
			if err := tx.checkConnection(ctx, form.ConnectionID, form.Provider); err != nil {
				return err
			}
		}
		key := displaytext.Fold(form.Name)
		for _, item := range items {
			if item.ID != id && displaytext.Fold(item.Name) == key {
				return fmt.Errorf("%w: 名称已存在", bot.ErrInput)
			}
		}
		if id == "" {
			if len(items) >= MaxNewBots {
				return fmt.Errorf("%w: 创建新记录前，可见 Bot 须少于 %d 个", bot.ErrInput, MaxNewBots)
			}
			id = uuid.New().String()
			if err := tx.insert(ctx, id, key, form); err != nil {
				return err
			}
			return tx.selectBot(ctx, id)
		}
		index := slices.IndexFunc(items, func(item Item) bool { return item.ID == id })
		if index < 0 {
			return bot.ErrMissing
		}
		if items[index].Version != form.Version {
			return ErrConflict
		}
		if items[index].Kind != form.Kind {
			return fmt.Errorf("%w: 不支持修改已有记录的类型", bot.ErrInput)
		}
		return tx.update(ctx, id, key, form)
	})
}

// Remove 在版本一致且没有群聊引用时软删除记录；删除当前项后选择相邻项。
func (service *Service) Remove(ctx context.Context, id string, version int) error {
	return service.repository.write(ctx, func(tx catalogTransaction) error {
		items, err := tx.readCatalog(ctx)
		if err != nil {
			return err
		}
		index := slices.IndexFunc(items, func(item Item) bool { return item.ID == id })
		if index < 0 {
			return bot.ErrMissing
		}
		if items[index].Version != version {
			return ErrConflict
		}
		for _, item := range items {
			if slices.Contains(item.Members, id) {
				return fmt.Errorf("%w: 仍有群聊使用这个助手", bot.ErrInput)
			}
		}
		running, err := tx.hasActiveTurn(ctx, id)
		if err != nil {
			return err
		}
		if running {
			return conversation.ErrBusy
		}
		if err := tx.remove(ctx, id); err != nil {
			return err
		}
		if items[index].Selected && len(items) > 1 {
			if index+1 < len(items) {
				return tx.selectBot(ctx, items[index+1].ID)
			}
			return tx.selectBot(ctx, items[index-1].ID)
		}
		return nil
	})
}
