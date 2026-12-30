package router

import (
	"net/http"
	"sort"
	"testing"

	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/module/audit"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/document"
	"github.com/ngq/admin-platform/internal/module/iam"
	"github.com/ngq/admin-platform/internal/module/mcpserver"
	"github.com/ngq/admin-platform/internal/module/setup"
	"github.com/ngq/admin-platform/internal/module/system"
	"github.com/ngq/admin-platform/internal/module/workspace"
	"github.com/ngq/admin-platform/internal/router/routesync"
	gorp "github.com/ngq/gorp"
)

type noopRouter struct{}

func (noopRouter) Use(...gorp.Middleware)                                      {}
func (noopRouter) Group(string, ...gorp.Middleware) gorp.Router                { return noopRouter{} }
func (noopRouter) Handle(string, string, gorp.Handler, ...gorp.Middleware)     {}
func (noopRouter) HandleFunc(string, string, gorp.Handler, ...gorp.Middleware) {}
func (noopRouter) GET(string, gorp.Handler, ...gorp.Middleware)                {}
func (noopRouter) POST(string, gorp.Handler, ...gorp.Middleware)               {}
func (noopRouter) PUT(string, gorp.Handler, ...gorp.Middleware)                {}
func (noopRouter) DELETE(string, gorp.Handler, ...gorp.Middleware)             {}
func (noopRouter) PATCH(string, gorp.Handler, ...gorp.Middleware)              {}
func (noopRouter) HEAD(string, gorp.Handler, ...gorp.Middleware)               {}
func (noopRouter) OPTIONS(string, gorp.Handler, ...gorp.Middleware)            {}
func (noopRouter) ANY(string, gorp.Handler, ...gorp.Middleware)                {}
func (noopRouter) Mount(string, http.Handler)                                  {}
func (noopRouter) Static(string, string)                                       {}
func (noopRouter) StaticFile(string, string)                                   {}
func (noopRouter) StaticFS(string, http.FileSystem)                            {}
func (noopRouter) NoRoute(gorp.Handler)                                        {}
func (noopRouter) NoMethod(gorp.Handler)                                       {}
func (noopRouter) Routes() []gorp.RouteInfo                                    { return nil }

func newTestRouteRegistry() *RouteRegistry {
	return NewRouteRegistry(
		NewSetupRoutes(setup.NewHandler(setup.NewService(setup.Options{Initialized: true}))),
		NewIAMRoutes(
			iam.NewAuthHandler(nil),
			iam.NewUserHandler(nil, nil),
			iam.NewDepartmentHandler(nil),
			iam.NewRoleHandler(nil),
			iam.NewMenuHandler(nil, nil),
			iam.NewButtonHandler(nil),
			iam.NewAPIHandler(nil),
			iam.NewPATHandler(nil),
			iam.NewPerspectiveHandler(nil),
		),
		NewSystemRoutes(
			system.NewParamHandler(nil),
			system.NewSystemHandler(nil),
		),
		NewAuditRoutes(
			audit.NewOperationLogHandler(nil),
			audit.NewLoginLogHandler(nil),
			audit.NewErrorLogHandler(nil),
		),
		NewWorkspaceRoutes(workspace.NewHandler(nil)),
		NewClarifyRoutes(clarify.NewHandler(nil)),
		NewDocumentRoutes(document.NewHandler(nil), clarify.NewHandler(nil)),
		NewArtifactRoutes(artifact.NewHandler(nil)),
		NewMCPServerRoutes(mcpserver.NewHandler(nil)),
	)
}

