// Package browser 将受限测试计划发送给独立的 Playwright Chromium 进程。
package browser

import (
	"bufio"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// program 是固定浏览器适配器，不把用例文本当代码加载。
//
//go:embed runner.cjs
var program string

// launchProgram 是运行、环境检查和录制共用的浏览器选择与启动逻辑。
//
//go:embed launch.cjs
var launchProgram string

//go:embed recording.cjs
var recordingProgram string

//go:embed locator.cjs
var locatorProgram string

//go:embed actions.cjs
var actionProgram string

// artifactName 限定步序截图，只读取本轮报告登记的 PNG。
var artifactName = regexp.MustCompile(`^[0-9]{1,3}-[0-9]{1,3}(-diff)?\.png$`)

// downloadName 匹配由步骤坐标生成的下载证据索引。
var downloadName = regexp.MustCompile(`^[0-9]{1,3}-[0-9]{1,3}\.download$`)

// traceName 匹配独立浏览器上下文确认保存的 ZIP。
var traceName = regexp.MustCompile(`^trace-[0-9]{1,3}\.zip$`)

// Driver 提供独立浏览器会话和按运行隔离的产物。
type Driver struct {
	files      *projectfs.Store          // 共用项目存储，用于运行证据和上传夹具。
	module     string                    // 已安装 Playwright 包。
	cache      string                    // 工作台专用的 Chromium 安装目录，空值仅用部署缓存。
	cacheStamp []byte                    // 已装配 Playwright 清单的指纹，用来避开历史版本的修复缓存。
	cacheMu    sync.RWMutex              // 持有专用缓存的执行进程与安装互斥。
	sessionMu  sync.Mutex                // 保护本机会话秘密。
	sessions   map[loginScope]savedLogin // 有时限的同环境登录快照。
}

// New 从应用目录或受控部署路径定位 Playwright，并在数据根内定位专用安装目录。
// 找不到 Playwright 时保留工作台并在运行报告中提示。
//
//	driver := browser.New(projectfs.New(dataDir), webDir, dataDir)
func New(files *projectfs.Store, webDir, dataDir string) *Driver {
	var candidates []string
	if module := os.Getenv("YQM_TESTING_PLAYWRIGHT"); module != "" {
		candidates = []string{module}
	} else {
		candidates = []string{
			filepath.Join(filepath.Dir(filepath.Clean(webDir)), "node_modules", "playwright"),
			filepath.Join("bot-ai", "web", "node_modules", "playwright"),
			filepath.Join("..", "web", "node_modules", "playwright"),
			filepath.Join("node_modules", "playwright"),
		}
	}
	cache, _ := filepath.Abs(filepath.Join(dataDir, "testing", "browser-cache"))
	driver := &Driver{files: files, cache: cache, sessions: make(map[loginScope]savedLogin)}
	for _, candidate := range candidates {
		absolute, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if info, err := os.Stat(filepath.Join(absolute, "package.json")); err == nil && info.Mode().IsRegular() {
			driver.module = absolute
			if manifest, err := os.ReadFile(filepath.Join(absolute, "package.json")); err == nil {
				stamp := sha256.Sum256(manifest)
				driver.cacheStamp = stamp[:]
			}
			break
		}
	}
	return driver
}

// message 是浏览器执行器与 Go 的逐行 JSON 信封。
type message struct {
	Trace             *testingworkbench.TraceArtifact   `json:"trace"`            // 已收尾的本轮轨迹，可空。
	Step              *testingworkbench.StepResult      `json:"step"`             // 已确认的步骤结果，非步骤事件为空。
	Browser           *testingworkbench.BrowserRuntime  `json:"browser"`          // 正式运行开始结构化步骤前确认的实际浏览器。
	Failure           *testingworkbench.BrowserFailure  `json:"failure"`          // 结构化浏览器故障，无故障时为空。
	BusinessStarting  bool                              `json:"businessStarting"` // 首个业务动作前要求写入持久报告。
	Error             string                            `json:"error"`            // 启动诊断，正常事件为空。
	Frame             *testingworkbench.LiveFrame       `json:"frame"`            // 即时浏览器画面。
	ClearFrame        bool                              `json:"clearFrame"`       // 页面关闭时清除旧画面。
	Manual            *testingworkbench.ManualPrompt    `json:"manual"`           // 等待人工输入的步骤。
	Identifiers       []string                          `json:"identifiers"`      // 只读页面检查返回的测试标识。
	LocatorCandidates []string                          `json:"repairCandidates"` // 失败现场同一范围的有限测试标识。
	Recording         *testingworkbench.RecordingUpdate `json:"recording"`        // 浏览器会话的画面、操作及回执。
	Login             json.RawMessage                   `json:"login"`            // 登录会话仅在进程私有管道与 Go 内存使用。
}

// manualCommand 通过私有标准输入投递人工输入，不写日志或报告。
type manualCommand struct {
	Manual manualValue `json:"manual"` // 绑定到当前等待步骤的一次提交。
}

// manualValue 用执行器生成的身份约束现场输入。
type manualValue struct {
	ID    string `json:"id"`    // 表示本轮具体等待。
	Value string `json:"value"` // 用户现场填写的内容。
}

// observationCommand 控制同一执行器的连续画面采集，独立于业务步骤和人工输入。
type observationCommand struct {
	Observe bool `json:"observe"` // 当前是否有人订阅连续画面。
}

// Execute 启动 Node，取消后给每一步和收尾有限退出时间。
func (d *Driver) Execute(ctx context.Context, run testingworkbench.Run, emit func(testingworkbench.ExecutionUpdate) error) error {
	input, err := prepareExecution(run)
	if err != nil {
		return err
	}
	input.Uploads = d.loadUploadFixtures(run)
	if needsLogin(run.Environment) {
		input.Session = d.login(run.Start.ProjectID, run.Environment)
		if len(input.Session) == 0 {
			return errors.New("测试环境等待登录，请在受控浏览器完成或重新登录")
		}
	}
	root, err := d.files.OpenRun(run.ProjectDirectory, run.ID, true)
	if err != nil {
		return errors.New("无法创建本轮证据目录")
	}
	defer root.Close()
	return d.execute(ctx, input, root.Name(), func(m message, deliver func(manualCommand) error) error {
		update := testingworkbench.ExecutionUpdate{Step: m.Step, Trace: m.Trace, Browser: m.Browser, BusinessStarting: m.BusinessStarting, Frame: m.Frame, Manual: m.Manual, ClearFrame: m.ClearFrame, LocatorCandidates: m.LocatorCandidates}
		if m.Manual != nil {
			promptID := m.Manual.ID
			update.Deliver = func(value string) error {
				return deliver(manualCommand{Manual: manualValue{ID: promptID, Value: value}})
			}
		}
		return emit(update)
	})
}

// execute 负责固定 Node 协议的输入、消息分发和退出。只有正式运行提供证据目录。
func (d *Driver) execute(ctx context.Context, input any, dir string, emit func(message, func(manualCommand) error) error) error {
	return d.executeBrowser(ctx, input, dir, nil, emit)
}

// executeBrowser 管理自动运行与录制共用的固定子进程协议。
func (d *Driver) executeBrowser(ctx context.Context, input any, dir string, commands <-chan testingworkbench.RecordingControl, emit func(message, func(manualCommand) error) error) error {
	node, err := d.node()
	if err != nil {
		return err
	}
	cache, release := d.installedCache()
	defer release()
	programFile, err := os.CreateTemp("", "yqm-browser-*.cjs")
	if err != nil {
		return fmt.Errorf("创建浏览器执行器临时文件: %w", err)
	}
	defer os.Remove(programFile.Name())
	// 只把内置代码写入临时文件。用例数据仍从私有管道传入，命令行长度不随执行器增长。
	_, writeErr := io.WriteString(programFile, strings.Join([]string{program, launchProgram, locatorProgram, recordingProgram, actionProgram}, "\n"))
	if err := errors.Join(writeErr, programFile.Close()); err != nil {
		return fmt.Errorf("写入浏览器执行器临时文件: %w", err)
	}
	// 正常取消走浏览器清理协议。只有浏览器未响应才强制停止驱动。
	lifetime, kill := context.WithCancel(context.Background())
	defer kill()
	cmd := exec.CommandContext(lifetime, node, programFile.Name(), d.module, dir, os.Getenv("YQM_TESTING_BROWSER_CHANNEL"), os.Getenv("PLAYWRIGHT_BROWSERS_PATH"))
	if cache != "" {
		cmd.Env = append(cmd.Environ(), "PLAYWRIGHT_BROWSERS_PATH="+cache)
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return &testingworkbench.BrowserFailure{Issue: testingworkbench.BrowserIssueDriver, Message: "无法启动浏览器执行驱动"}
	}
	done := make(chan struct{})
	defer close(done)
	if err = json.NewEncoder(stdin).Encode(input); err != nil {
		kill()
		_ = cmd.Wait()
		return errors.New("无法传递浏览器运行计划")
	}
	var inputLock sync.Mutex
	write := func(command any) error {
		inputLock.Lock()
		defer inputLock.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return json.NewEncoder(stdin).Encode(command)
	}
	deliver := func(command manualCommand) error { return write(command) }
	go func() {
		demand := testingworkbench.LiveFrameDemand(ctx)
		for {
			select {
			case enabled := <-demand:
				if write(observationCommand{Observe: enabled}) != nil {
					demand = nil // 采集命令失败时仍按原流程回收或取消执行器。
				}
			case command := <-commands:
				if write(command) != nil {
					kill()
					return
				}
			case <-done:
				return
			case <-ctx.Done():
				inputLock.Lock()
				_, _ = io.WriteString(stdin, "cancel\n")
				inputLock.Unlock()
				timer := time.NewTimer(18 * time.Second)
				defer timer.Stop()
				select {
				case <-done:
				case <-timer.C:
					kill()
				}
				return
			}
		}
	}()
	var protocolErr error
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 16<<10), 512<<10)
	for scanner.Scan() {
		var m message
		if err = json.Unmarshal(scanner.Bytes(), &m); err != nil {
			protocolErr = &testingworkbench.BrowserFailure{Issue: testingworkbench.BrowserIssueDriver, Message: "无法解析浏览器运行事件"}
			break
		}
		if m.Error != "" {
			protocolErr = fmt.Errorf("浏览器运行受阻: %s", m.Error)
			if m.Failure != nil {
				m.Failure.Message = protocolErr.Error()
				protocolErr = m.Failure
			}
			continue
		}
		if err = emit(m, deliver); err != nil {
			protocolErr = &testingworkbench.BrowserFailure{Issue: testingworkbench.BrowserIssueDriver, Message: "无法接收浏览器运行事件"}
			break
		}
		if m.BusinessStarting && write(map[string]bool{"businessReady": true}) != nil {
			protocolErr = &testingworkbench.BrowserFailure{Issue: testingworkbench.BrowserIssueDriver, Message: "无法确认业务步骤的开始状态"}
			break
		}
	}
	scanErr := scanner.Err()
	if scanErr != nil || protocolErr != nil {
		kill()
	}
	waitErr := cmd.Wait()
	if protocolErr != nil {
		return protocolErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if scanErr != nil || waitErr != nil {
		return &testingworkbench.BrowserFailure{Issue: testingworkbench.BrowserIssueDriver, Message: "浏览器执行器意外退出，已保存接收到的结果"}
	}
	return nil
}

