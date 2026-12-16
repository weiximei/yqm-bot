// Package main 启动 yqm-bot 本地 Go 服务。
package main

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot/proactive"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/handoff"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/mcptools"
	"slices"

	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/desktopimport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/chatresources"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation/visualization"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/serverconfig"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/serviceruntime"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/browser"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/toolinstall"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/orchestration"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/profile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/usage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/comments"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

const (
	// defaultPort 是开发时本机 API 的默认端口。
	defaultPort = 8080
	// startupTimeout 限制数据库启动和迁移等待。
	startupTimeout = 10 * time.Second
	// desktopImportTimeout 为首次一致性备份和数据接续提供独立期限。
	desktopImportTimeout = 2 * time.Minute
	// shutdownTimeout 限制 HTTP 优雅停止等待。
	shutdownTimeout = 5 * time.Second
)

// main 解析本地启动参数，响应系统退出信号并报告启动失败。
func main() {
	if len(os.Args) == 2 && os.Args[1] == gateway.BridgeFlag {
		if gateway.Bridge() != nil {
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == terminal.HelperFlag {
		terminal.RunHelper(os.Args[2:], os.Stdin, os.Stdout)
		return
	}
	port := flag.Int("port", defaultPort, "首选本机 HTTP 端口（被占用或传 0 时由系统分配）")
	dataDir := flag.String("data-dir", "", "可选数据目录，默认使用用户主目录下的 .yqm-bot")
	webDir := flag.String("web-dir", "", "可选 Web 构建产物目录")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *port, *dataDir, *webDir); err != nil {
		log.Print(err)
		if errors.Is(err, serviceruntime.ErrDataDirInUse) {
			os.Exit(serviceruntime.DataDirInUseExitCode)
		}
		os.Exit(1)
	}
}

// run 独占数据目录、启动本机服务并公布实际端口。内部重启期间保持相同端口及目录锁。
func run(ctx context.Context, port int, dataDir string, webDir string) error {
	if port < 0 || port > 65535 {
		return errors.New("端口必须在 0 到 65535 之间")
	}
	if dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("定位用户主目录: %w", err)
		}
		dataDir = filepath.Join(home, ".yqm-bot")
	}
	lease, err := serviceruntime.Acquire(dataDir)
	if err != nil {
		return err
	}
	defer func() {
		if err := lease.Close(); err != nil {
			log.Printf("释放本机运行地址: %v", err)
		}
	}()
	listener, err := serviceruntime.Listen(port)
	if err != nil {
		return fmt.Errorf("监听本机端口: %w", err)
	}
	defer listener.Close()
	if err := lease.Publish(listener); err != nil {
		return fmt.Errorf("记录本机服务端口: %w", err)
	}
	control, err := lease.PublishControl()
	if err != nil {
		return fmt.Errorf("发布桌面服务关闭凭据: %w", err)
	}
	ctx, shutdown := context.WithCancel(ctx)
	defer shutdown()
	if actual := listener.Addr().(*net.TCPAddr).Port; port != 0 && actual != port {
		log.Printf("本机端口 %d 不可用，已改用 %d", port, actual)
	}
	for ctx.Err() == nil {
		if err := listener.SetDeadline(time.Time{}); err != nil {
			return err
		}
		cycle, cancel := context.WithCancel(ctx)
		var requested atomic.Bool
		err = runCycle(cycle, &cycleListener{TCPListener: listener}, lease.Directory(), webDir, control, shutdown, func() {
			requested.Store(true)
			cancel()
		})
		cancel()
		if err != nil || !requested.Load() {
			return err
		}
	}
	return nil
}

// cycleListener 让单轮 HTTP 服务停止接收连接，同时由 run 保留端口所有权。
type cycleListener struct {
	// TCPListener 由外层生命周期持有，同一时间只有一轮使用它。
	*net.TCPListener
	// close 保证单轮重复关闭不会改变后续实例的监听状态。
	close sync.Once
}

// Close 中断当前 Accept；外层等待本轮结束后会重置 Deadline。
func (listener *cycleListener) Close() error {
	var err error
	listener.close.Do(func() { err = listener.SetDeadline(time.Now()) })
	return err
}

