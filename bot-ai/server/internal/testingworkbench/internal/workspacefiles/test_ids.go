package workspacefiles

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/fileaccess"
)

const (
	// sourceEntryLimit 限制单次扫描检查的目录条目数。
	sourceEntryLimit = 8192
	// sourceFileLimit 限制单次打开的源码文件数。
	sourceFileLimit = 400
	// sourceReadLimit 限制单次扫描读取的总字节。
	sourceReadLimit = 16 << 20
	// sourceFileSizeLimit 限制单个候选源码文件的字节。
	sourceFileSizeLimit = 256 << 10
	// sourceResultLimit 限制交给模型的静态定位证据数。
	sourceResultLimit = 60
)

var (
	// sourceTag 查找标记语言或 JSX 的开始标签，HTML 注释作为整段跳过。
	sourceTag = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)|<([A-Za-z][A-Za-z0-9_.:-]{0,63})(?:[[:space:]](?:[^<>"']|"[^"]*"|'[^']*')*)?/?>`)
	// sourceAttr 提取属性名及值。完整消费带引号的其他属性，避免把其内的文字误解为定位。
	sourceAttr = regexp.MustCompile(`[[:space:]]+([A-Za-z_:][A-Za-z0-9_:.-]*)[[:space:]]*=[[:space:]]*("[^"]*"|'[^']*'|\{[[:space:]]*(?:"[^"]*"|'[^']*')[[:space:]]*\}|[^[:space:]>]+)`)
	// sourceID 采用浏览器定位观察相同的稳定标识范围，且排除 JSX 动态值。
	sourceID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)
)

// SourceTestID 是只读扫描得到的一条静态声明，仅回传定位属性和相对来源。
type SourceTestID struct {
	TestID  string `json:"testId"`  // 稳定定位标识，无模板表达式。
	Path    string `json:"path"`    // 相对工作空间根的斜杠路径。
	Line    int    `json:"line"`    // 属性所在行，从 1 开始。
	Element string `json:"element"` // 声明属性的 HTML 元素或组件。
	Snippet string `json:"snippet"` // 定位属性原文，折叠属性内空白。
}

// SourceTestIDs 是一次有界扫描的结果，可能只覆盖了部分仓库。
type SourceTestIDs struct {
	Matches []SourceTestID `json:"matches"` // 按目标相关性排序的静态定位证据。
	Partial bool           `json:"partial"` // 已达到扫描预算、返回上限或部分目录不可读。
}

// FindTestIDs 从已登记根目录中静态查找与测试目标相关的 data-testid。
// 仅打开实际目录和受支持的普通源码文件，返回有界的定位证据。
//
//	evidence, err := workspacefiles.FindTestIDs(ctx, workspace.Root, "orders 查找订单状态")
func FindTestIDs(ctx context.Context, root, goal string) (SourceTestIDs, error) {
	folder, err := fileaccess.OpenDirectory(ctx, root, "")
	if err != nil {
		return SourceTestIDs{}, err
	}
	defer folder.Close()
	search := sourceSearch{entries: sourceEntryLimit, terms: sourceTerms(goal)}
	err = search.scanFolder(ctx, folder, "")
	if errors.Is(err, fileaccess.ErrScanLimit) {
		search.partial = true
	} else if err != nil {
		return SourceTestIDs{}, err
	}
	search.trim()
	result := SourceTestIDs{Matches: make([]SourceTestID, len(search.matches)), Partial: search.partial}
	for i, item := range search.matches {
		result.Matches[i] = item.SourceTestID
	}
	return result, nil
}

// sourceMatch 在静态证据上附加本轮排序权值。
type sourceMatch struct {
	SourceTestID     // 可进入本轮提示词的证据。
	score        int // 路径、元素和标识与目标词的匹配权值。
}

// sourceSearch 持有一次只读扫描的预算和候选结果。
type sourceSearch struct {
	entries int           // 剩余目录条目数。
	files   int           // 已打开源码文件数。
	read    int           // 已尝试读取的源码字节数。
	terms   []string      // 从用户目标、模块和页面提取的有限关键词。
	matches []sourceMatch // 尚待截断的候选列表。
	partial bool          // 扫描或候选被截断，或部分源码不可用。
}

// scanFolder 遍历一层，排除隐藏目录、生成目录、测试夹具和符号链接。
func (s *sourceSearch) scanFolder(ctx context.Context, folder *os.Root, relative string) error {
	var dirs []string
	err := fileaccess.Scan(ctx, folder, &s.entries, func(entry fs.DirEntry) error {
		name := entry.Name()
		candidate := path.Join(relative, name)
		if !fileaccess.ValidRelative(candidate) {
			return nil
		}
		if entry.IsDir() {
			if sourceDirectory(name) {
				dirs = append(dirs, name)
			}
			return nil
		}
		if !entry.Type().IsRegular() || !sourceExtension(name) {
			return nil
		}
		return s.inspectFile(folder, name, candidate)
	})
	if err != nil {
		return err
	}
	slices.SortFunc(dirs, func(a, b string) int {
		if delta := s.score(b) - s.score(a) + sourceDirectoryPriority(b) - sourceDirectoryPriority(a); delta != 0 {
			return delta
		}
		return strings.Compare(a, b)
	})
	for _, name := range dirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.scanChild(ctx, folder, name, path.Join(relative, name)); err != nil {
			return err
		}
	}
	return nil
}

