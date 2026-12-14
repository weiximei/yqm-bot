package adapter

import (
	"context"
	"fmt"
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// stageSkill 统一 ACP 与原生 RPC 的暂存失败提示，保留当前请求的取消语义。
func stageSkill(ctx context.Context, bundle ai.ChatSkillFiles, parent string) (string, func(), error) {
	dir, cleanup, err := bundle.Stage(ctx, parent)
	if err == nil {
		return dir, cleanup, nil
	}
	if ctx.Err() != nil {
		return "", nil, ctx.Err()
	}
	return "", nil, ai.ErrChatSkillFiles
}

// bindSkillDirectory 将资源路径交给当前轮次的工具，保留已有项目工作目录。
func bindSkillDirectory(messages []ai.Text, directory string) []ai.Text {
	if directory == "" || len(messages) == 0 {
		return messages
	}
	next := slices.Clone(messages)
	last := &next[len(next)-1]
	last.Body = fmt.Sprintf(
		"本轮平台 Skill 的完整目录：%q\n说明中的相对模板、资料和脚本路径从该目录解析。项目操作仍以当前项目为准。按 Skill 指示使用所需文件或运行脚本，使用本机支持的解释器。临时 Skill 文件无需提交到仓库。\n\n%s",
		directory, last.Body,
	)
	return next
}
