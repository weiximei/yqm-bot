package menubar

import "testing"

// TestDefaultGroup 覆盖新开面板时的三个业务优先级。
func TestDefaultGroup(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []task
		want taskGroup
	}{
		{"待处理优先", []task{{State: running}, {State: waitingPermission}}, pendingGroup},
		{"等待输入也是待处理", []task{{State: waitingInput}}, pendingGroup},
		{"排队任务也显示为运行中", []task{{State: done}, {State: queued}}, runningGroup},
		{"已结算", []task{{State: failed}}, recentGroup},
		{"全部空闲", nil, recentGroup},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := defaultGroup(tc.rows); got != tc.want {
				t.Fatalf("默认页签 = %v，期望 %v", got, tc.want)
			}
		})
	}
}
