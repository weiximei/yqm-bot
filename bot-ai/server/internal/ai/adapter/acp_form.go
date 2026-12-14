package adapter

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
	"github.com/google/jsonschema-go/jsonschema"
)

// formAction 是发送给适配器的表单处理结果。
type formAction string

const (
	// formAccepted 表示提交了已校验的表单。
	formAccepted formAction = "accept"
	// formDeclined 表示用户明确跳过表单。
	formDeclined formAction = "decline"
	// formCancelled 表示任务取消或表单已失效。
	formCancelled formAction = "cancel"
)

// capabilities 公布前台原生聊天的表单、网页授权和即时提示。
func (c *textACPClient) capabilities() acp.ClientCapabilities {
	if !c.showCommands {
		return acp.ClientCapabilities{}
	}
	return acp.ClientCapabilities{
		Elicitation: &acp.ElicitationCapabilities{
			Form: &acp.ElicitationFormCapabilities{},
			Url:  &acp.ElicitationUrlCapabilities{},
		},
		Session: &acp.ClientSessionCapabilities{Notices: &acp.NoticeCapabilities{}},
		// 只协商 CLI 已执行的命令输出，主机终端能力仍由独立字段控制。
		Meta: acp.Meta{"terminal_output_delta": json.RawMessage("true")},
	}
}

// CreateElicitation 按协议模式将当前交互分派到网页授权或普通表单处理。
func (c *textACPClient) CreateElicitation(ctx context.Context, request acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	if !c.showCommands {
		return acp.CreateElicitationResponse{}, acp.NewInvalidParams("当前会话未启用交互询问")
	}
	if request.Url != nil {
		return c.createURLElicitation(ctx, request.Url)
	}
	if request.Form == nil || request.Form.Session == nil {
		return acp.CreateElicitationResponse{}, acp.NewInvalidParams("需要会话内的交互请求")
	}
	return c.createFormElicitation(ctx, request.Form)
}

// createFormElicitation 校验活动会话和非敏感表单，等待用户提交、跳过或停止。
func (c *textACPClient) createFormElicitation(ctx context.Context, form *acp.CreateElicitationForm) (acp.CreateElicitationResponse, error) {
	c.mu.Lock()
	active := c.session != "" && c.session == form.Session.SessionId && !c.closed
	if active {
		c.interactions.Add(1)
	}
	c.mu.Unlock()
	cancelled := acp.CreateElicitationResponse{Cancel: &acp.CreateElicitationCancel{Action: string(formCancelled)}}
	if !active {
		return cancelled, nil
	}
	defer c.interactions.Done()
	question, schema, ok := projectACPForm(form)
	if !ok {
		return acp.CreateElicitationResponse{}, ai.ErrNativeInput
	}
	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(c.replyContext, cancel)
	defer stop()
	answer, err := c.consent.AskForm(wait, question, func(fields map[string]json.RawMessage) bool {
		return validACPFormAnswer(form.RequestedSchema, schema, fields)
	})
	if err != nil || wait.Err() != nil {
		return cancelled, nil
	}
	if answer.Cancel {
		return acp.CreateElicitationResponse{Decline: &acp.CreateElicitationDecline{Action: string(formDeclined)}}, nil
	}
	content := make(map[string]acp.ElicitationContentValue, len(answer.Form))
	for name, raw := range answer.Form {
		var value acp.ElicitationContentValue
		if err := json.Unmarshal(raw, &value); err != nil {
			return acp.CreateElicitationResponse{}, ai.ErrNativeInput
		}
		content[name] = value
	}
	return acp.CreateElicitationResponse{Accept: &acp.CreateElicitationAccept{Action: string(formAccepted), Content: content}}, nil
}

