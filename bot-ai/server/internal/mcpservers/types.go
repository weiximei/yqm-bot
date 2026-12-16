// Package mcpservers 管理本机 MCP 设置、配置预览与用户主动发起的连接检查。
package mcpservers

import (
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"net"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Transport 是 MCP 连接的固定协议值。
type Transport string

const (
	// Builtin 使用本机已登记的只读处理器。
	Builtin Transport = "builtin"
	// HTTP 通过 Streamable HTTP 进行 MCP 协议连接。
	HTTP Transport = "streamable-http"
	// Stdio 通过本机启动程序的标准输入输出连接。
	Stdio Transport = "stdio"
)

// State 是最近一次协议检查结果。缺少记录表示未检查。
type State string

const (
	// Available 表示握手与适用的工具清单读取完成。
	Available State = "available"
	// NeedsAuth 表示上游拒绝访问，用户可填写凭据后重试。
	NeedsAuth State = "needs-auth"
	// Unavailable 表示连接、协议初始化或列举工具失败。
	Unavailable State = "unavailable"
)

// Scope 是配置中保存的使用范围，ID 由设置选项提供。
type Scope struct {
	// DisabledConnections 保存用户明确排除的 AI 连接 ID。
	DisabledConnections []string `json:"disabledConnections"`
	// WorkspaceIDs 在 FutureWorkspaces 为真时是排除项，否则是选中项。
	WorkspaceIDs []string `json:"workspaceIds"`
	// FutureWorkspaces 表示覆盖以后新增的工作空间及独立对话。
	FutureWorkspaces bool `json:"futureWorkspaces"`
}

// Config 是可公开读回的设置，传输不适用的字段留空。
type Config struct {
	// Name 是用户可见显示名，忽略大小写去重。
	Name string `json:"name"`
	// CatalogID 是随应用发布的目录 ID，手动添加时为空。
	CatalogID string `json:"catalogId,omitempty"`
	// Transport 是连接方式。
	Transport Transport `json:"transport"`
	// URL 是远程 MCP 地址，禁止 URL 内置认证。
	URL string `json:"url,omitempty"`
	// Command 是要启动的单个可执行文件，不经 shell 解析。
	Command string `json:"command,omitempty"`
	// Args 是按原顺序直接传给程序的参数。
	Args []string `json:"args,omitempty"`
	// Scope 保存 AI 连接与工作空间偏好。
	Scope Scope `json:"scope"`
}

// Draft 是待校验的写入内容。秘密值只通过写接口传递。
type Draft struct {
	Config
	// Secrets 是认证头或变量。nil 保留旧值，空对象移除旧值。
	Secrets map[string]string `json:"secrets,omitempty"`
}

// Check 是可公开的最近检查摘要。
type Check struct {
	// PackageID 是内置服务的逻辑身份。
	PackageID string `json:"packageId,omitempty"`
	// PackageVersion 是当前二进制携带的版本。
	PackageVersion string `json:"packageVersion,omitempty"`
	// PackageDigest 用于识别包更新。
	PackageDigest string `json:"packageDigest,omitempty"`
	// Approval 列出必须逐次批准的内置操作。
	Approval []string `json:"approval,omitempty"`
	// Descriptions 为官方工具说明，外部声明不直接渲染。
	Descriptions map[string]string `json:"descriptions,omitempty"`
	// Digests 保存成功检查的声明摘要，缺失时需要重新检查。
	Digests map[string]string `json:"digests,omitempty"`
	// Truncated 表示只列出前 200 项。
	Truncated bool `json:"truncated,omitempty"`
	// Program 固定 stdio 检查时的真实路径，HTTP 为空。
	Program string `json:"program,omitempty"`
	// State 是连接诊断枚举。
	State State `json:"state"`
	// Time 是检查结束时的 Unix 毫秒。
	Time int64 `json:"time"`
	// Tools 是已读取的工具名称，最多 200 个。
	Tools []string `json:"tools"`
	// Message 是无秘密值的诊断。
	Message string `json:"message,omitempty"`
}

// Server 是单个服务器的读模型。
type Server struct {
	// Rules 独立于普通配置更新，只接受专用策略接口。
	Rules policy.Rules `json:"rules,omitempty"`
	Config
	// ID 是服务端分配的稳定 UUID。
	ID string `json:"id"`
	// Revision 是配置乐观锁，创建后为 1。
	Revision int64 `json:"revision"`
	// Enabled 是公共设置里的服务器开关。
	Enabled bool `json:"enabled"`
	// SecretNames 只显示已保存的凭据键，不返回值。
	SecretNames []string `json:"secretNames"`
	// Check 是本次配置对应的检查摘要，缺省时待检查。
	Check *Check `json:"check,omitempty"`
}

// ImportItem 是一次解析的逐项草稿或诊断。
type ImportItem struct {
	// Draft 是预览及编辑使用的配置，凭据还未持久化。
	Draft Draft `json:"draft"`
	// Error 是单项配置错误，可与其他成功项同时返回。
	Error string `json:"error,omitempty"`
	// ExistingID 是同名记录，前端可打开现有设置。
	ExistingID string `json:"existingId,omitempty"`
}

var (
	// ErrInput 表示参数未通过业务校验。
	ErrInput = errors.New("MCP 配置无效")
	// ErrConflict 表示名称已占用或配置已被修改。
	ErrConflict = errors.New("MCP 配置已存在或有变更，请刷新后重试")
	// ErrMissing 表示目标服务器不存在。
	ErrMissing = errors.New("MCP 服务器不存在")
	// ErrBusy 表示同一条目正在检查或已达到并发上限。
	ErrBusy = errors.New("已有 MCP 连接正在检查，请稍后重试")
	// envName 匹配跨平台的环境变量名称。
	envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// headerName 匹配 RFC HTTP 字段名允许的字符。
	headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
	// secretArg 匹配应放入凭据字段的常见明文授权参数。
	secretArg = regexp.MustCompile(`(?i)^(?:--?(?:token|secret|password|api[-_]?key|authorization)(?:=|$)|authorization:|bearer\s)`)
)

// endpoint 校验可用传输地址。明文 HTTP 只允许显式的本机回环地址。
func endpoint(value string) (*url.URL, bool) {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil, false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, false
	}
	for key := range query {
		key = strings.ToLower(key)
		if strings.Contains(key, "token") || strings.Contains(key, "secret") ||
			strings.Contains(key, "password") || strings.Contains(key, "auth") ||
			strings.Contains(strings.ReplaceAll(strings.ReplaceAll(key, "-", ""), "_", ""), "apikey") || key == "key" {
			return nil, false
		}
	}
	ip := net.ParseIP(u.Hostname())
	local := strings.EqualFold(u.Hostname(), "localhost") || (ip != nil && ip.IsLoopback())
	return u, u.Scheme == "https" || (u.Scheme == "http" && local)
}

