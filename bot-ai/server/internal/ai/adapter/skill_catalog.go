package adapter

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/skillcatalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
)

// InspectSkills 选择当前连接的原生目录或本机 Skill 发现策略，仅返回公开建议。
// folder 是服务确认的工作目录，空值使用临时目录。读取不会提交模型轮次。
//
//	catalog, err := adapter.InspectSkills(ctx, model, folder, selectedModel)
func InspectSkills(ctx context.Context, model ai.Model, folder, selectedModel string) (ai.SkillCatalog, error) {
	result := ai.SkillCatalog{Source: ai.SkillUnavailable, Skills: []ai.SkillSuggestion{}}
	var cleanup func()
	var err error
	if folder == "" {
		folder, cleanup, err = nativeDirectory("", "", "yqm-cli-skills-")
		if err != nil {
			return result, ai.ErrUnavailable
		}
		defer cleanup()
	}
	folder, err = ai.WorkspacePath(folder)
	if err != nil {
		return result, err
	}
	probe, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var entries []ai.SkillSuggestion
	var prefix string
	if pi, ok := model.(PiModel); ok {
		result.Source, prefix = ai.SkillNative, "/skill:"
		entries, err = piSkills(probe, pi, folder)
	} else if local := toolAccountModel(model); local != nil {
		switch {
		case local.brand == acpCodex:
			result.Source, prefix = ai.SkillNative, "$"
			if acp, ok := WithAgentTools(model).(*acpModel); ok {
				entries, err = codexACPSkills(probe, acp, folder, selectedModel)
			} else {
				entries, err = codexSkills(probe, local, folder)
			}
		case local.brand == acpClaude:
			result.Source, prefix = ai.SkillLocal, "/"
			entries = claudeSkills(probe, local, folder)
		case local.brand == acpGoogle, local.openCode:
			result.Source, prefix = ai.SkillLocal, "/"
			if local.openCode {
				prefix = "@"
			}
			entries = localSkills(probe, local, folder)
		}
	}
	if err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if probe.Err() != nil && len(entries) == 0 {
		return result, probe.Err()
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if !isCLIInvocationName(entry.Name) || seen[entry.Name] {
			continue
		}
		seen[entry.Name] = true
		entry.Description = publicToolText(entry.Description, 300)
		if entry.Insert == "" {
			entry.Insert = prefix + entry.Name
		}
		if entry.Origin != ai.ChatOriginProject {
			entry.Origin = ai.ChatOriginCLI
		}
		result.Skills = append(result.Skills, entry)
	}
	slices.SortFunc(result.Skills, func(a, b ai.SkillSuggestion) int { return cmp.Compare(a.Name, b.Name) })
	return result, nil
}

// codexACPSkills 用当前工作目录的 ACP 命令确定可选范围，App Server 补项目出处并兼容旧版本。
func codexACPSkills(ctx context.Context, model *acpModel, folder, selectedModel string) ([]ai.SkillSuggestion, error) {
	var fallback []ai.SkillSuggestion
	var fallbackErr error
	var read sync.WaitGroup
	read.Go(func() {
		fallback, fallbackErr = codexSkills(ctx, model, folder)
	})
	commands, acpErr := inspectACPCommands(ctx, model, folder, selectedModel)
	read.Wait()

	metadata := make(map[string]ai.SkillSuggestion, len(fallback))
	for _, entry := range fallback {
		metadata[entry.Name] = entry
	}
	var result []ai.SkillSuggestion
	for _, command := range commands {
		if !isCodexSkillCommand(command.Name) {
			continue
		}
		name := command.Name[1:]
		entry := metadata[name]
		entry.Name, entry.Insert = name, command.Name
		if command.Description != "" {
			entry.Description = command.Description
		}
		result = append(result, entry)
	}
	if len(result) > 0 {
		return result, nil
	}
	if fallbackErr == nil {
		return fallback, nil
	}
	return nil, errors.Join(acpErr, fallbackErr)
}

