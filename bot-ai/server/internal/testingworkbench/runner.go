package testingworkbench

import (
	"context"
	"fmt"
)

// RunnerKind 是运行快照保存的执行器类型。协议值在历史记录中保持稳定。
type RunnerKind string

const (
	// RunnerPlaywright 运行结构化浏览器步骤和已登记的 Playwright 脚本，也是历史记录的执行器。
	RunnerPlaywright RunnerKind = "playwright"
)

// Runner 执行一轮冻结计划并提供该轮证据。一次运行由同一个策略处理，共享会话的环节保持顺序。
type Runner interface {
	// Execute 执行计划并送出确认后的步骤或证据。取消返回前负责回收本轮运行资源。
	Execute(context.Context, Run, func(ExecutionUpdate) error) error
	// Artifact 读取该执行器已在报告中登记的运行产物。
	Artifact(run Run, name string) ([]byte, error)
}

// CapabilityChecker 允许可选执行器在受理前声明不支持的动作、定位或会话，禁止静默切换。
// 例如执行器实现 CheckPlan(run Run) error 后按 NewRunnerFactory 示例注册。
type CapabilityChecker interface {
	// CheckPlan 只读核对冻结步骤，返回包含受阻步骤的错误。
	CheckPlan(run Run) error
}

// RunnerBuilder 在服务启动时构造一个策略。工厂在服务生命周期内复用该实例及其会话。
type RunnerBuilder func() Runner

// RunnerFactory 在装配时创建并登记执行策略。之后只读，可供执行、复测与取证并发查询。
type RunnerFactory struct {
	defaultKind RunnerKind            // 新建普通运行时选用的类型。
	runners     map[RunnerKind]Runner // 已装配的执行策略。
}

// NewRunnerFactory 创建执行器并检查默认类型。缺失或空的注册项返回 ErrInput。
// 新增引擎时登记稳定类型和构造函数，实例内的每轮资源由 Execute 负责清理。
//
//	factory, err := testingworkbench.NewRunnerFactory(testingworkbench.RunnerPlaywright,
//		map[testingworkbench.RunnerKind]testingworkbench.RunnerBuilder{
//			testingworkbench.RunnerPlaywright: func() testingworkbench.Runner { return browser.New(files, webDir, dataDir) },
//		})
func NewRunnerFactory(defaultKind RunnerKind, builders map[RunnerKind]RunnerBuilder) (*RunnerFactory, error) {
	if defaultKind == "" || builders[defaultKind] == nil {
		return nil, invalid("请登记默认测试执行器")
	}
	runners := make(map[RunnerKind]Runner, len(builders))
	for kind, build := range builders {
		if kind == "" || build == nil {
			return nil, invalid("测试执行器注册无效")
		}
		runner := build()
		if runner == nil {
			return nil, fmt.Errorf("测试执行器 %q 未创建: %w", kind, ErrInput)
		}
		runners[kind] = runner
	}
	return &RunnerFactory{defaultKind: defaultKind, runners: runners}, nil
}

// resolve 查找冻结的执行器类型。显式未登记的类型会报错，避免用其他引擎重放。
func (f *RunnerFactory) resolve(kind RunnerKind) (Runner, error) {
	if runner := f.runners[kind]; runner != nil {
		return runner, nil
	}
	return nil, fmt.Errorf("测试执行器 %q 当前未配置: %w", kind, ErrInput)
}

// forPlan 为新运行选择执行策略。既有脚本和 Playwright 管理的账号或登录会话继续使用同一适配器。
func (f *RunnerFactory) forPlan(run Run) RunnerKind {
	if run.Environment.CredentialRef != "" || run.Environment.Login == LoginManual || run.Environment.Login == LoginReference {
		return RunnerPlaywright
	}
	for _, batch := range run.Batches {
		if batch.Script != nil {
			return RunnerPlaywright
		}
	}
	return f.defaultKind
}

// effectiveRunnerKind 兼容引入执行器字段之前的历史报告。
func (run Run) effectiveRunnerKind() RunnerKind {
	if run.RunnerKind == "" {
		return RunnerPlaywright
	}
	return run.RunnerKind
}

// browserRunner 返回与旧浏览器脚本登记、现场录制及账号引用共用的 Playwright 实例。
func (s *Service) browserRunner() Runner {
	return s.runners.runners[RunnerPlaywright]
}
