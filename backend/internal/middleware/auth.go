// Package middleware - JWT 认证中间件（带黑名单检查）。
package middleware

import (
	"context"
	"strings"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	securitycontract "github.com/ngq/gorp/framework/contract/security"
	jwtprovider "github.com/ngq/gorp/framework/provider/auth/jwt"
)

// TokenBlacklistChecker 最小黑名单查询接口，避免基础层反向依赖业务模块。
type TokenBlacklistChecker interface {
	IsTokenBlacklisted(ctx context.Context, token string) (bool, error)
}

// AuthMiddleware 创建带黑名单检查的 JWT 认证中间件。
func AuthMiddleware(jwtSvc securitycontract.JWTService, expectedSubjectType string, blacklist TokenBlacklistChecker) gorp.Middleware {
	inner := jwtprovider.AuthMiddleware(jwtSvc, expectedSubjectType)

	return func(next gorp.Handler) gorp.Handler {
		return func(ctx gorp.Context) {
			passed := false
			inner(func(c gorp.Context) {
				passed = true
			})(ctx)

			if !passed {
				ctx.Abort(401)
				return
			}

			token := extractBearerToken(ctx.GetHeader("Authorization"))
			if token != "" && blacklist != nil {
				blacklisted, err := blacklist.IsTokenBlacklisted(ctx.Context(), token)
				if err != nil {
					abortWithError(ctx, errors.InternalError("令牌校验失败"))
					return
				}
				if blacklisted {
					abortWithError(ctx, errors.Unauthorized("token已失效，请重新登录"))
					return
				}
			}

			if next != nil {
				next(ctx)
			}
		}
	}
}

func extractBearerToken(header string) string {
	const prefix = "Bearer "
	trimmed := strings.TrimSpace(header)
	if !strings.HasPrefix(trimmed, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
}
