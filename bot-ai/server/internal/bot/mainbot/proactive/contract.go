// Package proactive 为主对话调度用户主动开启的每日交流。宿主持有数据库，关闭前停止工作器。
// 读写失败不影响对话。公开资料和受限模型分别授权，未匹配的话题使用本地提问或跳过。
//
// svc := proactive.New(db, aiRuntime)
// stop := svc.Start(ctx)
// defer stop()
package proactive

import (
	"context"
	"database/sql"
	"sync"
	"time"
	_ "time/tzdata"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
)

// Mode 选择每日交流或仅新进展。
type Mode string

const (
	// Daily 每日一条。
	Daily Mode = "daily"
	// Updates 无材料则跳过。
	Updates Mode = "updates_only"
)

// Action 用户可执行的动作。
type Action string

const (
	// Configure 保存日程。
	Configure Action = "configure"
	// Follow 关注用户消息。
	Follow Action = "follow"
	// Resolve 结束跟进。
	Resolve Action = "resolve"
	// Mute 不再跟进。
	Mute Action = "mute"
	// Pause 暂停日程。
	Pause Action = "pause"
	// Seen 确认已读。
	Seen Action = "seen"
)

// State 每日投递阶段。
type State string

const (
	// Running 持有租约。
	Running State = "running"
	// Sent 已写入时间线。
	Sent State = "sent"
	// Skipped 当天跳过。
	Skipped State = "skipped"
)

// Plan 按本机用户独立配置。
type Plan struct {
	// Enabled 开启后才调度。
	Enabled bool `json:"enabled"`
	// Mode 每日或有更新时。
	Mode Mode `json:"mode"`
	// At 发送时间，HH:mm。
	At string `json:"at"`
	// Zone IANA 时区或 Local。
	Zone string `json:"zone"`
	// From 免打扰起点，HH:mm。
	From string `json:"from"`
	// Until 免打扰终点，与起点相同表示全天可发。
	Until string `json:"until"`
	// Revisit 历史问题回访。
	Revisit bool `json:"revisit"`
	// Work 工作进展跟进。
	Work bool `json:"work"`
	// Research 允许补充对比资料。
	Research bool `json:"research"`
	// Chat 无话题时日常交流。
	Chat bool `json:"chat"`
	// Online 允许读取订阅。
	Online bool `json:"online"`
	// Feeds 用户选择的公开 HTTPS 订阅地址，最多三个。
	Feeds []string `json:"feeds"`
	// Connection 后台授权连接与修订，空表示仅本地模板。
	Connection string `json:"connection"`
	// Model 受限表达型号，与连接同时配置或同时留空。
	Model string `json:"model"`
	// Version 设置修订，零为尚未保存。
	Version int `json:"version"`
	// Since 自动选题起始毫秒，服务器生成。
	Since int64 `json:"since"`
}

// Command 一次可重放的设置或话题操作。
type Command struct {
	// RequestID UUID v4。
	RequestID string `json:"requestId"`
	// Action 受控动作。
	Action Action `json:"action"`
	// Plan 完整设置，仅配置时使用。
	Plan Plan `json:"plan"`
	// ID 来源或主动消息 ID。
	ID string `json:"id"`
}

// View 主对话设置概况。
type View struct {
	// Plan 已提交设置。
	Plan Plan `json:"plan"`
	// Next 下次计划毫秒，关闭为零。
	Next int64 `json:"next"`
	// Last 最近投递结果。
	Last string `json:"last"`
	// Seen 上次实际阅读的序号，十进制字符串。
	Seen string `json:"seen"`
	// Unread 存在尚未阅读的主动消息。
	Unread bool `json:"unread"`
	// Following 用户手动关注的消息标识。
	Following []string `json:"following"`
}

// topic 话题的最小持久状态。
type topic struct {
	// Pinned 已主动关注。
	Pinned bool `json:"pinned"`
	// Closed 用户已解决或停止。
	Closed bool `json:"closed"`
	// Muted 表示用户明确要求不再跟进相同话题。
	Muted bool `json:"muted"`
	// Count 连续无响应次数。
	Count int `json:"count"`
	// Last 上次提醒毫秒。
	Last int64 `json:"last"`
}

// delivery 按计划日期唯一领取的结果。
type delivery struct {
	// State 投递阶段。
	State State `json:"state"`
	// Token 当前租约 ID。
	Token string `json:"token"`
	// Reserved 今日模型额度已经占用。
	Reserved bool `json:"reserved"`
	// Reason 公开结果说明。
	Reason string `json:"reason"`
	// Evidence 已发布资料的稳定摘要。
	Evidence string `json:"evidence"`
}

// Service 持有有界唤醒通道，运行时由服务宿主管理。
type Service struct {
	// OnPublished 仅在启动前绑定，提交后通知主对话订阅者。
	OnPublished func()
	// repo 共享连接池的数据访问边界。
	repo repository
	// runtime 用于受限表达，未配置时禁用。
	runtime *aiprofile.Runtime
	// mu 保护当前周期的取消句柄。
	mu sync.Mutex
	// cancel 配置撤回时立即中止正在进行的外部调用。
	cancel context.CancelFunc
	// wake 合并设置变更。
	wake chan struct{}
}

// New 装配本机单例，测试可不提供模型运行时。
func New(db *sql.DB, rt *aiprofile.Runtime) *Service {
	return &Service{repo: repository{db}, runtime: rt, wake: make(chan struct{}, 1)}
}

// Start 每分钟复核本地时钟，停服时取消调用并等待结束。
func (s *Service) Start(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			case <-s.wake:
			}
			call, stop := context.WithCancel(ctx)
			s.mu.Lock()
			s.cancel = stop
			s.mu.Unlock()
			s.run(call)
			stop()
			s.mu.Lock()
			s.cancel = nil
			s.mu.Unlock()
			timer.Reset(time.Minute)
		}
	}()
	return func() { cancel(); <-done }
}
