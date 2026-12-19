package sqlite

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/aics/ai-customer-service/internal/pkg/trace"
)

// storageLogger 存储层日志器，由启动装配注入。默认退回 slog 默认输出。
var storageLogger atomic.Pointer[slog.Logger]

// SetLogger 设置存储层日志器，使存储访问日志带上 traceId。
func SetLogger(logger *slog.Logger) {
	if logger == nil {
		return
	}
	storageLogger.Store(logger)
}

// logStorage 记录一次存储访问。成功为 Debug，失败为 Error，均自动携带 traceId。
func logStorage(ctx context.Context, op, entity string, err error) {
	logger := storageLogger.Load()
	if logger == nil {
		logger = slog.Default()
	}
	logger = trace.Logger(ctx, logger)
	if err != nil {
		logger.Error("存储访问失败", "op", op, "entity", entity, "error", err)
		return
	}
	logger.Debug("存储访问", "op", op, "entity", entity)
}

// logWrite 记录写操作结果。
func logWrite(ctx context.Context, entity string, err error) {
	logStorage(ctx, "write", entity, err)
}
