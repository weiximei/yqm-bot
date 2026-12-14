package aiprofile

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// LaunchReview 是需要用户确认的连接启动投影，环境值不会写入回执。
type LaunchReview struct {
	// Name 是待保存连接的显示名称。
	Name string `json:"name"`
	// Command 是将被 Go 启动的本机可执行文件。
	Command string `json:"command"`
	// Args 是逐项传给进程的参数。
	Args []string `json:"args"`
	// Variables 为参与本次变更的变量名，不包含值。
	Variables []string `json:"variables,omitempty"`
	// External 表示用户指定程序需要确认启动权限。
	External bool `json:"external,omitempty"`
}

// TrustChallenge 将显式确认绑定到本次保存的完整草稿和修订。
type TrustChallenge struct {
	// Token 由本机服务签发，修改草稿或重启服务后失效。
	Token string `json:"token"`
	// Launches 只显示新增或修改了启动配置的外部连接。
	Launches []LaunchReview `json:"launches"`
}

// SaveUser 保存浏览器编辑的连接。发现未经确认的外部启动配置时返回确认数据，
// 不写入 SQLite。通过 Go 固定注册表安装和添加的工具使用独立的保存入口。
//
//	result, review, err := profiles.SaveUser(ctx, input, token)
func (s *Service) SaveUser(ctx context.Context, input Settings, token string) (Settings, *TrustChallenge, error) {
	saved, err := s.Load(ctx)
	if err != nil {
		return Settings{}, nil, err
	}
	if saved.Revision != input.Revision {
		return Settings{}, nil, conversation.ErrSettingsConflict
	}
	for _, profile := range input.Profiles {
		for _, variable := range profile.Environment {
			if !allowsProfileVariable(variable.Name) {
				return Settings{}, nil, bad("环境变量名不受支持")
			}
		}
	}
	launches := changedLaunches(saved.Profiles, input.Profiles)
	if len(launches) != 0 {
		expected, err := s.trustToken(input)
		if err != nil {
			return Settings{}, nil, err
		}
		if !hmac.Equal([]byte(token), []byte(expected)) {
			return Settings{}, &TrustChallenge{Token: expected, Launches: launches}, nil
		}
	}
	result, err := s.Save(ctx, input)
	return result, nil, err
}

// changedLaunches 对外部工具的启动修改和官方工具新增的自定义变量要求确认。
func changedLaunches(saved, draft []Profile) []LaunchReview {
	prior := make(map[string]Profile, len(saved))
	for _, profile := range saved {
		prior[profile.ID] = profile
	}
	var reviews []LaunchReview
	for _, profile := range draft {
		old := prior[profile.ID]
		external := profile.Provider == ai.ProviderExternal && profile.Mode == ai.ModeACP
		launchChanged := old.ID == "" || old.Command != profile.Command || old.Mode != profile.Mode ||
			!slices.Equal(old.Args, profile.Args) || !slices.EqualFunc(old.Environment, profile.Environment,
			func(saved, next Environment) bool { return saved.Name == next.Name && next.Value == nil })
		var variables []string
		for _, variable := range profile.Environment {
			if external || (!knownProfileVariable(variable.Name) && variable.Value != nil) {
				variables = append(variables, variable.Name)
			}
		}
		if (external && launchChanged) || (!external && len(variables) > 0) {
			reviews = append(reviews, LaunchReview{Name: profile.Name, Command: profile.Command, Args: append([]string{}, profile.Args...), Variables: variables, External: external})
		}
	}
	return reviews
}

// trustToken 使用进程私有密钥签发草稿指纹，不保存用户输入过的凭据明文。
func (s *Service) trustToken(input Settings) (string, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	defer clear(data)
	digest := hmac.New(sha256.New, s.trustKey[:])
	_, _ = digest.Write(data)
	return base64.RawURLEncoding.EncodeToString(digest.Sum(nil)), nil
}