// codexSkills 从真正的 Codex App Server 读取启用项，ACP 连接复用同一 CLI 与环境。
func codexSkills(ctx context.Context, local *acpModel, folder string) ([]ai.SkillSuggestion, error) {
	if local.tool == "" {
		return nil, ai.ErrUnavailable
	}
	cmd := diagnosticCommand(local, local.tool, "app-server", "--listen", "stdio://")
	cmd.Dir = folder
	return readCodexSkills(ctx, cmd, folder)
}

// readCodexSkills 仅握手和读取 skills/list，取消请求时停止本地子进程。
func readCodexSkills(ctx context.Context, cmd *exec.Cmd, folder string) ([]ai.SkillSuggestion, error) {
	job, err := process.Start(cmd)
	if err != nil {
		return nil, ai.ErrUnavailable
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
		return nil, ai.ErrUnavailable
	}
	if _, err := catalogFrame(ctx, frames, "1"); err != nil {
		return nil, err
	}
	if err := writeAppFrame(encoder, appInitialized, 0, nil); err != nil {
		return nil, ai.ErrUnavailable
	}
	if err := writeAppFrame(encoder, appSkillList, 2, map[string]any{"cwds": []string{folder}, "forceReload": true}); err != nil {
		return nil, ai.ErrUnavailable
	}
	payload, err := catalogFrame(ctx, frames, "2")
	if err != nil {
		return nil, err
	}
	var parsed struct {
		// Data 为本次查询得到的各工作目录目录。
		Data []struct {
			// Skills 含有启用的和禁用的 Skill，仅投影启用项。
			Skills []struct {
				ai.SkillSuggestion
				// Enabled 表示工具当前允许使用该 Skill。
				Enabled bool `json:"enabled"`
				// Scope 由 Codex 标注目录所属范围，repo 表示项目。
				Scope string `json:"scope"`
			} `json:"skills"`
		} `json:"data"`
	}
	if json.Unmarshal(payload, &parsed) != nil || parsed.Data == nil {
		return nil, ai.ErrUnavailable
	}
	var result []ai.SkillSuggestion
	for _, entry := range parsed.Data {
		for _, skill := range entry.Skills {
			if skill.Enabled {
				if skill.Scope == "repo" {
					skill.Origin = ai.ChatOriginProject
				}
				result = append(result, skill.SkillSuggestion)
			}
		}
	}
	return result, nil
}

