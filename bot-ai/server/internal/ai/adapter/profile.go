package adapter

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// ProfileModel 装配固定品牌策略，并应用一次受理时的独立连接配置快照。
//
//	model, err := adapter.ProfileModel(base, launch)
func ProfileModel(base ai.Model, launch ai.ProfileLaunch) (ai.Model, error) {
	if err := ai.ValidateProfileCommand(launch.Provider, launch.Mode, launch.Command); err != nil {
		return nil, err
	}
	if launch.Command != "" {
		if _, err := exec.LookPath(launch.Command); err != nil {
			return nil, ai.ErrUnavailable
		}
	}
	if launch.Mode == ai.ModeSDK {
		return newSDKModel(base, launch)
	}
	if launch.Mode == ai.ModeAppServer {
		if launch.Provider != ai.ProviderCodex {
			return nil, ai.ErrUnavailable
		}
		tool, err := nativeProfilePath(base, launch.Command, "YQM_CODEX_BIN", "codex")
		if err != nil {
			return nil, ai.ErrUnavailable
		}
		return &codexAppServer{tool: tool, nativeRoot: launch.NativeRoot, preferences: launch.Preferences, environment: launch.Environment}, nil
	}
	var next acpModel
	if launch.Provider == ai.ProviderExternal {
		next = acpModel{brand: acpExternal, executable: launch.Command, profileArgs: launch.Args}
		program := strings.TrimSuffix(strings.ToLower(filepath.Base(launch.Command)), ".exe")
		if program == "node" && len(launch.Args) > 0 && filepath.IsAbs(launch.Args[0]) {
			switch strings.ToLower(filepath.Ext(launch.Args[0])) {
			case ".js", ".mjs", ".cjs":
				if info, err := os.Stat(launch.Args[0]); err != nil || !info.Mode().IsRegular() {
					return nil, ai.ErrUnavailable
				}
				next.entry, next.profileArgs = launch.Args[0], launch.Args[1:]
			}
		}
	} else {
		local, ok := base.(*acpModel)
		switch {
		case ok:
			next = *local
		case launch.Provider == ai.ProviderGoogle && launch.Command != "":
			next = acpModel{brand: acpGoogle}
		default:
			return nil, ai.ErrUnavailable
		}
		if launch.Command != "" {
			if launch.Provider == ai.ProviderGoogle {
				next.executable = launch.Command
				next.entry = ""
			} else {
				next.tool = launch.Command
			}
		}
	}
	next.profileEnvironment = launch.Environment
	if launch.NativeRoot != "" {
		next.nativeRoot = filepath.Join(launch.NativeRoot, "acp")
	}
	next.explicitModel = launch.Preferences.Model != ""
	return next.WithPreferences(launch.Preferences), nil
}

// nativeProfilePath 优先使用连接选择，再使用 Go 已登记的工具路径。
func nativeProfilePath(base ai.Model, explicit, environment, fallback string) (string, error) {
	if explicit != "" {
		return exec.LookPath(explicit)
	}
	if local, ok := base.(*acpModel); ok && local.tool != "" {
		return exec.LookPath(local.tool)
	}
	if configured := strings.TrimSpace(os.Getenv(environment)); configured != "" {
		return localprogram.Find(configured)
	}
	return localprogram.Find(fallback)
}
