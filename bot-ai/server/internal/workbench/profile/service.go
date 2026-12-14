// Package profile 管理工作台本机显示资料和修订版本。
package profile

import "database/sql"

// Service 读取本机显示资料并校验更新版本。
type Service struct {
	// repository 访问服务入口提供的本机 SQLite。
	repository repository
}

// New 绑定已初始化的工作台数据库，数据库由调用方关闭。
//
//	service := profile.New(db)
//	current, err := service.PersonalProfile(ctx)
func New(db *sql.DB) *Service {
	return &Service{repository: repository{db: db}}
}
