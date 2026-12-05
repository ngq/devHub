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
}
