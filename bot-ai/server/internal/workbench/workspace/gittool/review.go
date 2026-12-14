package gittool

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// ReviewState 是 Agent 与 Bot 可共用的工作区审查结果。
type ReviewState string

const (
	// PendingReview 表示当前提交可在确认后尝试合并。
	PendingReview ReviewState = "pending-review"
	// SourceDirty 表示源目录仍有未提交改动或在途 Git 操作。
	SourceDirty ReviewState = "source-dirty"
	// TargetDirty 表示目标目录仍有未提交改动或在途 Git 操作。
	TargetDirty ReviewState = "target-dirty"
	// ReviewInUse 表示当前有任务或终端使用源或目标目录。
	ReviewInUse ReviewState = "in-use"
	// Merged 表示目标已包含源提交。
	Merged ReviewState = "merged"
	// MergeConflict 表示三方计算发现冲突，目标目录没有参与应用。
	MergeConflict ReviewState = "conflict"
)

// ReviewBranch 是已核验检出的展示信息。
type ReviewBranch struct {
	// Directory 是 Git 检出的实际根目录。
	Directory string `json:"directory"`
	// Branch 是供用户确认的本地分支名称。
	Branch string `json:"branch"`
	// Commit 是当前检出的完整提交 ID。
	Commit string `json:"commit"`
}

// Review 是一次审查及可选合并结果。
type Review struct {
	// State 是当前审查或合并结果。
	State ReviewState `json:"state"`
	// Source 是任务 worktree 的检出信息。
	Source ReviewBranch `json:"source"`
	// Target 是目标目录的检出信息。
	Target ReviewBranch `json:"target"`
	// Key 绑定此次核验的仓库、实际路径及分支。
	Key string `json:"key"`
	// Diff 是此次源改动的有界 UTF-8 差异前缀。
	Diff string `json:"diff"`
	// DiffLimited 表示界面应告知用户检查完整差异。
	DiffLimited bool `json:"diffLimited"`
	// BaseCommit 是删除侧行号所属的比较基准。
	BaseCommit string `json:"baseCommit,omitempty"`
	// Lines 是有界预览中可批注的完整增删行。
	Lines []ReviewLine `json:"lines,omitempty"`
	// Conflicts 是 Git 返回的冲突路径，可能为空。
	Conflicts []string `json:"conflicts,omitempty"`
}

// Confirmation 是用户在审查后明确确认的不可变快照。
type Confirmation struct {
	// Key 绑定已看过的仓库和分支关系。
	Key string `json:"key"`
	// SourceCommit 是确认时的完整源提交。
	SourceCommit string `json:"sourceCommit"`
	// TargetCommit 是确认时的完整目标提交。
	TargetCommit string `json:"targetCommit"`
}

var (
	// ErrReviewInvalid 表示源和目标不是可审查的同仓库检出。
	ErrReviewInvalid = errors.New("请选择同一 Git 仓库的独立 worktree 和已检出的目标分支")
	// ErrReviewChanged 表示确认所绑定的目录、分支或提交已变化。
	ErrReviewChanged = errors.New("源或目标已变化，请重新检查改动并确认")
	// ErrReviewBusy 表示正在执行任务或已有合并使用工作台。
	ErrReviewBusy = errors.New("工作台正在执行任务、合并或使用相关终端，请等待结算后重试")
	// ErrReviewFailed 表示 Git 无法完成审查或合并。
	ErrReviewFailed = errors.New("Git 操作未确认完成，请检查工作区状态后重试")
)

// checkout 保留 Git 返回的检出身份，供歧义和陈旧确认检查使用。
type checkout struct {
	ReviewBranch
	// common 是仓库对象与引用的规范化公共目录。
	common string
	// gitDir 是当前检出自己的 Git 元数据目录。
	gitDir string
	// ref 是本地分支的完整引用。
	ref string
}

// reviewTimeout 是只读审查的最长等待。
const reviewTimeout = 12 * time.Second

