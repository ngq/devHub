package main

import (
	"context"
	"os"
	"sync"

	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/router"
	"github.com/ngq/admin-platform/internal/router/routesync"
	gorp "github.com/ngq/gorp"
)

func mountRoutes(rt *gorp.HTTPRuntime, app *AppContainer) (*routesync.Registry, func(context.Context)) {
	routeRegistry := routesync.NewRegistry()

	// 初始化 API 权限模式内存高速缓存（消除中间件每次 HTTP 请求直连数据库的开销）
	var permissionCache sync.Map
	reloadPermissionCache := func(ctx context.Context) {
		var rows []struct {
			Path           string `gorm:"column:path"`
			Method         string `gorm:"column:method"`
			PermissionMode string `gorm:"column:permission_mode"`
			Ignored        int8   `gorm:"column:ignored"`
		}
		if err := rt.DB.WithContext(ctx).Table("sys_apis").Select("path, method, permission_mode, ignored").Where("deleted_at IS NULL").Find(&rows).Error; err == nil {
			for _, row := range rows {
				mode := "casbin"
				if row.Ignored == 1 {
					mode = "ignored"
				} else if row.PermissionMode != "" {
					mode = row.PermissionMode
				}
				permissionCache.Store(row.Method+":"+row.Path, mode)
			}
		}
	}

	resolveMode := func(ctx context.Context, path, method string) (string, bool) {
		key := method + ":" + path
		if val, ok := permissionCache.Load(key); ok {
			return val.(string), true
		}
		var row struct {
			PermissionMode string
			Ignored        int8
		}
		err := rt.DB.WithContext(ctx).Table("sys_apis").Select("permission_mode, ignored").Where("path = ? AND method = ? AND deleted_at IS NULL", path, method).Take(&row).Error
		if err != nil {
			return "", false
		}
		mode := "casbin"
		if row.Ignored == 1 {
			mode = "ignored"
		} else if row.PermissionMode != "" {
			mode = row.PermissionMode
		}
		permissionCache.Store(key, mode)
		return mode, true
	}

	mode := router.ParseServerMode(os.Getenv("SERVER_MODE"))
	if mode == router.ServerModeAll && rt.Config != nil {
		if cfgMode := rt.Config.GetString("server.mode"); cfgMode != "" {
			mode = router.ParseServerMode(cfgMode)
		}
	}

	mw := router.Middlewares{
		Auth:         middleware.AuthMiddleware(rt.JWT, "user", app.TokenBlacklist),
		OperationLog: middleware.OperationLog(app.OpLogWriter, nil),
		Casbin:       middleware.CasbinRBACWithPermissionMode(app.Data.Casbin, resolveMode),
		PATAuth:      middleware.PATAuthMiddleware(app.PATAuth),
	}

	app.Routes.Register(routeRegistry.Wrap(rt.Router), mode, mw)
	return routeRegistry, reloadPermissionCache
}
