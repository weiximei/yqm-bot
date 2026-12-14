package ai

import (
	"context"
	"encoding/json"
)

// NativeFieldType 对应 ACP 非敏感表单的受支持字段。
type NativeFieldType string

const (
	// NativeFieldString 接收单行文字或单选值。
	NativeFieldString NativeFieldType = "string"
	// NativeFieldInteger 接收整数。
	NativeFieldInteger NativeFieldType = "integer"
	// NativeFieldNumber 接收数值。
	NativeFieldNumber NativeFieldType = "number"
	// NativeFieldBoolean 接收是或否。
	NativeFieldBoolean NativeFieldType = "boolean"
	// NativeFieldArray 接收多选字符串。
	NativeFieldArray NativeFieldType = "array"
)

// NativeForm 渲染一次 CLI 请求的非敏感输入。原始规则留在适配器，只在本轮校验。
type NativeForm struct {
	// Fields 按稳定顺序展示，可为空以请求确认一段说明。
	Fields []NativeFormField `json:"fields"`
}

// NativeFormField 是可交互的字段投影，字段键和选项值保留原协议值。
type NativeFormField struct {
	// ID 是该字段的原始键。
	ID string `json:"id"`
	// Type 决定输入控件和 JSON 值类型。
	Type NativeFieldType `json:"type"`
	// Title 是面向用户的字段名。
	Title string `json:"title"`
	// Description 是可选的公开输入说明。
	Description string `json:"description,omitempty"`
	// Required 表示表单提交时必须有该键。
	Required bool `json:"required"`
	// Default 是已知字段类型的可选默认值。
	Default json.RawMessage `json:"default,omitempty"`
	// Options 是普通单选或多选可以返回的固定值。
	Options []NativeFormOption `json:"options,omitempty"`
}

// NativeFormOption 分开面向用户的选项名和送回 CLI 的值。
type NativeFormOption struct {
	// Value 是该选项的固定字符串值。
	Value string `json:"value"`
	// Title 是可阅读的选项名。
	Title string `json:"title"`
}

// AskForm 复用当前轮次的问答归属与取消，提交前由适配器校验字段。
// 答复只返回请求方，不写入工作台历史。
//
//	answer, err := control.AskForm(ctx, ai.NativeQuestion{Prompt: message, Form: form}, validate)
func (control *NativeControl) AskForm(ctx context.Context, question NativeQuestion, validate func(map[string]json.RawMessage) bool) (NativeAnswer, error) {
	if question.Form == nil || question.Purpose != "" || validate == nil {
		return NativeAnswer{}, ErrNativeInput
	}
	return control.ask(ctx, question, validate)
}
