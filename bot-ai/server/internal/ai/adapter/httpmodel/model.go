// Package httpmodel 实现只接收文本的兼容 HTTP 流模型。
package httpmodel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// httpModel 通过明确配置的兼容接口读取文本，不接受客户端指定的网络地址。
type httpModel struct {
	// endpoint 是固定的 Chat Completions URL。
	endpoint string
	// key 只用于向该 URL 认证，留在 Go 内存。
	key string
	// model 是用户明确配置的模型身份。
	model string
	// client 拒绝重定向，响应读取期限由每轮上下文决定。
	client *http.Client
}

// New 校验配置出口。明文链路仅能指向本机文本模型。
//
//	model, err := httpmodel.New(baseURL, modelName, key)
func New(base, model, key string) (ai.Model, error) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return nil, fmt.Errorf("YQM_CODEX_BASE_URL 必须为有效的模型 API 基址")
	}
	loopback := strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
	if (u.Scheme != "https" && (u.Scheme != "http" || !loopback)) || model == "" {
		return nil, fmt.Errorf("HTTP 模式须设置 YQM_CODEX_MODEL，远程基址使用 HTTPS")
	}
	if !loopback && key == "" {
		return nil, fmt.Errorf("远程 HTTP 模式须设置 YQM_CODEX_API_KEY")
	}
	return &httpModel{endpoint: u.JoinPath("chat", "completions").String(), model: model, key: key,
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Mode 返回显式选用的 HTTP 方式。
func (*httpModel) Mode() ai.Mode { return ai.ModeHTTP }

// Name 返回连接配置中的模型名称。
func (model *httpModel) Name() string { return model.model }

// chatRequest 是纯文本兼容流请求，省略工具与扩展能力。
type chatRequest struct {
	// Model 是服务端选定的模型。
	Model string `json:"model"`
	// Messages 由 Go 从指定会话和 Bot 配置组装。
	Messages []ai.Text `json:"messages"`
	// Stream 固定为 true，使用事件流响应。
	Stream bool `json:"stream"`
}

// httpFinish 是兼容接口中有限的模型终止原因。
type httpFinish string

// httpStop 表示模型确认正常完成。
const httpStop httpFinish = "stop"

// httpChunk 是兼容流的最小正文投影。
type httpChunk struct {
	// Choices 是增量选项；只消费第 0 个选项。
	Choices []struct {
		// Index 是模型候选序号。
		Index int `json:"index"`
		// Finish 是明确完成原因，增量阶段为空。
		Finish httpFinish `json:"finish_reason"`
		// Delta 是本事件文本及是否尝试工具调用。
		Delta struct {
			// Text 是本次正文增量。
			Text string `json:"content"`
			// Refusal 是模型直接给用户的拒答正文。
			Refusal string `json:"refusal"`
			// ToolCalls 只用于拒绝非文本活动。
			ToolCalls []json.RawMessage `json:"tool_calls"`
			// FunctionCall 是旧接口的非文本调用字段。
			FunctionCall *json.RawMessage `json:"function_call"`
		} `json:"delta"`
	} `json:"choices"`
	// Error 表示服务方以事件返回的失败，原文不向 UI 透传。
	Error *json.RawMessage `json:"error"`
}

// Stream 向指定模型提交文本并逐个转发 SSE 正文事件。
func (model *httpModel) Stream(ctx context.Context, messages []ai.Text, delta func(string) error) error {
	payload, err := json.Marshal(chatRequest{Model: model.model, Messages: messages, Stream: true})
	if err != nil {
		return ai.ErrUpstream
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, model.endpoint, bytes.NewReader(payload))
	if err != nil {
		return ai.ErrUnavailable
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	if model.key != "" {
		request.Header.Set("Authorization", "Bearer "+model.key)
	}
	response, err := model.client.Do(request)
	if err != nil {
		return ai.ErrUpstream
	}
	defer response.Body.Close()
	kind, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if response.StatusCode != http.StatusOK || kind != "text/event-stream" {
		return ai.ErrUpstream
	}
	return readHTTPStream(response.Body, delta)
}

// readHTTPStream 解析多行 SSE 数据。成功需要正常的模型结束原因与完整流边界。
func readHTTPStream(body io.Reader, delta func(string) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 8192), 512<<10)
	var frame strings.Builder
	finished := false
	for scanner.Scan() {
		line := scanner.Text()
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			if frame.Len()+len(data)+1 > 512<<10 {
				return ai.ErrUpstream
			}
			frame.WriteString(strings.TrimPrefix(data, " "))
			frame.WriteByte('\n')
			continue
		}
		if line != "" || frame.Len() == 0 {
			continue
		}
		data := strings.TrimSpace(frame.String())
		frame.Reset()
		if data == "[DONE]" {
			if !finished {
				return ai.ErrUpstream
			}
			return nil
		}
		var chunk httpChunk
		if json.Unmarshal([]byte(data), &chunk) != nil || chunk.Error != nil {
			return ai.ErrUpstream
		}
		for _, choice := range chunk.Choices {
			if choice.Index != 0 {
				continue
			}
			if finished || len(choice.Delta.ToolCalls) > 0 || choice.Delta.FunctionCall != nil {
				return ai.ErrUpstream
			}
			if text := choice.Delta.Text + choice.Delta.Refusal; text != "" {
				if err := delta(text); err != nil {
					return err
				}
			}
			if choice.Finish != "" {
				if choice.Finish != httpStop {
					return ai.ErrUpstream
				}
				finished = true
			}
		}
	}
	return ai.ErrUpstream
}

// WithPreferences 复制 HTTP 策略，继续使用受信的固定服务地址和原有凭据。
func (model *httpModel) WithPreferences(preferences ai.Preferences) ai.Model {
	next := *model
	if preferences.Model != "" {
		next.model = preferences.Model
	}
	return &next
}

// ReviewDelivery 通过现有 HTTP 文本连接作一次独立复核。
func (m *httpModel) ReviewDelivery(ctx context.Context, input []ai.Text, delta func(string) error) error {
	return m.Stream(ctx, input, delta)
}
