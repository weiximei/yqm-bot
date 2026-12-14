// Package systemusage 读取工作台所在主机的资源占用，只公开有界汇总。
package systemusage

import (
	"context"
	"math"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
)

// Snapshot 是可供本机工作台展示的主机与服务进程树汇总。
type Snapshot struct {
	// CPU 是全机 CPU 的忙碌百分比；无法读取时为 null。
	CPU *float64 `json:"cpu"`
	// Cores 是分母使用的逻辑核心数。
	Cores int `json:"cores"`
	// Memory 是全机内存汇总；无法读取时为 null。
	Memory *Memory `json:"memory"`
	// Service 是 Go Server 和子进程；仅在请求详情时采集。
	Service *ProcessUsage `json:"service"`
	// Children 是子进程汇总，包含 Agent CLI；仅在详情时采集。
	Children *ProcessUsage `json:"children"`
}

// Memory 使用字节数表示整机已使用和总内存。
type Memory struct {
	// Used 是系统当前估算的已用物理内存，单位字节。
	Used uint64 `json:"used"`
	// Total 是系统报告的物理内存总量，单位字节。
	Total uint64 `json:"total"`
}

// ProcessUsage 是一组进程占用，进程身份和参数留在服务端。
type ProcessUsage struct {
	// CPU 按整机逻辑 CPU 总能力归一化，范围 0–100。
	CPU float64 `json:"cpu"`
	// RSS 汇总当下的常驻内存字节数，共享页可能被多个进程计入。
	RSS uint64 `json:"rss"`
}

// Sampler 合并并行浏览器的采样并复用短期快照。零值可用，无后台任务。
type Sampler struct {
	// mu 保护快照、过期时间和当前采样。
	mu sync.Mutex
	// previous 持有最近完成的快照。
	previous Snapshot
	// sampled 是最近快照的完成时间。
	sampled time.Time
	// detailed 表示最近一次已请求了进程树详情。
	detailed bool
	// pending 在当次采样结束时关闭，空值表示可开始采样。
	pending chan struct{}
}

// Read 读取最新的有界快照。调用方取消时结束等待，其他窗口可以重新采样。
//
//	var sampler systemusage.Sampler
//	view, err := sampler.Read(ctx, true)
func (s *Sampler) Read(ctx context.Context, detail bool) (Snapshot, error) {
	for {
		if err := ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		s.mu.Lock()
		if time.Since(s.sampled) < 3*time.Second && (!detail || s.detailed) {
			view := s.previous
			s.mu.Unlock()
			if !detail {
				view.Service, view.Children = nil, nil
			}
			return view, nil
		}
		if pending := s.pending; pending != nil {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return Snapshot{}, ctx.Err()
			case <-pending:
			}
			continue
		}
		s.pending = make(chan struct{})
		s.mu.Unlock()

		view := collect(ctx, detail)
		err := ctx.Err()
		s.mu.Lock()
		if err == nil {
			s.previous, s.sampled, s.detailed = view, time.Now(), detail
		}
		close(s.pending)
		s.pending = nil
		s.mu.Unlock()
		return view, err
	}
}

// collect 读取整机指标，详情在同一时间窗测量服务进程树。
func collect(ctx context.Context, detail bool) Snapshot {
	cores, err := cpu.CountsWithContext(ctx, true)
	if err != nil || cores < 1 {
		cores = runtime.NumCPU()
	}
	view := Snapshot{Cores: cores}
	var tracked []sample
	if detail {
		tracked = startProcesses(ctx)
	}
	if values, err := cpu.PercentWithContext(ctx, 300*time.Millisecond, false); err == nil && len(values) == 1 {
		value := math.Min(100, math.Max(0, values[0]))
		if !math.IsNaN(value) {
			view.CPU = &value
		}
	}
	if values, err := mem.VirtualMemoryWithContext(ctx); err == nil && values.Total > 0 && values.Available <= values.Total {
		view.Memory = &Memory{Used: values.Total - values.Available, Total: values.Total}
	}
	if len(tracked) > 0 {
		view.Service, view.Children = finishProcesses(ctx, tracked, cores)
	}
	return view
}

// sample 绑定采样身份和 CPU 起点，第二次读取时检查 PID 是否已被重用。
type sample struct {
	// target 是当前服务或其子进程。
	target *process.Process
	// startedAt 是该进程的创建时间。
	startedAt int64
	// seconds 是累计用户态和内核态 CPU 秒数。
	seconds float64
	// at 是对应进程 CPU 起点的读取时刻。
	at time.Time
}

// startProcesses 从当前服务发现有限的子进程，不扫描外部程序配置或读取命令行参数。
func startProcesses(ctx context.Context) []sample {
	root, err := process.NewProcessWithContext(ctx, int32(os.Getpid()))
	if err != nil {
		return nil
	}
	running, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil
	}
	byParent := make(map[int32][]*process.Process)
	for _, candidate := range running {
		if ctx.Err() != nil {
			return nil
		}
		if parent, err := candidate.PpidWithContext(ctx); err == nil {
			byParent[parent] = append(byParent[parent], candidate)
		}
	}
	tree := []*process.Process{root}
	seen := map[int32]bool{root.Pid: true}
	const limit = 64
	for index := 0; index < len(tree) && len(tree) < limit && ctx.Err() == nil; index++ {
		for _, child := range byParent[tree[index].Pid] {
			if !seen[child.Pid] {
				seen[child.Pid] = true
				tree = append(tree, child)
			}
			if len(tree) == limit {
				break
			}
		}
	}
	samples := make([]sample, 0, len(tree))
	for index, target := range tree {
		created, identityErr := target.CreateTimeWithContext(ctx)
		times, timeErr := target.TimesWithContext(ctx)
		if identityErr != nil || timeErr != nil {
			if index == 0 {
				return nil
			}
			continue
		}
		samples = append(samples, sample{target: target, startedAt: created, seconds: times.User + times.System, at: time.Now()})
	}
	return samples
}

// finishProcesses 只统计仍能识别的同一进程实例，短暂退出的子进程自然移出汇总。
func finishProcesses(ctx context.Context, samples []sample, cores int) (*ProcessUsage, *ProcessUsage) {
	var service, children ProcessUsage
	for index, entry := range samples {
		target, err := process.NewProcessWithContext(ctx, entry.target.Pid)
		if err != nil {
			continue
		}
		created, err := target.CreateTimeWithContext(ctx)
		if err != nil || created != entry.startedAt {
			continue
		}
		times, timesErr := target.TimesWithContext(ctx)
		capacity := time.Since(entry.at).Seconds() * float64(cores)
		memory, memoryErr := target.MemoryInfoWithContext(ctx)
		if timesErr != nil || memoryErr != nil || capacity <= 0 {
			continue
		}
		targetUsage := ProcessUsage{
			CPU: math.Min(100, math.Max(0, (times.User+times.System-entry.seconds)*100/capacity)),
			RSS: memory.RSS,
		}
		service.CPU += targetUsage.CPU
		service.RSS += targetUsage.RSS
		if index > 0 {
			children.CPU += targetUsage.CPU
			children.RSS += targetUsage.RSS
		}
	}
	if service.RSS == 0 {
		return nil, nil
	}
	service.CPU = math.Min(100, service.CPU)
	children.CPU = math.Min(100, children.CPU)
	return &service, &children
}
