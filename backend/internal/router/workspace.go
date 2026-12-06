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
	adminAuth.GET("/devhub/workspaces", r.h.ListWorkspaces)
	adminAuth.POST("/devhub/workspaces", r.h.CreateWorkspace)
	adminAuth.GET("/devhub/repos", r.h.ListRepos)
	adminAuth.POST("/devhub/repos", r.h.CreateRepo)
	adminAuth.POST("/devhub/repos/:id/update", r.h.UpdateRepo)
	adminAuth.POST("/devhub/repos/:id/delete", r.h.DeleteRepo)
	adminAuth.POST("/devhub/repos/:id/sync", r.h.SyncRepo)
	adminAuth.GET("/devhub/repos/:id/refs", r.h.ListRepoRefs)
	adminAuth.GET("/devhub/repos/:id/tree", r.h.ListRepoTree)
	adminAuth.GET("/devhub/repos/:id/file", r.h.ReadRepoFile)
	adminAuth.GET("/devhub/llm-config", r.h.GetLLMConfig)
	adminAuth.POST("/devhub/llm-config", r.h.SaveLLMConfig)
	adminAuth.GET("/devhub/reqs/:id/drift", r.h.DriftStatus)
	adminAuth.POST("/devhub/reqs/:id/drift/check", r.h.DriftCheck)
	adminAuth.POST("/devhub/drift/waive", r.h.WaiveFileDrift)
}
