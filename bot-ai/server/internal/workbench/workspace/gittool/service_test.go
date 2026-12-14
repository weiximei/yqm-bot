package gittool

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestCheckRepository 验证 Go 对实际仓库、空仓库和普通目录的检测结果。
func TestCheckRepository(t *testing.T) {
	service := New(t.Context())
	defer service.Close()
	git := service.Check(t.Context(), "")
	if git.Status != Available {
		t.Skipf("本机 Git 不可用: %+v", git)
	}
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if state := service.Check(t.Context(), directory).Repository; state != NotRepository {
		t.Fatalf("普通目录: %s", state)
	}
	if state := service.Check(t.Context(), filepath.Join(directory, "removed")).Repository; state != DirectoryUnavailable {
		t.Fatalf("缺失目录: %s", state)
	}
	if output, err := run(t.Context(), git.Path, directory, "init", "--quiet", "--template="); err != nil {
		t.Fatalf("初始化测试仓库: %v %s", err, output)
	}
	if state := service.Check(t.Context(), directory).Repository; state != NoCommit {
		t.Fatalf("空仓库: %s", state)
	}
	if output, err := run(t.Context(), git.Path, directory, "-c", "user.name=Git Test", "-c", "user.email=git-test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "--quiet", "--message", "baseline"); err != nil {
		t.Fatalf("创建测试基准: %v %s", err, output)
	}
	if view := service.Check(t.Context(), directory); view.Repository != RepositoryReady || view.Version == "" {
		t.Fatalf("已提交仓库: %+v", view)
	}
}

// TestInstallVerifiesGit 使用可控程序回执，验证安装器退出与 Git 可用是两种状态。
func TestInstallVerifiesGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("安装探测夹具使用 POSIX 脚本")
	}
	directory := t.TempDir()
	t.Setenv("PATH", directory)
	git := filepath.Join(directory, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\nprintf 'git version 2.54.0\\n'\n"), fs.FileMode(0700)); err != nil {
		t.Fatal(err)
	}
	service := New(t.Context())
	defer service.Close()
	done := make(chan struct{})
	service.install(installStrategy{path: "/usr/bin/true"}, done)
	<-done
	if operation := service.installation(); operation == nil || operation.Phase != Installed {
		t.Fatalf("可用的 Git 未通过安装复检: %+v", operation)
	}
	if err := os.WriteFile(git, []byte("#!/bin/sh\nexit 1\n"), fs.FileMode(0700)); err != nil {
		t.Fatal(err)
	}
	done = make(chan struct{})
	service.install(installStrategy{path: "/usr/bin/false"}, done)
	<-done
	if operation := service.installation(); operation == nil || operation.Phase != InstallFailed {
		t.Fatalf("安装失败未进入失败状态: %+v", operation)
	}
}
