// Package menubar 管理 macOS 菜单栏任务面板的只读快照和工作台定位。
package menubar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/localservice"
)

// DestinationKind 是原生入口可以打开的工作台目标。
type DestinationKind string

const (
	// Workbench 恢复或聚焦主窗口。
	Workbench DestinationKind = ""
	// Settings 打开已有公共设置。
	Settings DestinationKind = "settings"
	// Bot 打开已持久化的 Bot 会话。
	Bot DestinationKind = "bot"
	// Agent 打开已持久化的 Agent 会话。
	Agent DestinationKind = "agent"
	// Testing 打开已有测试运行报告。
	Testing DestinationKind = "testing"
)

// Destination 只携带可定位的稳定身份，没有命令或任意 URL。
type Destination struct {
	// Kind 是允许的工作台目标。
	Kind DestinationKind `json:"kind"`
	// ID 是 Agent、测试 UUID 或 Bot 会话键，设置及主窗口留空。
	ID string `json:"id,omitempty"`
	// Owner 是 Bot 或测试项目 UUID，其余目标留空。
	Owner string `json:"owner,omitempty"`
}

// taskState 是本机服务提供的稳定任务阶段。
type taskState string

const (
	// waitingPermission 等待一次性授权。
	waitingPermission taskState = "permission"
	// waitingInput 等待用户答复或手动步骤。
	waitingInput taskState = "input"
	// running 正在执行。
	running taskState = "running"
	// queued 已受理、尚未开始。
	queued taskState = "queued"
	// done 已成功。
	done taskState = "done"
	// failed 已失败。
	failed taskState = "failed"
	// stopped 已取消或中断。
	stopped taskState = "stopped"
)

// taskBrand 选择面板已提供原素材的来源。其他身份仍使用通用缩写。
type taskBrand string

const (
	// brandCodex 对应 Codex 模型品牌。
	brandCodex taskBrand = "codex"
	// brandClaude 对应 Claude Code 模型品牌。
	brandClaude taskBrand = "claude"
	// brandResearch 对应研究助手头像。
	brandResearch taskBrand = "research"
)

// task 是 Desktop 状态接口的有限摘要。
type task struct {
	// Source 是会话所属工作台。
	Source DestinationKind `json:"source"`
	// State 决定在面板中的优先级、文案和颜色。
	State taskState `json:"state"`
	// ID 是 Bot 复合会话键，或 Agent 会话、测试报告的 UUID。
	ID string `json:"id"`
	// Owner 是 Bot 或测试项目 UUID。
	Owner string `json:"owner"`
	// Key 区分同一会话的不同任务。
	Key string `json:"key"`
	// Title 是已由服务限制长度的任务名。
	Title string `json:"title"`
	// Detail 是可选的 Bot 或环境名。
	Detail string `json:"detail"`
	// Brand 是已有头像或模型品牌。
	Brand taskBrand `json:"brand"`
	// Updated 是任务最后一次活动的 Unix 毫秒。
	Updated int64 `json:"updated"`
	// Steps 和 Completed 是计划及已结算步骤数。
	Steps     int `json:"steps"`
	Completed int `json:"completed"`
}

// identityPattern 允许 Go Server 使用的标准 UUID v4。
var identityPattern = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

// ordinalPattern 匹配旧桌面迁移及首次发送使用的会话序号。
var ordinalPattern = regexp.MustCompile(`^[0-9]{1,19}$`)

// errFeedUnsupported 表示当前已连接的服务版本还没有菜单栏摘要能力。
var errFeedUnsupported = errors.New("当前本机服务不支持任务摘要")

// feedClient 只允许直接访问回环地址，禁止跟随重定向。
var feedClient = &http.Client{
	Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// readTasks 验证服务身份、读取数据并过滤无法识别的旧版或损坏项。
func readTasks(ctx context.Context, opts localservice.Options) ([]task, error) {
	server, err := localservice.Check(ctx, opts.Port, opts.DataDir)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.Origin+"/api/v1/desktop/tasks", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Yqm-Desktop-Data-Id", server.DataID)
	res, err := feedClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errFeedUnsupported
	}
	if res.StatusCode != http.StatusOK || res.Header.Get("X-Yqm-Desktop-Data-Id") != server.DataID {
		return nil, fmt.Errorf("任务状态暂不可用（HTTP %d）", res.StatusCode)
	}
	var rows []task
	decoder := json.NewDecoder(io.LimitReader(res.Body, 256<<10))
	if err := decoder.Decode(&rows); err != nil {
		return nil, err
	}
	if decoder.Decode(new(any)) != io.EOF || rows == nil || len(rows) > 96 {
		return nil, errors.New("无效的任务状态响应")
	}
	items := rows[:0]
	for _, item := range rows {
		if item.valid() {
			items = append(items, item)
		}
	}
	return items, nil
}

// valid 只让可定位的真实身份和已知阶段进入面板。
func (t task) valid() bool {
	if t.Key == "" || t.Completed < 0 || t.Steps < 0 {
		return false
	}
	switch t.Source {
	case Bot:
		if !botThread(t.Owner, t.ID) {
			return false
		}
	case Testing:
		if !identityPattern.MatchString(t.Owner) || !identityPattern.MatchString(t.ID) {
			return false
		}
	case Agent:
		if !identityPattern.MatchString(t.ID) {
			return false
		}
	default:
		return false
	}
	switch t.State {
	case waitingPermission, waitingInput, running, queued, done, failed, stopped:
		return true
	default:
		return false
	}
}

// botThread 核对旧 Desktop 序号会话和 Web 新建会话键归属于指定 Bot。
func botThread(owner, id string) bool {
	if !identityPattern.MatchString(owner) {
		return false
	}
	key, found := strings.CutPrefix(id, owner+":")
	if !found {
		return false
	}
	if value, web := strings.CutPrefix(key, "web:"); web {
		return identityPattern.MatchString(value)
	}
	return ordinalPattern.MatchString(key)
}
