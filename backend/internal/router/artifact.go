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
	adminAuth.POST("/devhub/reqs/:id/req-spec", r.h.EnsureReqSpec)
	adminAuth.GET("/devhub/artifacts/:id", r.h.GetArtifact)
	adminAuth.POST("/devhub/artifacts/:id/blocks", r.h.ApplyBlocks)
	adminAuth.GET("/devhub/artifacts/:id/export", r.h.ExportMarkdown)
	adminAuth.GET("/devhub/reqs/:id/gate", r.h.GateCheck)
	adminAuth.POST("/devhub/reqs/:id/advance", r.h.StageAdvance)
}
