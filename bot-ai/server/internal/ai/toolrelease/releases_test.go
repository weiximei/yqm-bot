package toolrelease

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
)

// releaseFixture 以确定的发行清单和安装包响应替代网络。
type releaseFixture func(*http.Request) (*http.Response, error)

func (f releaseFixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestManagedReleaseInstall 验证旧版本继续存在、坏包不会切换指针及完整安装才生效。
func TestManagedReleaseInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("夹具使用 POSIX 可执行脚本")
	}
	service := New(t.TempDir())
	adapterPath := filepath.Join(t.TempDir(), "codex-acp")
	if err := os.WriteFile(adapterPath, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	realAdapter, err := filepath.EvalSymlinks(adapterPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("YQM_CODEX_ACP_BIN", adapterPath)
	t.Setenv("YQM_CODEX_BIN", filepath.Join(t.TempDir(), "missing-codex"))
	version := "1.2.3"
	corrupt := false
	service.client.Transport = releaseFixture(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "registry.npmjs.org" &&
			(r.URL.Host != "registry.npmmirror.com" || !strings.HasSuffix(r.URL.Path, ".tgz")) {
			t.Fatalf("unexpected host %s", r.URL.Host)
		}
		payload := nativeFixture(t, version)
		sum := sha512.Sum512(payload)
		tag := version + "-" + runtime.GOOS + "-" + strings.ReplaceAll(runtime.GOARCH, "amd64", "x64")
		var body string
		switch {
		case strings.HasSuffix(r.URL.Path, "/latest"):
			body = fmt.Sprintf(`{"name":"@openai/codex","version":"%s"}`, version)
		case strings.HasSuffix(r.URL.Path, ".tgz"):
			body = string(payload)
			if corrupt {
				body += "changed"
			}
		default:
			body = fmt.Sprintf(`{"name":"@openai/codex","version":"%s","dist":{"integrity":"sha512-%s"}}`, tag, base64.StdEncoding.EncodeToString(sum[:]))
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	ctx := context.Background()
	view, err := service.Latest(ctx, ai.ProviderCodex, "1.2.2")
	if err != nil || !view.UpdateAvailable {
		t.Fatalf("release=%+v err=%v", view, err)
	}
	if got, err := service.Install(ctx, ai.ProviderCodex, version, InstallComplete); err != nil || got != version {
		t.Fatalf("install=%q err=%v", got, err)
	}
	previous := service.Active(ai.ProviderCodex)
	if previous == "" {
		t.Fatal("missing active entry")
	}
	model := service.InstalledModel(ai.ProviderCodex, nil)
	resolvedAdapter, _, explicit := adapter.ResolveACPAdapter(ai.ProviderCodex, "")
	if adapter.Check(ctx, model).Version != version || !explicit || resolvedAdapter != realAdapter {
		t.Fatalf("服务未重启时应识别已发布本体并沿用本机适配器，得到 %#v", model)
	}
	version = "1.2.4"
	corrupt = true
	if _, err := service.Install(ctx, ai.ProviderCodex, version, InstallComplete); err == nil || service.Active(ai.ProviderCodex) != previous {
		t.Fatal("corrupt package replaced current tool")
	}
	corrupt = false
	if _, err := service.Install(ctx, ai.ProviderCodex, version, InstallComplete); err != nil {
		t.Fatal(err)
	}
	if service.Active(ai.ProviderCodex) == previous {
		t.Fatal("version pointer was not updated")
	}
	next := service.InstalledModel(ai.ProviderCodex, model)
	if adapter.Check(ctx, next).Version != version || adapter.Check(ctx, model).Version != "1.2.3" {
		t.Fatalf("后续连接应使用新本体，已接收轮次保留旧本体，得到 %#v", next)
	}
	if _, err := os.Stat(previous); err != nil {
		t.Fatal(err)
	}
}

// TestLocalCLIInstallsOnlyACP 验证两种适配器优先镜像、官方回退，并复用本机 CLI 与 Node。
func TestLocalCLIInstallsOnlyACP(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("夹具使用 POSIX 可执行脚本")
	}
	for _, input := range []struct {
		id        ai.CatalogID // 当前品牌的固定目录入口。
		command   string       // 本机 CLI 的示例程序名。
		adapter   string       // npm 发布的适配器名及入口名。
		version   string       // 由工作台锁定的适配器版本。
		prefix    string       // 品牌启动环境变量前缀。
		mirror404 bool         // 模拟镜像没有对应归档。
	}{
		{ai.CatalogCodex, "codex", "codex-acp", managedCodexACPVersion, "YQM_CODEX", false},
		{ai.CatalogClaude, "claude", "claude-agent-acp", managedClaudeACPVersion, "YQM_CLAUDE", true},
	} {
		t.Run(string(input.id), func(t *testing.T) {
			checkLocalCLIAdapter(t, input.id, input.command, input.adapter, input.version, input.prefix, input.mirror404)
		})
	}
}

// checkLocalCLIAdapter 通过隔离的 CLI 与 npm 进程校验下载、发布和重试路径。
func checkLocalCLIAdapter(t *testing.T, id ai.CatalogID, command, adapterName, version, prefix string, mirror404 bool) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv(prefix+"_ACP_BIN", "")
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	program := filepath.Join(bin, command)
	packageName := "@agentclientprotocol/" + adapterName
	files := map[string]string{
		command: "#!/bin/sh\nprintf 'cli 3.4.5\\n'\n",
		"node":  "#!/bin/sh\nprintf 'v24.23.0\\n'\n",
		"npm": `#!/bin/sh
case "$1" in
  --version) printf '11.6.0\n'; exit;;
  install)
    for arg in "$@"; do last=$arg; done
    case "$last" in */catalog-package.tgz) [ -s "$last" ] || exit 1;; *) exit 1;; esac
    printf '{}' > package.json
    printf '{"lockfileVersion":3,"packages":{}}' > package-lock.json
    exit;;
  ci) [ -s package-lock.json ] || exit 1;;
  *) exit 1;;
esac
dir=node_modules/` + packageName + `
/bin/mkdir -p "$dir"
printf '%s' '{"name":"` + packageName + `","version":"` + version + `","bin":{"` + adapterName + `":"entry.js"}}' > "$dir/package.json"
printf 'process.exit(0)' > "$dir/entry.js"
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(prefix+"_BIN", program)
	data := t.TempDir()
	service := New(data)
	archive := []byte("npm fixture archive")
	sum := sha512.Sum512(archive)
	metadata := fmt.Sprintf(`{"name":%q,"version":%q,"dist":{"integrity":"sha512-%s"}}`, packageName, version, base64.StdEncoding.EncodeToString(sum[:]))
	archivePath := packageName + "/-/" + adapterName + "-" + version + ".tgz"
	requests := []string{}
	service.client.Transport = releaseFixture(func(r *http.Request) (*http.Response, error) {
		address := r.URL.String()
		requests = append(requests, address)
		status, body := http.StatusOK, string(archive)
		switch address {
		case registry + packageName + "/" + version:
			body = metadata
		case npmMirror + archivePath:
			if mirror404 {
				status = http.StatusNotFound
			}
		case registry + archivePath:
		default:
			t.Fatalf("不应获取 CLI 本体或额外运行时，得到 %s", address)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	tool, _ := ai.FindCatalogTool(id)
	ctx := t.Context()
	view, err := service.CatalogLatest(ctx, tool, "")
	if err != nil || view.Component != InstallAdapter || view.Latest != version {
		t.Fatalf("应仅确认适配器，得到 %+v，%v", view, err)
	}
	if _, err := service.InstallCatalog(ctx, tool, view.Latest, InstallComplete); !errors.Is(err, ErrReleaseChanged) {
		t.Fatalf("有本机 CLI 时应拒绝整套安装，得到 %v", err)
	}
	if _, err := service.InstallCatalog(ctx, tool, view.Latest, view.Component); err != nil {
		t.Fatal(err)
	}
	if service.Active(tool.Provider) != "" || service.managedNode() != "" || componentEntry(service.acpRoot(tool.Provider)) == "" {
		t.Fatal("应只发布 ACP 组件")
	}
	if got := adapter.Check(ctx, New(data).InstalledModel(tool.Provider, nil)).Version; got != "3.4.5" {
		t.Fatalf("新建服务应继续使用本机 CLI 版本 3.4.5，得到 %q", got)
	}
	if current, err := service.CatalogLatest(ctx, tool, "3.4.5"); err != nil || current.Component != InstallExisting {
		t.Fatalf("适配器就绪后直接复用，得到 %+v，%v", current, err)
	}
	if _, err := service.InstallCatalog(ctx, tool, view.Latest, view.Component); err != nil {
		t.Fatalf("重复请求应复用已安装适配器：%v", err)
	}
	want := []string{registry + packageName + "/" + version, npmMirror + archivePath}
	if mirror404 {
		want = append(want, registry+archivePath)
	}
	if !slices.Equal(requests, want) {
		t.Fatalf("下载顺序错误，得到 %v，应为 %v", requests, want)
	}
	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	if _, err := service.InstallCatalog(ctx, tool, view.Latest, view.Component); !errors.Is(err, ErrReleaseChanged) {
		t.Fatalf("已确认只补适配器的请求不能退回整套安装，得到 %v", err)
	}
}

// TestCatalogPrefersLocalPrograms 验证目录和版本查询都选择本机工具，已有入口阻止重复下载。
func TestCatalogPrefersLocalPrograms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("夹具使用 POSIX 可执行脚本")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("YQM_ANTIGRAVITY_ACP_BIN", "")
	for _, name := range []string{"agy", "copilot", "opencode"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	service := New(t.TempDir())
	service.client.Transport = releaseFixture(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("本机程序可用时不应访问发行源: %s", r.URL)
		return nil, nil
	})
	for _, id := range []ai.CatalogID{ai.CatalogCopilot, ai.CatalogOpenCode} {
		tool, _ := ai.FindCatalogTool(id)
		if id == ai.CatalogOpenCode {
			publishTerminalFixture(t, filepath.Join(service.root, string(tool.Provider)), "1.0.0", "opencode")
		} else {
			publishTerminalFixture(t, service.catalogPackageRoot(tool), "1.0.0", "copilot")
		}
		program := service.CatalogProgram(tool)
		want, err := filepath.EvalSymlinks(filepath.Join(bin, tool.Command))
		if err != nil || program.Command != want {
			t.Fatalf("应选用本机入口 %s，得到 %+v", want, program)
		}
		view, err := service.CatalogLatest(t.Context(), tool, "")
		if err != nil || view.Component != InstallExisting {
			t.Fatalf("应支持直接接入，得到 %+v，%v", view, err)
		}
		if _, err := service.InstallCatalog(t.Context(), tool, "1.2.3", InstallComplete); !errors.Is(err, ErrReleaseChanged) {
			t.Fatalf("应阻止重复安装，得到 %v", err)
		}
	}
	view, err := service.Latest(t.Context(), ai.ProviderGoogle, "1.2.3")
	if err != nil || view.Component != InstallExisting || service.InstalledModel(ai.ProviderGoogle, nil) == nil {
		t.Fatalf("Antigravity 应复用本机 ACP 入口，得到 %+v，%v", view, err)
	}
}

// TestPiPlansOnlyMissingComponent 验证 Pi 本体、适配器和运行命令分别解析。
func TestPiPlansOnlyMissingComponent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("夹具使用 POSIX 入口")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	tool, _ := ai.FindCatalogTool(ai.CatalogPi)
	service := New(t.TempDir())
	entry := filepath.Join(bin, "node_modules", filepath.FromSlash(piPackage), "entry.js")
	if err := os.MkdirAll(filepath.Dir(entry), 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		filepath.Join(bin, "pi"): "#!/bin/sh\nexit 0\n",
		entry:                    "process.exit(0)",
		filepath.Join(filepath.Dir(entry), "package.json"): `{"name":"` + piPackage + `","version":"1.2.3","bin":{"pi":"entry.js"}}`,
	} {
		if err := os.WriteFile(name, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if plan := service.catalogPlan(tool); plan.Component != InstallAdapter {
		t.Fatalf("已有 Pi 时应仅补适配器，得到 %+v", plan)
	}
	if err := os.WriteFile(filepath.Join(bin, "pi-acp"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if plan := service.catalogPlan(tool); plan.Component != InstallExisting || service.PiCommand("") != filepath.Join(bin, "pi") {
		t.Fatalf("两个入口都在时应直接接入，得到 %+v", plan)
	}
	if err := os.Remove(filepath.Join(bin, "pi")); err != nil {
		t.Fatal(err)
	}
	if plan := service.catalogPlan(tool); plan.Component != InstallRuntime || plan.Latest != piRuntimeVersion {
		t.Fatalf("已有适配器时应只补 Pi 本体，得到 %+v", plan)
	}
}

// nativeFixture 创建带正常入口和应被忽略的非白名单文件的测试包。
func nativeFixture(t *testing.T, version string) []byte {
	t.Helper()
	var result bytes.Buffer
	gz := gzip.NewWriter(&result)
	tarball := tar.NewWriter(gz)
	for _, item := range []struct{ filename, content string }{
		{"package/vendor/fixture/codex", "#!/bin/sh\nprintf 'codex-cli " + version + "\\n'\n"},
		{"../unrelated", "ignored"},
	} {
		if err := tarball.WriteHeader(&tar.Header{Name: item.filename, Mode: 0755, Size: int64(len(item.content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tarball, item.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarball.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return result.Bytes()
}
