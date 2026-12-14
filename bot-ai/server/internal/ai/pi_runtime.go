package ai

// PiRuntime 是从官方 Pi 包与可信本机 Node 静态解析出的运行时。
type PiRuntime struct {
	// Node 是本机 Node 绝对路径。
	Node string
	// Entry 是已核实 npm 包名的 CLI 入口。
	Entry string
}
