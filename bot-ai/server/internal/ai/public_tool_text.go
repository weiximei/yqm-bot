package ai

import "regexp"

// dsmlToolTag 匹配连接误发成公开正文的工具帧头。仅用于识别并截断正文，
// 不解析工具名、参数或块内内容。兼容连接报告中的全角和半角竖线。
var dsmlToolTag = regexp.MustCompile(`</?[ \t]{0,4}(?:[|｜][ \t]{0,4}){1,2}DSML[ \t]{0,4}(?:[|｜][ \t]{0,4}){1,2}(?:calls|tool_calls|invoke|parameter)(?:[ \t/>]|$)`)

// PublicToolTextPrefix 保留连接误发工具帧之前的公开回复。
// found 为 true 时，工具帧及后续内容没有得到有效回复协议确认。
// 调用方只在适配器回复或其历史投影上使用。
//
//	prefix, malformed := ai.PublicToolTextPrefix(assistantReply)
func PublicToolTextPrefix(text string) (prefix string, found bool) {
	if location := dsmlToolTag.FindStringIndex(text); location != nil {
		return text[:location[0]], true
	}
	return text, false
}
