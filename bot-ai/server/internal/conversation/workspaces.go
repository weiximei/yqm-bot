package conversation

import (
	"os"
	"path/filepath"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TryTaskWorkspace 在 Bot 和 Agent 间独占已登记任务，空身份沿用普通聊天行为。
// 受理失败或轮次结算后由调用者释放，释放后维护与后续任务可进入。
//
//	release, err := budget.TryTaskWorkspace(worktreeID)
//	if err == nil { defer release() }
func (b *Budget) TryTaskWorkspace(id string) (func(), error) {
	if id == "" {
		return func() {}, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, busy := b.taskWorkspaces[id]; busy || b.maintenance {
		return nil, ErrBusy
	}
	b.taskWorkspaces[id] = struct{}{}
	return func() {
		b.mu.Lock()
		delete(b.taskWorkspaces, id)
		b.notify()
		b.mu.Unlock()
	}, nil
}

// WorkspaceOwner 标识工作目录的使用入口。
type WorkspaceOwner string

const (
	// WorkspaceBot 表示 Bot 工作台的模型调用。
	WorkspaceBot WorkspaceOwner = "bot"
	// WorkspaceAgent 表示 Agent 工作台的模型调用。
	WorkspaceAgent WorkspaceOwner = "agent"
	// WorkspaceTerminal 表示已受理且本机进程尚未退出的项目终端。
	WorkspaceTerminal WorkspaceOwner = "terminal"
)

// WorkspaceTarget 是执行入口从配置或注册表核对的工作目录。
type WorkspaceTarget struct {
	// Directory 是本机执行目录，空值表示本轮使用私有临时目录。
	Directory string
	// WorkspaceID 是可选的注册表身份。
	WorkspaceID string
}

// WorkspaceOccupied 表示受理时另一实例仍占用该实际目录。
type WorkspaceOccupied struct {
	WorkspaceTarget
}

// Error 返回提示用户明确授权创建 worktree 的公开说明。
func (WorkspaceOccupied) Error() string {
	return "当前工作区已有 Agent，是否创建独立工作区？"
}

// WorkspaceActivity 是指定工作空间下的本机活动计数。
type WorkspaceActivity struct {
	// Bot 是正在使用该目录或重叠目录的 Bot 调用数。
	Bot int `json:"bot"`
	// Agent 是正在使用该目录或重叠目录的 Agent 调用数。
	Agent int `json:"agent"`
}

// workspaceUse 是同一入口对一条规范目录的活动登记键。
type workspaceUse struct {
	// root 是已解析的本机路径。
	root string
	// file 用文件系统身份识别不同大小写或别名指向的同一实际目录。
	file os.FileInfo
	// workspaceID 是该实际目录的已登记身份，供别名请求继承。
	workspaceID string
	// owner 标识使用入口。
	owner WorkspaceOwner
}

// ReserveWorkspaces 原子检查并占用本次执行的全部物理目录。
// IPC 重连沿用已启动实例，外部调用者在启动失败或进程结束后释放。
//
//	release, err := budget.ReserveWorkspaces(conversation.WorkspaceAgent, conversation.WorkspaceTarget{Directory: root})
//	if err == nil { defer release() }
func (b *Budget) ReserveWorkspaces(owner WorkspaceOwner, targets ...WorkspaceTarget) (func(), error) {
	uses := make([]workspaceUse, 0, len(targets))
	for _, target := range targets {
		if target.Directory == "" {
			continue
		}
		root, err := ai.WorkspacePath(target.Directory)
		if err != nil {
			return nil, err
		}
		file, err := os.Stat(root)
		if err != nil || !file.IsDir() {
			return nil, ai.ErrWorkspaceUnavailable
		}
		alreadyIncluded := false
		for _, use := range uses {
			if os.SameFile(use.file, file) {
				alreadyIncluded = true
				break
			}
		}
		if !alreadyIncluded {
			uses = append(uses, workspaceUse{root: root, file: file, owner: owner, workspaceID: target.WorkspaceID})
		}
	}
	if len(uses) == 0 {
		return func() {}, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.maintenance {
		return nil, ErrBusy
	}
	for _, next := range uses {
		for active := range b.workspaces {
			if active.file == nil {
				continue
			}
			relative, _ := filepath.Rel(active.root, next.root)
			if relative == "." || os.SameFile(active.file, next.file) {
				id := next.workspaceID
				if id == "" {
					id = active.workspaceID
				}
				return nil, WorkspaceOccupied{WorkspaceTarget: WorkspaceTarget{Directory: next.root, WorkspaceID: id}}
			}
		}
	}
	for _, use := range uses {
		b.workspaces[use] = 1
	}
	return func() {
		b.mu.Lock()
		for _, use := range uses {
			delete(b.workspaces, use)
		}
		b.mu.Unlock()
	}, nil
}

// TrackWorkspace 登记只读目录使用，供工作空间活动统计与 Git 更新前检查。
// 空路径或无法解析的路径不登记。
//
//	release := budget.TrackWorkspace(directory, conversation.WorkspaceAgent)
//	defer release()
func (b *Budget) TrackWorkspace(directory string, owner WorkspaceOwner) func() {
	root, err := ai.WorkspacePath(directory)
	if err != nil {
		return func() {}
	}
	key := workspaceUse{root: root, owner: owner}
	b.mu.Lock()
	b.workspaces[key]++
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		if b.workspaces[key] == 1 {
			delete(b.workspaces, key)
		} else {
			b.workspaces[key]--
		}
		b.mu.Unlock()
	}
}

// WorkspaceActivity 汇总两个入口对同一目录或父子目录的使用情况。
//
//	view := budget.WorkspaceActivity(savedWorkspace.Root)
func (b *Budget) WorkspaceActivity(root string) WorkspaceActivity {
	b.mu.Lock()
	defer b.mu.Unlock()
	var view WorkspaceActivity
	for use, count := range b.workspaces {
		if !containsDirectory(root, use.root) && !containsDirectory(use.root, root) {
			continue
		}
		switch use.owner {
		case WorkspaceBot:
			view.Bot += count
		case WorkspaceAgent, WorkspaceTerminal:
			view.Agent += count
		}
	}
	return view
}

// containsDirectory 区分共同前缀和真正的父子路径。
func containsDirectory(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(relative)
}
