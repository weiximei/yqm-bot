package mcpservers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// Parse 返回逐项可修改的导入预览。解析阶段只处理配置，不启动程序或请求远程服务器。
func (s *Service) Parse(ctx context.Context, input string) ([]ImportItem, error) {
	input = strings.TrimSpace(input)
	if input == "" || len(input) > 48<<10 {
		return nil, ErrInput
	}
	records, err := s.repo.list(ctx)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]string, len(records))
	for _, item := range records {
		if item.Transport != Builtin {
			existing[nameKey(item.Name)] = item.ID
		}
	}
	var items []ImportItem
	if strings.HasPrefix(input, "{") {
		items, err = parseJSON(input)
	} else {
		var draft Draft
		draft, err = parseCommand(input)
		items = []ImportItem{{Draft: draft}}
	}
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(items))
	for i := range items {
		item := &items[i]
		if item.Error != "" {
			continue
		}
		item.Draft.Scope.FutureWorkspaces = true
		draft, err := normalize(item.Draft)
		if err != nil {
			item.Error = err.Error()
			continue
		}
		item.Draft = draft
		key := nameKey(item.Draft.Name)
		item.ExistingID = existing[key]
		if _, repeated := seen[key]; repeated && item.ExistingID == "" {
			item.Error = "导入配置包含重复名称"
		}
		seen[key] = struct{}{}
	}
	return items, nil
}

// pastedServer 是常见 MCP 配置文件的受支持字段。
type pastedServer struct {
	// Type 声明传输，省略时根据 URL 和程序字段判断。
	Type string
	// URL 是远程 Streamable HTTP 地址。
	URL string
	// Command 是本机程序路径或命令名。
	Command string
	// Args 为分隔后的程序参数。
	Args []string
	// Headers 是远程凭据字段。
	Headers map[string]string
	// Env 是本地程序的变量配置。
	Env map[string]string
}

