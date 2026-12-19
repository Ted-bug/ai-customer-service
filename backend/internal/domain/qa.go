package domain

import "time"

// QA 普通问答对（来自成熟帮助文档）。
type QA struct {
	ID        string    `json:"id"`
	Question  string    `json:"question"`
	Answer    string    `json:"answer"`
	Category  string    `json:"category"`
	Tags      []string  `json:"tags"`
	Priority  int       `json:"priority"`
	Enabled   bool      `json:"enabled"`
	HitCount  int       `json:"hitCount"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SensitiveRule 敏感词规则。
type SensitiveRule struct {
	ID        string    `json:"id"`
	Word      string    `json:"word"`
	Category  string    `json:"category"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
}

// GuardResult 敏感词检测结果。
type GuardResult struct {
	Blocked  bool   `json:"blocked"`
	Word     string `json:"word,omitempty"`
	Category string `json:"category,omitempty"`
}
