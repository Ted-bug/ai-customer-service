// Package authctx 在请求上下文中传递登录身份。
// 业务层只信任这里的用户与租户信息，不再读取客户端传入的租户标识。
package authctx

import (
	"context"

	"github.com/aics/ai-customer-service/internal/domain"
)

type contextKey struct{}

type identity struct {
	user      *domain.User
	tokenHash string
}

// With 将登录用户与令牌哈希写入上下文。
func With(ctx context.Context, user *domain.User, tokenHash string) context.Context {
	if user == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, identity{user: user, tokenHash: tokenHash})
}

// UserFrom 读取当前登录用户，未登录时返回 nil。
func UserFrom(ctx context.Context) *domain.User {
	if ctx == nil {
		return nil
	}
	if v, ok := ctx.Value(contextKey{}).(identity); ok {
		return v.user
	}
	return nil
}

// UserID 返回当前登录用户 ID，未登录时返回空串。
func UserID(ctx context.Context) string {
	if user := UserFrom(ctx); user != nil {
		return user.ID
	}
	return ""
}

// TenantID 返回当前登录用户所属租户，未登录时返回空串。
func TenantID(ctx context.Context) string {
	if user := UserFrom(ctx); user != nil {
		return user.TenantID
	}
	return ""
}

// Role 返回当前用户角色。
func Role(ctx context.Context) string {
	if user := UserFrom(ctx); user != nil {
		return user.Role
	}
	return ""
}

// IsOwner 当前用户是否为租户管理员。
func IsOwner(ctx context.Context) bool { return UserFrom(ctx).IsOwner() }

// TokenHash 返回当前请求所用令牌的哈希，用于登出时撤销。
func TokenHash(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(contextKey{}).(identity); ok {
		return v.tokenHash
	}
	return ""
}
