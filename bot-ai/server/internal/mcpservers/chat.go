package mcpservers

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// ChatServers 取得当前聊天可用的设置快照。stdio 使用同一修订已有的主动检查确认。
// 此方法只读取数据库和解析程序路径，不启动服务器。
func (s *Service) ChatServers(ctx context.Context, connection, workspace string) ([]ai.ChatMCP, error) {
	rows, err := s.repo.list(ctx)
	if err != nil {
		return nil, err
	}
	var servers []ai.ChatMCP
	for _, item := range rows {
		if !item.Enabled || slices.Contains(item.Scope.DisabledConnections, connection) ||
			item.Scope.FutureWorkspaces == slices.Contains(item.Scope.WorkspaceIDs, workspace) {
			continue
		}
		server := ai.ChatMCP{
			Name: "platform_" + strings.ReplaceAll(item.ID, "-", ""), DisplayName: item.Name,
			URL: item.URL, Args: item.Args,
		}
		if item.Transport == Stdio {
			if item.Check == nil {
				continue
			}
			program, err := exec.LookPath(item.Command)
			if err != nil || !filepath.IsAbs(program) {
				continue
			}
			server.Command = program
		}
		secrets, err := s.open(item)
		if err != nil {
			return nil, err
		}
		server.Credentials = secrets
		servers = append(servers, server)
	}
	return servers, nil
}
