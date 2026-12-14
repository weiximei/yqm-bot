// Package main 构建目标平台的 Go Server，再交给 MyGo 编译 Web 并组装桌面包。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// mygoModule 是 Desktop go.mod 已锁定的 MyGo 模块，打包入口使用相同版本。
const mygoModule = "github.com/egoist/mygo"

// main 在 Desktop 模块目录解析打包选项。任一步失败都终止打包并保留工具的错误输出。
func main() {
	platform := flag.String("platform", runtime.GOOS+"/"+runtime.GOARCH, "目标平台，如 darwin/arm64、darwin/universal、windows/amd64 或 linux/amd64")
	output := flag.String("o", "dist", "打包产物的输出目录")
	version := flag.String("version", "", "发布版本号，省略时在终端确认建议版本")
	installWeb := flag.Bool("install-web-deps", false, "确认版本后按锁文件安装 Web 依赖")
	skipDMG := flag.Bool("skip-dmg", false, "macOS 保留应用包，跳过 DMG")
	skipInstaller := flag.Bool("skip-installer", false, "Windows 跳过安装程序，保留可运行目录")
	requireInstaller := flag.Bool("require-installer", false, "Windows 正式打包必须生成 NSIS 安装程序")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("请使用 -platform 与 -o 指定打包目标和输出目录")
	}
	if *requireInstaller && *skipInstaller {
		log.Fatal("要求生成 Windows 安装程序时不能跳过安装程序")
	}
	selected, err := resolveVersion(*version)
	if err != nil {
		log.Fatal(err)
	}
	mygoFlags := []string{"-version", selected}
	if *skipDMG {
		mygoFlags = append(mygoFlags, "-skip-dmg")
	}
	if *skipInstaller {
		mygoFlags = append(mygoFlags, "-skip-installer")
	}
	if err := build(*platform, *output, mygoFlags, *requireInstaller, *installWeb); err != nil {
		log.Fatal(err)
	}
}

// build 按目标架构准备服务二进制，并委托同版本 MyGo 收集资源、打包和签名。
func build(platform, output string, mygoFlags []string, requireInstaller, installWeb bool) error {
	goos, goarch, ok := strings.Cut(platform, "/")
	if !ok || (goos != "darwin" && goos != "windows" && goos != "linux") ||
		(goarch != "arm64" && goarch != "amd64" && platform != "darwin/universal") {
		return fmt.Errorf("不支持的 Desktop 目标平台 %q", platform)
	}
	if requireInstaller && goos != "windows" {
		return fmt.Errorf("-require-installer 适用于 Windows，当前目标为 %s", platform)
	}
	desktopDir, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(desktopDir, "mygo.config.ts")); err != nil {
		return fmt.Errorf("请从 bot-ai/desktop 运行打包命令: %w", err)
	}
	if installWeb {
		command := exec.Command("npm", "--prefix", "../web", "ci")
		if runtime.GOOS == "windows" {
			// npm 在 Windows 通过 cmd 脚本分发。所有参数都是固定值。
			command = exec.Command("cmd.exe", "/d", "/c", "npm.cmd", "--prefix", "../web", "ci")
		}
		command.Stdout, command.Stderr = os.Stdout, os.Stderr
		if err := command.Run(); err != nil {
			return fmt.Errorf("安装 Web 依赖: %w", err)
		}
	}
	goTool := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goTool += ".exe"
	}
	version, err := exec.Command(goTool, "list", "-m", "-f", "{{.Version}}", mygoModule).Output()
	if err != nil {
		return fmt.Errorf("读取 Desktop 的 MyGo 版本: %w", err)
	}
	architectures := []string{goarch}
	if goarch == "universal" {
		architectures = []string{"arm64", "amd64"}
	}
	for _, arch := range architectures {
		if err := buildServer(goTool, desktopDir, goos, arch); err != nil {
			return err
		}
	}
	args := []string{"run", mygoModule + "/cmd/mygo@" + strings.TrimSpace(string(version)), "build", "-platform", platform, "-o", output}
	command := exec.Command(goTool, append(args, mygoFlags...)...)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("打包 Desktop: %w", err)
	}
	if requireInstaller {
		return checkInstaller(filepath.Join(output, "windows-"+goarch), goarch)
	}
	return nil
}

// checkInstaller 检查本次 MyGo 替换后的输出目录，避免缺少 NSIS 时把可运行目录当成正式安装包。
func checkInstaller(directory, goarch string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("检查 Windows 安装产物: %w", err)
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.Contains(entry.Name(), "-setup-") && strings.HasSuffix(entry.Name(), "-"+goarch+".exe") {
			return nil
		}
	}
	return fmt.Errorf("在 %s 找不到 Windows 安装程序，请检查 NSIS（makensis）是否可用", directory)
}

// buildServer 将目标平台的服务放进 MyGo 对应的资源目录。打包器按平台收集程序，macOS 通用包合并两种架构。
func buildServer(goTool, desktopDir, goos, goarch string) error {
	name := "yqm-bot"
	if goos == "windows" {
		name += ".exe"
	}
	resources := filepath.Join(desktopDir, "resources", goos+"-"+goarch)
	if err := os.MkdirAll(resources, 0o755); err != nil {
		return fmt.Errorf("准备服务打包目录: %w", err)
	}
	command := exec.Command(goTool, "build", "-trimpath", "-o", filepath.Join(resources, name), "./cmd/yqm-bot")
	command.Dir = filepath.Join(desktopDir, "..", "server")
	command.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	log.Printf("正在构建 Go Server（%s/%s）", goos, goarch)
	if err := command.Run(); err != nil {
		return fmt.Errorf("构建 Go Server（%s/%s）: %w", goos, goarch, err)
	}
	return nil
}
