package router

import (
	"github.com/ngq/admin-platform/internal/module/setup"
	gorp "github.com/ngq/gorp"
)

// SetupRoutes 数据库初始化向导路由注册器。
type SetupRoutes struct {
	handler *setup.Handler
}

func NewSetupRoutes(handler *setup.Handler) *SetupRoutes {
	return &SetupRoutes{handler: handler}
}

func (r *SetupRoutes) RegisterPublic(public gorp.Router) {
	if r == nil || r.handler == nil {
		return
	}
	public.GET("/setup/status", r.handler.Status)
	public.POST("/setup/test-connection", r.handler.TestConnection)
	public.POST("/setup/database", r.handler.InitializeDatabase)
}
