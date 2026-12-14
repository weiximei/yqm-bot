package history

import (
	"bufio"
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/google/uuid"
)

// ErrTerminalResumeUnavailable 表示无法把归档唯一绑定到可继续的原生记录。
var ErrTerminalResumeUnavailable = errors.New("找不到可核验的原生会话，仍可查看已保存的终端历史")

// ResumeSource 保存工作台已经核验的厂商文件位置与会话身份。
type ResumeSource struct {
	// NativeID 是厂商会话 UUID。
	NativeID string `json:"nativeId"`
	// Root 是包含原生记录的本机绝对目录。
	Root string `json:"root"`
	// Path 是 Root 内的相对记录路径。
	Path string `json:"path"`
	// Directory 是历史首次记录的实际工作目录。
	Directory string `json:"directory"`
}

// ResumeHistory 是 Agent 服务持有的原归档与首轮来源校验参数。
type ResumeHistory struct {
	// ArchiveID 是继续写入的工作台归档 UUID。
	ArchiveID string
	// Provider 是首次归档时核验的 CLI 品牌。
	Provider ai.Provider
	// Source 为空时仅允许用 Claude Code 或 Pi 的同名 ID 查找原文件。
	Source ResumeSource
	// FirstTurnID 是首轮已保存的、可从厂商消息派生的稳定标识。
	FirstTurnID string
	// FirstRequest 是首轮公开提问，辅助校验厂商记录归属。
	FirstRequest string
	// FirstSavedAt 是旧归档第一次保存的 Unix 毫秒时间，用于限定回查范围。
	FirstSavedAt int64
}

// historySession 仅将已读取的原生来源交给 Agent 归档事务。
func (source *Transcript) historySession() HistorySession {
	session := source.session
	if source.path != "" && filepath.IsAbs(source.root) {
		id := source.nativeID
		if source.format == HistoryClaude || source.format == HistoryPi {
			id = session.ID
		}
		session.Resume = ResumeSource{NativeID: id, Root: source.root, Path: source.path, Directory: session.Directory}
	}
	return session
}

// prepareResumedHistory 验证原始文件后组装厂商恢复参数，并从新产生的记录继续归档。
func prepareResumedHistory(ctx context.Context, launch Launch, source *Transcript, resume ResumeHistory) (Launch, *Transcript, HistoryStatus) {
	if !source.locateResume(ctx, launch.Environment, resume) {
		if source.discovery != nil {
			source.discovery.close()
		}
		return launch, nil, HistoryUnavailable
	}
	switch source.format {
	case HistoryClaude:
		launch.Args = append(launch.Args, "--resume", source.session.ID)
	case HistoryPi:
		launch.Args = append(launch.Args, "--session", filepath.Join(source.root, source.path))
	case HistoryCodex:
		launch.Args = append(launch.Args, "resume", source.nativeID)
	case HistoryAntigravity:
		launch.Args = append(launch.Args, "--conversation", source.nativeID)
	}
	return launch, source, HistorySaved
}

// locateResume 核验指定目录与首轮归属，避免按最近会话或相似标题恢复错误的记录。
func (source *Transcript) locateResume(ctx context.Context, environment []string, resume ResumeHistory) bool {
	if resume.FirstTurnID == "" || resume.FirstRequest == "" {
		return false
	}
	if saved := resume.Source; saved.NativeID != "" {
		id, err := uuid.Parse(saved.NativeID)
		if err != nil || id.String() != saved.NativeID || saved.Directory != source.session.Directory ||
			!filepath.IsAbs(saved.Root) || !filepath.IsLocal(saved.Path) {
			return false
		}
		if source.format != HistoryAntigravity && !sameTranscriptDirectory(source.root, saved.Root) {
			return false
		}
		if (source.format == HistoryClaude || source.format == HistoryPi) && saved.NativeID != source.session.ID {
			return false
		}
		source.nativeID, source.root, source.path = saved.NativeID, saved.Root, saved.Path
	} else if source.format == HistoryCodex || source.format == HistoryAntigravity {
		return source.findLegacyResume(ctx, environment, resume)
	}
	return source.checkResumeFile(ctx, resume, false)
}

// checkResumeFile 只读有界前缀验证会话身份，后续归档从已保存文件的末尾继续。
func (source *Transcript) checkResumeFile(ctx context.Context, resume ResumeHistory, legacy bool) bool {
	file, err := source.open()
	if err != nil || file == nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	probe := *source
	reader := bufio.NewReaderSize(file, transcriptLineLimit)
	for probe.cursor < 4*transcriptBatchBytes && ctx.Err() == nil {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			probe.skipping = true
			probe.cursor += int64(len(line))
			continue
		}
		if err != nil && (!errors.Is(err, io.EOF) || len(line) == 0) {
			return false
		}
		probe.cursor += int64(len(line))
		if !probe.skipping {
			probe.apply(line)
		}
		probe.skipping = false
		if probe.current.ID != "" {
			if probe.current.ID != resume.FirstTurnID || probe.current.Request != resume.FirstRequest {
				return false
			}
			if legacy {
				age := time.UnixMilli(resume.FirstSavedAt).Sub(probe.currentAt)
				if probe.currentAt.IsZero() || age < -2*time.Second || age > 10*time.Second {
					return false
				}
			}
			// 升级前关闭的转录有时以未换行的最后一条记录结尾。
			// 后续追加时忽略旧行的尾部，避免把残片当作新轮次。
			var tail [1]byte
			if _, err := file.ReadAt(tail[:], info.Size()-1); err != nil {
				return false
			}
			source.verified, source.cursor, source.skipping = probe.verified, info.Size(), tail[0] != '\n'
			return true
		}
	}
	return false
}
