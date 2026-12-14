package adapter

import (
	"errors"
	"slices"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestRestrictedExecutionPolicy 核对后台会关闭 Pi 与官方 ACP 的工具，无此能力的 ACP 应拒绝受理。
func TestRestrictedExecutionPolicy(t *testing.T) {
	pi := PiModel{Preferences: ai.Preferences{Model: "fixture-model"}}
	restricted, err := ExecutionModel(pi, ai.AccessRestricted)
	if err != nil {
		t.Fatal(err)
	}
	args := restricted.(PiModel).rpcArguments()
	for _, flag := range []string{"--no-tools", "--no-extensions", "--no-skills", "--no-prompt-templates", "--no-context-files"} {
		if !slices.Contains(args, flag) || slices.Contains(pi.rpcArguments(), flag) {
			t.Errorf("独立后台快照须关闭 %s，交互会话保持配置", flag)
		}
	}
	if !slices.Contains(args, "--model=fixture-model") {
		t.Fatal("限制工具后须保留模型选择")
	}
	acp := &acpModel{brand: acpClaude, agentTools: true, manualApproval: true, permissionSelection: ai.PermissionSelection{Value: "fixture-approval"}}
	restricted, err = ExecutionModel(acp, ai.AccessRestricted)
	if err != nil {
		t.Fatal(err)
	}
	config := restricted.(*acpModel)
	if config.agentTools || config.manualApproval || config.permissionSelection.Value != "" || !acp.agentTools {
		t.Fatal("限制权限须局限于本轮模型快照")
	}
	if _, err := ExecutionModel(&acpModel{brand: acpExternal}, ai.AccessRestricted); !errors.Is(err, ai.ErrRestrictedTools) {
		t.Fatalf("未知外部工具策略应明确拒绝: %v", err)
	}
}
