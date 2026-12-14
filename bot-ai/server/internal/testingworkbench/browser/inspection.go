package browser

import (
	"context"
	"errors"
)

// pageInspection 只读探测计划。执行器不接收凭据、已有会话或模型指定的动作。
type pageInspection struct {
	URL  string `json:"url"`  // 已登记环境，用于确定来源。
	Path string `json:"path"` // 用户明确选择的同源页面。
}

// InspectPage 在新的 Chromium 中取得有限的 data-testid，不生成报告或证据。
// 由领域服务在用户选择已登记环境时调用，例如 driver.InspectPage(ctx, qaURL, "/orders")。
func (d *Driver) InspectPage(ctx context.Context, address, path string) ([]string, error) {
	input := struct {
		Inspect pageInspection `json:"inspect"` // 与运行计划互斥的内部操作。
	}{Inspect: pageInspection{URL: address, Path: path}}
	var identifiers []string
	err := d.execute(ctx, input, "", func(event message, _ func(manualCommand) error) error {
		identifiers = event.Identifiers
		return nil
	})
	if err == nil && identifiers == nil {
		err = errors.New("浏览器没有返回页面标识")
	}
	return identifiers, err
}
