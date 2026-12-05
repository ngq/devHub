package main

import (
	"context"
	"fmt"

	"github.com/ngq/admin-platform/cmd/app/seed"
	"github.com/ngq/admin-platform/internal/router/routesync"
	gorp "github.com/ngq/gorp"
)

func setupApp(rt *gorp.HTTPRuntime) error {
	app := initApp(rt)
	routeRegistry, reloadPermissionCache := mountRoutes(rt, app)

	if err := routesync.Sync(routeRegistry.Routes(), app.Data); err != nil {
		return fmt.Errorf("route sync: %w", err)
	}
	if err := seed.Run(rt, app.Data, app.Data.Casbin); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	// Seed creates the super-admin role. Run route sync again so that role is
	// linked to every protected API before Casbin policies are rebuilt.
	if err := routesync.Sync(routeRegistry.Routes(), app.Data); err != nil {
		return fmt.Errorf("post-seed route sync: %w", err)
	}
	if err := app.RoleSvc.SyncAllCasbinPolicies(context.Background()); err != nil {
		return fmt.Errorf("casbin sync: %w", err)
	}

	// 预热加载全部已同步的 API 权限规则到内存缓存
	reloadPermissionCache(context.Background())
	return nil
}
