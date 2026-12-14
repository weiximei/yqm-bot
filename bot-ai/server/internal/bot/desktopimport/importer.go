// Package desktopimport 在服务启动时从 Desktop 的一致性快照接续 Bot 和历史。
package desktopimport

import "database/sql"

// Importer 管理一次性接续，已提交的迁移会在再次启动时跳过。
type Importer struct {
	// db 是 Go Server 的目标 SQLite，连接由服务入口管理。
	db *sql.DB
}

// New 组装使用目标数据库的接续器。
//
//	importer := desktopimport.New(db)
//	count, err := importer.ImportDesktop(ctx, dataDir)
func New(db *sql.DB) *Importer { return &Importer{db: db} }
