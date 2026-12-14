package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// releaseTagPrefix 只选择 Desktop 正式发布标签。
const releaseTagPrefix = "desktop-v"

// releaseVersionPattern 匹配没有前导零的稳定 SemVer 版本。
var releaseVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// resolveVersion 校验显式版本或交互确认本地已同步发布标签计算出的下个版本。
func resolveVersion(value string) (string, error) {
	if value != "" {
		return validateVersion(value)
	}
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 || os.Getenv("CI") != "" {
		return "", errors.New("非交互打包请通过 -version 指定版本")
	}
	tags, err := exec.Command("git", "tag", "--list", releaseTagPrefix+"*").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "无法读取 Desktop 发布标签。请输入已核对的版本。")
	}
	return promptVersion(os.Stdin, os.Stderr, suggestedVersion(string(tags)))
}

// validateVersion 接受三个非负整数组成的正式版本。
func validateVersion(value string) (string, error) {
	if !releaseVersionPattern.MatchString(value) {
		return "", fmt.Errorf("无效的正式版本 %q，请使用 MAJOR.MINOR.PATCH", value)
	}
	return value, nil
}

// suggestedVersion 按数值比较发布标签并递增补丁号，无可信标签时返回空字符串。
func suggestedVersion(tags string) string {
	var latest [3]uint64
	found := false
	for _, tag := range strings.Fields(tags) {
		value, ok := strings.CutPrefix(tag, releaseTagPrefix)
		if !ok || !releaseVersionPattern.MatchString(value) {
			continue
		}
		var version [3]uint64
		valid := true
		for index, part := range strings.Split(value, ".") {
			number, err := strconv.ParseUint(part, 10, 64)
			if err != nil {
				valid = false
				break
			}
			version[index] = number
		}
		if valid && (!found || version[0] > latest[0] ||
			version[0] == latest[0] && (version[1] > latest[1] || version[1] == latest[1] && version[2] > latest[2])) {
			latest, found = version, true
		}
	}
	if !found || latest[2] == ^uint64(0) {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", latest[0], latest[1], latest[2]+1)
}

// promptVersion 读取一行确认值。空行接受已有建议，EOF 或无效输入终止打包。
func promptVersion(input io.Reader, output io.Writer, suggestion string) (string, error) {
	if suggestion == "" {
		fmt.Fprint(output, "没有 Desktop 正式发布基线，请输入初始版本: ")
	} else {
		fmt.Fprintf(output, "请输入发布版本 [%s]（回车接受）: ", suggestion)
	}
	line, err := bufio.NewReader(input).ReadString('\n')
	if err != nil {
		return "", errors.New("版本号未确认，请使用 -version 或在终端确认")
	}
	value := strings.TrimSpace(line)
	if value == "" {
		value = suggestion
	}
	return validateVersion(value)
}
