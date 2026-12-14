package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

// legacyDirectoryLimit 限制一次枚举的目录项数，超限时无法证明匹配唯一。
const legacyDirectoryLimit = 512

// legacyResumeCandidate 是从当前工具档案目录中找到的原生 UUID 和受限文件位置。
type legacyResumeCandidate struct {
	// id 是厂商会话 UUID。
	id string
	// root 是当前厂商配置对应的绝对路径。
	root string
	// path 是 root 下的记录相对路径。
	path string
}

// findLegacyResume 仅在用户点恢复时回查旧版未持久化的厂商 ID。
// 原生消息、首存时间、工作目录以及候选唯一性共同验证归属。
func (source *Transcript) findLegacyResume(ctx context.Context, environment []string, resume ResumeHistory) bool {
	if resume.FirstSavedAt <= 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	candidates, err := source.legacyCandidates(environment, time.UnixMilli(resume.FirstSavedAt))
	if err != nil {
		return false
	}
	var match *Transcript
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return false
		}
		probe := *source
		probe.nativeID, probe.root, probe.path = candidate.id, candidate.root, candidate.path
		if !probe.checkResumeFile(ctx, resume, true) {
			continue
		}
		if probe.format == HistoryAntigravity && !antigravityLegacyWorkspace(ctx, candidate, source.session.Directory) {
			continue
		}
		if match != nil {
			return false
		}
		match = &probe
	}
	if match == nil || ctx.Err() != nil {
		return false
	}
	*source = *match
	return true
}

// legacyCandidates 按当前连接的原生目录枚举候选，Codex 使用首存日期附近的日历目录。
func (source *Transcript) legacyCandidates(environment []string, firstSaved time.Time) ([]legacyResumeCandidate, error) {
	var candidates []legacyResumeCandidate
	if source.format == HistoryCodex {
		for offset := -1; offset <= 1; offset++ {
			day := firstSaved.Local().AddDate(0, 0, offset).Format("2006/01/02")
			entries, err := legacyEntries(source.root, day)
			if err != nil {
				return nil, err
			}
			for _, entry := range entries {
				name := entry.Name()
				if entry.Type().IsRegular() && strings.HasPrefix(name, "rollout-") && strings.HasSuffix(name, ".jsonl") && len(name) >= 42 {
					if id := legacyUUID(name[len(name)-42 : len(name)-6]); id != "" {
						candidates = append(candidates, legacyResumeCandidate{id: id, root: source.root, path: filepath.Join(day, name)})
					}
				}
			}
		}
		return candidates, nil
	}
	for _, root := range legacyAntigravityRoots(environment, source.root, source.session.Directory) {
		entries, err := legacyEntries(root, ".")
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if id := legacyUUID(entry.Name()); entry.IsDir() && id != "" {
				candidates = append(candidates, legacyResumeCandidate{id: id, root: root, path: filepath.Join(id, ".system_generated", "logs", "transcript_full.jsonl")})
			}
		}
	}
	return candidates, nil
}

// legacyEntries 有界读取受信根下的一层目录，缺失或尚未创建的日期目录返回空列表。
func legacyEntries(base, relative string) ([]os.DirEntry, error) {
	root, err := os.OpenRoot(base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	folder, err := root.Open(relative)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	entries, err := folder.ReadDir(legacyDirectoryLimit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(entries) > legacyDirectoryLimit {
		return nil, ErrTerminalResumeUnavailable
	}
	return entries, nil
}

// legacyUUID 只允许目录名或文件名中的规范原生 UUID 进入恢复命令。
func legacyUUID(value string) string {
	if id, err := uuid.Parse(value); err == nil && id.String() == value {
		return value
	}
	return ""
}

// legacyAntigravityRoots 汇合默认档案目录和当前连接声明的本机配置位置。
func legacyAntigravityRoots(environment []string, fallback, directory string) []string {
	roots := []string{fallback}
	home, _ := os.UserHomeDir()
	for _, path := range []string{
		terminalEnvironment(environment, "ANTIGRAVITY_APP_DATA_DIR"),
		terminalEnvironment(environment, "ANTIGRAVITY_CONFIG_REL_DIR"),
	} {
		if path == "" {
			continue
		}
		base := nativeConfigPath(path, directory, home)
		for _, root := range []string{filepath.Join(base, "brain"), filepath.Join(filepath.Dir(base), "antigravity-cli", "brain")} {
			duplicate := false
			for _, known := range roots {
				duplicate = duplicate || root == known || sameTranscriptDirectory(root, known)
			}
			if !duplicate {
				roots = append(roots, root)
			}
		}
	}
	return roots
}

// antigravityLegacyWorkspace 优先读厂商摘要中的工作区 URI，摘要尚未落盘时核对原生项目缓存。
func antigravityLegacyWorkspace(ctx context.Context, candidate legacyResumeCandidate, directory string) bool {
	base := filepath.Dir(candidate.root)
	path := filepath.Join(base, "conversation_summaries.db")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return antigravityCachedWorkspace(ctx, base, candidate.id, directory)
	}
	uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/"), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return false
	}
	defer db.Close()
	var raw string
	if err := db.QueryRowContext(ctx, `SELECT workspace_uris FROM conversation_summaries WHERE conversation_id=?
		AND length(workspace_uris)<=65536`, candidate.id).Scan(&raw); err != nil {
		return antigravityCachedWorkspace(ctx, base, candidate.id, directory)
	}
	var workspaces []string
	if json.Unmarshal([]byte(raw), &workspaces) != nil {
		return false
	}
	for _, value := range workspaces {
		if uri, err := url.Parse(value); err == nil && uri.Scheme == "file" && uri.Host == "" {
			path := filepath.FromSlash(uri.Path)
			if drivePath := strings.TrimPrefix(uri.Path, "/"); filepath.VolumeName(drivePath) != "" {
				path = filepath.FromSlash(drivePath)
			}
			if sameTranscriptDirectory(directory, path) {
				return true
			}
		}
	}
	return false
}

// antigravityCachedWorkspace 核对厂商为当前项目保存的精确原生 ID，恢复时仍需通过首轮校验。
func antigravityCachedWorkspace(ctx context.Context, base, nativeID, directory string) bool {
	if ctx.Err() != nil {
		return false
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return false
	}
	defer root.Close()
	const path = "cache/last_conversations.json"
	const limit = 256 << 10
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return false
	}
	file, err := root.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var entries map[string]string
	if err := json.NewDecoder(io.LimitReader(file, limit)).Decode(&entries); err != nil {
		return false
	}
	for workspace, id := range entries {
		if id == nativeID && sameTranscriptDirectory(directory, workspace) {
			return true
		}
	}
	return false
}
