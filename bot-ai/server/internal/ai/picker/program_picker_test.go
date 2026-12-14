package picker

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestValidateChosenProgram 验证系统选择结果只能指向对应品牌且可执行的文件。
func TestValidateChosenProgram(t *testing.T) {
	root := filepath.Join(t.TempDir(), "带 空格")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	tool := "codex"
	if runtime.GOOS == "windows" {
		tool += ".exe"
	}
	path := filepath.Join(root, tool)
	if err := os.WriteFile(path, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if err := validateChosenProgram(ai.ProviderCodex, ai.ModeACP, path); err != nil {
		t.Fatal(err)
	}
	if err := validateChosenProgram(ai.ProviderClaude, ai.ModeACP, path); !errors.Is(err, ErrProgramSelectionInvalid) {
		t.Fatalf("wrong brand: %v", err)
	}
	if err := validateChosenProgram(ai.ProviderExternal, ai.ModeACP, root); !errors.Is(err, ErrProgramSelectionInvalid) {
		t.Fatalf("directory: %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := exec.LookPath(path); err == nil {
			t.Fatal("fixture unexpectedly executable")
		}
		if err := validateChosenProgram(ai.ProviderCodex, ai.ModeACP, path); !errors.Is(err, ErrProgramSelectionInvalid) {
			t.Fatalf("unexecutable file: %v", err)
		}
	}
}
