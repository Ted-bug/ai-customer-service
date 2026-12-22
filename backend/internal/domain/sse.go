// SSE 对话接口的协议声明：事件名、管线阶段与阶段状态。
// 前端对应声明位于 frontend/src/constants/index.js，修改时需同步。
package domain

// SSE 事件名，对应 POST /api/sessions/{id}/chat 的 SSE event 字段。
const (
	SSEEventSession   = "session"
	SSEEventStage     = "stage"
	SSEEventDelta     = "delta"
	SSEEventTool      = "tool"
	SSEEventMessage   = "message"
	SSEEventInterrupt = "interrupt"
	SSEEventError     = "error"
	SSEEventDone      = "done"
)

// StageName 对话管线阶段名，对应 stage 事件 payload.stage。
type StageName string

// 管线阶段。
const (
	StageGuard StageName = "guard"
	StageQA    StageName = "qa"
	StageRAG   StageName = "rag"
)

// StageStatus 阶段状态，对应 stage 事件 payload.status。
type StageStatus string

// 阶段状态。
const (
	StageStatusRunning StageStatus = "running"
	StageStatusPassed  StageStatus = "passed"
	StageStatusBlocked StageStatus = "blocked"
	StageStatusFailed  StageStatus = "failed"
	StageStatusHit     StageStatus = "hit"
	StageStatusMiss    StageStatus = "miss"
)

// StageEventPayload 是 stage 事件的统一负载。
type StageEventPayload struct {
	Stage  StageName   `json:"stage"`
	Status StageStatus `json:"status"`
	Detail string      `json:"detail,omitempty"`
}
