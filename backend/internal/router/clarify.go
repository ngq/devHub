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

func (r *ClarifyRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	if r == nil || r.h == nil {
		return
	}
	adminAuth.GET("/devhub/clarify/health", r.h.Health)
}
