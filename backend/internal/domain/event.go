package domain

import "time"

// 事件通道：C 端展示消息与框架事件分开记录，读取时按会话 ID 组装。
const (
	// ChannelClient 面向 C 端展示的事件（用户消息、客服消息、追问、报告卡片等）。
	ChannelClient = "client"
	// ChannelFramework 框架/管线内部事件（tRPC-Agent-Go 事件、分层命中、检索细节）。
	ChannelFramework = "framework"
)

// C 端展示事件类型。
const (
	EventUserMessage      = "user_message"
	EventAssistantMessage = "assistant_message"
	EventSystemNotice     = "system_notice"
	EventInterrupt        = "interrupt"
	EventReport           = "report"
)

// 框架事件类型。
const (
	EventPipelineStart   = "pipeline.start"
	EventPipelineResume  = "pipeline.resume"
	EventGuardPassed     = "guard.passed"
	EventGuardBlocked    = "guard.blocked"
	EventQAHit           = "qa.hit"
	EventQAMiss          = "qa.miss"
	EventRAGRewrite      = "rag.rewrite"
	EventRAGRetrieve     = "rag.retrieve"
	EventRAGRerank       = "rag.rerank"
	EventRAGMiss         = "rag.miss"
	EventAgentRun        = "agent.run"
	EventAgentEvent      = "agent.event"
	EventAgentToolCall   = "agent.tool_call"
	EventAgentToolResult = "agent.tool_result"
	EventAgentInterrupt  = "agent.interrupt"
	EventRunDone         = "run.done"
	EventRunError        = "run.error"
	EventRunCancelled    = "run.cancelled"
	EventReportGenerated = "report.generated"
)

// Event 统一事件记录。两个通道使用同一张表，通过 channel 字段区分。
type Event struct {
	Seq       int64          `json:"seq"`
	ID        string         `json:"id"`
	SessionID string         `json:"sessionId"`
	Channel   string         `json:"channel"`
	Type      string         `json:"type"`
	Role      string         `json:"role,omitempty"`
	Content   string         `json:"content,omitempty"`
	Payload   map[string]any `json:"payload,omitempty"`
	RequestID string         `json:"requestId,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
}

// Source 知识来源（随客服消息一起展示）。
type Source struct {
	Index   int     `json:"index"`
	Title   string  `json:"title"`
	KBID    string  `json:"kbId,omitempty"`
	Snippet string  `json:"snippet"`
	Score   float64 `json:"score"`
	Origin  string  `json:"origin,omitempty"`
}

// ToolCallRecord 记录一次工具调用，用于前端卡片与事件回放。
type ToolCallRecord struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments,omitempty"`
	Result    string `json:"result,omitempty"`
	Status    string `json:"status,omitempty"`
}
