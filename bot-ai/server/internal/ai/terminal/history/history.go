// Package history 绑定、读取和恢复本机 CLI 的公开会话记录。
package history

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/google/uuid"
)

// HistoryStatus 表示工作台对当前终端的归档状态。空值表示调用方未请求归档。
type HistoryStatus string

const (
	// HistoryPending 等待 CLI 记录第一条有效用户消息。
	HistoryPending HistoryStatus = "pending"
	// HistorySaved 已保存至少一条消息到 Agent 历史。
	HistorySaved HistoryStatus = "saved"
	// HistoryUnavailable 当前 CLI 没有可绑定的公开消息来源。
	HistoryUnavailable HistoryStatus = "unavailable"
	// HistoryFailed 本次读取或持久化失败，活动终端会继续尝试。
	HistoryFailed HistoryStatus = "failed"
)

// HistoryFormat 是可通过启动参数绑定到单一终端的厂商消息记录格式。
type HistoryFormat string

const (
	// HistoryClaude 是 Claude Code 的项目 JSONL 记录。
	HistoryClaude HistoryFormat = "claude"
	// HistoryPi 是 Pi 的原生会话 JSONL。
	HistoryPi HistoryFormat = "pi"
	// HistoryCodex 是 Codex 的本地结构化会话记录。
	HistoryCodex HistoryFormat = "codex"
	// HistoryAntigravity 是 Antigravity 的结构化会话记录。
	HistoryAntigravity HistoryFormat = "antigravity"
)

// HistorySession 是服务端核验后传给归档服务的终端归属。
type HistorySession struct {
	// ID 是稳定归档会话 ID，首个进程与其相同，恢复的进程拥有独立 ID。
	ID string
	// WorkspaceID 是已登记项目 ID，临时会话为空。
	WorkspaceID string
	// Directory 是终端进程工作目录。
	Directory string
	// Provider 是已确认的 CLI 品牌。
	Provider ai.Provider
	// ConnectionID 是命名连接 UUID，固定品牌为空。
	ConnectionID string
	// Resume 是已绑定的本地原生会话，仅在厂商文件已读取时设置。
	Resume ResumeSource
}

// HistoryTurn 是一条实际提交过的公开用户消息及当前已收到的正文。
type HistoryTurn struct {
	// ID 是用终端与厂商消息身份派生的稳定键。
	ID string
	// Request 是已提交的问题或任务。
	Request string
	// SubmittedAt 是原生档案记录的用户提交时间，旧档案无法确认时间时为空。
	SubmittedAt time.Time
	// Reply 是当前已收到的可见回复，未收到时为空。
	Reply string
	// Interrupted 表示厂商已确认本轮中断，可能保留部分公开回复。
	Interrupted bool
}

// SaveHistory 原子保存同一个终端的有序轮次。错误时保留读取游标以便重试。
type SaveHistory func(context.Context, HistorySession, []HistoryTurn) error

// HistoryCapture 由已验证的 CLI 启动策略组装。空格式表示该 CLI 无归档来源。
type HistoryCapture struct {
	// Format 决定 CLI 参数、来源位置与消息解析规则。
	Format HistoryFormat
	// Session 为已验证的归属，Directory 在启动前由终端服务填入。
	Session HistorySession
	// Save 仅在读取到实际公开消息变化时调用。
	Save SaveHistory
	// Resume 为关闭后继续已归档会话的服务端恢复参数。
	Resume *ResumeHistory
}

// Launch 是归档所需的 CLI 启动参数。厂商策略只修改参数和环境。
type Launch struct {
	// Args 是 CLI 已解析的原生命令参数。
	Args []string
	// Environment 是原生子进程的环境快照。
	Environment []string
	// History 是服务端的归档配置。空值表示无需收集。
	History *HistoryCapture
}

