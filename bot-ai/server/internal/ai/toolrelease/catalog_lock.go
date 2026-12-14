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
	"time"
)

// installLockedCatalog 先从官方源锁定依赖，再用同一摘要尝试镜像；原始锁文件用于回退。
func installLockedCatalog(ctx context.Context, payload string, packages []string, run func(context.Context, string, ...string) (string, error)) (string, error) {
	args := append([]string{"--package-lock-only", "--"}, packages...)
	if output, err := run(ctx, "install", args...); err != nil {
		return output, err
	}
	manifest := filepath.Join(payload, "package.json")
	lock := filepath.Join(payload, "package-lock.json")
	official, err := os.ReadFile(lock)
	if err != nil {
		return "", err
	}
	var output string
	if mirror := catalogMirrorLock(official); mirror != nil {
		if err := os.WriteFile(lock, mirror, 0600); err != nil {
			return "", err
		}
		attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
		output, err = run(attempt, "ci")
		cancel()
		if err == nil {
			return output, errors.Join(os.Remove(manifest), os.Remove(lock))
		}
		if ctx.Err() != nil || strings.Contains(output, "EBADENGINE") {
			return output, err
		}
		if err := os.WriteFile(lock, official, 0600); err != nil {
			return "", err
		}
	}
	output, err = run(ctx, "ci")
	if err == nil {
		err = errors.Join(os.Remove(manifest), os.Remove(lock))
	}
	return output, err
}

// catalogMirrorLock 只替换官方域名的下载地址。无有效 SHA-512 的依赖继续使用原始地址。
func catalogMirrorLock(official []byte) []byte {
	var lock map[string]json.RawMessage
	var packages map[string]map[string]json.RawMessage
	if json.Unmarshal(official, &lock) != nil || json.Unmarshal(lock["packages"], &packages) != nil {
		return nil
	}
	changed := false
	for _, entry := range packages {
		var address, integrity string
		if json.Unmarshal(entry["resolved"], &address) != nil || json.Unmarshal(entry["integrity"], &integrity) != nil {
			continue
		}
		relative, officialURL := strings.CutPrefix(address, registry)
		sum, supported := strings.CutPrefix(integrity, "sha512-")
		digest, err := base64.StdEncoding.DecodeString(sum)
		if !officialURL || relative == "" || strings.ContainsAny(relative, "?#") || !supported || err != nil || len(digest) != sha512.Size {
			continue
		}
		entry["resolved"], _ = json.Marshal(npmMirror + relative)
		changed = true
	}
	if !changed {
		return nil
	}
	lock["packages"], _ = json.Marshal(packages)
	updated, _ := json.Marshal(lock)
	return updated
}
