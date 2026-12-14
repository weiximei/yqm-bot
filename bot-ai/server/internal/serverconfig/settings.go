// Package serverconfig 管理数据根目录下独立于业务数据库的本机服务设置。
package serverconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	"github.com/google/uuid"
)

const (
	// fileName 保留在数据根，允许关闭服务后手动回退。
	fileName = "server.json"
	// backendKey 是文件中的 PTY 配置字段。
	backendKey = "ptyBackend"
	// maxBytes 限制本机配置读取大小。
	maxBytes = 64 << 10
)

// View 为公共设置提供持久化的选择及本轮启动身份。
type View struct {
	// Backend 是用户保存的选择，缺省为自动。
	Backend terminal.Backend `json:"ptyBackend"`
	// Effective 是此时打开新终端将优先尝试的后端。
	Effective terminal.Backend `json:"effectivePtyBackend"`
	// InstanceID 每次服务启动或重新初始化时变化。
	InstanceID string `json:"instanceId"`
}

// Store 持有文件内容和设置快照，通过原子替换保存后才更新内存。
type Store struct {
	// mu 串行保存并保护读取到的设置。
	mu sync.RWMutex
	// file 是数据根中的服务配置绝对路径。
	file string
	// raw 保留其它配置字段，避免局部更新覆盖后续版本字段。
	raw map[string]json.RawMessage
	// backend 控制本轮新开的原生终端。
	backend terminal.Backend
	// instanceID 标识本轮服务初始化。
	instanceID string
}

// Load 读取本机文件。缺失、不可读或无效值走自动配置，并记录诊断。
//
//	settings := serverconfig.Load(dataDir)
//	preference := settings.Backend()
func Load(dataDir string) *Store {
	store := &Store{
		file: filepath.Join(dataDir, fileName), raw: make(map[string]json.RawMessage),
		backend: terminal.BackendAuto, instanceID: uuid.NewString(),
	}
	raw, err := readFile(store.file)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("读取本机服务配置，使用默认设置: %v", err)
		}
		return store
	}
	store.raw = raw
	if saved, found := raw[backendKey]; found {
		var configured terminal.Backend
		if err := json.Unmarshal(saved, &configured); err == nil && configured.Valid() {
			store.backend = configured
		} else {
			log.Print("本机服务配置的 PTY 后端无效，使用自动设置")
		}
	}
	return store
}

// readFile 读取有界 JSON 对象，缺失和解析失败保留原始错误供启动诊断。
func readFile(path string) (map[string]json.RawMessage, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("本机服务配置超过大小限制")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("本机服务配置必须是 JSON 对象")
	}
	return raw, nil
}

// Backend 读取新会话应采用的配置。
func (store *Store) Backend() terminal.Backend {
	store.mu.RLock()
	defer store.mu.RUnlock()
	return store.backend
}

// Snapshot 返回当前配置与可用于验证重启的本轮身份。
func (store *Store) Snapshot() View {
	backend := store.Backend()
	return View{Backend: backend, Effective: backend.Effective(), InstanceID: store.instanceID}
}

// SetBackend 验证并原子保存选择；失败时继续使用旧值。
func (store *Store) SetBackend(backend terminal.Backend) error {
	if !backend.Valid() {
		return errors.New("无效的 PTY 后端")
	}
	value, err := json.Marshal(backend)
	if err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	raw := make(map[string]json.RawMessage, len(store.raw)+1)
	for key, entry := range store.raw {
		raw[key] = entry
	}
	raw[backendKey] = value
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > maxBytes {
		return errors.New("本机服务配置超过大小限制")
	}
	if err := replace(store.file, append(data, '\n')); err != nil {
		return fmt.Errorf("保存本机服务配置: %w", err)
	}
	store.raw, store.backend = raw, backend
	return nil
}

// replace 在同一目录提交完整配置，写入失败时清除临时文件。
func replace(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".server-settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
