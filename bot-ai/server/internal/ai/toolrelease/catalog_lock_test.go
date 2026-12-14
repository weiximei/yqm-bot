package toolrelease

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCatalogMirrorLockKeepsOfficialIntegrity 验证仅带完整官方摘要的依赖归档会切换镜像。
func TestCatalogMirrorLockKeepsOfficialIntegrity(t *testing.T) {
	sum := sha512.Sum512([]byte("fixture archive"))
	integrity := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	const relative = "valid/-/valid-1.0.0.tgz"
	const oldRelative = "older/-/older-1.0.0.tgz"
	lock := map[string]any{"lockfileVersion": 3, "packages": map[string]any{
		"node_modules/valid": map[string]string{"resolved": registry + relative, "integrity": integrity, "version": "1.0.0"},
		"node_modules/old":   map[string]string{"resolved": registry + oldRelative, "integrity": "sha1-test"},
		"node_modules/local": map[string]string{"resolved": "file:../catalog-package.tgz", "integrity": integrity},
		"node_modules/query": map[string]string{"resolved": registry + relative + "?private=fixture", "integrity": integrity},
	}}
	input, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Version  int                          `json:"lockfileVersion"`
		Packages map[string]map[string]string `json:"packages"`
	}
	if err := json.Unmarshal(catalogMirrorLock(input), &result); err != nil {
		t.Fatal(err)
	}
	valid := result.Packages["node_modules/valid"]
	if result.Version != 3 || valid["resolved"] != npmMirror+relative || valid["integrity"] != integrity || valid["version"] != "1.0.0" {
		t.Fatalf("锁定版本和摘要应保持，仅切换归档域名，得到 %+v", result)
	}
	if result.Packages["node_modules/old"]["resolved"] != registry+oldRelative ||
		result.Packages["node_modules/local"]["resolved"] != "file:../catalog-package.tgz" ||
		!strings.HasPrefix(result.Packages["node_modules/query"]["resolved"], registry) {
		t.Fatalf("本地文件、不匹配的摘要及带查询参数的地址应保持，得到 %+v", result)
	}
}

// TestInstallLockedCatalogRestoresOfficialDownloads 验证依赖镜像失败后恢复原地址及官方摘要。
func TestInstallLockedCatalogRestoresOfficialDownloads(t *testing.T) {
	payload := t.TempDir()
	lock := filepath.Join(payload, "package-lock.json")
	sum := sha512.Sum512([]byte("fixture dependency"))
	address := registry + "dependency/-/dependency-1.0.0.tgz"
	official := `{"packages":{"node_modules/dependency":{"resolved":"` + address + `","integrity":"sha512-` + base64.StdEncoding.EncodeToString(sum[:]) + `"}}}`
	var attempts int
	_, err := installLockedCatalog(t.Context(), payload, []string{"fixture.tgz"}, func(_ context.Context, action string, _ ...string) (string, error) {
		if action == "install" {
			if err := os.WriteFile(lock, []byte(official), 0600); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(payload, "package.json"), []byte("{}"), 0600)
		}
		attempts++
		data, err := os.ReadFile(lock)
		if err != nil {
			return "", err
		}
		if attempts == 1 {
			if !strings.Contains(string(data), npmMirror+"dependency/-/dependency-1.0.0.tgz") {
				t.Fatalf("第一轮依赖下载应使用镜像，得到 %s", data)
			}
			return "", errors.New("镜像归档不可用")
		}
		if string(data) != official {
			t.Fatalf("官方回退应恢复原锁文件，得到 %s", data)
		}
		return "", nil
	})
	if err != nil || attempts != 2 {
		t.Fatalf("应依次下载镜像和官方归档，尝试 %d 次，错误 %v", attempts, err)
	}
}
