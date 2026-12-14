package toolrelease

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestPrepareMissingNPMKeepsNode 验证 npm 缺失时只下载 npm 包，原有解释器继续使用。
func TestPrepareMissingNPMKeepsNode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("夹具使用 POSIX 进程")
	}
	node := filepath.Join(t.TempDir(), "node")
	if err := os.WriteFile(node, []byte(nodeProbeFixture), 0700); err != nil {
		t.Fatal(err)
	}
	archive := runtimeArchiveFixture(t, map[string]string{"package/bin/npm-cli.js": "fixture"})
	sum := sha512.Sum512(archive)
	service := New(t.TempDir())
	var requests int
	service.client.Transport = releaseFixture(func(r *http.Request) (*http.Response, error) {
		requests++
		var body io.Reader
		switch r.URL.String() {
		case registry + "npm/" + workbenchNPMVersion:
			body = strings.NewReader(fmt.Sprintf(`{"name":"npm","version":"%s","dist":{"integrity":"sha512-%s"}}`, workbenchNPMVersion, base64.StdEncoding.EncodeToString(sum[:])))
		case npmMirror + "npm/-/npm-" + workbenchNPMVersion + ".tgz":
			body = bytes.NewReader(archive)
		default:
			t.Fatalf("只应查询和下载 npm，得到 %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
	})
	for range 2 {
		current, err := service.prepareNPM(t.Context(), t.TempDir(), nodeRuntime{node: node})
		if err != nil || current.node != node || !filepath.IsAbs(current.npm) || service.managedNode() != "" {
			t.Fatalf("应继续复用本机 Node，得到 %+v，%v", current, err)
		}
	}
	if requests != 2 {
		t.Fatalf("应只查询和下载一次 npm，收到 %d 次请求", requests)
	}
}

// TestPrepareNodeReusesLocal 验证兼容解释器和 npm 已存在时不触发下载、不发布私有运行时。
func TestPrepareNodeReusesLocal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("测试版本检查由 POSIX 夹具提供")
	}
	directory := t.TempDir()
	node := filepath.Join(directory, "bin", "node")
	for name, body := range map[string]string{node: nodeProbeFixture, filepath.Join(directory, "lib/node_modules/npm/bin/npm-cli.js"): "fixture"} {
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", filepath.Dir(node))
	service := New(t.TempDir())
	service.client.Transport = releaseFixture(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("本机运行时可用时不应发出下载请求：%s", request.URL.Host)
		return nil, nil
	})
	current, err := service.prepareNode(t.Context(), t.TempDir(), false)
	if err != nil || current.node != node || service.managedNode() != "" {
		t.Fatalf("应复用本机运行时，得到 %+v，%v", current, err)
	}
}

// nodeProbeFixture 为 Node/npm 版本探测提供无网络的 POSIX 进程。
const nodeProbeFixture = `#!/bin/sh
if [ "$1" = --version ]; then
  printf 'v24.23.0\n'
elif [ "$2" = --version ]; then
  printf '11.6.0\n'
else
  exit 1
fi
`

// TestRuntimeArchiveFallback 验证镜像校验不匹配时用官方包，工具启动可复用已发布的私有 Node。
func TestRuntimeArchiveFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX 程序用于模拟已安装的 Node")
	}
	node, npm := nodeRuntimeEntries()
	content := runtimeArchiveFixture(t, map[string]string{node: nodeProbeFixture, npm: "fixture", "../escape": "bad"})
	sum := sha256.Sum256(content)
	service := New(t.TempDir())
	var hosts []string
	service.client.Transport = releaseFixture(func(request *http.Request) (*http.Response, error) {
		hosts = append(hosts, request.URL.Host)
		data := content
		if request.URL.Host == "npmmirror.com" {
			data = []byte("tampered")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	stage := t.TempDir()
	asset := runtimeAsset{
		version: workbenchNodeVersion, sum: hex.EncodeToString(sum[:]),
		urls: []string{"https://npmmirror.com/mirrors/node/test.tar.gz", "https://nodejs.org/dist/test.tar.gz"},
	}
	if err := service.installRuntime(t.Context(), service.nodeRuntimeRoot(), asset, node, func(name string) string {
		if name == node || name == npm {
			return name
		}
		return ""
	}, func(payload string) error {
		return nodeAt(filepath.Join(payload, node)).verify(t.Context(), stage, asset.version)
	}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(hosts, ","); got != "npmmirror.com,nodejs.org" {
		t.Fatalf("镜像失败后应访问官方源，实际为 %s", got)
	}
	current, err := service.prepareNode(t.Context(), stage, true)
	if err != nil || current.node != service.managedNode() || len(hosts) != 2 {
		t.Fatalf("应复用已校验运行时，得到 %+v，%v", current, err)
	}
	entry := filepath.Join(stage, "agent.js")
	program := service.catalogJavaScript(entry, []string{"--acp"}, "1.0.0", true)
	if program.Command != current.node || len(program.Args) != 2 || program.Args[0] != entry {
		t.Fatalf("目录连接应立即使用私有解释器，得到 %+v", program)
	}
}

// runtimeArchiveFixture 组装带确定内容的 gzip tar，以覆盖提取和摘要验证。
func runtimeArchiveFixture(t *testing.T, contents map[string]string) []byte {
	t.Helper()
	var output bytes.Buffer
	gz := gzip.NewWriter(&output)
	writer := tar.NewWriter(gz)
	for name, body := range contents {
		if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0700, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(writer, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
