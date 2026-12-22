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
	// ID 会话唯一标识。
	ID string `json:"id"`
	// UserID 会话归属用户 ID，用于按用户隔离和校验访问权限。
	UserID string `json:"userId"`
	// Title 会话标题，默认「新会话」，首条消息到达时用其截断内容自动命名。
	Title string `json:"title"`
	// Status 会话状态：active 进行中 / awaiting_user 等待用户补充（中断追问）/ interrupted 被用户取消、可继续恢复。
	Status SessionStatus `json:"status"`
	// WorkspaceID 当前会话绑定的工作区 ID，决定系统提示词、模型与知识库等配置；为空时回退租户默认工作区。
	WorkspaceID string `json:"workspaceId"`
	// ModelConfigID 会话级指定的模型配置 ID（优先级高于工作区模型）；为空时沿用工作区或租户默认模型。
	ModelConfigID string `json:"modelConfigId"`
	// PendingQuestion 最近一次触发中断追问时助手提出的问题，用于恢复对话时注入提示词；正常结束后清空。
	PendingQuestion string `json:"pendingQuestion,omitempty"`
	// LastMessage 最近一条消息的预览文本（截断保存），用于会话列表展示。
	LastMessage string `json:"lastMessage"`
	// MessageCount 会话消息计数，用于列表展示和运行统计。
	MessageCount int `json:"messageCount"`
	// CreatedAt 会话创建时间，用于列表排序等展示。
	CreatedAt time.Time `json:"createdAt"`
	// UpdatedAt 最近一次更新（收发消息、状态变化）的时间。
	UpdatedAt time.Time `json:"updatedAt"`
}
