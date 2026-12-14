// Package main 以产品名称构建并运行源码版 Desktop，供各平台启动脚本共用。
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand"
)

// main 在 Desktop 模块运行，原样转交桌面参数。构建或启动失败时报告错误并退出。
func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

// run 构建到 Desktop 能识别的开发目录。为每次启动分配独立目录，等待窗口进程退出后清理。
func run(args []string) error {
	dir := filepath.Join(".mygo", "dev")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, "source-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(stage); err != nil {
			log.Printf("清理开发程序目录: %v", err)
		}
	}()
	goTool := filepath.Join(runtime.GOROOT(), "bin", "go")
	// 与 MyGo 一样保留品牌的空格和大小写，把文件系统保留字符替换为连字符。
	name := strings.Map(func(char rune) rune {
		if char < ' ' || strings.ContainsRune(`/\:*?"<>|`, char) {
			return '-'
		}
		return char
	}, strings.TrimSpace(brand.Name()))
	if runtime.GOOS == "windows" {
		goTool += ".exe"
		name += ".exe"
	}
	executable := filepath.Join(stage, name)
	// 终端的 Ctrl+C 同时到达子进程。保留启动器直到子进程退出，确保临时文件被清理。
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	build := exec.Command(goTool, "build", "-o", executable, "./cmd/yqm-desktop")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("构建源码版: %w", err)
	}
	desktop := exec.Command(executable, args...)
	desktop.Stdin, desktop.Stdout, desktop.Stderr = os.Stdin, os.Stdout, os.Stderr
	return desktop.Run()
}
