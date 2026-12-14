package agent

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// Artifact 是当前登记项目中的纯文本预览，浏览器不接收本机绝对路径。
type Artifact struct {
	// Path 是用于展示的项目相对路径。
	Path string `json:"path"`
	// Text 是核验后的 UTF-8 文本。
	Text string `json:"text"`
	// Bytes 为实际正文的文件字节数。
	Bytes int64 `json:"bytes"`
}

// ReadArtifact 在明确归属的工作空间中读取有界文本；不跟随通向项目之外的链接。
func (service *Service) ReadArtifact(ctx context.Context, id, name string) (Artifact, error) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".csv", ".json", ".yaml", ".yml", ".log":
	default:
		return Artifact{}, conversation.ErrInput
	}
	local, err := filepath.Localize(name)
	if err != nil || len(name) > 512 || strings.ContainsAny(name, "\\\x00") || !filepath.IsLocal(local) {
		return Artifact{}, conversation.ErrInput
	}
	actual, err := service.artifactWorkspace(ctx, id)
	if err != nil {
		return Artifact{}, err
	}
	root, err := os.OpenRoot(actual)
	if err != nil {
		return Artifact{}, conversation.ErrMissing
	}
	defer root.Close()
	const maxBytes = 256 << 10
	info, err := root.Stat(local)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return Artifact{}, conversation.ErrMissing
	}
	file, err := root.Open(local)
	if err != nil {
		return Artifact{}, conversation.ErrMissing
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		return Artifact{}, conversation.ErrMissing
	}
	body, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(body) > maxBytes || !utf8.Valid(body) || strings.ContainsRune(string(body), 0) {
		return Artifact{}, conversation.ErrInput
	}
	return Artifact{Path: name, Text: string(body), Bytes: int64(len(body))}, nil
}

// artifactWorkspace 从当前 Agent 的登记身份解析可操作的本机目录。
func (service *Service) artifactWorkspace(ctx context.Context, id string) (string, error) {
	session, err := service.repository.session(ctx, id)
	if err != nil {
		return "", err
	}
	directory, err := service.repository.directory(ctx, session.WorkspaceID)
	if err != nil {
		return "", err
	}
	actual, err := ai.WorkspacePath(directory)
	if err != nil || actual != directory {
		return "", conversation.ErrMissing
	}
	return actual, nil
}

// RevealArtifact 只在用户显式操作时打开已核验项目文件所属的本机文件夹。
func (service *Service) RevealArtifact(ctx context.Context, id, name string) error {
	if _, err := service.ReadArtifact(ctx, id, name); err != nil {
		return err
	}
	workspace, err := service.artifactWorkspace(ctx, id)
	if err != nil {
		return err
	}
	local, err := filepath.Localize(name)
	if err != nil {
		return conversation.ErrInput
	}
	folder := filepath.Join(workspace, filepath.Dir(local))
	actual, err := ai.WorkspacePath(folder)
	if err != nil || actual != folder {
		return conversation.ErrMissing
	}
	request, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.CommandContext(request, "/usr/bin/open", folder)
	case "windows":
		explorer := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
		if !filepath.IsAbs(explorer) {
			return ai.ErrWorkspaceUnavailable
		}
		command = exec.CommandContext(request, explorer, folder)
	case "linux":
		command = exec.CommandContext(request, "xdg-open", folder)
	default:
		return ai.ErrWorkspaceUnavailable
	}
	if err := command.Run(); err != nil {
		return ai.ErrWorkspaceUnavailable
	}
	return nil
}
