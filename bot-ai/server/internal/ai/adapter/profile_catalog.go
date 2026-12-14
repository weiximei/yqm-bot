package adapter

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
)

// InspectProfileOptions 按已保存连接的执行策略读取可选模型和等级。
//
//	options, err := adapter.InspectProfileOptions(ctx, model, "", true)
func InspectProfileOptions(ctx context.Context, model ai.Model, selected string, allModels bool) (ai.Catalog, error) {
	switch local := model.(type) {
	case *codexAppServer:
		return local.options(ctx, selected)
	case *acpModel:
		copy := *local
		copy.model = ""
		result, err := inspectOptions(ctx, &copy, ai.Preferences{Model: selected}, allModels)
		if local.brand == acpClaude && (err != nil || len(result.Models) == 0) && ctx.Err() == nil {
			return configuredClaudeOptions(local.environment()), nil
		}
		result.Source = ai.CatalogToolOptions
		return result, err
	case *sdkModel:
		if local.provider == ai.ProviderClaude {
			return configuredClaudeOptions(local.sdkEnvironment()), nil
		}
	}
	return emptyCatalog(), nil
}

// emptyCatalog 保持 JSON 集合形状一致，即使工具没有公开目录。
func emptyCatalog() ai.Catalog { return ai.Catalog{Models: []ai.Option{}, Efforts: []ai.Option{}} }

// configuredClaudeOptions 只投影有效环境的模型 ID 和未配置的官方别名。
func configuredClaudeOptions(env []string) ai.Catalog {
	result := emptyCatalog()
	result.Source = ai.CatalogClaudeAliases
	for _, item := range []struct{ key, alias, name string }{
		{"ANTHROPIC_MODEL", "", "当前配置"},
		{"ANTHROPIC_DEFAULT_SONNET_MODEL", "sonnet", "Sonnet"},
		{"ANTHROPIC_DEFAULT_OPUS_MODEL", "opus", "Opus"},
		{"ANTHROPIC_DEFAULT_HAIKU_MODEL", "haiku", "Haiku"},
	} {
		model := configuredValue(env, item.key)
		if strings.TrimSpace(model) != "" && len(model) <= 160 && !strings.ContainsAny(model, "\x00\r\n") {
			result.Source = ai.CatalogLocalModels
			option := ai.Option{Value: model, Label: model + "（" + item.name + "）"}
			if item.alias != "" {
				// 选用公开别名，让 CLI 继续按当前网关设置解析其映射。
				option.Value = item.alias
			}
			result.Models = append(result.Models, option)
		} else if item.alias != "" {
			result.Models = append(result.Models, ai.Option{Value: item.alias, Label: item.name})
		}
	}
	return result
}

// options 仅调用握手和 model/list；无会话、用户消息或工作区权限。
func (m *codexAppServer) options(ctx context.Context, selected string) (ai.Catalog, error) {
	result := emptyCatalog()
	dir, err := os.MkdirTemp("", "yqm-codex-models-")
	if err != nil {
		return result, ai.ErrUnavailable
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := diagnosticCommand(toolAccountModel(m), m.tool, "app-server", "--listen", "stdio://")
	cmd.Dir = dir
	job, err := process.Start(cmd)
	if err != nil {
		return result, ai.ErrUnavailable
	}
	cleanup := sync.OnceFunc(job.Stop)
	defer cleanup()
	stop := context.AfterFunc(ctx, cleanup)
	defer stop()
	frames := make(chan appFrame, 8)
	go readAppFrames(ctx, job.Output, frames)
	encoder := json.NewEncoder(job.Input)
	if err := writeAppFrame(encoder, appInitialize, 1, map[string]any{
		"clientInfo": map[string]string{"name": "yqm_bot", "title": brand.Name(), "version": "1.0.0"},
	}); err != nil {
		return result, ai.ErrUnavailable
	}
	if _, err := catalogFrame(ctx, frames, "1"); err != nil {
		return result, err
	}
	if err := writeAppFrame(encoder, appInitialized, 0, nil); err != nil {
		return result, ai.ErrUnavailable
	}
	cursor := ""
	for page := 2; page <= 3; page++ {
		params := map[string]any{"limit": 100, "includeHidden": false}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if err := writeAppFrame(encoder, appModelList, page, params); err != nil {
			return result, ai.ErrUnavailable
		}
		payload, err := catalogFrame(ctx, frames, strconv.Itoa(page))
		if err != nil {
			return result, err
		}
		var parsed struct {
			Data []struct {
				Model   string `json:"model"`
				Name    string `json:"displayName"`
				Default bool   `json:"isDefault"`
				Efforts []struct {
					Value ai.Effort `json:"reasoningEffort"`
				} `json:"supportedReasoningEfforts"`
			} `json:"data"`
			Cursor string `json:"nextCursor"`
		}
		if json.Unmarshal(payload, &parsed) != nil || parsed.Data == nil {
			return result, ai.ErrUnavailable
		}
		for _, entry := range parsed.Data[:min(100, len(parsed.Data))] {
			if entry.Model == "" || len(entry.Model) > 160 || entry.Name == "" || len(entry.Name) > 200 {
				continue
			}
			result.Models = append(result.Models, ai.Option{Value: entry.Model, Label: entry.Name})
			if entry.Model == selected || (selected == "" && entry.Default) {
				for _, effort := range entry.Efforts[:min(20, len(entry.Efforts))] {
					if effort.Value != ai.EffortDefault && ai.KnownEffort(effort.Value) {
						result.Efforts = append(result.Efforts, ai.Option{Value: string(effort.Value), Label: string(effort.Value)})
					}
				}
			}
		}
		cursor = parsed.Cursor
		if cursor == "" || len(cursor) > 2048 {
			break
		}
	}
	result.Source = ai.CatalogToolOptions
	return result, nil
}

// catalogFrame 只接收匹配已发请求 ID 的 App Server 响应。
func catalogFrame(ctx context.Context, frames <-chan appFrame, id string) (json.RawMessage, error) {
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case frame, ok := <-frames:
			if !ok || (len(frame.Error) != 0 && string(frame.Error) != "null" && string(frame.ID) == id) {
				return nil, ai.ErrUnavailable
			}
			if frame.Method == "" && string(frame.ID) == id {
				return frame.Result, nil
			}
		}
	}
}
