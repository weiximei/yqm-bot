package history

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// piTranscriptRoot 遵循内置 Pi 的会话目录优先级，保留用户已有的原生历史和继续会话能力。
func piTranscriptRoot(environment []string, directory, home string) string {
	if path := terminalEnvironment(environment, "PI_CODING_AGENT_SESSION_DIR"); path != "" {
		return nativeConfigPath(path, directory, home)
	}
	agentDir := filepath.Join(home, ".pi", "agent")
	if path := terminalEnvironment(environment, "PI_CODING_AGENT_DIR"); path != "" {
		agentDir = nativeConfigPath(path, directory, home)
	}
	for _, config := range []string{filepath.Join(directory, ".pi", "settings.json"), filepath.Join(agentDir, "settings.json")} {
		if path := piConfiguredSessionDir(config); path != "" {
			return nativeConfigPath(path, directory, home)
		}
	}
	if directory != "" && (directory[0] == '/' || directory[0] == '\\') {
		directory = directory[1:]
	}
	slug := strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(directory)
	return filepath.Join(agentDir, "sessions", "--"+slug+"--")
}

// piConfiguredSessionDir 仅读取 Pi 设置的会话目录字段，并限制本地设置文件的读取量。
func piConfiguredSessionDir(path string) string {
	const settingsLimit = 1 << 20
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > settingsLimit {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	var settings struct {
		// SessionDir 是官方设置中覆盖默认会话目录的本机路径。
		SessionDir string `json:"sessionDir"`
	}
	if json.NewDecoder(io.LimitReader(file, settingsLimit)).Decode(&settings) != nil {
		return ""
	}
	return settings.SessionDir
}

// nativeConfigPath 按 CLI 子进程工作目录及用户主目录解析本机路径。
func nativeConfigPath(path, directory, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		return filepath.Join(home, path[2:])
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(directory, path)
}
