package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ngq/admin-platform/internal/pkg/pat"
	gorp "github.com/ngq/gorp"
	ginprovider "github.com/ngq/gorp/framework/provider/gin"
)

type stubPATAuth struct {
	validToken string
	identity   *PATIdentity
}

func (s *stubPATAuth) AuthenticatePAT(_ context.Context, plaintext string) (*PATIdentity, error) {
	if plaintext != s.validToken {
		return nil, errors.New("not found")
	}
	return s.identity, nil
}

func TestPATAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	plain, _, err := pat.Generate()
	if err != nil {
		t.Fatal(err)
	}
	stub := &stubPATAuth{
		validToken: plain,
		identity: &PATIdentity{
			TokenID:         "tok_1",
			UserID:          42,
			Username:        "ai-agent",
			ActorKind:       "ai",
			Roles:           []string{"ai"},
			EffectiveScopes: pat.Intersect([]pat.Scope{pat.ScopeRead, pat.ScopeWrite}, []string{"ai"}, "ai"),
		},
	}

	engine := ginprovider.NewTestEngine()
	engine.GET("/mcp-test",
		ginprovider.AdaptMiddleware(PATAuthMiddleware(stub)),
		ginprovider.AdaptHandler(func(c gorp.Context) {
			id, ok := GetPATIdentity(c)
			if !ok || id.Username != "ai-agent" {
				c.JSON(http.StatusInternalServerError, map[string]any{"ok": false})
				return
			}
			c.JSON(http.StatusOK, map[string]any{"ok": true, "user": id.Username})
		}),
	)

	// 1. 无 token → 401
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mcp-test", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 2. 合法 PAT → 200
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/mcp-test", nil)
	req.Header.Set("Authorization", "Bearer "+plain)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid PAT, got %d body=%s", rec.Code, rec.Body.String())
	}
}
