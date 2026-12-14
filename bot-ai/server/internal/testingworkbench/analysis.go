package testingworkbench

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	chat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/requirementchat"
)

// validateRequirementModel 在入队前校验身份和偏好的传输格式，实际模型能力由受限适配器复核。
func validateRequirementModel(selection chat.ModelSelection) error {
	if len(selection.Connection) > 100 {
		return invalid("AI 连接无效")
	}
	if preferences := selection.Preferences; preferences != nil &&
		(selection.Connection == "" || !ai.ValidModelID(ai.ModeACP, preferences.Model) || !ai.ValidEffort(preferences.Effort)) {
		return invalid("AI 模型或思考等级无效")
	}
	return nil
}

// resolveModel 取得受限连接的独立快照，显式选项仅应用于本次执行。
func (s *Service) resolveModel(ctx context.Context, connection string, preferences *ai.Preferences) (ai.Model, error) {
	if s.resolver == nil {
		return nil, ai.ErrUnavailable
	}
	model, err := s.resolver(ctx, connection)
	if err != nil {
		return nil, err
	}
	if model == nil {
		return nil, ai.ErrUnavailable
	}
	if preferences == nil {
		return model, nil
	}
	configurable, ok := model.(ai.ConfigurableModel)
	if !ok || !ai.ValidModelID(model.Mode(), preferences.Model) || !ai.SupportsEffort(model.Mode(), preferences.Effort) {
		return nil, ai.ErrUnsupportedOption
	}
	return configurable.WithPreferences(*preferences), nil
}

// analysisJSON 使用已配置连接判定用户明确选中的资料或会话内容。
func (s *Service) analysisJSON(ctx context.Context, connection, prompt string, input any, images []ai.ImageInput, output any) error {
	return s.analysisWithModel(ctx, chat.ModelSelection{Connection: connection}, prompt, input, images, output)
}

// analysisWithModel 使用受限连接及本次偏好分析资料，按共享额度和超时释放执行资源。
func (s *Service) analysisWithModel(ctx context.Context, selection chat.ModelSelection, prompt string, input any, images []ai.ImageInput, output any) error {
	ctx, stop := context.WithTimeout(ctx, 55*time.Second)
	defer stop()
	release, err := s.modelBudget.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	model, err := s.resolveModel(ctx, selection.Connection, selection.Preferences)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return err
	}
	messages := []ai.Text{{Role: ai.RoleSystem, Body: prompt}, {Role: ai.RoleUser, Body: string(payload)}}
	var body strings.Builder
	delta := func(part string) error {
		if body.Len()+len(part) > 48<<10 {
			return ai.ErrUpstream
		}
		body.WriteString(part)
		return nil
	}
	if len(images) > 0 {
		imageModel, ok := model.(ai.ImageModel)
		if !ok {
			return ai.ErrImageInput
		}
		err = imageModel.StreamWithImages(ctx, "", "", messages, images, nil, delta)
	} else {
		err = model.Stream(ctx, messages, delta)
	}
	if err != nil {
		return err
	}
	result := strings.TrimSpace(body.String())
	if text, code := strings.CutPrefix(result, "```json"); code {
		result = strings.TrimSpace(strings.TrimSuffix(text, "```"))
	}
	decoder := json.NewDecoder(strings.NewReader(result))
	decoder.DisallowUnknownFields()
	if !json.Valid([]byte(result)) || decoder.Decode(output) != nil {
		return fmt.Errorf("%w: 资料判定格式无效", ai.ErrUpstream)
	}
	return nil
}

// brief 限制存入判定队列的文本大小并保留完整 UTF-8 字符。
func brief(text string, size int) string {
	text = strings.TrimSpace(text)
	if len(text) <= size {
		return text
	}
	for !utf8.RuneStart(text[size]) {
		size--
	}
	return text[:size]
}
