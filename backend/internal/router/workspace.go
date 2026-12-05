package router

import (
	"github.com/ngq/admin-platform/internal/module/workspace"
	gorp "github.com/ngq/gorp"
)

// WorkspaceRoutes 工作区、仓库与 Git 探测业务域路由注册器。
type WorkspaceRoutes struct {
	h *workspace.Handler
}

func NewWorkspaceRoutes(h *workspace.Handler) *WorkspaceRoutes {
	return &WorkspaceRoutes{h: h}
}

func (r *WorkspaceRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	if r == nil || r.h == nil {
		return
	}
	adminAuth.GET("/devhub/workspace/health", r.h.Health)
}
