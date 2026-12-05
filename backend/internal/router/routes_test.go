package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/gin-gonic/gin"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/module/setup"
	gorp "github.com/ngq/gorp"
	jwtprovider "github.com/ngq/gorp/framework/provider/auth/jwt"
	ginprovider "github.com/ngq/gorp/framework/provider/gin"
)

const testCasbinModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = r.sub == p.sub && r.obj == p.obj && r.act == p.act
`

type ginTestRouter struct {
	group  *gin.RouterGroup
	engine *gin.Engine
}

func newGinTestRouter(engine *gin.Engine) gorp.Router {
	return &ginTestRouter{group: &engine.RouterGroup, engine: engine}
}

func (r *ginTestRouter) Use(mws ...gorp.Middleware) {
	for _, mw := range mws {
		if mw != nil {
			r.group.Use(ginprovider.AdaptMiddleware(mw))
		}
	}
}

func (r *ginTestRouter) Group(prefix string, mws ...gorp.Middleware) gorp.Router {
	adapted := make([]gin.HandlerFunc, 0, len(mws))
	for _, mw := range mws {
		if mw != nil {
			adapted = append(adapted, ginprovider.AdaptMiddleware(mw))
		}
	}
	return &ginTestRouter{group: r.group.Group(prefix, adapted...), engine: r.engine}
}

func (r *ginTestRouter) Handle(method, path string, handler gorp.Handler, mws ...gorp.Middleware) {
	handlers := make([]gin.HandlerFunc, 0, len(mws)+1)
	for _, mw := range mws {
		if mw != nil {
			handlers = append(handlers, ginprovider.AdaptMiddleware(mw))
		}
	}
	handlers = append(handlers, ginprovider.AdaptHandler(handler))
	r.group.Handle(method, path, handlers...)
}

func (r *ginTestRouter) HandleFunc(method, path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(method, path, h, mws...)
}
func (r *ginTestRouter) GET(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodGet, path, h, mws...)
}
func (r *ginTestRouter) POST(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodPost, path, h, mws...)
}
func (r *ginTestRouter) PUT(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodPut, path, h, mws...)
}
func (r *ginTestRouter) DELETE(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodDelete, path, h, mws...)
}
func (r *ginTestRouter) PATCH(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodPatch, path, h, mws...)
}
func (r *ginTestRouter) HEAD(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodHead, path, h, mws...)
}
func (r *ginTestRouter) OPTIONS(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodOptions, path, h, mws...)
}
func (r *ginTestRouter) ANY(path string, h gorp.Handler, mws ...gorp.Middleware) {
	r.Handle(http.MethodGet, path, h, mws...)
}
func (r *ginTestRouter) Mount(string, http.Handler)         {}
func (r *ginTestRouter) Static(string, string)              {}
func (r *ginTestRouter) StaticFile(string, string)          {}
func (r *ginTestRouter) StaticFS(string, http.FileSystem)   {}
func (r *ginTestRouter) NoRoute(h gorp.Handler)             { r.engine.NoRoute(ginprovider.AdaptHandler(h)) }
func (r *ginTestRouter) NoMethod(h gorp.Handler)            { r.engine.NoMethod(ginprovider.AdaptHandler(h)) }
func (r *ginTestRouter) Routes() []gorp.RouteInfo           { return nil }

func TestRoutes_SecurityDomainBoundaries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := ginprovider.NewTestEngine()
	jwtSvc := jwtprovider.NewJWTService("test-secret", "admin-platform", "")

	m, err := model.NewModelFromString(testCasbinModel)
	if err != nil {
		t.Fatalf("new casbin model: %v", err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatalf("new casbin enforcer: %v", err)
	}

	rr := newTestRouteRegistry()
	rr.Setup = NewSetupRoutes(setup.NewHandler(setup.NewService(setup.Options{Initialized: true})))

	rr.Register(newGinTestRouter(engine), ServerModeAll, Middlewares{
		Auth:   middleware.AuthMiddleware(jwtSvc, "user", nil),
		Casbin: middleware.CasbinRBAC(enforcer),
	})

	// 1. public 路由无需 JWT 可访问
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public /api/v1/setup/status expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 2. adminAuth 路由无 JWT 返回 401
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/system/health", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("adminAuth /api/v1/system/health without token expected 401, got %d", rec.Code)
	}

	// 签发普通角色 token（无 Casbin 策略）
	claims := jwtSvc.NewClaims(1, "user", "viewer", []string{"viewer"}, 3600)
	token, err := jwtSvc.Sign(claims)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	// 3. adminAuth 路由携带有效 JWT 可通过（不触发 Casbin 403）
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/system/health", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("adminAuth /api/v1/system/health with valid token expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 4. admin 路由携带无权限 JWT 被 Casbin 拦截返回 403
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("admin /api/v1/users without casbin policy expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
}