// mergeTimeout 是合并请求确认后等待 Git 结算的最长时间。
const mergeTimeout = 35 * time.Second

// ReviewWorktree 读取两个已登记目录的已提交差异和合并前检查。
//
//	review, err := git.ReviewWorktree(ctx, source.Root, target.Root)
func (service *Service) ReviewWorktree(ctx context.Context, source, target string) (Review, error) {
	return service.inspectWorktree(ctx, source, target, true)
}

// SummarizeWorktree 用于轮次结束和刷新后的任务卡，仅返回当前状态及提交。
//
//	view, err := git.SummarizeWorktree(ctx, source.Root, target.Root)
func (service *Service) SummarizeWorktree(ctx context.Context, source, target string) (Review, error) {
	return service.inspectWorktree(ctx, source, target, false)
}

// inspectWorktree 在共用的只读探测额度内检查源与目标。
func (service *Service) inspectWorktree(ctx context.Context, source, target string, diff bool) (Review, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	select {
	case service.probes <- struct{}{}:
		defer func() { <-service.probes }()
	case <-ctx.Done():
		return Review{}, ErrReviewFailed
	}
	git, from, into, err := reviewPair(ctx, source, target)
	if err != nil {
		return Review{}, err
	}
	return inspectReview(ctx, git, from, into, diff)
}

// ConfirmWorktreeMerge 只应用用户确认过的提交。冲突在更新目标目录之前计算。
// inUse 由调用方提供，负责检测相应目录的本机任务与终端。
//
//	result, err := git.ConfirmWorktreeMerge(ctx, source.Root, target.Root, confirmed, workspaceBusy)
func (service *Service) ConfirmWorktreeMerge(ctx context.Context, source, target string, confirmed Confirmation, inUse func(string, string) bool) (Review, error) {
	select {
	case service.merges <- struct{}{}:
		defer func() { <-service.merges }()
	default:
		return Review{}, ErrReviewBusy
	}
	if ctx.Err() != nil || service.life.Err() != nil {
		return Review{}, ErrReviewFailed
	}
	// 确认已收到后让 Git 在有界时间内完成结算，客户端断开可重新查询包含关系。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mergeTimeout)
	defer cancel()
	git, from, into, err := reviewPair(ctx, source, target)
	if err != nil {
		return Review{}, err
	}
	if reviewKey(from, into) != confirmed.Key || from.Commit != confirmed.SourceCommit {
		return Review{}, ErrReviewChanged
	}
	if into.Commit != confirmed.TargetCommit {
		// 相同确认可能已成功，源目录后来新增草稿不改变旧提交的交付结果。
		included, err := ancestor(ctx, git, into.Directory, from.Commit, into.Commit)
		if err != nil {
			return Review{}, err
		}
		if !included {
			return Review{}, ErrReviewChanged
		}
		return Review{State: Merged, Source: from.ReviewBranch, Target: into.ReviewBranch, Key: confirmed.Key}, nil
	}
	view, err := inspectReview(ctx, git, from, into, true)
	if err != nil {
		return Review{}, err
	}
	if view.State == Merged {
		return view, nil
	}
	if view.State != PendingReview {
		return view, nil
	}
	if inUse != nil && inUse(from.Directory, into.Directory) {
		return Review{}, ErrReviewBusy
	}
	tip, conflicts, err := prepareMerge(ctx, git, from, into)
	if err != nil {
		return Review{}, err
	}
	if conflicts != nil {
		view.State, view.Conflicts = MergeConflict, conflicts
		return view, nil
	}
	// 三方计算后再确认外部进程没有改变任一分支、提交或目录。
	_, currentSource, currentTarget, err := reviewPair(ctx, source, target)
	if err != nil || currentSource != from || currentTarget != into {
		return Review{}, ErrReviewChanged
	}
	state, err := checkReviewState(ctx, git, from, into)
	if err != nil {
		return Review{}, err
	}
	if state != PendingReview {
		view.State = state
		return view, nil
	}
	if inUse != nil && inUse(from.Directory, into.Directory) {
		return Review{}, ErrReviewBusy
	}
	if _, err := run(ctx, git, into.Directory, "merge", "--ff-only", "--no-edit", "--no-autostash", "--no-overwrite-ignore", tip); err != nil {
		return Review{}, ErrReviewFailed
	}
	updated, err := readCheckout(ctx, git, target)
	if err != nil || updated.ref != into.ref || updated.Commit != tip {
		return Review{}, ErrReviewChanged
	}
	view.State, view.Target = Merged, updated.ReviewBranch
	return view, nil
}

