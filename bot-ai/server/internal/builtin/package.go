// Package builtin 定义随二进制交付的资源清单。由启动入口调用 Register，目录不接收用户上传的处理器。
// 例如 err := builtin.Register(ctx, packs, servers, center)，注册完成后资源只读，生命周期归宿主。
package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"regexp"
	"sort"
)

// Scope 只由受管代理根据真实会话和调用流水生成。
type Scope struct {
	Skill     contract.Ref    // 伴随调用的系统技能快照，独立工具调用时为空。
	Target    contract.Target // 实际执行主体。
	Selection policy.Item     // 冻结的工具授权。
	Turn      string          // 原始轮次。
	CallID    string          // 审计流水。
}

// Tool 在调用前复核声明并按风险强制交互审批，处理器必须遵守上下文取消。
type Tool struct {
	Declaration *mcp.Tool                                                  // 供模型发现的输入输出契约。
	ReadOnly    bool                                                       // 仅无外发的只读操作允许用户核定免审批。
	Handle      func(context.Context, Scope, json.RawMessage) (any, error) `json:"-"` // 本地业务适配器。
}

// Package 的 UUID 在发布时分配，空资源不参与装配。
type Package struct {
	ID         string          // 稳定包名。
	Version    string          // 独立发布版本。
	Name       string          // 展示名。
	SkillID    string          // 技能身份。
	ServerID   string          // 受管服务身份。
	Files      []skills.File   // 只读内嵌文件。
	Tools      map[string]Tool // 按工具原名查找。
	Requires   string          // 同包必需工具，空值允许独立技能。
	TemplateID string          // 可选创建模板。
}

// Servers 是受管中心的启动期注册契约。
type Servers interface {
	Install(context.Context, Package, string) error
	// Withdraw 在组合包登记失败后撤下本轮处理器。
	Withdraw(string)
}

// Skills 是技能中心的启动期注册契约。
type Skills interface {
	InstallPackage(context.Context, Package, string) error
}

// validID 限制系统包名与个人目录使用相同的字符集。
var validID = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

// Register 先核验所有身份、契约与依赖再装配，损坏项单独隔离，返回可记录的汇总错误。
func Register(ctx context.Context, packs []Package, servers Servers, center Skills) error {
	seen := map[string]int{}
	for _, p := range packs {
		for _, id := range []string{p.ID, p.SkillID, p.ServerID, p.TemplateID} {
			if id != "" {
				seen[id]++
			}
		}
	}
	var issues []error
	for _, p := range packs {
		valid := validID.MatchString(p.ID) && seen[p.ID] == 1 && p.Version != "" && p.Name != "" && (len(p.Files)+len(p.Tools) > 0)
		for _, id := range []string{p.SkillID, p.ServerID, p.TemplateID} {
			if id != "" && (seen[id] != 1 || uuid.Validate(id) != nil) {
				valid = false
			}
		}
		if (len(p.Tools) > 0) != (p.ServerID != "") || (len(p.Files) > 0) != (p.SkillID != "") || p.Requires != "" && (p.SkillID == "" || p.Tools[p.Requires].Handle == nil) {
			valid = false
		}
		for k, t := range p.Tools {
			if k == "" || t.Handle == nil || t.Declaration == nil || t.Declaration.Name != k {
				valid = false
				break
			}
			for _, v := range []any{t.Declaration.InputSchema, t.Declaration.OutputSchema} {
				raw, e := json.Marshal(v)
				var schema jsonschema.Schema
				if e != nil || v == nil || json.Unmarshal(raw, &schema) != nil || schema.Type != "object" {
					valid = false
					break
				}
				if _, e = schema.Resolve(nil); e != nil {
					valid = false
					break
				}
			}
		}
		if p.SkillID != "" {
			_, err := skills.New("").Preview(ctx, skills.Package{ID: p.ID, Files: p.Files}, skills.SourceImported)
			if err != nil {
				valid = false
			}
		}
		sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Path < p.Files[j].Path })
		digest := policy.Digest(p)
		if !valid || digest == "" {
			issues = append(issues, errors.New("系统包清单无效："+p.ID))
			continue
		}
		if p.ServerID != "" {
			if err := servers.Install(ctx, p, digest); err != nil {
				issues = append(issues, err)
				continue
			}
		}
		if p.SkillID != "" {
			if err := center.InstallPackage(ctx, p, digest); err != nil {
				if p.ServerID != "" {
					servers.Withdraw(p.ServerID)
				}
				issues = append(issues, err)
			}
		}
	}
	return errors.Join(issues...)
}

// Failure 只承载允许转给模型的错误信息，不包含原始异常和输入。
type Failure struct {
	Code      int    `json:"code"`      // 对应 HTTP 状态码。
	Retryable bool   `json:"retryable"` // 可在核对状态后重试。
	Next      string `json:"next"`      // 提示用户的安全操作。
}

// Error 返回已脱敏的下一步提示。
func (e *Failure) Error() string { return e.Next }
