package skills

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Entry 是可展示的文件或空目录清单，JSON 字段顺序构成 v1 指纹契约。
type Entry struct {
	// Path 是区分大小写的包内相对路径。
	Path string `json:"path"`
	// Directory 为真时无内容。
	Directory bool `json:"directory"`
	// Size 以字节计。
	Size int `json:"size"`
	// Hash 是文件 SHA256，目录为空。
	Hash string `json:"hash"`
	// Mode 是原始执行位。
	Mode uint32 `json:"mode"`
	// Executable 是计入脚本首行后的有效运行权限。
	Executable bool `json:"executable"`
}

// archive 是内部格式，绝不接受 HTTP 提供的存档。
type archive struct {
	// Entries 按路径升序，路径与文件长度均由 JSON 编码分隔。
	Entries []Entry
	// Data 按对应文件路径保存原始字节。
	Data map[string][]byte
}

// Snapshot 从同一次读取生成规范清单、摘要和存档，供事务发布。
//
// files, digest, raw := bundle.Snapshot()
func (b *ChatBundle) Snapshot() ([]Entry, string, []byte) {
	a := archive{Data: map[string][]byte{}}
	for _, d := range b.directories {
		a.Entries = append(a.Entries, Entry{Path: d, Directory: true})
	}
	for _, f := range b.files {
		a.Entries = append(a.Entries, Entry{Path: f.Path, Size: len(f.Data), Hash: fmt.Sprintf("%x", sha256.Sum256(f.Data)), Mode: f.mode, Executable: f.executable})
		a.Data[f.Path] = f.Data
	}
	sort.Slice(a.Entries, func(i, j int) bool { return a.Entries[i].Path < a.Entries[j].Path })
	manifest, _ := json.Marshal(a.Entries)
	raw, _ := json.Marshal(a)
	return a.Entries, fmt.Sprintf("%x", sha256.Sum256(append([]byte("skill-v1\x00"), manifest...))), raw
}

// Restore 从受控版本库恢复，复核路径、文件限额、主说明和完整清单后才允许暂存。
//
// bundle, err := skills.Restore(raw, digest)
func Restore(raw []byte, digest string) (*ChatBundle, error) {
	var a archive
	if json.Unmarshal(raw, &a) != nil || len(a.Entries) > maxChatEntries {
		return nil, ErrInput
	}
	b := &ChatBundle{}
	remaining := MaxBytes
	seen := map[string]bool{}
	for _, e := range a.Entries {
		k := strings.ToLower(e.Path)
		if !validPath(e.Path) || seen[k] {
			return nil, ErrInput
		}
		seen[k] = true
		if e.Directory {
			b.directories = append(b.directories, e.Path)
			continue
		}
		data, ok := a.Data[e.Path]
		remaining -= len(data)
		if !ok || remaining < 0 || len(b.files) >= MaxFiles {
			return nil, ErrInput
		}
		b.files = append(b.files, chatFile{File: File{Path: e.Path, Data: data}, executable: e.Executable, mode: e.Mode})
		if e.Path == MainFile {
			b.main = string(data)
		}
	}
	if _, actual, _ := b.Snapshot(); actual != digest || b.main == "" || len(b.main) > maxMarkdown {
		return nil, ErrInput
	}
	return b, nil
}

// SystemBundle 将已通过 Library.Preview 的内嵌包转换为不可执行的只读快照。
// 例如 files, digest, raw := skills.SystemBundle(pack).Snapshot()。
func SystemBundle(pack Package) *ChatBundle {
	b := &ChatBundle{}
	for _, f := range pack.Files {
		b.files = append(b.files, chatFile{File: f})
		if f.Path == MainFile {
			b.main = string(f.Data)
		}
	}
	return b
}

// PersonalCopy 返回给个人库重新校验的文件集合，不带授权和执行权限。
func (b *ChatBundle) PersonalCopy(slug string) Package {
	p := Package{ID: slug}
	for _, f := range b.files {
		p.Files = append(p.Files, f.File)
	}
	return p
}
