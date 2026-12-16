// Package httpapi 装配本地工作台的 HTTP 通道和前端资源入口。
package httpapi

import (
	"context"
	"encoding/json"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot/proactive"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/memoryroutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"io"
	"io/fs"
	"net/http"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation/visualization"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/agentroutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/airoutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/botroutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/desktoproutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/mcproutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/skillroutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/testingroutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/visualizationroutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/workbenchroutes"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/serverconfig"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/authoring"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/toolinstall"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/orchestration"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/profile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/usage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/comments"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

// status 是健康接口对外传输的稳定状态。
type status string

const (
	// ready 表示数据库可接受连接检查。
	ready status = "ready"
	// unavailable 表示数据库当前无法接受连接检查。
	unavailable status = "unavailable"
	// missing 表示该 API 路径不存在。
	missing status = "not_found"
)

// statusResponse 是健康接口与未知 API 的最小响应对象。
type statusResponse struct {
	// Status 表示服务就绪状态或 API 路径状态。
	Status status `json:"status"`
}

// statusTimeout 限制单次健康探测等待数据库的时间。
const statusTimeout = 2 * time.Second

// desktopWebAvailability 是健康响应中固定的 Web 资源提供能力。
type desktopWebAvailability string

const (
	// desktopWebServed 表示页面与 API 由同一个服务提供。
	desktopWebServed desktopWebAvailability = "served"
	// desktopWebAbsent 表示服务只提供 API。
	desktopWebAbsent desktopWebAvailability = "absent"
)

// Services 是根命令装配的工作台业务与后台运行时。
type Services struct {
	// Daily 每日主动消息，可选装配。
	Daily *proactive.Service
	// Memory 维护本机用户独立保存的记忆。
	Memory *memory.Service
	// MainBot 提供本机置顶会话及任务派发。
	MainBot *mainbot.Service
	// Engine 统一受理所有新任务及原对话控制。
	Engine *orchestration.Service
	// Visualizations 提供历史回复中的交互式 HTML 快照。
	Visualizations *visualization.Store
	// Streams 使已受理的对话轮次独立于浏览器网络连接。
	Streams *conversation.TurnStreams
	// Testing 提供测试资产、浏览器执行及开发任务。
	Testing *testingworkbench.Service
	// Library 提供 Bot 配置目录、选择和未读状态。
	Library *catalog.Service
	// History 提供 Bot 会话列表、消息与归档定位。
	History *history.Service
	// Chat 提供 Bot 对话与已配置的模型策略。
	Chat *botchat.ChatService
	// Agents 提供 Agent 会话和独立任务。
	Agents *agent.Service
	// Workspaces 提供本机项目目录浏览和登记。
	Workspaces *workspace.Service
	// ReviewComments 提供可跨工作台读取的逐行批注和原会话交接。
	ReviewComments *comments.Service
	// Git 提供公共设置和项目工作区共用的本机 Git 检查及安装。
	Git *gittool.Service
	// DataDir 是 Go 服务用户数据根，用于受管 Git 检出。
	DataDir string
	// PersonalProfile 提供本机个人资料读写。
	PersonalProfile *profile.Service
	// Usage 提供模型用量汇总和分页报表。
	Usage *usage.Service
	// Budget 提供共享运行额度及目录活动计数。
	Budget *conversation.Budget
	// Releases 提供固定工具的发布与安装入口。
	Releases *toolrelease.ToolReleases
	// Installations 提供后台安装状态，与 Releases 共用。
	Installations *toolinstall.ToolOperations
	// MCPServers 提供公共 MCP 配置和主动检查。
	MCPServers *mcpservers.Service
	// Skills 提供个人 Skill 文件库。
	Skills *skills.Library
	// ServerConfig 提供独立于数据库的本机配置。
	ServerConfig *serverconfig.Store
	// Restart 请求本轮停止服务并由命令入口重新初始化。
	Restart func()
	// DesktopDataID 是实际数据目录绝对路径的 SHA-256 十六进制摘要。
	// 空值表示当前服务没有提供 Desktop 实例复用信息。
	DesktopDataID string
	// DesktopControl 是进程级本机关闭凭据，仅由启动入口和当前用户运行文件传递。
	DesktopControl string
	// Shutdown 请求进程退出并走已有的会话、后台任务与 SQLite 关闭流程。
	Shutdown func()
}

// New 装配本机路由与静态资源。host 必须是监听地址的 host:port；assets 可为空。
// check 检查数据库连通性。HTTP Handler 不持有任何服务或文件系统的生命周期。
//
//	handler := httpapi.New(listener.Addr().String(), db.PingContext, nil, services)
//	server := &http.Server{Handler: handler}
func New(host string, check func(context.Context) error, assets fs.FS, services Services) http.Handler {
	mux := http.NewServeMux()
	desktoproutes.RegisterShutdown(mux, services.DesktopControl, services.Shutdown)
	if services.DesktopDataID != "" && services.Chat != nil && services.Agents != nil && services.Testing != nil {
		desktoproutes.RegisterTasks(mux, services.DesktopDataID, services.Chat.DesktopTasks, services.Agents.DesktopTasks, services.Testing.DesktopTasks)
	}
	memoryroutes.Register(mux, services.Memory)
	memoryroutes.RegisterDaily(mux, services.Daily)
	testingroutes.Register(mux, services.Testing)
	visualizationroutes.Register(mux, services.Visualizations)
	transport.RegisterTurnStreams(mux, services.Streams)
	botroutes.RegisterMainBot(mux, services.MainBot, services.Engine)
	workbenchroutes.RegisterDialogue(mux, services.Engine)
	botroutes.Register(mux, services.Library, services.History, services.Chat, services.Streams, services.Engine)
	var saveTerminalHistory terminalhistory.SaveHistory
	if services.Agents != nil {
		saveTerminalHistory = services.Agents.SaveTerminalHistory
	}
	airoutes.Register(mux, services.Chat, services.Releases, services.Installations, saveTerminalHistory)
	agentroutes.Register(mux, services.Agents, services.Streams, services.Engine)
	workbenchroutes.Register(mux, services.Workspaces, services.PersonalProfile, services.Usage, services.Budget, services.Testing)
	workbenchroutes.RegisterChatFiles(mux, services.Agents, services.Chat, services.Testing)
	workbenchroutes.RegisterGit(mux, services.Workspaces, services.Git)
	workbenchroutes.RegisterReviewComments(mux, services.ReviewComments, services.Agents, services.Chat, services.Streams)
	workbenchroutes.RegisterWorktreeReview(mux, services.Workspaces, services.Git, services.Budget, services.Agents)
	workbenchroutes.RegisterTaskWorktrees(mux, services.Workspaces, services.Git, services.DataDir, services.Budget, services.Agents)
	mcproutes.Register(mux, services.MCPServers)
	var skillModel authoring.StreamModel
	if services.Agents != nil {
		skillModel = services.Agents.StreamDraft
	}
	skillroutes.Register(mux, services.Skills, services.Streams, skillModel, services.Chat.SkillCenter())
	if services.ServerConfig != nil {
		registerServerSettings(mux, services.ServerConfig, services.Restart)
	}
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
		defer cancel()
		if err := check(ctx); err != nil {
			writeStatus(w, http.StatusServiceUnavailable, unavailable)
			return
		}
		if services.DesktopDataID != "" {
			w.Header().Set("X-Yqm-Desktop-Protocol", "yqm-workbench-v1")
			w.Header().Set("X-Yqm-Desktop-Data-Id", services.DesktopDataID)
			web := desktopWebServed
			if assets == nil {
				web = desktopWebAbsent
			}
			w.Header().Set("X-Yqm-Desktop-Web", string(web))
		}
		writeStatus(w, http.StatusOK, ready)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		// 同路径的非 GET/HEAD 请求应返回 405，保留协议语义。
		if r.URL.Path == "/api/v1/health" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "不支持此方法", http.StatusMethodNotAllowed)
			return
		}
		writeStatus(w, http.StatusNotFound, missing)
	})
	if assets != nil {
		files := http.FileServerFS(assets)
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				http.Error(w, "不支持此方法", http.StatusMethodNotAllowed)
				return
			}
			files.ServeHTTP(w, r)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "无效的本机 Host", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

// writeStatus 写入不可缓存的 JSON 健康响应；连接关闭时无需再尝试发送。
func writeStatus(w http.ResponseWriter, code int, value status) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	data, err := json.Marshal(statusResponse{Status: value})
	if err != nil {
		return
	}
	// 只包含一个字符串字段，Marshal 成功后仅剩下客户端连接写入。
	if _, err := io.WriteString(w, string(data)); err != nil {
		return
	}
}