// Prepare 将原生会话绑定到已校验的工作台 UUID 和实际工作目录。
// 返回调用方的参数和环境，并按厂商格式附加归档设置。无法绑定时由调用方依据状态决定是否启动。
// 读取方串行调用 Sync，结束或放弃启动时关闭返回的记录。
//
//	prepared, source, status := terminalhistory.Prepare(ctx, launch, directory, sessionID)
//	if source != nil {
//		defer source.Close()
//	}
func Prepare(ctx context.Context, launch Launch, directory, session string) (Launch, *Transcript, HistoryStatus) {
	history := launch.History
	if history == nil {
		return launch, nil, ""
	}
	if history.Format == "" {
		return launch, nil, HistoryUnavailable
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return launch, nil, HistoryUnavailable
	}
	source := &Transcript{session: history.Session, format: history.Format, save: history.Save}
	if history.Resume != nil {
		session = history.Resume.ArchiveID
	}
	source.session.ID, source.session.Directory = session, directory
	source.namespace = uuid.MustParse(session)
	launch.Args = append([]string(nil), launch.Args...)
	launch.Environment = append([]string(nil), launch.Environment...)
	switch history.Format {
	case HistoryClaude:
		config := terminalEnvironment(launch.Environment, "CLAUDE_CONFIG_DIR")
		if config == "" {
			config = filepath.Join(home, ".claude")
		} else if !filepath.IsAbs(config) {
			config = filepath.Join(directory, config)
		}
		source.root = filepath.Join(config, "projects")
		source.pattern = "*/" + session + ".jsonl"
	case HistoryPi:
		source.root = piTranscriptRoot(launch.Environment, directory, home)
		source.pattern = "*_" + session + ".jsonl"
	case HistoryCodex, HistoryAntigravity:
		prepared, err := prepareDiscoveredHistory(launch, source, home)
		if err != nil {
			return launch, nil, HistoryFailed
		}
		if history.Resume != nil {
			return prepareResumedHistory(ctx, prepared, source, *history.Resume)
		}
		return prepared, source, HistoryPending
	default:
		return launch, nil, HistoryUnavailable
	}
	if history.Resume == nil {
		// 新终端只接受本次启动后出现的文件，避免旧 ID 误导归属。
		if file, err := source.open(); file != nil || err != nil {
			if file != nil {
				_ = file.Close()
			}
			return launch, nil, HistoryUnavailable
		}
	}
	if source.format == HistoryClaude {
		// Claude 的早期取消只写进程日志。每个 PTY 使用独立目录，关闭时释放。
		directory, err := os.MkdirTemp("", "yqm-terminal-history-")
		if err != nil {
			return launch, nil, HistoryFailed
		}
		const filename = "claude-debug.log"
		source.discovery = &historyDiscovery{directory: directory, filename: filename}
		launch.Args = append(launch.Args, "--debug-file", filepath.Join(directory, filename))
	}
	if history.Resume != nil {
		return prepareResumedHistory(ctx, launch, source, *history.Resume)
	}
	launch.Args = append(launch.Args, "--session-id", session)
	return launch, source, HistoryPending
}

// terminalEnvironment 按实际启动命令查找服务端已确认的环境变量，最后一个值优先。
func terminalEnvironment(environment []string, name string) string {
	for i := len(environment) - 1; i >= 0; i-- {
		key, value, _ := strings.Cut(environment[i], "=")
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}

// open 打开与当前服务生成的会话 ID 精确匹配的普通文件，并限制在厂商记录根目录内。
func (source *Transcript) open() (*os.File, error) {
	ready, err := source.bindLogSession()
	if !ready || err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(source.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if source.path == "" {
		paths, err := fs.Glob(root.FS(), source.pattern)
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		if len(paths) != 1 {
			return nil, errors.New("终端会话记录身份不唯一")
		}
		source.path = paths[0]
	}
	info, err := root.Lstat(source.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("终端会话记录不是普通文件")
	}
	return root.Open(source.path)
}
