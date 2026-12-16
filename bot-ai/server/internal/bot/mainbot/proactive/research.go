package proactive

import (
	"regexp"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
)

var (
	// releaseVersion 同一订阅的语义版本不随标题、链接或发布时间的编辑重复投递。
	releaseVersion = regexp.MustCompile(`(?i)\bv?(\d+\.\d+\.\d+(?:-[a-z0-9.]+)?)\b`)
	// product 仅在本地匹配可直接核对的产品名或用户关心的方面。
	product = regexp.MustCompile(`(?i)[a-z][a-z0-9-]{2,}|终端|性能|成本|计费|缓存|延迟|兼容|部署|模型|内存|价格`)
	// pricing 表示需要按实际任务区分的成本指标。
	pricing = regexp.MustCompile(`(?i)成本|价格|费用|计费|省钱|缓存|price|cost|token`)
	// latency 表示需要按同一环境对比的运行指标。
	latency = regexp.MustCompile(`(?i)性能|速度|延迟|耗时|内存|latency|performance`)
)

// evidenceKey 优先使用订阅与明确版本，缺少稳定链接时按发布日期去重。
func evidenceKey(item entry, source string, at time.Time) string {
	identity := item.Link
	if version := releaseVersion.FindStringSubmatch(item.Title); version != nil {
		identity = source + "#" + strings.ToLower(version[1])
	} else if identity == source {
		identity += at.UTC().Format(time.RFC3339)
	}
	key, _ := dialogue.Fingerprint(identity)
	return key
}

// research 在本机通过相同关键词关联获准的历史问题，明确区分单条公开依据和待验证建议。
func research(j job, item entry) (string, bool) {
	if !j.p.Research {
		return "", false
	}
	abstract := plain(item.Description+" "+item.Summary, 280)
	if abstract == "" {
		return "", false
	}
	result := "\n\n公开摘要：" + abstract
	words := product.FindAllString(strings.ToLower(item.Title+" "+abstract), -1)
	for _, term := range product.FindAllString(strings.ToLower(j.choice.text), -1) {
		for _, word := range words {
			if term != word || term == "the" || term == "and" || term == "for" || term == "with" {
				continue
			}
			prompt := "建议先用你原来的一条实际任务验证兼容性，再决定是否切换。"
			switch {
			case pricing.MatchString(j.choice.text):
				prompt = "建议固定模型和任务，把单轮和连续修改分开，比较每个通过验收的任务花了多少钱。"
			case latency.MatchString(j.choice.text):
				prompt = "建议在同一台机器上分别测冷启动和连续运行，记录耗时与峰值内存。"
			}
			return result + "\n\n你之前提到过「" + term + "」。单条发布说明还不能证明你的环境会有同样的结果。" + prompt + "要一起列个对比清单吗？", true
		}
	}
	return result + "\n\n这是一条来源的说明。要一起看看它对你的方案有什么影响吗？", false
}
