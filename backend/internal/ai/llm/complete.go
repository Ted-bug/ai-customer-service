package llm

import (
	"context"
	"fmt"
	"strings"

	"trpc.group/trpc-go/trpc-agent-go/model"
)

// Complete 以非流式方式调用模型并返回完整文本。
// 供查询改写、重排等内部流程使用。
func Complete(ctx context.Context, m model.Model, systemPrompt, userPrompt string, temperature float64) (string, error) {
	req := model.NewRequest([]model.Message{
		model.NewSystemMessage(systemPrompt),
		model.NewUserMessage(userPrompt),
	})
	req.Stream = false
	req.Temperature = &temperature

	ch, err := m.GenerateContent(ctx, req)
	if err != nil {
		return "", fmt.Errorf("模型调用失败: %w", err)
	}
	var (
		builder strings.Builder
		final   string
	)
	for resp := range ch {
		if resp == nil {
			continue
		}
		if resp.Error != nil {
			return "", fmt.Errorf("模型返回错误: %s", resp.Error.Message)
		}
		if len(resp.Choices) == 0 {
			continue
		}
		choice := resp.Choices[0]
		if resp.IsPartial {
			builder.WriteString(choice.Delta.Content)
			continue
		}
		if choice.Message.Content != "" {
			final = choice.Message.Content
		}
	}
	if strings.TrimSpace(final) != "" {
		return strings.TrimSpace(final), nil
	}
	return strings.TrimSpace(builder.String()), nil
}
