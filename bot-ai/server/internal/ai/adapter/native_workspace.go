package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// nativeScopePattern 限定 Go 生成的 SHA-256 目录名称。
var nativeScopePattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// nativeDirectory 在当前数据根的私有目录中创建受配置身份约束的工作目录。
func nativeDirectory(root, scope, prefix string) (string, func(), error) {
	if scope == "" {
		dir, err := os.MkdirTemp("", prefix)
		return dir, func() { _ = os.RemoveAll(dir) }, err
	}
	if !nativeScopePattern.MatchString(scope) || root == "" {
		return "", func() {}, ai.ErrUnavailable
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", func() {}, err
	}
	parent, err := os.OpenRoot(root)
	if err != nil {
		return "", func() {}, err
	}
	defer parent.Close()
	if err := parent.Mkdir(scope, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", func() {}, err
	}
	info, err := parent.Lstat(scope)
	if err != nil || !info.IsDir() {
		return "", func() {}, ai.ErrUnavailable
	}
	return filepath.Join(root, scope), func() {}, nil
}

// nativePrompt 分开受信的 Bot 指令与用户上下文，续接时只发送该次新增内容。
func nativePrompt(messages []ai.Text, run ai.NativeRun) (prompt, instructions string) {
	if len(messages) > 0 && messages[0].Role == ai.RoleSystem {
		instructions = messages[0].Body
		messages = messages[1:]
	}
	if run.Resume != "" && !run.ReplayContext && len(messages) > 0 {
		return messages[len(messages)-1].Body, instructions
	}
	return formatPrompt(messages), instructions
}