// parseJSON 接受 mcpServers 包装或单个对象，逐条给出失败原因。
func parseJSON(input string) ([]ImportItem, error) {
	var outer map[string]json.RawMessage
	if err := json.Unmarshal([]byte(input), &outer); err != nil {
		return nil, fmt.Errorf("%w：JSON 格式无效", ErrInput)
	}
	if wrapped, ok := outer["mcpServers"]; ok {
		var entries map[string]json.RawMessage
		if err := json.Unmarshal(wrapped, &entries); err != nil || len(entries) == 0 || len(entries) > 30 {
			return nil, fmt.Errorf("%w：mcpServers 须包含 1 至 30 个服务器", ErrInput)
		}
		keys := make([]string, 0, len(entries))
		for key := range entries {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		result := make([]ImportItem, 0, len(keys))
		for _, key := range keys {
			result = append(result, parseJSONItem(key, entries[key]))
		}
		return result, nil
	}
	var name string
	_ = json.Unmarshal(outer["name"], &name)
	return []ImportItem{parseJSONItem(name, json.RawMessage(input))}, nil
}

// parseJSONItem 转换单个外部条目，未知传输及无效字段留在预览中。
func parseJSONItem(name string, raw json.RawMessage) ImportItem {
	item := ImportItem{Draft: Draft{Config: Config{Name: name}}}
	var entry pastedServer
	if err := json.Unmarshal(raw, &entry); err != nil {
		item.Error = "服务器字段格式无效"
		return item
	}
	switch {
	case entry.URL != "" && entry.Command == "" && len(entry.Args) == 0 && len(entry.Env) == 0 &&
		(entry.Type == "" || entry.Type == "http" || entry.Type == string(HTTP)):
		item.Draft.Transport, item.Draft.URL, item.Draft.Secrets = HTTP, entry.URL, entry.Headers
		if name == "" {
			item.Draft.Name = urlName(entry.URL)
		}
	case entry.Command != "" && entry.URL == "" && len(entry.Headers) == 0 && (entry.Type == "" || entry.Type == string(Stdio)):
		item.Draft.Transport, item.Draft.Command, item.Draft.Args, item.Draft.Secrets = Stdio, entry.Command, entry.Args, entry.Env
		if name == "" {
			item.Draft.Name = programName(entry.Command)
		}
	default:
		item.Error = "请选择一种受支持的远程地址或本地启动命令"
	}
	return item
}

// parseCommand 读取 URL、普通本地命令或常用的 Claude/Codex MCP 添加语法。
func parseCommand(input string) (Draft, error) {
	draft := Draft{}
	if strings.HasPrefix(input, "https://") || strings.HasPrefix(input, "http://") {
		draft.Config = Config{Name: urlName(input), Transport: HTTP, URL: input}
		return draft, nil
	}
	args, err := words(input)
	if err != nil || len(args) == 0 {
		return draft, fmt.Errorf("%w：请检查命令引号或换行", ErrInput)
	}
	if len(args) >= 3 && (args[0] == "claude" || args[0] == "codex") && args[1] == "mcp" && args[2] == "add" {
		return parseCLI(args[3:])
	}
	draft.Config = Config{Name: programName(args[0]), Transport: Stdio, Command: args[0], Args: args[1:]}
	return draft, nil
}

// parseCLI 读取添加命令中的名称、URL、传输及明确的头/环境变量配置。
func parseCLI(args []string) (Draft, error) {
	d := Draft{Secrets: make(map[string]string)}
	var declared string
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(positional) > 1 && d.URL == "" && declared != "http" && declared != string(HTTP) && !strings.HasPrefix(positional[1], "https://") && !strings.HasPrefix(positional[1], "http://") {
			positional = append(positional, args[i:]...)
			break
		}
		switch arg {
		case "--url", "--transport", "-t", "--env", "-e", "--header", "-H", "--scope", "-s":
			i++
			if i == len(args) {
				return d, fmt.Errorf("%w：添加命令缺少选项值", ErrInput)
			}
			value := args[i]
			switch arg {
			case "--url":
				d.URL = value
			case "--transport", "-t":
				declared = value
			case "--scope", "-s": // CLI 的写入范围与工作台无关。
			case "--env", "-e", "--header", "-H":
				delimiter := "="
				if arg == "--header" || arg == "-H" {
					delimiter = ":"
				}
				key, secret, ok := strings.Cut(value, delimiter)
				if !ok {
					return d, fmt.Errorf("%w：凭据选项格式无效", ErrInput)
				}
				d.Secrets[strings.TrimSpace(key)] = strings.TrimSpace(secret)
			}
		default:
			if strings.HasPrefix(arg, "-") {
				return d, fmt.Errorf("%w：该 CLI 选项暂不支持", ErrInput)
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) == 0 {
		return d, fmt.Errorf("%w：添加命令没有服务器名称", ErrInput)
	}
	d.Name = positional[0]
	positional = positional[1:]
	if d.URL == "" && len(positional) == 1 && (declared == "http" || strings.HasPrefix(positional[0], "https://") || strings.HasPrefix(positional[0], "http://")) {
		d.URL, positional = positional[0], nil
	}
	switch {
	case d.URL != "" && len(positional) == 0 && (declared == "" || declared == "http" || declared == string(HTTP)):
		d.Transport = HTTP
	case d.URL == "" && len(positional) > 0 && (declared == "" || declared == string(Stdio)):
		d.Transport, d.Command, d.Args = Stdio, positional[0], positional[1:]
	default:
		return d, fmt.Errorf("%w：添加命令缺少连接目标或传输不受支持", ErrInput)
	}
	return d, nil
}

// words 按空白和引号拆分命令，仅解开转义的空白或引号，保留 Windows 路径。
func words(value string) ([]string, error) {
	input := []rune(value)
	var result []string
	var word strings.Builder
	var quote rune
	started := false
	flush := func() {
		if started {
			result = append(result, word.String())
			word.Reset()
			started = false
		}
	}
	for i := 0; i < len(input); i++ {
		ch := input[i]
		switch {
		case ch == '\n' || ch == '\r' || ch == 0:
			return nil, ErrInput
		case ch == '\\' && quote != '\'' && i+1 < len(input) && (input[i+1] == '"' || (quote == 0 && unicode.IsSpace(input[i+1]) && input[i+1] != '\n' && input[i+1] != '\r')):
			i++
			word.WriteRune(input[i])
		case quote != 0 && ch == quote:
			quote = 0
		case quote == 0 && (ch == '"' || ch == '\''):
			quote = ch
		case quote == 0 && unicode.IsSpace(ch):
			flush()
			continue
		default:
			word.WriteRune(ch)
		}
		started = true
	}
	if quote != 0 {
		return nil, ErrInput
	}
	flush()
	return result, nil
}

// urlName 从远程主机得出默认名称，错误地址稍后统一校验。
func urlName(value string) string {
	u, err := url.Parse(value)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// programName 从可执行文件路径提取默认名称，兼容粘贴的 Windows 路径。
func programName(value string) string { return filepath.Base(strings.ReplaceAll(value, "\\", "/")) }