// scanChild 固定子目录句柄，发现不可读的目录时继续扫描同层其他候选。
func (s *sourceSearch) scanChild(ctx context.Context, parent *os.Root, name, relative string) error {
	folder, err := fileaccess.OpenChild(parent, name)
	if err != nil {
		s.partial = true
		return nil
	}
	defer folder.Close()
	err = s.scanFolder(ctx, folder, relative)
	if errors.Is(err, fileaccess.ErrUnavailable) {
		s.partial = true
		return nil
	}
	return err
}

// inspectFile 读取受限的完整 UTF-8 源码，逐个记录其中的静态属性。
func (s *sourceSearch) inspectFile(folder *os.Root, name, relative string) error {
	remaining := sourceReadLimit - s.read
	if s.files >= sourceFileLimit || remaining < sourceFileSizeLimit+1 {
		return fileaccess.ErrScanLimit
	}
	s.files++
	data, err := fileaccess.ReadRegular(folder, name, sourceFileSizeLimit)
	s.read += len(data)
	if err != nil || len(data) > sourceFileSizeLimit || !utf8.Valid(data) {
		s.partial = true
		return nil
	}
	ctx := sourceLine{line: 1}
	fileScore := s.score(relative)
	for _, tag := range sourceTag.FindAllSubmatchIndex(data, -1) {
		if tag[2] == -1 {
			continue
		}
		element := string(data[tag[2]:tag[3]])
		attributes := data[tag[3]:tag[1]]
		for _, attr := range sourceAttr.FindAllSubmatchIndex(attributes, -1) {
			if string(attributes[attr[2]:attr[3]]) != "data-testid" {
				continue
			}
			value := literalTestID(string(attributes[attr[4]:attr[5]]))
			if value == "" {
				continue
			}
			offset := tag[3] + attr[2]
			ctx.line += bytes.Count(data[ctx.offset:offset], []byte{'\n'})
			ctx.offset = offset
			s.matches = append(s.matches, sourceMatch{
				SourceTestID: SourceTestID{
					TestID: value, Path: relative, Line: ctx.line, Element: element,
					Snippet: strings.Join(strings.Fields(string(attributes[attr[0]:attr[1]])), " "),
				},
				score: fileScore + 2*s.score(value) + s.score(element),
			})
			if len(s.matches) >= 2*sourceResultLimit {
				s.trim()
			}
		}
	}
	return nil
}

// literalTestID 接受 HTML 字面值和 JSX 中完整的字符串字面量，跳过运行时表达式。
func literalTestID(value string) string {
	if expression, ok := strings.CutPrefix(value, "{"); ok {
		expression, closed := strings.CutSuffix(expression, "}")
		value = strings.TrimSpace(expression)
		if !closed || len(value) < 2 || (value[0] != '"' && value[0] != '\'') {
			return ""
		}
	}
	if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	if sourceID.MatchString(value) {
		return value
	}
	return ""
}

// sourceLine 记录最近匹配属性的字节位置和行号，避免反复从文件头计算。
type sourceLine struct {
	offset int // 上个属性的字节位置。
	line   int // 上个属性所在行，从 1 开始。
}

// trim 优先保留相关定位，使用文件和行号为同分候选提供稳定顺序。
func (s *sourceSearch) trim() {
	slices.SortFunc(s.matches, func(a, b sourceMatch) int {
		if a.score != b.score {
			return b.score - a.score
		}
		if order := strings.Compare(a.Path, b.Path); order != 0 {
			return order
		}
		return a.Line - b.Line
	})
	if len(s.matches) > sourceResultLimit {
		s.matches = s.matches[:sourceResultLimit]
		s.partial = true
	}
}

// score 计算候选对本轮关键词的命中数。
func (s *sourceSearch) score(value string) int {
	score := 0
	value = strings.ToLower(value)
	for _, term := range s.terms {
		if strings.Contains(value, term) {
			score++
		}
	}
	return score
}

// sourceTerms 提取最多 20 个不同词，路径和标识的大小写统一按小写匹配。
func sourceTerms(goal string) []string {
	var terms []string
	for _, term := range strings.FieldsFunc(strings.ToLower(goal), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}) {
		if len(term) >= 3 && !slices.Contains(terms, term) {
			terms = append(terms, term)
		}
		if len(terms) >= 20 {
			break
		}
	}
	return terms
}

// sourceDirectory 跳过常见的依赖、生成产物以及已有测试目录。
func sourceDirectory(name string) bool {
	switch strings.ToLower(name) {
	case "node_modules", "vendor", "dist", "build", "out", "target", "coverage", "test", "tests", "__tests__", "e2e", "fixtures", "test-results", "playwright-report":
		return false
	default:
		return true
	}
}

// sourceDirectoryPriority 在无明确目标词时优先尝试常见页面源码目录。
func sourceDirectoryPriority(name string) int {
	switch strings.ToLower(name) {
	case "src", "app", "web", "frontend", "pages", "views", "components", "routes":
		return 1
	default:
		return 0
	}
}

// sourceExtension 限定前端标记文件及可能包含内联模板的脚本，跳过测试和故事文件。
func sourceExtension(name string) bool {
	name = strings.ToLower(name)
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	switch path.Ext(base) {
	case ".spec", ".test", ".stories":
		return false
	}
	switch ext {
	case ".vue", ".tsx", ".jsx", ".svelte", ".astro", ".html", ".htm", ".js", ".ts":
		return true
	default:
		return false
	}
}
