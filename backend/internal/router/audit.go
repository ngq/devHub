package router

import (
	"github.com/ngq/admin-platform/internal/module/audit"
	gorp "github.com/ngq/gorp"
)

// AuditRoutes 审计日志业务域路由注册器（操作日志、登录日志、错误日志）。
type AuditRoutes struct {
	opH    *audit.OperationLogHandler
	loginH *audit.LoginLogHandler
	errorH *audit.ErrorLogHandler
}

func NewAuditRoutes(
	opH *audit.OperationLogHandler,
	loginH *audit.LoginLogHandler,
	errorH *audit.ErrorLogHandler,
) *AuditRoutes {
	return &AuditRoutes{opH: opH, loginH: loginH, errorH: errorH}
}

func (r *AuditRoutes) RegisterAdmin(admin gorp.Router) {
	if r == nil {
		return
	}
	// Operation logs
	admin.GET("/operation-logs", r.opH.List)
	admin.POST("/operation-logs/delete/:id", r.opH.Delete)
	admin.POST("/operation-logs/batch-delete", r.opH.BatchDelete)

	// Login logs
	admin.GET("/login-logs", r.loginH.List)
	admin.POST("/login-logs/delete/:id", r.loginH.Delete)
	admin.POST("/login-logs/batch-delete", r.loginH.BatchDelete)

	// Error logs
	admin.GET("/error-logs", r.errorH.List)
	admin.POST("/error-logs/:id", r.errorH.Update)
	admin.POST("/error-logs/delete/:id", r.errorH.Delete)
	admin.POST("/error-logs/batch-delete", r.errorH.BatchDelete)
}
