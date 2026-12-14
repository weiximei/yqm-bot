package toolrelease

import (
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestCatalogCopilotUsesPlatformPackage 验证 Copilot 发行版取当前平台官方专包的摘要。
func TestCatalogCopilotUsesPlatformPackage(t *testing.T) {
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	if (platform != "darwin" && platform != "linux" && platform != "win32") ||
		(runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		t.Skip("当前平台没有 Copilot 官方安装包")
	}
	const base = "@github/copilot"
	const version = "1.2.3"
	pkg := base + "-" + platform + "-" + distributionArch(runtime.GOARCH)
	sum := sha512.Sum512([]byte("fixture asset"))
	service := New(t.TempDir())
	service.client.Transport = releaseFixture(func(req *http.Request) (*http.Response, error) {
		var body string
		switch req.URL.String() {
		case registry + base + "/latest":
			body = fmt.Sprintf(`{"name":%q,"version":%q}`, base, version)
		case registry + pkg + "/" + version:
			body = fmt.Sprintf(`{"name":%q,"version":%q,"dist":{"integrity":"sha512-%s"}}`,
				pkg, version, base64.StdEncoding.EncodeToString(sum[:]))
		default:
			t.Fatalf("不应访问其他发行源：%s", req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	release, err := service.copilotRelease(t.Context())
	if err != nil || release.version != version || !bytes.Equal(release.digest, sum[:]) ||
		release.asset != registry+pkg+"/-/"+path.Base(pkg)+"-"+version+".tgz" || !isNativeCopilot(release.executable) {
		t.Fatalf("应使用官方对应平台的归档，得到 %+v，%v", release, err)
	}
}

// TestNativeMirrorFallsBackOnIntegrityMismatch 验证镜像数据损坏时按同一官方摘要回退。
func TestNativeMirrorFallsBackOnIntegrityMismatch(t *testing.T) {
	service := New(t.TempDir())
	payload := []byte("official-package")
	sum := sha512.Sum512(payload)
	const address = registry + "opencode-darwin-arm64/-/opencode-darwin-arm64-1.2.3.tgz"
	var hosts []string
	service.client.Transport = releaseFixture(func(req *http.Request) (*http.Response, error) {
		hosts = append(hosts, req.URL.Host)
		body := payload
		if req.URL.Host == "registry.npmmirror.com" {
			body = []byte("tampered")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	destination := filepath.Join(t.TempDir(), "archive")
	if err := service.download(t.Context(), nativeRelease{asset: address, digest: sum[:]}, destination); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(hosts, ","); got != "registry.npmmirror.com,registry.npmjs.org" {
		t.Fatalf("镜像失败后应访问官方源，得到 %s", got)
	}
	if data, err := os.ReadFile(destination); err != nil || !bytes.Equal(data, payload) {
		t.Fatalf("归档应来自校验过的官方源，得到 %q，%v", data, err)
	}
}
