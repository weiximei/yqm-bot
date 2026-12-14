// Package workspace 管理工作空间登记和有界的本机目录浏览。
package workspace

import (
	"database/sql"
	"sync"
)

// Service 校验本机目录并读写项目登记。
type Service struct {
	// repository 访问服务入口提供的本机 SQLite。
	repository repository
	// directoryReads 限制并行本机目录读取，不占用对话执行额度。
	directoryReads chan struct{}
	// worktreeChanges 串行登记与清理本服务创建的 Git 工作区。
	worktreeChanges sync.Mutex
}

// New 绑定已初始化的工作台数据库，数据库由调用方关闭。
//
//	service := workspace.New(db)
//	items, err := service.Workspaces(ctx)
func New(db *sql.DB) *Service {
	return &Service{repository: repository{db: db}, directoryReads: make(chan struct{}, 4)}
}
