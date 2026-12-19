// Package trace 提供请求级 traceId 的生成、透传与日志注入。
// 同一条请求（含异步编排流程）的日志都会带上 traceId，便于串联排查。
package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
)

type contextKey struct{}

// NewID 生成一个新的 traceId。
func NewID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "tr_0000000000000000"
	}
	return "tr_" + hex.EncodeToString(buf[:])
}

// WithID 将 traceId 写入上下文。
func WithID(ctx context.Context, id string) context.Context {
	if ctx == nil || id == "" {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, id)
}

// ID 读取上下文中的 traceId，未设置时返回空串。
func ID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(contextKey{}).(string); ok {
		return v
	}
	return ""
}

// Logger 返回自动携带 traceId 的日志器。
// 未设置 traceId 时退回基础日志器，保证日志不会因为缺少 trace 而丢失。
func Logger(ctx context.Context, base *slog.Logger) *slog.Logger {
	if base == nil {
		base = slog.Default()
	}
	if id := ID(ctx); id != "" {
		return base.With("traceId", id)
	}
	return base
}
