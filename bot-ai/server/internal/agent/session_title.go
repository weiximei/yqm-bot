package agent

import "strings"

// sessionTitleLimit 保留原目录标题的最大 Unicode 字符数。
const sessionTitleLimit = 40

// newSessionTitle 是尚未发送首轮任务的会话标题。
const newSessionTitle = "新对话"

// sessionTitle 从首条任务提取简短标题。只剥离已验证的项目根路径，保留任务中提到的文件。
func sessionTitle(request, directory string) string {
	request = strings.TrimSpace(request)
	if directory != "" {
		for _, prefix := range []string{directory, "`" + directory + "`", `"` + directory + `"`, "'" + directory + "'"} {
			if rest, found := strings.CutPrefix(request, prefix); found && (rest == "" || rest != trimDirectorySeparator(rest)) {
				request = trimDirectorySeparator(rest)
				break
			}
		}
	}
	line, _, _ := strings.Cut(request, "\n")
	line = strings.Join(strings.Fields(line), " ")
	if line == "" {
		return "项目对话"
	}
	return shortSessionTitle(line)
}

// trimDirectorySeparator 去除项目路径和任务之间的空白及常见分隔符。
func trimDirectorySeparator(value string) string {
	return strings.TrimLeft(value, " \t\r\n:：,，;；")
}

// shortSessionTitle 截取标题，也用于识别旧版本自动生成的首轮标题。
func shortSessionTitle(value string) string {
	characters := []rune(value)
	return string(characters[:min(sessionTitleLimit, len(characters))])
}
