package browser

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// localConfig 是由服务操作员提供的本机清单。其磁盘路径、脚本路径和凭据留在执行器。
type localConfig struct {
	Scripts     map[string]localScript     `json:"scripts"`     // 明确授权执行的项目自有回归脚本。
	Credentials map[string]localCredential `json:"credentials"` // 允许按别名绑定的测试账号。
}

// localScript 固定已信任代码所在工作区、配置、单个测试文件及测试来源。
type localScript struct {
	Name    string   `json:"name"`    // 显示名称。
	Root    string   `json:"root"`    // 操作员登记的项目绝对目录。
	Config  string   `json:"config"`  // 目录内 Playwright 配置文件。
	Spec    string   `json:"spec"`    // 目录内原有 Playwright 测试文件。
	Origins []string `json:"origins"` // 允许配合此脚本的精确 HTTP(S) 来源。
}

// localCredential 限定测试秘密只流向指定的测试站点。
type localCredential struct {
	Origin   string `json:"origin"`   // 必须与运行环境来源一致。
	Username string `json:"username"` // 测试账号，只通过私有执行通道传递。
	Password string `json:"password"` // 测试密码，只通过私有执行通道传递。
}

// scriptExecution 是 Node 执行器可见的已解析脚本，不写入 Go 运行快照。
type scriptExecution struct {
	Root   string `json:"root"`   // 本机受信项目目录。
	Config string `json:"config"` // 受信配置文件绝对路径。
	Spec   string `json:"spec"`   // 相对于项目的准确文件名。
}

// executionInput 将可公开快照与本轮私有执行参数一次性写到 stdin。
type executionInput struct {
	testingworkbench.Run
	ObserveLocatorRepairs bool                     `json:"observeLocatorRepairs,omitempty"` // 正式执行可观测失败现场的有限候选。
	Scripts               map[int]scriptExecution  `json:"localScripts,omitempty"`          // 以环节序号查询受信脚本。
	Credential            *localCredential         `json:"credential,omitempty"`            // 仅引用到登录步骤的账号。
	Session               json.RawMessage          `json:"session,omitempty"`               // 当前环境的私有登录会话，不写入运行报告。
	Uploads               map[string]uploadFixture `json:"uploads,omitempty"`               // 项目夹具，仅传入本轮子进程。
}

// uploadFixture 是本轮使用的只读文件内容，字节用 Base64 通过私有管道传递。
type uploadFixture struct {
	MIMEType string `json:"mimeType"` // 已识别的媒体类型，未知时为 application/octet-stream。
	Data     []byte `json:"data"`     // 文件内容，不进入运行快照。
}

// executionSteps 遍历所有声明步骤，供浏览器预备凭据和夹具。
func executionSteps(steps []testingworkbench.Step, visit func(testingworkbench.Step)) {
	for _, step := range steps {
		visit(step)
		executionSteps(step.Steps, visit)
		executionSteps(step.ElseSteps, visit)
	}
}

// readLocalConfig 仅读取 Go 进程配置的清单。环境或网页参数不控制清单路径。
func readLocalConfig() (localConfig, error) {
	var config localConfig
	path := os.Getenv("YQM_TESTING_LOCAL_CONFIG")
	if path == "" {
		return config, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return config, errors.New("无法打开本机测试清单")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 128<<10 {
		return config, errors.New("本机测试清单须为最多 128 KiB 的普通文件")
	}
	decoder := json.NewDecoder(io.LimitReader(file, 128<<10))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&config); err != nil || decoder.Decode(new(any)) != io.EOF {
		return config, errors.New("本机测试清单 JSON 格式无效")
	}
	return config, nil
}

