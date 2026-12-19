package domain

import "time"

// Report 生成的会话报告。
type Report struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId"`
	Title     string    `json:"title"`
	Filename  string    `json:"filename"`
	URL       string    `json:"url,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReportContent 报告正文（Markdown）。
type ReportContent struct {
	Title    string
	Filename string
	Markdown string
}

// Capabilities 当前系统可用的能力清单，供 C 端配置面板展示。
type Capabilities struct {
	Tools        []CapabilityItem `json:"tools"`
	Skills       []CapabilityItem `json:"skills"`
	MCP          []MCPServer      `json:"mcp"`
	RerankModes  []string         `json:"rerankModes"`
	RewriteModes []string         `json:"rewriteModes"`
}

// CapabilityItem Tool / Skill 的元信息。
type CapabilityItem struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description"`
	Category    string `json:"category,omitempty"`
	Source      string `json:"source,omitempty"`
}
