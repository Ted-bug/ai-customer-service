// Package domain 定义业务实体。
// 该层不依赖任何存储/框架实现，保证核心业务可被不同适配器复用。
package domain

import (
	"errors"
	"time"
)

// ErrNotFound 统一表示实体不存在。
var ErrNotFound = errors.New("resource not found")

// SessionStatus 会话状态。
type SessionStatus string

const (
	// SessionActive 会话正常进行中。
	SessionActive SessionStatus = "active"
	// SessionAwaitingUser 智能体正在等待用户补充信息（中断追问）。
	SessionAwaitingUser SessionStatus = "awaiting_user"
	// SessionInterrupted 上一轮生成被用户中断，可继续恢复。
	SessionInterrupted SessionStatus = "interrupted"
)

// Session C 端会话。
type Session struct {
	ID              string        `json:"id"`
	UserID          string        `json:"userId"`
	Title           string        `json:"title"`
	Status          SessionStatus `json:"status"`
	WorkspaceID     string        `json:"workspaceId"`
	ModelConfigID   string        `json:"modelConfigId"`
	PendingQuestion string        `json:"pendingQuestion,omitempty"`
	LastMessage     string        `json:"lastMessage"`
	MessageCount    int           `json:"messageCount"`
	CreatedAt       time.Time     `json:"createdAt"`
	UpdatedAt       time.Time     `json:"updatedAt"`
}