// reviewPair 要求两个检出属于同一个本机仓库，源必须是独立 worktree。
func reviewPair(ctx context.Context, source, target string) (string, checkout, checkout, error) {
	git := detect(ctx)
	if git.Status != Available {
		return "", checkout{}, checkout{}, fmt.Errorf("%w: 本机 Git 不可用", ErrReviewFailed)
	}
	from, sourceErr := readCheckout(ctx, git.Path, source)
	into, targetErr := readCheckout(ctx, git.Path, target)
	if sourceErr != nil || targetErr != nil || from.gitDir == from.common || from.common != into.common || from.gitDir == into.gitDir || from.ref == into.ref {
		return "", checkout{}, checkout{}, ErrReviewInvalid
	}
	return git.Path, from, into, nil
}

// readCheckout 核验实际路径、Git 元数据和检出的本地分支。
func readCheckout(ctx context.Context, git, directory string) (checkout, error) {
	actual, err := ai.WorkspacePath(directory)
	if err != nil || actual != directory {
		return checkout{}, ErrReviewInvalid
	}
	raw, err := run(ctx, git, actual, "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir", "--git-common-dir", "HEAD^{commit}")
	lines := strings.Split(strings.ReplaceAll(strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r"), "\r\n", "\n"), "\n")
	if err != nil || len(lines) != 4 || !validObjectID(lines[3]) {
		return checkout{}, ErrReviewInvalid
	}
	root, rootErr := ai.WorkspacePath(lines[0])
	gitDir, gitDirErr := ai.WorkspacePath(lines[1])
	common, commonErr := ai.WorkspacePath(lines[2])
	if rootErr != nil || gitDirErr != nil || commonErr != nil {
		return checkout{}, ErrReviewInvalid
	}
	refOutput, err := run(ctx, git, actual, "symbolic-ref", "--quiet", "HEAD")
	ref := strings.TrimRight(refOutput, "\r\n")
	branch, ok := strings.CutPrefix(ref, "refs/heads/")
	if err != nil || !ok || branch == "" || strings.ContainsAny(ref, "\r\n") {
		return checkout{}, ErrReviewInvalid
	}
	return checkout{
		ReviewBranch: ReviewBranch{Directory: root, Branch: branch, Commit: lines[3]},
		common:       common, gitDir: gitDir, ref: ref,
	}, nil
}

// validObjectID 只接受 Git SHA-1 或 SHA-256 的完整对象 ID。
func validObjectID(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// reviewKey 固定真实仓库、两个检出及分支，提交在确认载荷中单独检查。
func reviewKey(from, into checkout) string {
	hash := sha256.Sum256([]byte(strings.Join([]string{from.common, from.Directory, from.gitDir, from.ref, into.Directory, into.gitDir, into.ref}, "\x00")))
	return hex.EncodeToString(hash[:])
}

// inspectReview 读取审查状态和有界差异。工作树中的未提交改动通过状态提醒。
func inspectReview(ctx context.Context, git string, from, into checkout, withDiff bool) (Review, error) {
	state, err := checkReviewState(ctx, git, from, into)
	if err != nil {
		return Review{}, err
	}
	view := Review{State: state, Source: from.ReviewBranch, Target: into.ReviewBranch, Key: reviewKey(from, into)}
	if withDiff && state != Merged {
		base, err := run(ctx, git, from.Directory, "merge-base", into.Commit, from.Commit)
		base = strings.TrimSpace(base)
		if err != nil || !validObjectID(base) {
			return Review{}, ErrReviewFailed
		}
		diff, err := run(ctx, git, from.Directory, "-c", "core.quotePath=false", "--no-pager", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--src-prefix=a/", "--dst-prefix=b/", base, from.Commit, "--")
		if err != nil {
			return Review{}, ErrReviewFailed
		}
		view.Diff, view.DiffLimited = strings.ToValidUTF8(diff, "�"), len(diff) >= 16<<10
		view.BaseCommit = base
		view.Lines = reviewLines(view.Diff)
	}
	return view, nil
}

// checkReviewState 先核对源目录，再判断是否已合并以及目标是否干净。
func checkReviewState(ctx context.Context, git string, from, into checkout) (ReviewState, error) {
	clean, err := checkoutClean(ctx, git, from)
	if err != nil {
		return "", err
	}
	if !clean {
		return SourceDirty, nil
	}
	contains, err := ancestor(ctx, git, into.Directory, from.Commit, into.Commit)
	if err != nil {
		return "", err
	}
	if contains {
		return Merged, nil
	}
	clean, err = checkoutClean(ctx, git, into)
	if err != nil {
		return "", err
	}
	if !clean {
		return TargetDirty, nil
	}
	return PendingReview, nil
}

// checkoutClean 覆盖暂存、未暂存、未跟踪文件和仍在处理的 Git 操作。
func checkoutClean(ctx context.Context, git string, item checkout) (bool, error) {
	status, err := run(ctx, git, item.Directory, "-c", "core.fsmonitor=false", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return false, ErrReviewFailed
	}
	if status != "" {
		return false, nil
	}
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_START"} {
		if _, err := os.Stat(filepath.Join(item.gitDir, marker)); !errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
	}
	return true, nil
}

// ancestor 在 Git 明确返回 1 时表示两个提交没有所请求的包含关系。
func ancestor(ctx context.Context, git, directory, ancestorID, descendantID string) (bool, error) {
	_, err := run(ctx, git, directory, "merge-base", "--is-ancestor", ancestorID, descendantID)
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, ErrReviewFailed
}

// prepareMerge 生成待应用的提交或冲突清单，期间只写 Git 对象。
func prepareMerge(ctx context.Context, git string, from, into checkout) (string, []string, error) {
	ff, err := ancestor(ctx, git, into.Directory, into.Commit, from.Commit)
	if err != nil {
		return "", nil, err
	}
	if ff {
		return from.Commit, nil, nil
	}
	raw, err := run(ctx, git, into.Directory, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", into.Commit, from.Commit)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			// -z 格式先给出树 ID，然后给出 NUL 分隔的冲突文件；丢弃截断尾部。
			_, paths, _ := strings.Cut(raw, "\x00")
			files := strings.Split(paths, "\x00")
			return "", files[:len(files)-1], nil
		}
		return "", nil, fmt.Errorf("%w: 请确认 Git 支持 merge-tree 三方合并", ErrReviewFailed)
	}
	tree := strings.TrimRight(raw, "\x00\r\n")
	if !validObjectID(tree) {
		return "", nil, ErrReviewFailed
	}
	message := "Merge " + from.Branch + " into " + into.Branch
	args := []string{"commit-tree", tree, "-p", into.Commit, "-p", from.Commit, "-m", message}
	sign, err := run(ctx, git, into.Directory, "config", "--type=bool", "--get", "commit.gpgSign")
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return "", nil, fmt.Errorf("%w: 无法读取 Git 签名设置", ErrReviewFailed)
		}
	}
	if strings.TrimSpace(sign) == "true" {
		args = append(args, "-S")
	}
	output, err := run(ctx, git, into.Directory, args...)
	tip := strings.TrimSpace(output)
	if err != nil || !validObjectID(tip) {
		return "", nil, fmt.Errorf("%w: 请检查本机 Git 提交身份和权限", ErrReviewFailed)
	}
	return tip, nil, nil
}
