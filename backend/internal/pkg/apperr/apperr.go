// Package apperr 定义跨层传递的业务错误类型，由接口层统一映射为 HTTP 状态码。
// Message 面向用户，cause 仅供日志记录，不直接暴露给客户端。
package apperr

import "fmt"

// Kind 表示错误的业务分类。
type Kind int

const (
	KindInvalid Kind = iota + 1
	KindNotFound
	KindConflict
	KindUnauthorized
	KindForbidden
	KindUpstream
)

// Error 带分类的业务错误。
type Error struct {
	Kind    Kind
	Message string
	cause   error
}

func (e *Error) Error() string { return e.Message }

// Unwrap 返回底层原因，供日志与 errors.Is 使用。
func (e *Error) Unwrap() error { return e.cause }

func newError(kind Kind, cause error, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...), cause: cause}
}

// Invalidf 构造参数校验错误（400）。
func Invalidf(format string, args ...any) *Error {
	return newError(KindInvalid, nil, format, args...)
}

// NotFoundf 构造资源不存在错误（404）。
func NotFoundf(format string, args ...any) *Error {
	return newError(KindNotFound, nil, format, args...)
}

// Conflictf 构造资源冲突错误（409）。
func Conflictf(format string, args ...any) *Error {
	return newError(KindConflict, nil, format, args...)
}

// Unauthorizedf 构造未认证/凭证无效错误（401）。
func Unauthorizedf(format string, args ...any) *Error {
	return newError(KindUnauthorized, nil, format, args...)
}

// Forbiddenf 构造无权限错误（403）。
func Forbiddenf(format string, args ...any) *Error {
	return newError(KindForbidden, nil, format, args...)
}

// Upstreamf 构造外部依赖失败错误（502），cause 用于日志记录。
func Upstreamf(cause error, format string, args ...any) *Error {
	return newError(KindUpstream, cause, format, args...)
}

// Wrapf 包装底层错误并保留其分类；底层不是业务错误时返回 nil，由调用方决定如何处理。
func Wrapf(err error, format string, args ...any) *Error {
	if err == nil {
		return nil
	}
	return &Error{Kind: KindInvalid, Message: fmt.Sprintf(format, args...), cause: err}
}
