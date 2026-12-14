package group

import (
	"regexp"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// Assignment 是从本轮用户要求和群成员公开用途提取的分工。
type Assignment struct {
	// Index 是收到的成员列表内的零起始位置。
	Index int
	// Task 是该成员负责的用户目标片段。
	Task string
}

// groupTaskBreaks 将显式分步和常见顺接表达拆成有序任务。
var groupTaskBreaks = regexp.MustCompile(`(?i)[\n；;，,]+|然后|接着|随后|最后|之后|再由|再|并且|\band then\b|\bthen\b`)

// groupSkills 用中英文常用职责词匹配成员公开名称和用途。
var groupSkills = []*regexp.Regexp{
	regexp.MustCompile(`(?i)调研|研究|搜索|搜集|查找|比较|对比|竞品|\bresearch\b`),
	regexp.MustCompile(`(?i)写作|写一|写成|撰写|文章|文稿|文案|编辑|总结|稿件|draft|writ`),
	regexp.MustCompile(`(?i)审查|审核|审阅|评审|核对|review`),
	regexp.MustCompile(`(?i)测试|回归|验收|\bqa\b|test`),
	regexp.MustCompile(`(?i)数据|统计|图表|报表|analytics|statistics`),
	regexp.MustCompile(`(?i)翻译|译者|本地化|translat`),
	regexp.MustCompile(`(?i)前端|界面|交互|frontend|\bui\b`),
	regexp.MustCompile(`(?i)后端|数据库|服务端|接口|backend|\bapi\b`),
	regexp.MustCompile(`(?i)开发|实现|编码|编程|重构|修复|代码|implement|cod(?:e|ing)|refactor`),
	regexp.MustCompile(`(?i)设计|图像|绘制|插画|design|illustrat`),
	regexp.MustCompile(`(?i)规划|策划|需求|排期|planning|roadmap`),
	regexp.MustCompile(`(?i)客服|售后|退款|服务咨询|support|refund`),
}

// Member 是分工匹配所需的公开成员信息。
type Member struct {
	// ID 标识当前群成员，引导计划避免重复选择。
	ID string
	// Name 支持用户直接指定成员名称。
	Name string
	// Purpose 用于匹配正文中的职责。
	Purpose string
}

// Plan 将可明确匹配的任务按用户顺序分给不同成员，模糊任务交由用户指定。
//
//	assignments, phase := group.Plan(text, members)
func Plan(text string, members []Member) ([]Assignment, conversation.GroupPhase) {
	if len(members) == 0 {
		return nil, conversation.GroupUnavailable
	}
	if len(members) == 1 {
		return []Assignment{{Index: 0, Task: TaskExcerpt(text)}}, conversation.GroupRouting
	}
	var plan []Assignment
	var leading []string
	seen := make(map[string]bool)
	for _, part := range groupTaskBreaks.Split(TaskExcerpt(text), 8) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var selected int
		var best int
		tied := false
		for index, member := range members {
			score := groupSkillScore(part, member)
			if score > best {
				selected, best, tied = index, score, false
			} else if score > 0 && score == best {
				tied = true
			}
		}
		if tied {
			return nil, conversation.GroupNeedsMember
		}
		if best == 0 {
			if len(plan) == 0 {
				leading = append(leading, part)
			} else {
				plan[len(plan)-1].Task += "；" + part
			}
			continue
		}
		if len(plan) > 0 && members[plan[len(plan)-1].Index].ID == members[selected].ID {
			plan[len(plan)-1].Task += "；" + part
			continue
		}
		// 独立回复表每轮只为同一成员保存一份回复，重复接手由用户明确安排。
		if seen[members[selected].ID] {
			return nil, conversation.GroupNeedsMember
		}
		seen[members[selected].ID] = true
		if len(leading) > 0 {
			part = strings.Join(append(leading, part), "；")
			leading = nil
		}
		plan = append(plan, Assignment{Index: selected, Task: part})
	}
	if len(plan) == 0 || len(plan) > 4 {
		return nil, conversation.GroupNeedsMember
	}
	return plan, conversation.GroupRouting
}

// groupSkillScore 优先匹配成员名称，再依据公开职责匹配任务。
func groupSkillScore(text string, member Member) int {
	name := strings.ToLower(strings.TrimSpace(member.Name))
	if name != "" && strings.Contains(strings.ToLower(text), name) {
		return 100
	}
	var score int
	for _, skill := range groupSkills {
		if !skill.MatchString(text) {
			continue
		}
		if skill.MatchString(name) {
			score += 3
		} else if skill.MatchString(member.Purpose) {
			score++
		}
	}
	return score
}

// TaskExcerpt 限制调度匹配和公开分工文本体量，原始输入仍完整交给执行成员。
func TaskExcerpt(text string) string {
	chars := []rune(strings.TrimSpace(text))
	if len(chars) > 1200 {
		return string(chars[:900]) + "\n" + string(chars[len(chars)-300:])
	}
	return string(chars)
}
