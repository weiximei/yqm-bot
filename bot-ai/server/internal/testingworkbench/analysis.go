package testingworkbench

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// resolveModel 将未配置模型和空的适配器结果都结算为可恢复的暂不可用。
func (s *Service) resolveModel(ctx context.Context, connection string) (ai.Model, error) {
	if s.resolver == nil {
		return nil, ai.ErrUnavailable
	}
	model, err := s.resolver(ctx, connection)
	if err == nil && model == nil {
		return nil, ai.ErrUnavailable
	}
	return model, err
}

// analysisJSON 使用已配置连接判定用户明确选中的资料或会话内容。
func (s *Service) analysisJSON(ctx context.Context, connection, prompt string, input any, images []ai.ImageInput, output any) error {
	if s.resolver == nil {
		return ai.ErrUnavailable
	}
	ctx, stop := context.WithTimeout(ctx, 55*time.Second)
	defer stop()
	release, err := s.modelBudget.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	model, err := s.resolveModel(ctx, connection)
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
