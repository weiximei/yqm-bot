// Package history 提供 Bot 会话列表、消息分页、历史定位和已保存结果操作。
package history

import (
	"context"
	"database/sql"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// Service 使用现有 SQLite 提供已保存对话的历史能力。
type Service struct {
	// repository 负责历史查询与写事务。
	repository repository
}

// repository 使用启动时传入的 SQLite，连接由服务入口关闭。
type repository struct {
	// db 是已完成迁移的本机数据库。
	db *sql.DB
}

// New 组装会话历史服务。
//
//	historyService := history.New(db)
//	items, err := historyService.Conversations(ctx, botID)
func New(db *sql.DB) *Service { return &Service{repository: repository{db: db}} }

// write 执行带事务的会话与目录变更。
func (repo repository) write(ctx context.Context, action func(*sql.Tx) error) error {
	return storage.Write(ctx, repo.db, action)
}
