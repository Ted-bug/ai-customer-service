package domain

import "time"

// 租户状态。
const (
	// TenantActive 租户可用。
	TenantActive = "active"
	// TenantDisabled 租户被停用，接口层会拒绝其业务请求。
	TenantDisabled = "disabled"
)

// Tenant 企业级租户。所有业务数据（会话、知识库、模型、工作区等）都归属于某个租户。
type Tenant struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Code      string       `json:"code"`
	Status    string       `json:"status"`
	Remark    string       `json:"remark,omitempty"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
	Stats     *TenantStats `json:"stats,omitempty"`
}

// TenantStats 租户下的资源数量统计，便于管理端展示。
type TenantStats struct {
	Sessions       int `json:"sessions"`
	Workspaces     int `json:"workspaces"`
	KnowledgeBases int `json:"knowledgeBases"`
	Models         int `json:"models"`
}
