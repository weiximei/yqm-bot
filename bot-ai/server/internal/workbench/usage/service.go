// Package usage 根据已保存的 Bot 和 Agent 请求统计实际模型用量。
package usage

import "database/sql"

// Service 查询模型用量汇总与分页报表。
type Service struct {
	// repository 访问服务入口提供的本机 SQLite。
	repository repository
}

// New 绑定已初始化的工作台数据库，数据库由调用方关闭。
//
//	service := usage.New(db)
//	report, err := service.UsageReport(ctx, usage.UsageReportQuery{Days: 30})
func New(db *sql.DB) *Service {
	return &Service{repository: repository{db: db}}
}
