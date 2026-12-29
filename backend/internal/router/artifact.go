package router

import (
	"github.com/ngq/admin-platform/internal/module/artifact"
	gorp "github.com/ngq/gorp"
)

// ArtifactRoutes 产物、评审、工位、实施计划与门禁业务域路由注册器。
type ArtifactRoutes struct {
	h *artifact.Handler
}

func NewArtifactRoutes(h *artifact.Handler) *ArtifactRoutes {
	return &ArtifactRoutes{h: h}
}

func (r *ArtifactRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	if r == nil || r.h == nil {
		return
	}
	adminAuth.GET("/devhub/artifact/health", r.h.Health)
	adminAuth.GET("/devhub/artifacts", r.h.ListArtifacts)
	adminAuth.POST("/devhub/artifacts", r.h.CreateArtifact)
	adminAuth.POST("/devhub/reqs/:id/req-spec", r.h.EnsureReqSpec)
	adminAuth.GET("/devhub/artifacts/:id", r.h.GetArtifact)
	adminAuth.POST("/devhub/artifacts/:id/blocks", r.h.ApplyBlocks)
	adminAuth.GET("/devhub/artifacts/:id/export", r.h.ExportMarkdown)
	adminAuth.GET("/devhub/artifacts/:id/export-html", r.h.ExportOfflineHTML)
	adminAuth.GET("/devhub/artifacts/:id/deps", r.h.ListDependencies)
	adminAuth.POST("/devhub/artifacts/:id/deps", r.h.ManageDependency)
	adminAuth.GET("/devhub/artifacts/:id/reviews", r.h.ListReviews)
	adminAuth.POST("/devhub/artifacts/:id/reviews", r.h.SubmitReview)
	adminAuth.POST("/devhub/reqs/:id/context-pack", r.h.MaterializeContextPack)
	adminAuth.GET("/devhub/reqs/:id/impl-tasks", r.h.ListImplTasks)
	adminAuth.POST("/devhub/reqs/:id/impl-tasks", r.h.UpsertImplTasks)
	adminAuth.POST("/devhub/reqs/:id/impl-tasks/sync-workitems", r.h.SyncImplTasksToWorkItems)
	adminAuth.POST("/devhub/reqs/:id/ai-plan/stream", r.h.RunAIPlanStream)
	adminAuth.GET("/devhub/reqs/:id/coverage", r.h.ListACCoverage)
	adminAuth.GET("/devhub/workitems", r.h.ListWorkItems)
	adminAuth.POST("/devhub/workitems/action", r.h.WorkItemAction)
	adminAuth.GET("/devhub/reqs/:id/change-requests", r.h.ListChangeRequests)
	adminAuth.POST("/devhub/reqs/:id/change-requests", r.h.CreateChangeRequest)
	adminAuth.POST("/devhub/change-requests/:cr_id/accept", r.h.AcceptChangeRequest)
	adminAuth.GET("/devhub/reqs/:id/gate", r.h.GateCheck)
	adminAuth.GET("/devhub/reqs/:id/readiness", r.h.GetReadiness)
	adminAuth.POST("/devhub/reqs/:id/advance", r.h.StageAdvance)
}