// projectACPForm 同时生成 Web 表单与 Go 校验器。校验器只使用当前消息中的已知原始字段。
func projectACPForm(form *acp.CreateElicitationForm) (ai.NativeQuestion, *jsonschema.Resolved, bool) {
	input := form.RequestedSchema
	prompt := publicToolText(form.Message, 1024)
	if prompt == "" || len(input.Properties) > 12 || len(input.Required) > len(input.Properties) {
		return ai.NativeQuestion{}, nil, false
	}
	fields := make([]ai.NativeFormField, 0, len(input.Properties))
	for _, key := range slices.Sorted(maps.Keys(input.Properties)) {
		field, ok := projectACPField(key, input.Properties[key])
		if !ok {
			return ai.NativeQuestion{}, nil, false
		}
		field.Required = slices.Contains(input.Required, key)
		fields = append(fields, field)
	}
	for _, key := range input.Required {
		if _, exists := input.Properties[key]; !exists {
			return ai.NativeQuestion{}, nil, false
		}
	}
	encoded, err := json.Marshal(input)
	if err != nil || len(encoded) > 32<<10 {
		return ai.NativeQuestion{}, nil, false
	}
	var schema jsonschema.Schema
	if json.Unmarshal(encoded, &schema) != nil || (schema.Type != "" && schema.Type != string(acp.ElicitationSchemaTypeObject)) {
		return ai.NativeQuestion{}, nil, false
	}
	resolved, err := schema.Resolve(&jsonschema.ResolveOptions{ValidateDefaults: true})
	question := ai.NativeQuestion{Prompt: prompt, Form: &ai.NativeForm{Fields: fields}}
	if input.Title != nil {
		question.Title = publicToolText(*input.Title, 100)
	}
	return question, resolved, err == nil
}

// projectACPField 复用 ACP 生成类型的 JSON 契约，并保留枚举的原值与用户标签。
func projectACPField(key string, property acp.ElicitationPropertySchema) (ai.NativeFormField, bool) {
	if key == "" || len(key) > 120 || strings.ContainsRune(key, 0) || property.Other != nil {
		return ai.NativeFormField{}, false
	}
	encoded, err := json.Marshal(property)
	if err != nil || len(encoded) > 4<<10 {
		return ai.NativeFormField{}, false
	}
	field := ai.NativeFormField{ID: key, Title: key}
	if json.Unmarshal(encoded, &field) != nil {
		return ai.NativeFormField{}, false
	}
	field.Title = publicToolText(field.Title, 120)
	if field.Title == "" {
		field.Title = key
	}
	field.Description = publicToolText(field.Description, 240)
	var values []string
	var titled []acp.EnumOption
	switch field.Type {
	case ai.NativeFieldString:
		values, titled = property.String.Enum, property.String.OneOf
	case ai.NativeFieldArray:
		switch items := property.Array.Items; {
		case items.String != nil:
			values = items.String.Enum
		case items.Titled != nil:
			titled = items.Titled.AnyOf
		default:
			return ai.NativeFormField{}, false
		}
	case ai.NativeFieldNumber, ai.NativeFieldInteger, ai.NativeFieldBoolean:
	default:
		return ai.NativeFormField{}, false
	}
	if len(values)+len(titled) > 32 {
		return ai.NativeFormField{}, false
	}
	for _, value := range values {
		field.Options = append(field.Options, ai.NativeFormOption{Value: value, Title: publicToolText(value, 120)})
	}
	for _, option := range titled {
		field.Options = append(field.Options, ai.NativeFormOption{Value: option.Const, Title: publicToolText(option.Title, 120)})
	}
	return field, true
}

// validACPFormAnswer 拒绝多余字段、未知 ACP 值及不符合原始 schema 的答复。
func validACPFormAnswer(input acp.ElicitationSchema, schema *jsonschema.Resolved, fields map[string]json.RawMessage) bool {
	if len(fields) > len(input.Properties) {
		return false
	}
	values := make(map[string]any, len(fields))
	for key, raw := range fields {
		if _, exists := input.Properties[key]; !exists || len(raw) > 4096 {
			return false
		}
		var value any
		if json.Unmarshal(raw, &value) != nil || value == nil {
			return false
		}
		values[key] = value
	}
	return schema.Validate(values) == nil
}
