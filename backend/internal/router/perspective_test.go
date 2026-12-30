package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/document"
	"github.com/ngq/admin-platform/internal/module/iam"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	jwtprovider "github.com/ngq/gorp/framework/provider/auth/jwt"
	ginprovider "github.com/ngq/gorp/framework/provider/gin"
)

const perspectivePath = "/api/v1/devhub/me/perspective"

type perspectiveSession struct {
	engine http.Handler
	token  string
}

func perspectiveLogin(t *testing.T, data *datainfra.Data, id int64, role string) perspectiveSession {
	t.Helper()
	jwt := jwtprovider.NewJWTService("perspective-test", "admin-platform", "")
	token, err := jwt.Sign(jwt.NewClaims(id, "user", "tester", []string{role}, 3600))
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.NewModelFromString(testCasbinModel)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatal(err)
	}
	rr := newTestRouteRegistry()
	rr.IAM.perspectiveH = iam.NewPerspectiveHandler(iam.NewPerspectiveService(iam.NewPerspectiveStore(data)))
	rr.Document = NewDocumentRoutes(document.NewHandler(data), clarify.NewHandler(clarify.NewService(clarify.NewStore(data))))
	engine := ginprovider.NewTestEngine()
	rr.Register(newGinTestRouter(engine), ServerModeAll, Middlewares{
		Auth:   middleware.AuthMiddleware(jwt, "user", nil),
		Casbin: middleware.CasbinRBAC(enforcer),
	})
	return perspectiveSession{engine: engine, token: token}
}

func (s perspectiveSession) request(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	rec := httptest.NewRecorder()
	s.engine.ServeHTTP(rec, req)
	return rec
}

func (s perspectiveSession) expect(t *testing.T, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	rec := s.request(method, path, body)
	if rec.Code != status {
		t.Fatalf("%s %s %s: expected %d, got %d: %s", method, path, body, status, rec.Code, rec.Body)
	}
	return rec
}

func TestPerspectiveLoginAndStrictInput(t *testing.T) {
	s := perspectiveLogin(t, nil, 1, "viewer")
	for _, token := range []string{"", "dh_pat_not-a-login-token"} {
		other := perspectiveSession{engine: s.engine, token: token}
		other.expect(t, "GET", perspectivePath, "", http.StatusUnauthorized)
		other.expect(t, "POST", perspectivePath, `{}`, http.StatusUnauthorized)
	}
	s.expect(t, "GET", perspectivePath+"?user_id=2", "", http.StatusBadRequest)
	s.expect(t, "GET", perspectivePath, `{}`, http.StatusBadRequest)
	s.expect(t, "POST", perspectivePath+"?user_id=2", `{"expected_revision":0,"onboarding_completed":true}`, http.StatusBadRequest)
	for _, body := range []string{
		``, `null`, `[]`, `{}`, `{"expected_revision":0}`, `{"onboarding_completed":true}`,
		`{"expected_revision":-1,"onboarding_completed":true}`,
		`{"expected_revision":null,"onboarding_completed":true}`,
		`{"expected_revision":0.1,"onboarding_completed":true}`,
		`{"expected_revision":"0","onboarding_completed":true}`,
		`{"expected_revision":9223372036854775808,"onboarding_completed":true}`,
		`{"expected_revision":0,"expected_revision":1,"onboarding_completed":true}`,
		`{"expected_revision":0,"onboarding_completed":true} {}`,
		`{"expected_revision":0,"onboarding_completed":true`,
		`{"expected_revision":0,"onboarding_completed":true}` + strings.Repeat(" ", 4096),
		`{"expected_revision":0,"onboarding_completed":0}`,
		`{"expected_revision":0,"onboarding_completed":null}`,
	} {
		s.expect(t, "POST", perspectivePath, body, http.StatusBadRequest)
	}
	// Even an otherwise valid onboarding patch must fail as a whole.
	for _, field := range []string{
		`"selected_perspectives":[]`, `"primary_perspective":null`,
		`"selected_perspectives":null,"primary_perspective":null`,
		`"selected_perspectives":"qa","primary_perspective":"qa"`,
		`"selected_perspectives":[],"primary_perspective":"all"`,
		`"selected_perspectives":["qa"],"primary_perspective":null`,
		`"selected_perspectives":["qa"],"primary_perspective":"backend"`,
		`"selected_perspectives":["all"],"primary_perspective":"all"`,
		`"selected_perspectives":["admin","qa"],"primary_perspective":"qa"`,
		`"selected_perspectives":[null,"qa"],"primary_perspective":"qa"`,
		`"selected_perspectives":["qa","qa"],"primary_perspective":"qa"`,
		`"selected_perspectives":["product","designer","architect","backend","frontend","qa","manager","product"],"primary_perspective":"qa"`,
		`"selected_perspectives":[],"selected_perspectives":[],"primary_perspective":null`,
		`"selected_perspectives":[],"primary_perspective":null,"primary_perspective":null`,
		`"startup_mode":"fixed"`, `"default_perspectives":[],"default_primary":null`,
		`"startup_mode":"last","default_primary":null`,
		`"startup_mode":"last","default_perspectives":[]`,
		`"startup_mode":"last","default_perspectives":["qa"],"default_primary":"qa"`,
		`"startup_mode":"auto","default_perspectives":[],"default_primary":null`,
		`"startup_mode":null,"default_perspectives":[],"default_primary":null`,
		`"startup_mode":"fixed","default_perspectives":null,"default_primary":null`,
		`"startup_mode":"fixed","default_perspectives":[],"default_primary":"qa"`,
		`"startup_mode":"fixed","default_perspectives":["qa"],"default_primary":null`,
		`"startup_mode":"fixed","default_perspectives":["qa"],"default_primary":"manager"`,
		`"startup_mode":"fixed","default_perspectives":["all"],"default_primary":"all"`,
		`"startup_mode":"fixed","default_perspectives":["qa","qa"],"default_primary":"qa"`,
		`"startup_mode":"fixed","default_perspectives":[],"default_primary":null,"default_primary":null`,
		`"onboarding_completed":false`, `"SELECTED_PERSPECTIVES":[],"primary_perspective":null`,
		`"current_perspective":"qa"`, `"default_perspective":null`, `"favorite_perspectives":["qa"]`,
		`"user_id":2`, `"roles":["admin"]`, `"actor_kind":"human"`, `"actor_role":"product"`,
		`"permissions":["*"]`, `"url":"/users"`, `"revision":1`, `"extra":true`,
	} {
		s.expect(t, "POST", perspectivePath, `{"expected_revision":0,"onboarding_completed":true,`+field+`}`, http.StatusBadRequest)
	}
}
