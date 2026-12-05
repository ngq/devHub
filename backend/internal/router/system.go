package router

import (
	"github.com/ngq/admin-platform/internal/module/system"
	gorp "github.com/ngq/gorp"
)

// SystemRoutes 系统管理业务域路由注册器（系统参数、仪表盘、系统信息、健康检查）。
type SystemRoutes struct {
	paramH  *system.ParamHandler
	systemH *system.SystemHandler
}

func NewSystemRoutes(paramH *system.ParamHandler, systemH *system.SystemHandler) *SystemRoutes {
	return &SystemRoutes{paramH: paramH, systemH: systemH}
}

func (r *SystemRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	if r == nil {
		return
	}
	adminAuth.GET("/system/dashboard", r.systemH.Dashboard)
	adminAuth.GET("/system/info", r.systemH.SystemInfo)
	adminAuth.GET("/system/health", r.systemH.HealthCheck)
}

func (r *SystemRoutes) RegisterAdmin(admin gorp.Router) {
	if r == nil {
		return
	}
	admin.GET("/params", r.paramH.List)
	admin.GET("/params/:id", r.paramH.Get)
	admin.POST("/params", r.paramH.Create)
	admin.POST("/params/:id", r.paramH.Update)
	admin.POST("/params/delete/:id", r.paramH.Delete)
}
