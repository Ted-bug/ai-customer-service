// Package tenantctx 在请求上下文中传递租户标识。
// 仓储层统一从这里读取租户 ID，从而保证 SQL 层天然按租户隔离。
package tenantctx

import (
	"context"
	"strings"
)

type contextKey struct{}

// With 将租户 ID 写入上下文。空租户不会写入，后续读取会得到空值并失败关闭。
func With(ctx context.Context, tenantID string) context.Context {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, tenantID)
}

// ID 读取上下文中的租户 ID。调用方必须显式设置租户，不做默认回落，
// 避免漏设上下文的代码静默读写默认企业的数据。
func ID(ctx context.Context) string {
	if ctx != nil {
		if v, ok := ctx.Value(contextKey{}).(string); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// AgentAppName 生成按租户隔离的 tRPC-Agent-Go 应用名。
// 框架的 app/user/session 三级状态都以应用名为前缀，借此实现智能体会话隔离。
func AgentAppName(appName, tenantID string) string {
	return appName + "@" + strings.TrimSpace(tenantID)
}
