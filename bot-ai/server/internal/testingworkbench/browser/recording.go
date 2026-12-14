package browser

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// loginScope 将私有快照绑定到确切环境配置，变更地址或登录方式后不可复用。
type loginScope struct {
	project, environment, address, account string
	mode                                   test.BrowserLogin
}

// savedLogin 是本机内存中有独立过期时间的 Chromium 登录状态。
type savedLogin struct {
	state   json.RawMessage // 仅向隔离 Chromium 上下文提供。
	expires time.Time       // 服务端的最晚重新确认时间。
}

// recordingInput 是 Node 固定浏览器录制模式的启动参数。
type recordingInput struct {
	Recording  test.RecordingSpec `json:"recording"`            // 已验证环境及录制模式。
	Session    json.RawMessage    `json:"session,omitempty"`    // 已确认时注入会话。
	Credential *localCredential   `json:"credential,omitempty"` // 只允许明确的登录操作使用。
	Probe      bool               `json:"probe,omitempty"`      // 单次只读打开并返回连接状态。
}

// needsLogin 判断此已登记环境是否要求先在受控浏览器登录。
func needsLogin(env test.Environment) bool {
	return env.Login == test.LoginManual || env.Login == test.LoginReference
}

// scopeForLogin 以环境身份及地址构建会话隔离键。
func scopeForLogin(project string, env test.Environment) loginScope {
	return loginScope{project, env.ID, env.URL, env.CredentialRef, env.Login}
}

// login 读取当前环境未过期的副本，调用者可独立构建浏览器上下文。
func (d *Driver) login(project string, env test.Environment) json.RawMessage {
	d.sessionMu.Lock()
	defer d.sessionMu.Unlock()
	key := scopeForLogin(project, env)
	entry := d.sessions[key]
	if !time.Now().Before(entry.expires) {
		delete(d.sessions, key)
		return nil
	}
	return slices.Clone(entry.state)
}

// storeLogin 仅在服务内保留有界的有效期快照，返回值永不进入 HTTP 响应。
func (d *Driver) storeLogin(project string, env test.Environment, state json.RawMessage) {
	if len(state) == 0 || len(state) > 192<<10 || !needsLogin(env) {
		return
	}
	d.sessionMu.Lock()
	defer d.sessionMu.Unlock()
	now := time.Now()
	for key, item := range d.sessions {
		if !now.Before(item.expires) || key.project == project && key.environment == env.ID {
			delete(d.sessions, key)
		}
	}
	if len(d.sessions) >= 24 {
		var oldest loginScope
		var expires time.Time
		for key, item := range d.sessions {
			if expires.IsZero() || item.expires.Before(expires) {
				oldest, expires = key, item.expires
			}
		}
		delete(d.sessions, oldest)
	}
	d.sessions[scopeForLogin(project, env)] = savedLogin{state: slices.Clone(state), expires: now.Add(2 * time.Hour)}
}

// Record 启动平台内的受控 Chromium 并分流画面、回执及独立的私有会话。
// Service 的 StartRecording 通过已登记项目创建本入口的固定计划。
func (d *Driver) Record(ctx context.Context, spec test.RecordingSpec, commands <-chan test.RecordingControl, emit func(test.RecordingUpdate)) error {
	input := recordingInput{Recording: spec, Session: d.login(spec.ProjectID, spec.Environment)}
	if spec.Environment.Login == test.LoginReference {
		config, err := readLocalConfig()
		if err != nil {
			return err
		}
		origin, err := environmentOrigin(spec.Environment.URL)
		credential := config.Credentials[spec.Environment.CredentialRef]
		if err != nil || credential.Origin != origin || credential.Username == "" || credential.Password == "" {
			return errors.New("测试账号引用无法用于当前环境")
		}
		input.Credential = &credential
	}
	return d.executeBrowser(ctx, input, "", commands, func(event message, _ func(manualCommand) error) error {
		if event.Login != nil {
			d.storeLogin(spec.ProjectID, spec.Environment, event.Login)
		}
		if event.Recording != nil {
			emit(*event.Recording)
		}
		return nil
	})
}

// Probe 使用真实 Chromium 检查环境是否连通，以及当前会话是否需要登录。
func (d *Driver) Probe(ctx context.Context, project string, env test.Environment) (test.StepResult, error) {
	input := recordingInput{Recording: test.RecordingSpec{RecordingRequest: test.RecordingRequest{Viewport: env.Viewport}, Environment: env}, Session: d.login(project, env), Probe: true}
	var result test.StepResult
	err := d.execute(ctx, input, "", func(event message, _ func(manualCommand) error) error {
		if event.Step != nil {
			result = *event.Step
		}
		return nil
	})
	return result, err
}
