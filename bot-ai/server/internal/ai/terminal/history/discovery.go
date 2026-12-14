package history

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/google/uuid"
)

const (
	// discoveryLogBuffer 限制一条厂商启动日志在内存中的最大字节数。
	discoveryLogBuffer = 64 << 10
	// discoveryLogBatch 限制一个归档轮询最多读取的日志片段数。
	discoveryLogBatch = 128
)

var (
	// codexThreadLog 只匹配 Codex 根会话启动行，跳过模型请求和其它日志。
	codexThreadLog = regexp.MustCompile(`^[^ ]+ +INFO session_loop\{thread_id=([[:xdigit:]-]{36})\}: (?:codex_core::session|codex_core::codex): new\s*$`)
	// antigravityThreadLog 只匹配 Antigravity 本进程创建对话的日志行。
	antigravityThreadLog = regexp.MustCompile(`^I[0-9]+ [0-9:.]+ +[0-9]+ server\.go:[0-9]+\] Created conversation ([[:xdigit:]-]{36}) \(backend=[A-Z_0-9]+\)$`)
	// antigravityDataLog 是 CLI 发布当前启动配置根的明确日志行。
	antigravityDataLog = regexp.MustCompile(`^I[0-9]+ [0-9:.]+ +[0-9]+ common\.go:[0-9]+\] CLI app data directory: (.+)$`)
)

// historyDiscovery 从本次进程自己的日志中绑定原生会话 ID，避免多窗口或同目录会话串档。
type historyDiscovery struct {
	// directory 是服务生成的私有日志目录，终端退出时释放。
	directory string
	// filename 固定为启动参数指定的原生日志文件。
	filename string
	// marker 只提取平台公开的会话标识。
	marker *regexp.Regexp
	// dataRoot 是 Antigravity 当前启动日志声明的绝对应用数据根。
	dataRoot string
	// cursor 是已读取的原生日志字节位置。
	cursor int64
	// skipping 表示正在丢弃一条超过内存上限的诊断日志。
	skipping bool
}

// prepareDiscoveredHistory 使用进程独有的日志发现会话 ID，正文仍由厂商会话记录提供。
func prepareDiscoveredHistory(launch Launch, source *Transcript, home string) (Launch, error) {
	directory, err := os.MkdirTemp("", "yqm-terminal-history-")
	if err != nil {
		return launch, err
	}
	discovery := &historyDiscovery{directory: directory}
	source.discovery = discovery
	switch source.format {
	case HistoryCodex:
		discovery.filename, discovery.marker = "codex-tui.log", codexThreadLog
		launch.Args = append(launch.Args, "-c", "log_dir="+strconv.Quote(filepath.ToSlash(directory)))
		launch.Environment = append(launch.Environment, "RUST_LOG=codex_core::session=info,codex_core::codex=info")
		config := terminalEnvironment(launch.Environment, "CODEX_HOME")
		if config == "" {
			config = filepath.Join(home, ".codex")
		}
		source.root = filepath.Join(nativeConfigPath(config, source.session.Directory, home), "sessions")
	case HistoryAntigravity:
		discovery.filename, discovery.marker = "antigravity.log", antigravityThreadLog
		launch.Args = append(launch.Args, "--log-file", filepath.Join(directory, discovery.filename))
		source.root = filepath.Join(home, ".gemini", "antigravity-cli", "brain")
	}
	return launch, nil
}

// close 仅释放为当前终端创建的诊断日志目录。
func (discovery *historyDiscovery) close() {
	_ = os.RemoveAll(discovery.directory)
}

// find 从追加日志起点查找当前进程原生 ID。完整行之前保留上一游标。
func (discovery *historyDiscovery) find() (string, error) {
	var found string
	err := discovery.scan(func(line []byte) bool {
		if discovery.marker == antigravityThreadLog && discovery.dataRoot == "" {
			config := antigravityDataLog.FindSubmatch(line)
			if len(config) == 2 && filepath.IsAbs(string(config[1])) {
				discovery.dataRoot = filepath.Clean(string(config[1]))
			}
		}
		match := discovery.marker.FindSubmatch(line)
		if len(match) == 2 {
			if id, err := uuid.ParseBytes(match[1]); err == nil {
				found = id.String()
				return false
			}
		}
		return true
	})
	return found, err
}

// scan 有界读取当前进程日志的完整行，访问函数返回 false 时保留下次继续位置。
func (discovery *historyDiscovery) scan(visit func([]byte) bool) error {
	file, err := os.Open(filepath.Join(discovery.directory, discovery.filename))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Seek(discovery.cursor, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(file, discoveryLogBuffer)
	start := discovery.cursor
	for index := 0; index < discoveryLogBatch && discovery.cursor-start < transcriptBatchBytes; index++ {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, io.EOF) {
			return nil
		}
		discovery.cursor += int64(len(line))
		if errors.Is(err, bufio.ErrBufferFull) {
			discovery.skipping = true
			continue
		}
		if err != nil {
			return err
		}
		if discovery.skipping {
			discovery.skipping = false
			continue
		}
		if !visit(bytes.TrimSpace(line)) {
			break
		}
	}
	return nil
}

// bindLogSession 只设置一次经当前进程验证的厂商 ID，生成精确的记录文件匹配模式。
func (source *Transcript) bindLogSession() (bool, error) {
	if source.discovery == nil || source.discovery.marker == nil || source.nativeID != "" {
		return true, nil
	}
	id, err := source.discovery.find()
	if err != nil || id == "" {
		return false, err
	}
	source.nativeID = id
	switch source.format {
	case HistoryCodex:
		source.pattern = "*/*/*/rollout-*-" + id + ".jsonl"
	case HistoryAntigravity:
		if source.discovery.dataRoot != "" {
			source.root = filepath.Join(source.discovery.dataRoot, "brain")
		}
		source.pattern = id + "/.system_generated/logs/transcript_full.jsonl"
	}
	return true, nil
}
