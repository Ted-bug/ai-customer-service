package llm

import (
	"context"
	"strings"
	"time"

	"trpc.group/trpc-go/trpc-agent-go/model"
)

// 知识库上下文标记，由编排层在系统提示词中注入。
const (
	knowledgeStart = "【知识库资料开始】"
	knowledgeEnd   = "【知识库资料结束】"
)

// MockModel 内置演示模型：零密钥离线可用，便于快速体验完整链路。
// 它会读取系统提示词中的知识库资料，生成带来源说明的 Markdown 回复。
type MockModel struct {
	name    string
	delayMS int
}

var _ model.Model = (*MockModel)(nil)

// NewMockModel 创建演示模型。
func NewMockModel(name string, delayMS int) *MockModel {
	if name == "" {
		name = "mock-chat"
	}
	if delayMS < 0 {
		delayMS = 0
	}
	return &MockModel{name: name, delayMS: delayMS}
}

// Info 返回模型信息。
func (m *MockModel) Info() model.Info {
	return model.Info{Name: m.name, ContextWindow: 8192}
}

// GenerateContent 生成回复，按字符流式输出。
func (m *MockModel) GenerateContent(ctx context.Context, req *model.Request) (<-chan *model.Response, error) {
	var (
		query       string
		instruction string
	)
	for _, msg := range req.Messages {
		if msg.Role == model.RoleSystem {
			instruction = msg.Content
		}
		if msg.Role == model.RoleUser && strings.TrimSpace(msg.Content) != "" {
			query = msg.Content
		}
	}
	answer := buildMockAnswer(query, extractKnowledge(instruction))

	ch := make(chan *model.Response)
	go func() {
		defer close(ch)
		runes := []rune(answer)
		const step = 4
		for i := 0; i < len(runes); i += step {
			end := i + step
			if end > len(runes) {
				end = len(runes)
			}
			chunk := string(runes[i:end])
			if !send(ctx, ch, &model.Response{
				ID:        "mock-" + m.name,
				Object:    model.ObjectTypeChatCompletionChunk,
				Created:   time.Now().Unix(),
				Model:     m.name,
				Timestamp: time.Now(),
				IsPartial: true,
				Choices: []model.Choice{{
					Index: 0,
					Delta: model.Message{Role: model.RoleAssistant, Content: chunk},
				}},
			}) {
				return
			}
			if m.delayMS > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Duration(m.delayMS) * time.Millisecond):
				}
			}
		}
		finish := "stop"
		usage := &model.Usage{PromptTokens: len([]rune(instruction)) / 2, CompletionTokens: len(runes) / 2, TotalTokens: len([]rune(instruction))/2 + len(runes)/2}
		_ = send(ctx, ch, &model.Response{
			ID:        "mock-" + m.name,
			Object:    model.ObjectTypeChatCompletion,
			Created:   time.Now().Unix(),
			Model:     m.name,
			Timestamp: time.Now(),
			Done:      true,
			IsPartial: false,
			Usage:     usage,
			Choices: []model.Choice{{
				Index:        0,
				Message:      model.NewAssistantMessage(answer),
				FinishReason: &finish,
			}},
		})
	}()
	return ch, nil
}

func send(ctx context.Context, ch chan<- *model.Response, resp *model.Response) bool {
	select {
	case <-ctx.Done():
		return false
	case ch <- resp:
		return true
	}
}

// extractKnowledge 从系统提示词中提取知识库资料段落。
func extractKnowledge(instruction string) string {
	start := strings.Index(instruction, knowledgeStart)
	end := strings.Index(instruction, knowledgeEnd)
	if start < 0 || end <= start {
		return ""
	}
	return strings.TrimSpace(instruction[start+len(knowledgeStart) : end])
}

func buildMockAnswer(query, knowledge string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		query = "你的问题"
	}
	var b strings.Builder
	b.WriteString("### 已收到你的问题\n\n")
	b.WriteString("> " + query + "\n\n")
	if knowledge != "" {
		trimmed := []rune(knowledge)
		if len(trimmed) > 600 {
			trimmed = trimmed[:600]
		}
		b.WriteString("### 根据知识库检索结果\n\n")
		b.WriteString(string(trimmed))
		b.WriteString("\n\n")
		b.WriteString("### 下一步\n\n")
		b.WriteString("- 如果以上信息已经解决你的问题，直接回复「已解决」即可；\n")
		b.WriteString("- 如果需要人工介入，可以回复「转人工」，我会为你创建工单。\n\n")
	} else {
		b.WriteString("### 初步建议\n\n")
		b.WriteString("我在知识库中没有找到与该问题直接相关的资料，建议：\n\n")
		b.WriteString("1. 补充具体的订单号或产品型号，便于进一步定位；\n")
		b.WriteString("2. 如需人工客服协助，回复「转人工」为你创建工单。\n\n")
	}
	b.WriteString("---\n\n")
	b.WriteString("*当前为内置演示模型（Mock），可在「模型接入」中配置真实模型以获得更自然的回答。*")
	return b.String()
}
