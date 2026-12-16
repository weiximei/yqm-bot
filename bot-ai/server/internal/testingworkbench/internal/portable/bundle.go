// Package portable 校验跨项目交换文件的结构。只处理文本，不打开磁盘或启用自动计划。
// 示例 bundle, err := portable.Read(text)。
package portable

import (
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/assetyaml"
	"regexp"
	"strings"
)

// Kind 表示可移植目录种类，不允许路径由用户自由拼接。
type Kind string

const (
	Project     Kind = "project"     // 项目元数据。
	Environment Kind = "environment" // 环境标识，不携带账号。
	Elements    Kind = "elements"    // 页面元素。
	Case        Kind = "case"        // 用例。
	Flow        Kind = "flow"        // 共享会话编排。
	Suite       Kind = "suite"       // 独立回归集。
	Plan        Kind = "plan"        // 默认不启用的触发定义。
	Requirement Kind = "requirement" // 待重新核对的验收规则。
	Dataset     Kind = "dataset"     // 非敏感参数组。
)

// Bundle 外层使用 V2 文件映射，内层独立保留原文和注释。
type Bundle struct {
	Files map[string]string `yaml:"files"` // 相对名到独立 YAML。
}

// Header 只接受有稳定身份的元数据。
type Header struct {
	Kind Kind   `yaml:"kind"` // 必须匹配目录。
	ID   string `yaml:"id"`   // 导入时映射到本机新身份。
	Name string `yaml:"name"` // 显示名。
}

// EnvironmentFile 不保存真实地址，目标机须选定环境。
type EnvironmentFile struct {
	Header      `yaml:",inline"` // 环境名称与标识。
	VersionPath string           `yaml:"versionPath,omitempty"` // 建议的相对探测路径。
}

// Rule 仅保留已确认的业务预期和复核线索。
type Rule struct {
	ID           string     `yaml:"id"`                     // 原规则身份。
	Expected     string     `yaml:"expected"`               // 业务预期。
	Verification *Reference `yaml:"verification,omitempty"` // 复核参考，不能携带通过结论。
}

// Reference 标识明确的成员断言。
type Reference struct {
	FlowID      string `yaml:"flowId,omitempty"`   // 编排身份。
	CaseID      string `yaml:"caseId,omitempty"`   // 单用例身份。
	MemberID    string `yaml:"memberId,omitempty"` // 所属成员。
	AssertionID string `yaml:"assertionId"`        // 稳定步骤身份。
}

// Requirements 表示一组待验收规则。
type Requirements struct {
	Header `yaml:",inline"` // 任务身份。
	Rules  []Rule           `yaml:"rules"` // 业务规则。
}

// DatasetFile 只允许有限的普通参数及受控夹具名称。
type DatasetFile struct {
	Header     `yaml:",inline"`  // 参数组名称。
	Parameters map[string]string `yaml:"parameters"`         // 不含真实账号。
	Fixtures   []string          `yaml:"fixtures,omitempty"` // 需在本地重新登记。
}

// directories 是唯一允许的项目相对目录。
var directories = map[Kind]string{Elements: "elements", Environment: "environments", Case: "cases", Flow: "flows", Suite: "suites", Requirement: "requirements", Dataset: "datasets", Plan: "plans"}

// identity 限制单段文件身份。
var identity = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,79}$")

// Path 将受支持的种类转换为相对文件名。
func Path(kind Kind, id string) string {
	if kind == Project {
		return "project.yaml"
	}
	return directories[kind] + "/" + id + ".yaml"
}

// Split 仅接受单层目录，拒绝路径穿越与别名。
func Split(path string) (Kind, string, error) {
	if path == "project.yaml" {
		return Project, "", nil
	}
	dir, file, _ := strings.Cut(path, "/")
	id := strings.TrimSuffix(file, ".yaml")
	for kind, folder := range directories {
		if folder == dir && identity.MatchString(id) && path == Path(kind, id) {
			return kind, id, nil
		}
	}
	return "", "", fmt.Errorf("不支持的文件路径 %s", path)
}

// Read 校验入口、数量和路径，不解压外部文件。
func Read(text string) (Bundle, error) {
	b, err := assetyaml.Decode[Bundle](text)
	if err != nil {
		return b, err
	}
	v, err := assetyaml.Schema(text)
	if err != nil || v != assetyaml.Structured || len(b.Files) == 0 || len(b.Files) > 200 {
		return b, errors.New("请提供 1 至 200 份独立文件的 V2 定义包")
	}
	seen := map[string]bool{}
	for path, body := range b.Files {
		kind, _, err := Split(path)
		if err != nil {
			return b, err
		}
		key := strings.ToLower(path)
		if seen[key] {
			return b, fmt.Errorf("重复文件 %s", path)
		}
		seen[key] = true
		version, err := assetyaml.Schema(body)
		if err != nil || version != assetyaml.Structured && kind != Case && kind != Flow {
			return b, fmt.Errorf("%s 版本或格式错误", path)
		}
	}
	return b, nil
}
