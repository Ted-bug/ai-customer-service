// Package logx 提供统一的日志初始化。
package logx

import (
	"log/slog"
	"os"
	"strings"
)

// New 创建带服务名字段的 JSON 日志器。
func New(service string) *slog.Logger {
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(handler).With("service", service)
}