// Artifact 仅读取有界截图、下载或轨迹证据，不跟随运行目录外的链接。
func (d *Driver) Artifact(run testingworkbench.Run, name string) ([]byte, error) {
	if !artifactName.MatchString(name) && !traceName.MatchString(name) && !downloadName.MatchString(name) {
		return nil, testingworkbench.ErrMissing
	}
	root, err := d.files.OpenRun(run.ProjectDirectory, run.ID, false)
	if err != nil {
		return nil, testingworkbench.ErrMissing
	}
	defer root.Close()
	file, err := root.Open(name)
	if err != nil {
		return nil, testingworkbench.ErrMissing
	}
	defer file.Close()
	limit := int64(12 << 20)
	if strings.HasSuffix(name, ".zip") {
		limit = 32 << 20
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, testingworkbench.ErrMissing
	}
	return io.ReadAll(io.LimitReader(file, limit))
}

// SaveImage 写入经过 Go 比较的差异截图，沿用该运行受限的证据目录。
func (d *Driver) SaveImage(run testingworkbench.Run, name string, source []byte) error {
	if !artifactName.MatchString(name) || len(source) > 12<<20 {
		return testingworkbench.ErrInput
	}
	root, err := d.files.OpenRun(run.ProjectDirectory, run.ID, false)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.WriteFile(name, source, 0o600)
}
