package adapter

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"slices"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/skillcatalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
)

// claudeBundledSkills 记录官方命令参考标记为 Skill 的内置命令。
// 只分类 CLI 本次实际返回的项，不补发别名或当前版本不可用的名称。
// https://code.claude.com/docs/en/commands
var claudeBundledSkills = []string{
	"artifact-capabilities", "artifact-diagramming", "batch", "claude-api", "claude-approvals",
	"claude-in-chrome", "code-review", "dataviz", "debug", "design", "design-sync", "doctor",
	"eval-builder", "fewer-permission-prompts", "loop", "motion", "run", "run-skill-generator",
	"ship", "simplify", "slides", "steward", "update-config", "verify", "whiteboard", "workflow-authoring",
}

// claudeSkills 读取 Claude 启动时公布的 Skill 和自定义命令。启动查询不可用时发现本机文件。
func claudeSkills(ctx context.Context, model *acpModel, folder string) []ai.SkillSuggestion {
	if model.tool != "" {
		if result := claudeStartupSkills(ctx, model, folder); result != nil {
			home, _ := os.UserHomeDir()
			local := skillcatalog.Read(ctx, projectSkillDirectories(folder, home, []string{".claude/skills"}), true)
			for i := range result {
				if slices.ContainsFunc(local, func(item ai.SkillSuggestion) bool { return item.Name == result[i].Name }) {
					result[i].Origin = ai.ChatOriginProject
				}
			}
			return result
		}
	}
	return localSkills(ctx, model, folder)
}

// claudeStartupSkills 仅发送初始化控制帧，避免提交消息、创建聊天记录或启动 MCP 服务。
func claudeStartupSkills(ctx context.Context, model *acpModel, folder string) []ai.SkillSuggestion {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := diagnosticCommand(model, model.tool, "--print", "--verbose", "--input-format", "stream-json",
		"--output-format", "stream-json", "--no-session-persistence", "--setting-sources", "user,project,local",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`)
	cmd.Dir = folder
	job, err := process.Start(cmd)
	if err != nil {
		return nil
	}
	cleanup := sync.OnceFunc(job.Stop)
	defer cleanup()
	stop := context.AfterFunc(ctx, cleanup)
	defer stop()
	if err := json.NewEncoder(job.Input).Encode(map[string]any{
		"type": "control_request", "request_id": "skills", "request": map[string]string{"subtype": "initialize"},
	}); err != nil {
		return nil
	}
	scanner := bufio.NewScanner(job.Output)
	scanner.Buffer(make([]byte, 8192), 4<<20)
	for scanner.Scan() {
		var frame struct {
			// Response 是初始化回执，其他通知不提供目录。
			Response struct {
				// ID 匹配本次唯一的控制请求。
				ID string `json:"request_id"`
				// Value 包含 Claude 当前公开的命令目录。
				Value struct {
					// Commands 混合内置命令、已启用的 Skill 和自定义命令。
					Commands []struct {
						ai.SkillSuggestion
						// Builtin 表示定义随当前版本发布。
						Builtin bool `json:"builtin"`
					} `json:"commands"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(scanner.Bytes(), &frame) != nil || frame.Response.ID != "skills" {
			continue
		}
		commands := frame.Response.Value.Commands
		if commands == nil {
			return nil
		}
		result := make([]ai.SkillSuggestion, 0, len(commands))
		for _, command := range commands {
			if !command.Builtin || slices.Contains(claudeBundledSkills, command.Name) {
				result = append(result, command.SkillSuggestion)
			}
		}
		return result
	}
	return nil
}
