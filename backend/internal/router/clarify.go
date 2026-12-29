package router

import (
	"github.com/ngq/admin-platform/internal/module/clarify"
	gorp "github.com/ngq/gorp"
)

// ClarifyRoutes 需求澄清业务域路由注册器。
type ClarifyRoutes struct {
	h *clarify.Handler
}

func NewClarifyRoutes(h *clarify.Handler) *ClarifyRoutes {
	return &ClarifyRoutes{h: h}
}

func (r *ClarifyRoutes) RegisterPublic(public gorp.Router) {
	if r == nil || r.h == nil {
		return
	}
	public.GET("/devhub/reqs/:id/assets/*filepath", r.h.ServeAsset)
}

func (r *ClarifyRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	if r == nil || r.h == nil {
		return
	}
	adminAuth.GET("/devhub/clarify/health", r.h.Health)
	adminAuth.GET("/devhub/reqs", r.h.ListReqs)
	adminAuth.POST("/devhub/reqs", r.h.CreateReq)
	adminAuth.GET("/devhub/reqs/:id", r.h.GetReq)
	adminAuth.POST("/devhub/reqs/:id/update", r.h.UpdateReq)
	adminAuth.POST("/devhub/reqs/:id/delete", r.h.DeleteReq)
	adminAuth.POST("/devhub/reqs/:id/apply-clarifications", r.h.ApplyClarifications)
	adminAuth.POST("/devhub/reqs/:id/target", r.h.UpdateReqTarget)
	adminAuth.POST("/devhub/reqs/:id/ai-audit", r.h.RunAIAudit)
	adminAuth.POST("/devhub/reqs/:id/ai-audit/stream", r.h.RunAIAuditStream)
	adminAuth.POST("/devhub/reqs/:id/assets", r.h.UploadAssets)
	adminAuth.POST("/devhub/reqs/:id/assets/import-zip", r.h.ImportZip)
	adminAuth.POST("/devhub/reqs/:id/assets/import-doc", r.h.ImportDoc)
	adminAuth.GET("/devhub/reqs/:id/assets-list", r.h.ListAssets)
	adminAuth.GET("/devhub/reqs/:id/entries", r.h.ListEntries)
	adminAuth.GET("/devhub/reqs/:id/assumptions", r.h.ListAssumptions)
	adminAuth.GET("/devhub/reqs/:id/change-points", r.h.ListChangePoints)
	adminAuth.POST("/devhub/reqs/:id/clarify/batch", r.h.BatchUpsert)
	adminAuth.GET("/devhub/entries/:entry_id/resolutions", r.h.ListResolutions)
	adminAuth.POST("/devhub/entries/:entry_id/resolve", r.h.ResolveAdd)
	adminAuth.POST("/devhub/assumptions/:assumption_id/status", r.h.UpdateAssumptionStatus)
	adminAuth.GET("/devhub/reqs/:id/verifications", r.h.ListVerifications)
	adminAuth.POST("/devhub/reqs/:id/verifications/batch", r.h.BatchUpsertVerifications)
	adminAuth.POST("/devhub/verifications/:item_id/resolve", r.h.ResolveVerification)
	adminAuth.POST("/devhub/verifications/:item_id/escalate", r.h.EscalateVerification)
	adminAuth.GET("/devhub/reqs/:id/source-coverage", r.h.ListSourceCoverage)
	adminAuth.POST("/devhub/reqs/:id/source-coverage/batch", r.h.BatchUpsertSourceCoverage)
	adminAuth.GET("/devhub/reqs/:id/reaudit/preview", r.h.PreviewReaudit)
	adminAuth.GET("/devhub/reqs/:id/reaudit/batches", r.h.ListReviewBatches)
	adminAuth.GET("/devhub/reaudit/batches/:batch_id", r.h.GetReviewBatch)
	adminAuth.POST("/devhub/reqs/:id/reaudit/batches", r.h.SaveReviewBatch)
	adminAuth.POST("/devhub/reaudit/batches/:batch_id/merge", r.h.MergeReviewBatch)
}