// normalize 统一表示并校验可保存的草稿。错误只含字段说明。
func normalize(d Draft) (Draft, error) {
	d.Name, d.URL, d.Command = strings.TrimSpace(d.Name), strings.TrimSpace(d.URL), strings.TrimSpace(d.Command)
	invalid := func(message string) (Draft, error) { return d, fmt.Errorf("%w：%s", ErrInput, message) }
	if d.Name == "" || utf8.RuneCountInString(d.Name) > 80 || strings.ContainsAny(d.Name, "\x00\r\n") || len(d.CatalogID) > 80 {
		return invalid("服务器名称须为 1 至 80 个字符")
	}
	switch d.Transport {
	case HTTP:
		if _, ok := endpoint(d.URL); !ok || len(d.URL) > 2048 || d.Command != "" || len(d.Args) != 0 {
			return invalid("请填写 HTTPS 或本机 HTTP 地址，凭据请单独填写")
		}
	case Stdio:
		if d.Command == "" || d.URL != "" || len(d.Command) > 1024 || strings.ContainsAny(d.Command, "\x00\r\n") || len(d.Args) > 64 {
			return invalid("请填写单个本地程序及结构化参数")
		}
		for _, arg := range d.Args {
			if len(arg) > 4096 || strings.ContainsRune(arg, 0) || secretArg.MatchString(arg) {
				return invalid("启动参数无效，令牌等凭据请放在环境变量")
			}
		}
	default:
		return invalid("请选择受支持的连接方式")
	}
	if len(d.Secrets) > 20 || len(d.Scope.DisabledConnections) > 200 || len(d.Scope.WorkspaceIDs) > 200 {
		return invalid("凭据或使用范围条目过多")
	}
	for key, value := range d.Secrets {
		if len(key) > 128 || len(value) > 8192 || strings.ContainsAny(value, "\x00\r\n") {
			return invalid("凭据键和值的格式不受支持")
		}
		switch d.Transport {
		case HTTP:
			canonical := textproto.CanonicalMIMEHeaderKey(key)
			switch canonical {
			case "Accept", "Content-Type", "Host", "Connection", "Transfer-Encoding", "Content-Length", "Proxy-Authorization", "Mcp-Session-Id", "Mcp-Protocol-Version", "Origin":
				return invalid("认证头不得覆盖传输字段")
			}
			if !headerName.MatchString(key) {
				return invalid("请填写有效的 HTTP 认证头名称")
			}
		case Stdio:
			if !envName.MatchString(key) {
				return invalid("请填写有效的环境变量名称")
			}
		}
	}
	return d, nil
}