// runCycle 管理单轮 HTTP、后台任务、原生进程和 SQLite。dataDir 已解析为实际目录，shutdown 结束整个服务进程。
func runCycle(ctx context.Context, listener net.Listener, dataDir, webDir, control string, shutdown, restart func()) error {
	var assets fs.FS
	if webDir != "" {
		root, err := os.OpenRoot(webDir)
		if err != nil {
			return fmt.Errorf("打开 Web 构建目录: %w", err)
		}
		defer root.Close()
		assets = root.FS()
		if index, err := fs.Stat(assets, "index.html"); err != nil || !index.Mode().IsRegular() {
			return errors.New("Web 构建目录缺少 index.html")
		}
	}

	startCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	db, err := sqlite.Open(startCtx, dataDir)
	cancel()
	if err != nil {
		return err
	}
	directoryHash := sha256.Sum256([]byte(dataDir))
	library := catalog.New(db)
	historyService := history.New(db)
	importer := desktopimport.New(db)
	importCtx, cancelImport := context.WithTimeout(ctx, desktopImportTimeout)
	count, err := importer.ImportDesktop(importCtx, dataDir)
	if err != nil {
		cancelImport()
		return errors.Join(err, db.Close())
	}
	if count > 0 {
		log.Printf("已接续 %d 条 Desktop Bot 数据（包含软删除记录）", count)
	}
	threads, err := importer.ImportDesktopHistory(importCtx, dataDir, count > 0)
	cancelImport()
	if err != nil {
		return errors.Join(err, db.Close())
	}
	if threads > 0 {
		log.Printf("已接续 %d 个 Desktop Bot 会话及其消息", threads)
	}
	releases := toolrelease.New(dataDir)
	model, err := adapter.FromEnvironment(releases.Active(ai.ProviderCodex))
	if err != nil {
		return errors.Join(err, db.Close())
	}

	adapters := map[ai.Provider]ai.Model{
		ai.ProviderClaude:   adapter.ClaudeFromEnvironment(releases.Active(ai.ProviderClaude)),
		ai.ProviderGoogle:   adapter.AntigravityACPFromEnvironment(releases.Active(ai.ProviderGoogle)),
		ai.ProviderExternal: adapter.ExternalACPFromEnvironment(releases.Active(ai.ProviderExternal)),
	}
	model = adapter.WithACPStateDirectory(model, dataDir)
	for provider, connected := range adapters {
		adapters[provider] = adapter.WithACPStateDirectory(connected, dataDir)
	}
	budget := conversation.NewBudget()
	installations := toolinstall.New(budget)
	settings := serverconfig.Load(dataDir)
	profiles := aiprofile.NewConfigured(db, dataDir, releases, settings.Backend)
	adapters[ai.ProviderCodex] = model
	aiRuntime := aiprofile.NewRuntime(profiles, adapters, budget)
	chat := botchat.NewWithRuntime(botchat.NewChatRepository(db), aiRuntime)
	mcpService := mcpservers.New(db, dataDir)
	if err := mcpService.Gate.Recover(ctx); err != nil {
		return errors.Join(err, db.Close())
	}
	skillLibrary := skills.New(dataDir)
	visualizations := visualization.New(dataDir)
	resources := chatresources.New(mcpService, skillLibrary, visualizations)
	resources.Memory = memory.New(db, dataDir, aiRuntime)
	resources.Center, err = center.New(ctx, db, skillLibrary)
	if err != nil {
		return errors.Join(err, db.Close())
	}
	chat.SetChatResources(resources)
	testFiles := projectfs.New(dataDir)
	testRunners, err := testingworkbench.NewRunnerFactory(testingworkbench.RunnerPlaywright,
		map[testingworkbench.RunnerKind]testingworkbench.RunnerBuilder{
			testingworkbench.RunnerPlaywright: func() testingworkbench.Runner { return browser.New(testFiles, webDir, dataDir) },
		})
	var testingService *testingworkbench.Service
	if err == nil {
		testingService, err = testingworkbench.New(ctx, testingworkbench.NewRepository(db), testFiles, testRunners, func(ctx context.Context, connection string) (ai.Model, error) {
			resolved, err := aiRuntime.Resolve(ctx, db, aiprofile.ParseSelection(connection), ai.AccessRestricted)
			return resolved.Model, err
		}, aiRuntime.Budget())
	}
	if err != nil {
		installations.Close()
		profiles.Terminals().Close()
		chat.CloseToolAuth()
		return errors.Join(err, db.Close())
	}
	testingService.AuthorizeTool = mcpService.Authorized
	if pack, e := mcptools.Package(testingService); e != nil {
		log.Printf("内置测试资源不可用：%v", e)
	} else if e = builtin.Register(ctx, []builtin.Package{pack}, mcpService, resources.Center); e != nil {
		log.Printf("内置能力登记失败：%v", e)
	}
	daily := proactive.New(db, aiRuntime)
	var stopDaily func()
	stopLearning := resources.Memory.StartLearning(ctx)
	compactionCtx, stopCompaction := context.WithCancel(ctx)
	compactionDone := make(chan struct{})
	go func() {
		defer close(compactionDone)
		chat.RunContextCompaction(compactionCtx)
	}()
	streams := conversation.NewTurnStreams(ctx)
	mcpCtx, stopMCPChecks := context.WithCancel(ctx)
	mcpChecksDone := mcpService.StartStartupChecks(mcpCtx)
	// 关闭 SQLite 前等待启动检查退出、对话终态提交和后台摘要释放查询。
	var engine *orchestration.Service
	closeDatabase := func() error {
		if stopDaily != nil {
			stopDaily()
		}
		stopLearning()
		stopMCPChecks()
		<-mcpChecksDone
		if engine != nil {
			engine.Close()
		}
		streams.Close()
		mcpService.Gate.Close()
		testingService.Close()
		stopCompaction()
		<-compactionDone
		installations.Close()
		releases.CloseTerminalPreparation()
		profiles.Terminals().Close()
		chat.CloseToolAuth()
		return db.Close()
	}
	mainBot, err := mainbot.New(ctx, mainbot.NewRepository(db), library, budget, func(ctx context.Context, choice *mainbot.ModelSelection) (aiprofile.Resolved, error) {
		selected := aiprofile.Selection{}
		if choice != nil {
			selected = choice.Selection
		}
		resolved, err := aiRuntime.Resolve(ctx, db, selected, ai.AccessRestricted)
		if err != nil || choice == nil {
			return resolved, err
		}
		if !ai.ValidModelID(resolved.Model.Mode(), choice.Preferences.Model) {
			return aiprofile.Resolved{}, ai.ErrUnsupportedOption
		}
		resolved.Model, err = aiRuntime.ApplyPreferences(resolved.Model, choice.Preferences)
		return resolved, err
	})
	if err != nil {
		return errors.Join(err, closeDatabase())
	}
	mainBot.Memory = resources.Memory
	agents := agent.NewWithRuntime(agent.NewRepository(db), aiRuntime)
	agents.SetChatResources(resources)
	mcpService.SkillAvailable = resources.Center.AvailableFor
	mcpService.Requirements = resources.Center.Requirements
	mcpService.Impact = resources.Center.DependenciesFor
	resources.Center.ValidMCP = mcpService.ValidDependency
	resources.Center.HasMCP = func(ctx context.Context, t contract.Target, name string) bool {
		actual, err := mcpService.Target(ctx, t)
		if err != nil {
			return false
		}
		entries, err := mcpService.Catalog(ctx, actual)
		if err != nil {
			return false
		}
		for _, e := range entries {
			if e.Reason == "" && slices.Contains(chatresources.Keys(&policy.Selection{Items: []policy.Item{e.Item}})[e.Member], name) {
				return true
			}
		}
		return false
	}
	resources.Center.ResolveTarget = func(ctx context.Context, t contract.Target) (contract.Target, error) {
		if !t.Agent {
			return chat.SkillTarget(ctx, t)
		}
		session, err := agents.Session(ctx, t.Owner)
		if err != nil || session.Archived || session.Kind != conversation.AgentSessionChat || t.Member != "" || t.Conversation != "" && t.Conversation != t.Owner {
			return contract.Target{}, conversation.ErrInput
		}
		t.Conversation, t.Workspace, t.Connection = t.Owner, session.WorkspaceID, session.ConnectionID
		if t.Connection == "" {
			t.Connection = string(session.Provider)
		}
		return t, nil
	}
	mcpService.Target = func(ctx context.Context, t contract.Target) (contract.Target, error) {
		if !t.Agent {
			return chat.MCPTarget(ctx, t)
		}
		return resources.Center.ResolveTarget(ctx, t)
	}
	projects := workspace.New(db)
	git := gittool.New(ctx)
	defer git.Close()
	chat.SetTestingCollector(testingCollector(testingService, testingworkbench.Bot))
	agents.SetTestingCollector(testingCollector(testingService, testingworkbench.Agent))
	agents.SetTerminalTestingCollector(func(ctx context.Context, session, messageID, text string, submitted time.Time, prior []ai.Text) {
		if err := testingService.CaptureTerminal(ctx, session, messageID, text, submitted, prior); err != nil {
			log.Printf("AI 测试终端采集失败: %v", err)
		}
	})
	engine, err = orchestration.New(ctx, dialogue.New(db, mainbot.Project), mainbot.NewRepository(db), mainBot, library, historyService, chat, agents, streams)
	if err != nil {
		return errors.Join(err, closeDatabase())
	}
	// 只使用实际群成员和会话解析出的工具授权，个人授权不自动扩展到群。
	testingService.ConnectHandoffs(engine, func(ctx context.Context, r handoff.Record) bool {
		if len(r.Jobs) < 2 {
			return false
		}
		view, err := mcpService.Preview(ctx, contract.Target{Owner: r.Group, Conversation: r.Session}, []string{r.Jobs[0].Member, r.Jobs[1].Member})
		if err != nil {
			return false
		}
		for _, e := range view.Entries {
			if e.Member == r.Jobs[1].Member && e.PackageID == "yqm-testing" && e.Reason == "" && slices.Contains(e.Tools, string(mcptools.ProjectGet)) && slices.Contains(e.Tools, string(mcptools.Preview)) {
				return true
			}
		}
		return false
	})
	daily.OnPublished = engine.NotifyMessages
	stopDaily = daily.Start(ctx)
	server := &http.Server{
		Handler: httpapi.New(listener.Addr().String(), db.PingContext, assets, httpapi.Services{
			Streams: streams, Engine: engine, MainBot: mainBot, Testing: testingService, Library: library, History: historyService, Chat: chat, Agents: agents,
			Workspaces: projects, Git: git, ReviewComments: comments.New(db, projects, git, agents), DataDir: dataDir, PersonalProfile: profile.New(db), Usage: usage.New(db),
			Daily: daily, Memory: resources.Memory, MCPServers: mcpService, Skills: skillLibrary, Visualizations: visualizations,
			Budget: budget, Releases: releases, Installations: installations, ServerConfig: settings, Restart: restart,
			DesktopDataID:  hex.EncodeToString(directoryHash[:]),
			DesktopControl: control, Shutdown: shutdown,
		}),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	log.Printf("%s 已就绪 http://%s", brand.Name(), listener.Addr())

	select {
	case err := <-serveErr:
		return errors.Join(err, closeDatabase())
	case <-ctx.Done():
		stopCtx, stop := context.WithTimeout(context.Background(), shutdownTimeout)
		defer stop()
		var err error
		if shutdownErr := server.Shutdown(stopCtx); shutdownErr != nil {
			log.Printf("本机服务关闭等待超时，关闭剩余 HTTP 连接: %v", shutdownErr)
			err = server.Close()
		}
		if serveFailure := <-serveErr; !errors.Is(serveFailure, http.ErrServerClosed) {
			err = errors.Join(err, serveFailure)
		}
		return errors.Join(err, closeDatabase())
	}
}

// testingCollector 将已持久化的用户输入交给测试域，并为运行候选提供工作台回复。
func testingCollector(service *testingworkbench.Service, kind testingworkbench.SourceKind) conversation.TestingCollector {
	return func(ctx context.Context, session, id, text string, prior []ai.Text) string {
		ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		handled, err := service.CaptureChat(ctx, kind, session, id, text, prior)
		if err != nil {
			log.Printf("AI 测试会话消息登记失败: %v", err)
			if handled {
				return "暂时无法登记测试请求，请重新发送。"
			}
		}
		if handled {
			return "测试请求已交给 AI 测试工作台。请在这条消息下查看预览，再确认运行。"
		}
		return ""
	}
}
