package testingworkbench

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// verifiedDeployment 将已检查的环境绑定到待提交的验收。环境修改后旧检查不再有效。
type verifiedDeployment struct {
	environment Environment
	evidence    DeploymentEvidence
}

// validVersionPath 限制配置为无查询、凭据或片段的同源绝对路径。
func validVersionPath(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && len(value) <= 512 && strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") &&
		!strings.ContainsAny(value, "\\?#\r\n") && parsed.Host == "" && parsed.Scheme == "" && parsed.User == nil
}

// verifyTaskDeployment 只向已登记环境执行一次同源读取，不跟随重定向或附加测试凭据。
// 通过任务启动接口触发，返回 API 结果中记录的实际部署证据。
func (s *Service) verifyTaskDeployment(ctx context.Context, taskID string, input Start, expected string) (*verifiedDeployment, error) {
	if taskID == "" {
		return nil, nil
	}
	var task DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
		return nil, err
	}
	if task.ProjectID != input.ProjectID || task.EnvironmentID != input.EnvironmentID {
		return nil, ErrMissing
	}
	var project Project
	if err := s.repo.get(ctx, projectDoc, input.ProjectID, &project); err != nil {
		return nil, err
	}
	env, err := environment(project, input.EnvironmentID)
	if err != nil {
		return nil, err
	}
	if expected = strings.TrimSpace(expected); expected == "" {
		expected = strings.TrimSpace(env.Version)
	}
	if expected == "" {
		return nil, invalid("验收前请登记目标部署版本")
	}
	return readDeployment(ctx, env, expected)
}

// readDeployment 核对冻结环境，可在排队结束后再次读取。
func readDeployment(ctx context.Context, env Environment, expected string) (*verifiedDeployment, error) {
	site, err := url.Parse(env.URL)
	if err != nil {
		return nil, err
	}
	site.RawQuery, site.Fragment, site.ForceQuery = "", "", false
	if env.VersionPath != "" {
		if !validVersionPath(env.VersionPath) {
			return nil, invalid("部署版本接口配置无效")
		}
		relative, _ := url.Parse(env.VersionPath)
		site.Path, site.RawPath = relative.Path, relative.RawPath
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, site.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Cache-Control", "no-cache")
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, invalid("无法连接测试环境核对部署版本")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, invalid("部署版本接口未成功响应")
	}
	actual := strings.TrimSpace(response.Header.Get("X-YQM-Deployment-Version"))
	if actual == "" && env.VersionPath != "" {
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 4097))
		if readErr != nil || len(body) > 4096 {
			return nil, invalid("部署版本接口响应无效")
		}
		var record struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &record) == nil {
			actual = strings.TrimSpace(record.Version)
		} else {
			actual = strings.TrimSpace(string(body))
		}
	}
	if actual == "" {
		return nil, invalid("未读到实际部署版本，请配置版本接口或入口响应头")
	}
	if actual != expected {
		return nil, fmt.Errorf("环境版本未达到本次验收目标 %q: %w", expected, ErrConflict)
	}
	return &verifiedDeployment{environment: env, evidence: DeploymentEvidence{Version: actual, Path: site.EscapedPath(), CheckedAt: time.Now().UTC()}}, nil
}
