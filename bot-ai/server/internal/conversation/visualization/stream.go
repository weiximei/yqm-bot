package visualization

import (
	"context"
	"encoding/json"
	"os"
	"strings"
)

// Codex 的私用区标记在 ACP 中作为文本增量交付。
const (
	// referenceStart 标识 Codex 原版可视化的 JSON 引用。
	referenceStart = "\uE200visualize\uE202"
	// referenceEnd 结束原生及归档引用。
	referenceEnd = "\uE201"
	// archiveStart 标识工作台自己的归档 JSON。
	archiveStart = "\uE200yqm-visualization\uE202"
	// 上限保留 Windows 长路径和 JSON 转义的空间，避免不完整标记积累。
	maxReferenceBytes = 8192
	// 每轮只归档有限数量的图，单轮最多占 8 MiB。
	maxVisualizations = 8
	unavailableText   = "\n\n可视化结果暂时无法显示。\n\n"
)

// displayMode 对应 Visualize 的内联尺寸，缺省为常规宽度。
type displayMode string

const (
	// wideMode 请求占用较宽的回复区域。
	wideMode displayMode = "wide"
)

// reference 是 Codex 在回复中嵌入的执行端文件引用。
type reference struct {
	// Path 是执行端的绝对路径，必须属于本轮写入目录。
	Path string `json:"path"`
	// Mode 可为空或指定宽版。
	Mode displayMode `json:"mode"`
	// Title 是可选的可视化标题。
	Title string `json:"title"`
}

// artifact 是进入公开回复和 SQLite 历史的产物引用，不含执行端路径。
type artifact struct {
	// ID 是已归档 HTML 的随机标识。
	ID string `json:"id"`
	// Mode 可为空或指定宽版。
	Mode displayMode `json:"mode,omitempty"`
	// Title 用于 iframe 无障碍名称，可为空。
	Title string `json:"title,omitempty"`
}

// Turn 在一轮串行回复流中转换 Visualize 引用。调用方在停止增量后再调用 Finish。
type Turn struct {
	// directory 是仅向本轮 ACP 分配的可写目录。
	directory string
	// store 管理长期归档。
	store *Store
	// context 控制新文件的归档。
	context context.Context
	// deliver 把正文或已归档引用交给现有回复流。
	deliver func(string) error
	// pending 包含尚未组成完整标记的尾部。
	pending string
	// discarding 表示当前标记过长，等待其结束符。
	discarding bool
	// count 是成功持久化的产物数量。
	count int
}

// Directory 返回本轮可写目录的绝对路径。
func (t *Turn) Directory() string { return t.directory }

// Close 删除本轮临时文件，已归档内容仍可从历史读取。
func (t *Turn) Close() { _ = os.RemoveAll(t.directory) }

// Write 立即交付普通文本，只缓存可能跨 ACP 增量的引用并传播下游错误。
func (t *Turn) Write(chunk string) error {
	t.pending += chunk
	for len(t.pending) > 0 {
		if t.discarding {
			end := strings.Index(t.pending, referenceEnd)
			if end < 0 {
				t.pending = markerSuffix(t.pending, referenceEnd)
				return nil
			}
			t.pending = t.pending[end+len(referenceEnd):]
			t.discarding = false
			continue
		}
		start := strings.Index(t.pending, referenceStart)
		if start < 0 {
			tail := markerSuffix(t.pending, referenceStart)
			text := t.pending[:len(t.pending)-len(tail)]
			t.pending = tail
			if text != "" {
				return t.deliver(text)
			}
			return nil
		}
		if start > 0 {
			if err := t.deliver(t.pending[:start]); err != nil {
				return err
			}
			t.pending = t.pending[start:]
		}
		payload := t.pending[len(referenceStart):]
		end := strings.Index(payload, referenceEnd)
		if end < 0 {
			if len(payload) <= maxReferenceBytes {
				return nil
			}
			t.pending = markerSuffix(payload, referenceEnd)
			t.discarding = true
			return t.deliver(unavailableText)
		}
		t.pending = payload[end+len(referenceEnd):]
		if err := t.deliver(t.resolve(payload[:end])); err != nil {
			return err
		}
	}
	return nil
}

// Finish 清理中断的引用，避免把执行端文件路径显示在聊天里。
func (t *Turn) Finish() error {
	if t.pending == "" || t.discarding {
		return nil
	}
	t.pending = ""
	return t.deliver(unavailableText)
}

// resolve 验证完整引用、归档文件并生成只包含公开元数据的标记。
func (t *Turn) resolve(payload string) string {
	var ref reference
	if t.context.Err() != nil || t.count >= maxVisualizations || len(payload) > maxReferenceBytes ||
		json.Unmarshal([]byte(payload), &ref) != nil {
		return unavailableText
	}
	id, err := t.store.archive(t.directory, ref.Path)
	if err != nil {
		return unavailableText
	}
	t.count++
	value := artifact{ID: id}
	if ref.Mode == wideMode {
		value.Mode = wideMode
	}
	if len(ref.Title) <= 240 {
		value.Title = strings.TrimSpace(ref.Title)
	}
	encoded, _ := json.Marshal(value)
	return "\n\n" + archiveStart + string(encoded) + referenceEnd + "\n\n"
}

// markerSuffix 找出文本尾部可能在下个增量补完的标记。
func markerSuffix(text, marker string) string {
	for length := min(len(text), len(marker)-1); length > 0; length-- {
		if suffix := text[len(text)-length:]; suffix == marker[:length] {
			return suffix
		}
	}
	return ""
}
