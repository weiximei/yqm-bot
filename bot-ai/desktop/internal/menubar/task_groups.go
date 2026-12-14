package menubar

// taskGroup 同时表示任务所属分组和菜单面板的页签索引。
type taskGroup int

const (
	// pendingGroup 显示等待授权、回答或填写的任务。
	pendingGroup taskGroup = 0
	// runningGroup 显示执行中和已受理排队的任务。
	runningGroup taskGroup = 1
	// recentGroup 显示已结算的任务。
	recentGroup taskGroup = 2
)

// groupOf 将任务状态映射到唯一页签。
func groupOf(state taskState) taskGroup {
	switch state {
	case waitingPermission, waitingInput:
		return pendingGroup
	case running, queued:
		return runningGroup
	default:
		return recentGroup
	}
}

// groupCounts 计算各页签数量，索引与 taskGroup 一致。
func groupCounts(rows []task) [3]int {
	var counts [3]int
	for _, row := range rows {
		counts[groupOf(row.State)]++
	}
	return counts
}

// defaultGroup 在打开面板时优先显示待处理，其次显示运行中，空闲时显示最近结果。
func defaultGroup(rows []task) taskGroup {
	counts := groupCounts(rows)
	if counts[pendingGroup] > 0 {
		return pendingGroup
	}
	if counts[runningGroup] > 0 {
		return runningGroup
	}
	return recentGroup
}