// ScriptChoice 校验脚本文件归属并生成内容指纹，绝对路径只在执行期间使用。
func scriptChoice(id string, script localScript) (testingworkbench.ScriptChoice, scriptExecution, error) {
	ref := testingworkbench.ScriptChoice{Name: script.Name}
	var execution scriptExecution
	root, err := os.OpenRoot(script.Root)
	if err != nil || !filepath.IsAbs(script.Root) {
		if root != nil {
			_ = root.Close()
		}
		return ref, execution, errors.New("Playwright 脚本项目目录不可访问")
	}
	defer root.Close()
	digest := sha256.New()
	for _, name := range []string{script.Config, script.Spec} {
		if !filepath.IsLocal(name) || filepath.Clean(name) != name {
			return ref, execution, errors.New("Playwright 脚本相对路径无效")
		}
		file, err := root.Open(name)
		if err != nil {
			return ref, execution, errors.New("Playwright 脚本或配置文件不可读")
		}
		info, statErr := file.Stat()
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
			_ = file.Close()
			return ref, execution, errors.New("Playwright 文件必须是可读取的普通文件")
		}
		_, err = io.Copy(digest, io.LimitReader(file, 8<<20))
		_ = file.Close()
		if err != nil {
			return ref, execution, errors.New("无法读取 Playwright 版本内容")
		}
		digest.Write([]byte{0})
	}
	ref.ScriptRef = testingworkbench.ScriptRef{ID: id, Revision: hex.EncodeToString(digest.Sum(nil))}
	return ref, scriptExecution{Root: script.Root, Config: filepath.Join(script.Root, script.Config), Spec: script.Spec}, nil
}

// Scripts 投影可用的脚本显示名称、入口 ID 与内容指纹。
func (*Driver) Scripts() ([]testingworkbench.ScriptChoice, error) {
	config, err := readLocalConfig()
	if err != nil {
		return nil, err
	}
	choices := []testingworkbench.ScriptChoice{}
	for id, script := range config.Scripts {
		choice, _, err := scriptChoice(id, script)
		if err == nil {
			choices = append(choices, choice)
		}
	}
	sort.Slice(choices, func(i, j int) bool { return choices[i].ID < choices[j].ID })
	return choices, nil
}

// CredentialRefs 仅返回覆盖指定来源且具有完整字段的凭据引用。
func (*Driver) CredentialRefs(address string) ([]string, error) {
	config, err := readLocalConfig()
	if err != nil {
		return nil, err
	}
	origin, err := environmentOrigin(address)
	if err != nil {
		return nil, err
	}
	aliases := []string{}
	for id, value := range config.Credentials {
		if value.Origin == origin && value.Username != "" && value.Password != "" {
			aliases = append(aliases, id)
		}
	}
	sort.Strings(aliases)
	return aliases, nil
}

// environmentOrigin 为清单查询和运行校验使用同一个测试来源。
func environmentOrigin(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("测试环境地址无效")
	}
	return u.Scheme + "://" + u.Host, nil
}

// prepareExecution 在执行前重新校验引用和测试来源。
func prepareExecution(run testingworkbench.Run) (executionInput, error) {
	input := executionInput{Run: run, Scripts: map[int]scriptExecution{}, ObserveLocatorRepairs: run.ObserveLocatorRepairs}
	usesSecrets := false
	for _, batch := range run.Batches {
		executionSteps(batch.Steps, func(step testingworkbench.Step) {
			usesSecrets = usesSecrets || strings.HasPrefix(step.Value, "{{credential.")
		})
	}
	hasScript := false
	for _, batch := range run.Batches {
		hasScript = hasScript || batch.Script != nil
	}
	if !hasScript && !usesSecrets {
		return input, nil
	}
	config, err := readLocalConfig()
	if err != nil {
		return input, err
	}
	origin, err := environmentOrigin(run.Environment.URL)
	if err != nil {
		return input, err
	}
	if usesSecrets {
		value, found := config.Credentials[run.Environment.CredentialRef]
		if !found || value.Origin != origin || value.Username == "" || value.Password == "" {
			return input, errors.New("测试凭据未登记、字段不完整或与环境来源不匹配")
		}
		input.Credential = &value
	}
	for i, batch := range run.Batches {
		if batch.Script == nil {
			continue
		}
		local := config.Scripts[batch.Script.ID]
		allowed := false
		for _, item := range local.Origins {
			allowed = allowed || item == origin
		}
		if !allowed {
			continue
		}
		choice, execution, err := scriptChoice(batch.Script.ID, local)
		if err == nil && choice.ScriptRef == *batch.Script {
			input.Scripts[i] = execution
		}
	}
	return input, nil
}