func TestRouteRegistry_NoDuplicateRoutesAndExactSnapshot(t *testing.T) {
	reg := routesync.NewRegistry()
	rr := newTestRouteRegistry()
	rr.Register(reg.Wrap(noopRouter{}), ServerModeAll, Middlewares{})

	got := reg.Routes()
	seen := make(map[string]int, len(got))
	for _, r := range got {
		key := r.Method + " " + r.Path
		seen[key]++
		if seen[key] > 1 {
			t.Fatalf("duplicate route registered: %s", key)
		}
	}

	expected := []string{
		"GET /api/v1/setup/status",
		"POST /api/v1/setup/test-connection",
		"POST /api/v1/setup/database",
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/refresh",
		"GET /api/v1/auth/captcha",
		"POST /api/v1/auth/logout",
		"GET /api/v1/auth/current",
		"POST /api/v1/auth/password",
		"GET /api/v1/auth/codes",
		"GET /api/v1/menu/all",
		"GET /api/v1/devhub/me/perspective",
		"POST /api/v1/devhub/me/perspective",
		"GET /api/v1/system/dashboard",
		"GET /api/v1/system/info",
		"GET /api/v1/system/health",
		"GET /api/v1/users",
		"GET /api/v1/users/:id",
		"POST /api/v1/users",
		"POST /api/v1/users/:id",
		"POST /api/v1/users/delete/:id",
		"POST /api/v1/users/password",
		"POST /api/v1/users/roles",
		"GET /api/v1/departments",
		"GET /api/v1/departments/:id",
		"POST /api/v1/departments",
		"POST /api/v1/departments/:id",
		"POST /api/v1/departments/delete/:id",
		"GET /api/v1/roles",
		"GET /api/v1/roles/permission-config",
		"POST /api/v1/roles/permission-config",
		"GET /api/v1/roles/:id",
		"POST /api/v1/roles",
		"POST /api/v1/roles/:id",
		"POST /api/v1/roles/delete/:id",
		"GET /api/v1/roles/menus",
		"POST /api/v1/roles/menus",
		"GET /api/v1/roles/apis",
		"POST /api/v1/roles/apis",
		"GET /api/v1/roles/buttons",
		"POST /api/v1/roles/buttons",
		"GET /api/v1/menus",
		"GET /api/v1/menus/tree",
		"GET /api/v1/menus/:id",
		"POST /api/v1/menus",
		"POST /api/v1/menus/:id",
		"POST /api/v1/menus/delete/:id",
		"GET /api/v1/menus/buttons",
		"POST /api/v1/buttons",
		"POST /api/v1/buttons/:id",
		"POST /api/v1/buttons/delete/:id",
		"GET /api/v1/apis",
		"GET /api/v1/apis/all",
		"POST /api/v1/apis",
		"POST /api/v1/apis/:id",
		"POST /api/v1/apis/delete/:id",
		"POST /api/v1/apis/batch-delete",
		"GET /api/v1/params",
		"GET /api/v1/params/:id",
		"POST /api/v1/params",
		"POST /api/v1/params/:id",
		"POST /api/v1/params/delete/:id",
		"GET /api/v1/operation-logs",
		"POST /api/v1/operation-logs/delete/:id",
		"POST /api/v1/operation-logs/batch-delete",
		"GET /api/v1/login-logs",
		"POST /api/v1/login-logs/delete/:id",
		"POST /api/v1/login-logs/batch-delete",
		"GET /api/v1/error-logs",
		"POST /api/v1/error-logs/:id",
		"POST /api/v1/error-logs/delete/:id",
		"POST /api/v1/error-logs/batch-delete",
		"GET /api/v1/devhub/workspace/health",
		"GET /api/v1/devhub/workspaces",
		"POST /api/v1/devhub/workspaces",
		"GET /api/v1/devhub/repos",
		"POST /api/v1/devhub/repos",
		"POST /api/v1/devhub/repos/:id/update",
		"POST /api/v1/devhub/repos/:id/delete",
		"POST /api/v1/devhub/repos/:id/sync",
		"GET /api/v1/devhub/repos/:id/refs",
		"GET /api/v1/devhub/repos/:id/tree",
		"GET /api/v1/devhub/repos/:id/file",
		"GET /api/v1/devhub/llm-config",
		"POST /api/v1/devhub/llm-config",
		"GET /api/v1/devhub/reqs/:id/drift",
		"POST /api/v1/devhub/reqs/:id/drift/check",
		"POST /api/v1/devhub/drift/waive",
		"GET /api/v1/devhub/clarify/health",
		"GET /api/v1/devhub/reqs",
		"POST /api/v1/devhub/reqs",
		"GET /api/v1/devhub/reqs/:id",
		"POST /api/v1/devhub/reqs/:id/update",
		"POST /api/v1/devhub/reqs/:id/delete",
		"POST /api/v1/devhub/reqs/:id/apply-clarifications",
		"POST /api/v1/devhub/reqs/:id/target",
		"POST /api/v1/devhub/reqs/:id/ai-audit",
		"POST /api/v1/devhub/reqs/:id/ai-audit/stream",
		"GET /api/v1/devhub/reqs/:id/assets/*filepath",
		"POST /api/v1/devhub/reqs/:id/assets",
		"POST /api/v1/devhub/reqs/:id/assets/import-zip",
		"POST /api/v1/devhub/reqs/:id/assets/import-doc",
		"GET /api/v1/devhub/reqs/:id/assets-list",
		"GET /api/v1/devhub/reqs/:id/entries",
		"GET /api/v1/devhub/reqs/:id/assumptions",
		"GET /api/v1/devhub/reqs/:id/change-points",
		"POST /api/v1/devhub/reqs/:id/clarify/batch",
		"GET /api/v1/devhub/entries/:entry_id/resolutions",
		"POST /api/v1/devhub/entries/:entry_id/resolve",
		"POST /api/v1/devhub/assumptions/:assumption_id/status",
		"GET /api/v1/devhub/reqs/:id/verifications",
		"POST /api/v1/devhub/reqs/:id/verifications/batch",
		"POST /api/v1/devhub/verifications/:item_id/resolve",
		"POST /api/v1/devhub/verifications/:item_id/escalate",
		"GET /api/v1/devhub/reqs/:id/source-coverage",
		"POST /api/v1/devhub/reqs/:id/source-coverage/batch",
		"GET /api/v1/devhub/reqs/:id/reaudit/preview",
		"GET /api/v1/devhub/reqs/:id/reaudit/batches",
		"GET /api/v1/devhub/reaudit/batches/:batch_id",
		"POST /api/v1/devhub/reqs/:id/reaudit/batches",
		"POST /api/v1/devhub/reaudit/batches/:batch_id/merge",
		"GET /api/v1/devhub/artifact/health",
		"GET /api/v1/devhub/artifacts",
		"POST /api/v1/devhub/artifacts",
		"POST /api/v1/devhub/reqs/:id/req-spec",
		"GET /api/v1/devhub/artifacts/:id",
		"POST /api/v1/devhub/artifacts/:id/blocks",
		"GET /api/v1/devhub/artifacts/:id/export",
		"GET /api/v1/devhub/artifacts/:id/export-html",
		"GET /api/v1/devhub/artifacts/:id/deps",
		"POST /api/v1/devhub/artifacts/:id/deps",
		"GET /api/v1/devhub/artifacts/:id/reviews",
		"POST /api/v1/devhub/artifacts/:id/reviews",
		"POST /api/v1/devhub/reqs/:id/context-pack",
		"GET /api/v1/devhub/reqs/:id/impl-tasks",
		"POST /api/v1/devhub/reqs/:id/impl-tasks",
		"POST /api/v1/devhub/reqs/:id/impl-tasks/sync-workitems",
		"POST /api/v1/devhub/reqs/:id/ai-plan/stream",
		"GET /api/v1/devhub/reqs/:id/coverage",
		"GET /api/v1/devhub/workitems",
		"POST /api/v1/devhub/workitems/action",
		"GET /api/v1/devhub/reqs/:id/change-requests",
		"POST /api/v1/devhub/reqs/:id/change-requests",
		"POST /api/v1/devhub/change-requests/:cr_id/accept",
		"GET /api/v1/devhub/reqs/:id/gate",
		"GET /api/v1/devhub/reqs/:id/readiness",
		"POST /api/v1/devhub/reqs/:id/advance",
		"GET /api/v1/devhub/docs",
		"POST /api/v1/devhub/docs",
		"GET /api/v1/devhub/docs/people",
		"GET /api/v1/devhub/docs/:doc_id",
		"POST /api/v1/devhub/docs/:doc_id/update",
		"POST /api/v1/devhub/docs/:doc_id/sync",
		"GET /api/v1/devhub/docs/:doc_id/members",
		"GET /api/v1/devhub/docs/:doc_id/versions",
		"POST /api/v1/devhub/docs/:doc_id/versions",
		"POST /api/v1/devhub/docs/:doc_id/versions/:version_id/restore",
		"POST /api/v1/devhub/docs/:doc_id/test-coverage",
		"POST /api/v1/devhub/docs/:doc_id/files",
		"GET /api/v1/devhub/docs/:doc_id/files/:file_id",
		"GET /api/v1/devhub/docs/:doc_id/reviews",
		"POST /api/v1/devhub/docs/:doc_id/reviews",
		"POST /api/v1/devhub/docs/:doc_id/reviews/:review_id/replies",
		"POST /api/v1/devhub/docs/:doc_id/reviews/:review_id",
		"POST /api/v1/devhub/docs/:doc_id/assist",
		"POST /api/v1/devhub/docs/:doc_id/assist/transfer",
		"GET /api/v1/devhub/docs/:doc_id/delivery",
		"POST /api/v1/devhub/docs/:doc_id/publish",
		"POST /api/v1/devhub/docs/:doc_id/advance",
		"POST /api/v1/devhub/docs/:doc_id/freeze",
		"POST /api/v1/devhub/docs/:doc_id/changes",
		"POST /api/v1/devhub/docs/:doc_id/changes/:cr_id/accept",
		"POST /api/v1/devhub/docs/:doc_id/trace-blocks",
		"POST /api/v1/devhub/docs/:doc_id/test-results",
		"POST /api/v1/devhub/docs/:doc_id/acceptance",
		"GET /api/v1/devhub/docs/:doc_id/handoffs/:version",
		"GET /api/v1/devhub/mcp/health",
		"POST /mcp",
		"GET /api/v1/devhub/tokens",
		"POST /api/v1/devhub/tokens",
		"POST /api/v1/devhub/tokens/:id/revoke",
	}

	gotKeys := make([]string, 0, len(got))
	for _, r := range got {
		gotKeys = append(gotKeys, r.Method+" "+r.Path)
	}
	sort.Strings(gotKeys)
	sort.Strings(expected)

	if len(gotKeys) != len(expected) {
		t.Fatalf("route count mismatch: got %d, want %d", len(gotKeys), len(expected))
	}
	for i := range expected {
		if gotKeys[i] != expected[i] {
			t.Fatalf("route mismatch at %d: got %q, want %q", i, gotKeys[i], expected[i])
		}
	}
}

func TestRouteRegistry_ServerModeIsolation(t *testing.T) {
	rr := newTestRouteRegistry()

	userReg := routesync.NewRegistry()
	rr.Register(userReg.Wrap(noopRouter{}), ServerModeUser, Middlewares{})
	for _, r := range userReg.Routes() {
		switch r.Path {
		case "/api/v1/users", "/api/v1/roles", "/api/v1/operation-logs", "/api/v1/devhub/me/perspective":
			t.Fatalf("admin route %s %s should not be mounted in SERVER_MODE=user", r.Method, r.Path)
		}
	}

	adminReg := routesync.NewRegistry()
	rr.Register(adminReg.Wrap(noopRouter{}), ServerModeAdmin, Middlewares{})
	required := map[string]bool{
		"GET /api/v1/users":                  true,
		"GET /api/v1/devhub/me/perspective":  true,
		"POST /api/v1/devhub/me/perspective": true,
	}
	for _, r := range adminReg.Routes() {
		delete(required, r.Method+" "+r.Path)
	}
	for route := range required {
		t.Errorf("missing route %s in SERVER_MODE=admin", route)
	}
}
