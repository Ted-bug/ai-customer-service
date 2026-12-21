package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
)

// writeError 把领域错误统一映射为 HTTP 响应。
// 未识别的内部错误只记录日志并返回通用提示，避免把 SQL 语句、约束名等细节暴露给客户端。
func writeError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		status := http.StatusInternalServerError
		switch appErr.Kind {
		case apperr.KindInvalid:
			status = http.StatusBadRequest
		case apperr.KindNotFound:
			status = http.StatusNotFound
		case apperr.KindConflict:
			status = http.StatusConflict
		case apperr.KindUnauthorized:
			status = http.StatusUnauthorized
		case apperr.KindForbidden:
			status = http.StatusForbidden
		case apperr.KindUpstream:
			status = http.StatusBadGateway
		}
		if status >= 500 {
			logFailure(r, logger, appErr.Unwrap(), err)
		}
		httpx.WriteError(w, status, appErr.Message)
		return
	}
	switch {
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "资源不存在")
	default:
		logFailure(r, logger, err, err)
		httpx.WriteError(w, http.StatusInternalServerError, "服务器内部错误")
	}
}

func logFailure(r *http.Request, logger *slog.Logger, cause, err error) {
	attrs := []any{"path", r.URL.Path, "error", err.Error()}
	if cause != nil && cause != err {
		attrs = append(attrs, "cause", cause.Error())
	}
	if logger != nil {
		trace.Logger(r.Context(), logger).Error("请求处理失败", attrs...)
	}
}
