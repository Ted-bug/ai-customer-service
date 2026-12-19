package domain

import "time"

// 用户角色。
const (
	// RoleOwner 租户管理员，可修改企业信息。
	RoleOwner = "owner"
	// RoleMember 普通成员，仅能访问自己的会话。
	RoleMember = "member"
)

// 用户状态。
const (
	// UserActive 账号可正常登录。
	UserActive = "active"
	// UserDisabled 账号被停用，登录与鉴权都会被拒绝。
	UserDisabled = "disabled"
)

// User 登录账号。租户由账号归属推导，客户端不再自行指定租户。
type User struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenantId"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	DisplayName  string    `json:"displayName"`
	Role         string    `json:"role"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// IsOwner 是否为租户管理员。
func (u *User) IsOwner() bool { return u != nil && u.Role == RoleOwner }

// AuthToken 登录令牌。数据库只保存令牌哈希，明文仅在签发时返回给客户端。
type AuthToken struct {
	TokenHash string    `json:"-"`
	UserID    string    `json:"userId"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

// Expired 判断令牌是否已过期。
func (t *AuthToken) Expired(now time.Time) bool { return !t.ExpiresAt.After(now) }