// piSkills 查询 RPC 的命令目录，仅使用 Pi 标记为 skill 的项。
func piSkills(ctx context.Context, model PiModel, folder string) ([]ai.SkillSuggestion, error) {
	cmd := exec.CommandContext(ctx, model.Runtime.Node, append(piArguments(model.Runtime, model.Preferences), "--mode", "rpc", "--no-session")...)
	cmd.Dir = folder
	cmd.Env = (&acpModel{profileEnvironment: model.Environment}).environment()
	job, err := process.Start(cmd)
	if err != nil {
		return nil, ai.ErrUnavailable
	}
	cleanup := sync.OnceFunc(job.Stop)
	defer cleanup()
	stop := context.AfterFunc(ctx, cleanup)
	defer stop()
	if json.NewEncoder(job.Input).Encode(map[string]string{"type": "get_commands", "id": "skills"}) != nil {
		return nil, ai.ErrUnavailable
	}
	scanner := bufio.NewScanner(job.Output)
	scanner.Buffer(make([]byte, 8192), 4<<20)
	for scanner.Scan() {
		var frame struct {
			// Command 返回 RPC 请求类型。
			Command string `json:"command"`
			// Success 是 Pi 的确认状态。
			Success bool `json:"success"`
			// Data 是命令目录，其他 RPC 事件不检查。
			Data struct {
				// Commands 含扩展、提示词和 Skill。
				Commands []struct {
					ai.SkillSuggestion
					// Source 区分目录项来自何种资源。
					Source string `json:"source"`
				} `json:"commands"`
			} `json:"data"`
		}
		if json.Unmarshal(scanner.Bytes(), &frame) != nil || frame.Command != "get_commands" {
			continue
		}
		if !frame.Success || frame.Data.Commands == nil {
			return nil, ai.ErrUnavailable
		}
		var result []ai.SkillSuggestion
		for _, item := range frame.Data.Commands {
			if item.Source == "skill" {
				item.Name = strings.TrimPrefix(item.Name, "skill:")
				result = append(result, item.SkillSuggestion)
			}
		}
		return result, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, ai.ErrUnavailable
}

// localSkills 仅探查已知 CLI 目录。靠近当前目录的同名 Skill 优先于全局定义。
func localSkills(ctx context.Context, model *acpModel, folder string) []ai.SkillSuggestion {
	home, _ := os.UserHomeDir()
	env := model.environment()
	var relative, global []string
	var nameFromFolder bool
	switch {
	case model.brand == acpClaude:
		nameFromFolder = true
		relative = []string{".claude/skills"}
		config := configuredValue(env, "CLAUDE_CONFIG_DIR")
		if filepath.IsAbs(config) {
			global = []string{filepath.Join(config, "skills")}
		} else if home != "" {
			global = []string{filepath.Join(home, ".claude", "skills")}
		}
	case model.brand == acpGoogle:
		relative = []string{".agents/skills"}
		if home != "" {
			for _, value := range []string{".gemini/antigravity-cli/skills", ".gemini/skills", ".gemini/config/skills", ".agents/skills"} {
				global = append(global, filepath.Join(home, value))
			}
		}
	case model.openCode:
		nameFromFolder = true
		relative = []string{".opencode/skills", ".agents/skills", ".claude/skills"}
		if config, err := os.UserConfigDir(); err == nil {
			global = append(global, filepath.Join(config, "opencode", "skills"))
		}
		if home != "" {
			global = append(global, filepath.Join(home, ".agents", "skills"), filepath.Join(home, ".claude", "skills"))
		}
	}
	dirs := projectSkillDirectories(folder, home, relative)
	for _, item := range global {
		dirs = append(dirs, skillcatalog.Directory{Path: item})
	}
	if model.brand == acpClaude && model.tool != "" {
		dirs = append(dirs, claudePluginSkillDirs(ctx, model, folder)...)
	}
	return skillcatalog.Read(ctx, dirs, nameFromFolder)
}

// projectSkillDirectories 生成项目及其 CLI 可见父目录中的已知 Skill 路径。
func projectSkillDirectories(folder, home string, relative []string) []skillcatalog.Directory {
	var dirs []skillcatalog.Directory
	for current := folder; ; current = filepath.Dir(current) {
		for _, item := range relative {
			dirs = append(dirs, skillcatalog.Directory{Path: filepath.Join(current, item), Origin: ai.ChatOriginProject})
		}
		_, git := os.Lstat(filepath.Join(current, ".git"))
		if git == nil || current == home || current == filepath.Dir(current) {
			break
		}
	}
	return dirs
}

// claudePluginSkillDirs 通过官方 CLI 取得当前启用的插件，只读取其本机 skills 目录。
// 对未提供目录的内置插件和旧版本保持个人、项目目录可用。
func claudePluginSkillDirs(ctx context.Context, model *acpModel, folder string) []skillcatalog.Directory {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := diagnosticCommand(model, model.tool, "plugin", "list", "--json")
	cmd.Dir = folder
	job, err := process.Start(cmd)
	if err != nil {
		return nil
	}
	cleanup := sync.OnceFunc(job.Stop)
	defer cleanup()
	stop := context.AfterFunc(ctx, cleanup)
	defer stop()
	data, err := io.ReadAll(io.LimitReader(job.Output, 4<<20))
	if err != nil {
		return nil
	}
	var plugins []struct {
		// ID 为 CLI 提供的名称和市场标识。
		ID string `json:"id"`
		// Enabled 表示当前环境启用该插件。
		Enabled bool `json:"enabled"`
		// InstallPath 是 CLI 已解析的本机安装路径。
		InstallPath string `json:"installPath"`
	}
	if json.Unmarshal(data, &plugins) != nil {
		return nil
	}
	var dirs []skillcatalog.Directory
	for _, entry := range plugins {
		name, _, _ := strings.Cut(entry.ID, "@")
		if !entry.Enabled || !isCLIInvocationName(name) {
			continue
		}
		root, err := ai.WorkspacePath(entry.InstallPath)
		if err == nil {
			dirs = append(dirs, skillcatalog.Directory{Path: filepath.Join(root, "skills"), Namespace: name + ":"})
		}
	}
	return dirs
}
