module git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop

go 1.27.3

toolchain go1.27.5

require (
	git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand v0.0.0
	github.com/egoist/mygo v1.0.0-beta.10
	golang.org/x/image v0.46.0
	golang.org/x/sys v0.48.0
)

replace git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand => ../brand

require (
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)
