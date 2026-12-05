// Package errors defines business-domain error codes and constructors.
package errors

import (
	"fmt"

	"github.com/ngq/gorp/framework/httpx"
)

const (
	// 通用错误码 / Common error codes
	CodeBadRequest         = 1001
	CodeUnauthorized       = 1002
	CodeForbidden          = 1003
	CodeNotFound           = 1004
	CodeInternalError      = 1005
	CodeServiceUnavailable = 1006
	CodeTooManyRequests    = 1007
	CodeConflict           = 1008
	CodeValidationFailed   = 1009

	// 用户域错误码 / User domain error codes (10001-10999)
	CodeUserNotFound      = 10001
	CodeUserAlreadyExists = 10002
	CodeUserPasswordWrong = 10003
	CodeUserDisabled      = 10004
	CodeUserTokenExpired  = 10005
	CodeUserTokenInvalid  = 10006
)

func New(code int, message string) *httpx.BizError {
	canonicalCode := mapToCanonicalCode(code)
	return httpx.NewBizError(canonicalCode, fmt.Sprintf("%d", code), message)
}

func BadRequest(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodeInvalidArgument, fmt.Sprintf("%d", CodeBadRequest), message)
}

func Unauthorized(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodeUnauthenticated, fmt.Sprintf("%d", CodeUnauthorized), message)
}

func Forbidden(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodePermissionDenied, fmt.Sprintf("%d", CodeForbidden), message)
}

func NotFound(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodeNotFound, fmt.Sprintf("%d", CodeNotFound), message)
}

func InternalError(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodeInternal, fmt.Sprintf("%d", CodeInternalError), message)
}

func Conflict(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodeAlreadyExists, fmt.Sprintf("%d", CodeConflict), message)
}

func UserNotFound() *httpx.BizError {
	return httpx.NewBizError(httpx.CodeNotFound, fmt.Sprintf("%d", CodeUserNotFound), "用户不存在")
}

func UserAlreadyExists() *httpx.BizError {
	return httpx.NewBizError(httpx.CodeAlreadyExists, fmt.Sprintf("%d", CodeUserAlreadyExists), "用户名已存在")
}

func UserPasswordWrong(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodeInvalidArgument, fmt.Sprintf("%d", CodeUserPasswordWrong), message)
}

func UserDisabled() *httpx.BizError {
	return httpx.NewBizError(httpx.CodePermissionDenied, fmt.Sprintf("%d", CodeUserDisabled), "用户已被禁用")
}

func UserTokenInvalid(message string) *httpx.BizError {
	return httpx.NewBizError(httpx.CodeUnauthenticated, fmt.Sprintf("%d", CodeUserTokenInvalid), message)
}

func mapToCanonicalCode(code int) httpx.Code {
	switch code {
	case CodeBadRequest, CodeValidationFailed:
		return httpx.CodeInvalidArgument
	case CodeUnauthorized, CodeUserTokenExpired, CodeUserTokenInvalid:
		return httpx.CodeUnauthenticated
	case CodeForbidden, CodeUserDisabled:
		return httpx.CodePermissionDenied
	case CodeNotFound, CodeUserNotFound:
		return httpx.CodeNotFound
	case CodeConflict, CodeUserAlreadyExists:
		return httpx.CodeAlreadyExists
	case CodeTooManyRequests:
		return httpx.CodeResourceExhausted
	case CodeServiceUnavailable:
		return httpx.CodeUnavailable
	case CodeInternalError:
		return httpx.CodeInternal
	default:
		if code >= 10000 && code < 11000 {
			return httpx.CodeInvalidArgument
		}
		return httpx.CodeInternal
	}
}
