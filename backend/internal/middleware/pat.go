package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/ngq/admin-platform/internal/pkg/pat"
	gorp "github.com/ngq/gorp"
)

const patIdentityContextKey = "devhub_pat_identity"

// PATIdentity 表示通过 PAT 令牌鉴权后的调用方身份与生效权限。
type PATIdentity struct {
	TokenID         string        `json:"token_id"`
	UserID          uint64        `json:"user_id"`
	Username        string        `json:"username"`
	Nickname        string        `json:"nickname"`
	ActorKind       string        `json:"actor_kind"` // human|ai
	Roles           []string      `json:"roles"`
	EffectiveScopes pat.Effective `json:"effective_scopes"`
}

// PATAuthenticator 定义 PAT 令牌验证契约（由 iam 模块实现，避免 middleware 向上依赖 module）。
type PATAuthenticator interface {
	AuthenticatePAT(ctx context.Context, plaintext string) (*PATIdentity, error)
}

// PATAuthMiddleware 校验 Authorization: Bearer dh_pat_... 令牌并将身份写入请求上下文。
func PATAuthMiddleware(auth PATAuthenticator) gorp.Middleware {
	return func(next gorp.Handler) gorp.Handler {
		return func(c gorp.Context) {
			raw := strings.TrimSpace(c.GetHeader("Authorization"))
			if !strings.HasPrefix(raw, "Bearer ") {
				c.JSON(http.StatusUnauthorized, map[string]any{
					"code":      "UNAUTHORIZED",
					"message":   "missing Bearer PAT token",
					"retryable": false,
				})
				c.Abort(http.StatusUnauthorized)
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
			if !pat.IsPATFormat(token) || auth == nil {
				c.JSON(http.StatusUnauthorized, map[string]any{
					"code":      "INVALID_TOKEN",
					"message":   "invalid PAT token format",
					"retryable": false,
				})
				c.Abort(http.StatusUnauthorized)
				return
			}
			identity, err := auth.AuthenticatePAT(c.Context(), token)
			if err != nil || identity == nil {
				c.JSON(http.StatusUnauthorized, map[string]any{
					"code":      "UNAUTHORIZED",
					"message":   "PAT token is invalid, expired, revoked, or user disabled",
					"retryable": false,
				})
				c.Abort(http.StatusUnauthorized)
				return
			}
			c.Set(patIdentityContextKey, identity)
			if next != nil {
				next(c)
			}
		}
	}
}

// GetPATIdentity 从请求上下文读取已鉴权的 PAT 身份。
func GetPATIdentity(c gorp.Context) (*PATIdentity, bool) {
	v, ok := c.Get(patIdentityContextKey)
	if !ok || v == nil {
		return nil, false
	}
	id, ok := v.(*PATIdentity)
	return id, ok
}
