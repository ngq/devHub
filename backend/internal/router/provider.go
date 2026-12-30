package router

import (
	"github.com/google/wire"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/module/audit"
	"github.com/ngq/admin-platform/internal/module/clarify"
	"github.com/ngq/admin-platform/internal/module/document"
	"github.com/ngq/admin-platform/internal/module/iam"
	"github.com/ngq/admin-platform/internal/module/mcpserver"
	"github.com/ngq/admin-platform/internal/module/setup"
	"github.com/ngq/admin-platform/internal/module/system"
	"github.com/ngq/admin-platform/internal/module/workspace"
)

// ProviderSet 汇总全部业务域 ProviderSet 与路由注册器。
var ProviderSet = wire.NewSet(
	iam.ProviderSet,
	system.ProviderSet,
	audit.ProviderSet,
	setup.ProviderSet,
	workspace.ProviderSet,
	clarify.ProviderSet,
	document.NewHandler,
	NewDocumentRoutes,
	artifact.ProviderSet,
	mcpserver.ProviderSet,
	NewIAMRoutes,
	NewSystemRoutes,
	NewAuditRoutes,
	NewSetupRoutes,
	NewWorkspaceRoutes,
	NewClarifyRoutes,
	NewArtifactRoutes,
	NewMCPServerRoutes,
	NewRouteRegistry,
)
