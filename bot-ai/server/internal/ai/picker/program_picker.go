// Package picker 使用各平台的系统窗口选择工作区或本机工具。
package picker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

var (
	// ErrProgramPickerBusy 表示本机已有一个程序选择窗口。
	ErrProgramPickerBusy = errors.New("已有程序选择窗口，请先完成选择")
	// ErrProgramPickerUnavailable 表示系统没有可用的图形选择器。
	ErrProgramPickerUnavailable = errors.New("无法打开系统文件选择器，请手动填写本机程序路径")
	// ErrProgramSelectionInvalid 表示品牌、方式或选中的程序无效。
	ErrProgramSelectionInvalid = errors.New("程序选择无效")
)

// ProgramPicker 管理工作台唯一的原生文件选择窗口。零值可用，选择不会执行或保存程序。
//
//	var picker picker.ProgramPicker
//	path, err := picker.Choose(ctx, ai.ProviderCodex, ai.ModeACP)
type ProgramPicker struct {
	// active 避免同一 Go 服务因重复点击打开多个系统窗口。
	active sync.Mutex
}

// Choose 使用本机文件对话框返回已校验的路径；取消返回空串，上下文结束时关闭子进程。
func (picker *ProgramPicker) Choose(ctx context.Context, provider ai.Provider, mode ai.Mode) (string, error) {
	if !ai.ValidProfileMode(provider, mode) {
		return "", fmt.Errorf("%w：当前品牌和接入方式不支持选择程序", ErrProgramSelectionInvalid)
	}
	path, err := picker.choose(ctx, pickerProgram)
	if path == "" || err != nil {
		return path, err
	}
	if err := validateChosenProgram(provider, mode, path); err != nil {
		return "", err
	}
	return path, nil
}

// pickerKind 将程序和目录选择限定为系统预设，不接受窗口脚本。
type pickerKind string

const (
	// pickerProgram 选择可执行程序。
	pickerProgram pickerKind = "program"
	// pickerDirectory 选择已存在的本机目录。
	pickerDirectory pickerKind = "directory"
)

// ChooseDirectory 打开同一服务的原生目录窗口。取消返回空路径，成功后重新核对本机目录。
func (picker *ProgramPicker) ChooseDirectory(ctx context.Context) (string, error) {
	path, err := picker.choose(ctx, pickerDirectory)
	if path == "" || err != nil {
		return path, err
	}
	return ai.WorkspacePath(path)
}

// choose 执行固定系统窗口命令，同一时间只允许一个选择请求。
func (picker *ProgramPicker) choose(ctx context.Context, kind pickerKind) (string, error) {
	if !picker.active.TryLock() {
		return "", ErrProgramPickerBusy
	}
	defer picker.active.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd, err := pickerCommand(ctx, kind)
	if err != nil {
		return "", err
	}
	var stdout, stderr localprogram.Output
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var exitErr *exec.ExitError
		if runtime.GOOS == "linux" && errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && stderr.String() == "" {
			return "", nil
		}
		return "", ErrProgramPickerUnavailable
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	path := strings.TrimSuffix(strings.TrimSuffix(stdout.String(), "\n"), "\r")
	if path == "" {
		return "", nil
	}
	return path, nil
}

// validateChosenProgram 复用连接的品牌和接入方式规则，并核对文件存在且可执行。
func validateChosenProgram(provider ai.Provider, mode ai.Mode, path string) error {
	if err := ai.ValidateProfileCommand(provider, mode, path); err != nil {
		return fmt.Errorf("%w：%s", ErrProgramSelectionInvalid, err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%w：请选择本机可执行文件", ErrProgramSelectionInvalid)
	}
	if _, err := exec.LookPath(path); err != nil {
		return fmt.Errorf("%w：所选文件没有执行权限", ErrProgramSelectionInvalid)
	}
	return nil
}
