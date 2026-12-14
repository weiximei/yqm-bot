package toolrelease

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// runtimeAsset 描述一个固定平台组件，所有下载地址均使用同一个固定校验值。
type runtimeAsset struct {
	version       string
	urls          []string
	sum           string
	zip           bool
	mirrorTimeout time.Duration
}

// installRuntime 在工具安装互斥范围内准备独立组件。校验及探测成功后再发布路径。
func (service *ToolReleases) installRuntime(ctx context.Context, base string, asset runtimeAsset, entry string, selectFile func(string) string, probe func(string) error) error {
	return publishRuntimeArchive(ctx, base, asset.version, entry, asset.zip, selectFile, probe,
		func(archive string) error { return service.downloadRuntime(ctx, asset, archive) })
}

// publishRuntimeArchive 共用运行时暂存、受限解包、探测与原子发布，下载由组件提供。
func publishRuntimeArchive(ctx context.Context, base, version, entry string, zipped bool, selectFile func(string) string, probe func(string) error, download func(string) error) error {
	if err := os.MkdirAll(base, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(base, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	archive, payload := filepath.Join(stage, "download"), filepath.Join(stage, "payload")
	if err := download(archive); err != nil {
		return err
	}
	if err := os.Mkdir(payload, 0700); err != nil {
		return err
	}
	if err := unpackRuntime(ctx, zipped, archive, payload, selectFile); err != nil {
		return err
	}
	if err := probe(payload); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	directory := version + "-" + strings.TrimPrefix(filepath.Base(stage), ".install-")
	destination := filepath.Join(base, directory)
	if err := os.Rename(payload, destination); err != nil {
		return err
	}
	if err := publishRelease(base, installedRelease{Version: version, Directory: directory, Entry: entry}); err != nil {
		return errors.Join(err, os.RemoveAll(destination))
	}
	return nil
}

// downloadRuntime 允许固定镜像和发行方的 HTTPS CDN 跳转。每个候选独立校验，失败后尝试后续源。
func (service *ToolReleases) downloadRuntime(ctx context.Context, asset runtimeAsset, destination string) error {
	client := *service.client
	client.CheckRedirect = runtimeRedirect
	sum, err := hex.DecodeString(asset.sum)
	if err != nil || len(sum) != sha256.Size {
		return errors.New("运行时缺少有效校验值")
	}
	for i, address := range asset.urls {
		attempt := ctx
		cancel := func() {}
		if i+1 < len(asset.urls) {
			limit := asset.mirrorTimeout
			if limit == 0 {
				limit = 45 * time.Second
			}
			attempt, cancel = context.WithTimeout(ctx, limit)
		}
		err := copyRuntimeArchive(attempt, &client, address, destination, sum)
		cancel()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return errors.New("无法下载或校验运行时安装包，请检查网络后重试")
}

// runtimeRedirect 限制重定向协议、主机及跳转次数，禁止重定向到本机或自定义网络目标。
func runtimeRedirect(request *http.Request, previous []*http.Request) error {
	hosts := []string{"npmmirror.com", "cdn.npmmirror.com", "registry.npmmirror.com", "nodejs.org", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com"}
	if len(previous) >= 5 || request.URL.Scheme != "https" || request.URL.User != nil ||
		!slices.Contains(hosts, request.URL.Host) {
		return http.ErrUseLastResponse
	}
	return nil
}

// copyRuntimeArchive 将小于上限且 SHA-256 一致的归档写入临时文件。
func copyRuntimeArchive(ctx context.Context, client *http.Client, address, destination string, expected []byte) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(request)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("运行时发行源请求失败")
	}
	file, err := os.Create(destination)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, archiveLimit+1))
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if n > archiveLimit || !bytes.Equal(hash.Sum(nil), expected) {
		return errors.New("运行时安装包大小或校验值不匹配")
	}
	return nil
}

// unpackRuntime 仅释放选定的普通文件，限制展开总量，拒绝覆盖及越界路径。
func unpackRuntime(ctx context.Context, zipped bool, archive, destination string, selectFile func(string) string) error {
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	var remaining int64 = archiveLimit
	write := func(name string, size uint64, reader io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) || path.Clean(name) != name || strings.Contains(name, "\\") {
			return nil
		}
		name = filepath.FromSlash(selectFile(name))
		if name == "" {
			return nil
		}
		if !filepath.IsLocal(name) || size > uint64(remaining) {
			return errors.New("运行时归档的路径或大小无效")
		}
		remaining -= int64(size)
		if err := root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(reader, int64(size)+1))
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		if n != int64(size) {
			return errors.New("运行时归档文件与清单大小不一致")
		}
		return nil
	}
	if zipped {
		return unpackRuntimeZip(archive, write)
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	stream, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer stream.Close()
	reader := tar.NewReader(stream)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag == tar.TypeReg {
			if err := write(header.Name, uint64(header.Size), reader); err != nil {
				return err
			}
		}
	}
}

// unpackRuntimeZip 逐文件校验压缩数据，忽略外部链接和其他非普通文件。
func unpackRuntimeZip(archive string, write func(string, uint64, io.Reader) error) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		if !file.Mode().IsRegular() {
			continue
		}
		stream, err := file.Open()
		if err != nil {
			return err
		}
		if err := errors.Join(write(file.Name, file.UncompressedSize64, stream), stream.Close()); err != nil {
			return err
		}
	}
	return nil
}

// componentEntry 返回已发布组件的绝对入口，未完成的安装目录不参与查找。
func componentEntry(base string) string {
	release := readManagedRelease(base)
	if release.Entry == "" {
		return ""
	}
	return filepath.Join(base, release.Directory, filepath.FromSlash(release.Entry))
}
