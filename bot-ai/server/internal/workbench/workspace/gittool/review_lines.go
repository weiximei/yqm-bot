package gittool

import (
	"regexp"
	"strconv"
	"strings"
)

// ReviewSide 指定代码来自比较基准还是任务提交。
type ReviewSide string

const (
	// ReviewBefore 是删除行所属的旧文件。
	ReviewBefore ReviewSide = "before"
	// ReviewAfter 是新增行所属的新文件。
	ReviewAfter ReviewSide = "after"
)

// LineAnchor 以 Git 路径、代码侧和原始行号定位一条变更。
type LineAnchor struct {
	// Path 是对应一侧的仓库相对路径。
	Path string `json:"path"`
	// Side 是修改前或修改后。
	Side ReviewSide `json:"side"`
	// Line 是对应文件从 1 开始的行号。
	Line int `json:"line"`
}

// ReviewLine 将权威行定位关联到客户端收到的同一份 patch。
type ReviewLine struct {
	LineAnchor
	// Snippet 是 Git 返回的一行原文，保留空白和缩进。
	Snippet string `json:"snippet"`
	// PatchIndex 是有界 patch 从 0 开始的文本行序号。
	PatchIndex int `json:"patchIndex"`
	// DisplayPath 是文件列表使用的路径，重命名时优先取新侧。
	DisplayPath string `json:"displayPath"`
}

// hunkRange 只识别 Git 统一差异的旧侧及新侧起始行。
var hunkRange = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// reviewLines 从完整的 patch 文本行提取代码行，截断尾行及上下文行不生成定位。
func reviewLines(diff string) []ReviewLine {
	var result []ReviewLine
	var beforePath, afterPath string
	var before, after int
	complete, _, ok := strings.Cut(diff, "\x00")
	if ok {
		diff = complete
	}
	index := 0
	for {
		line, remaining, ok := strings.Cut(diff, "\n")
		if !ok {
			break
		}
		if strings.HasPrefix(line, "diff --git ") {
			beforePath, afterPath = "", ""
			before, after = 0, 0
		} else if match := hunkRange.FindStringSubmatch(line); match != nil {
			before, _ = strconv.Atoi(match[1])
			after, _ = strconv.Atoi(match[2])
		} else if before == 0 && after == 0 {
			if value, found := strings.CutPrefix(line, "--- "); found {
				beforePath = patchPath(value, "a/")
			}
			if value, found := strings.CutPrefix(line, "+++ "); found {
				afterPath = patchPath(value, "b/")
			}
		} else if len(line) != 0 {
			anchor := LineAnchor{}
			switch line[0] {
			case '-':
				anchor = LineAnchor{Path: beforePath, Side: ReviewBefore, Line: before}
				before++
			case '+':
				anchor = LineAnchor{Path: afterPath, Side: ReviewAfter, Line: after}
				after++
			case ' ':
				before++
				after++
			}
			if anchor.Path != "" && anchor.Line > 0 {
				display := afterPath
				if display == "" {
					display = beforePath
				}
				result = append(result, ReviewLine{LineAnchor: anchor, Snippet: line[1:], PatchIndex: index, DisplayPath: display})
			}
		}
		diff = remaining
		index++
	}
	return result
}

// patchPath 解析 git 的 C 引号及未加引号文件名末尾的制表符。
func patchPath(value, prefix string) string {
	value = strings.TrimSuffix(value, "\t")
	if strings.HasPrefix(value, "\"") {
		decoded, err := strconv.Unquote(value)
		if err != nil {
			return ""
		}
		value = decoded
	}
	path, found := strings.CutPrefix(value, prefix)
	if !found {
		return ""
	}
	return path
}
