package router

import (
	"strings"

	gorp "github.com/ngq/gorp"
)

// ServerMode 控制路由按端拆分挂载模式（all / user / admin）。
type ServerMode string

const (
	ServerModeAll   ServerMode = "all"
	ServerModeUser  ServerMode = "user"
	ServerModeAdmin ServerMode = "admin"
)

// ParseServerMode 解析 SERVER_MODE 环境变量或配置，非法值默认回退为 all。
func ParseServerMode(raw string) ServerMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ServerModeUser):
		return ServerModeUser
	case string(ServerModeAdmin):
		return ServerModeAdmin
	default:
		return ServerModeAll
	}
}

// Middlewares 路由安全域隔离树所需中间件集合。
type Middlewares struct {
	Auth         gorp.Middleware
	OperationLog gorp.Middleware
	Casbin       gorp.Middleware
	PATAuth      gorp.Middleware
}

// RouteRegistry 全站唯一路由总装器，按安全域隔离挂载各业务域路由。
type RouteRegistry struct {
	Setup     *SetupRoutes
	IAM       *IAMRoutes
	System    *SystemRoutes
	Audit     *AuditRoutes
	Workspace *WorkspaceRoutes
	Clarify   *ClarifyRoutes
	Document  *DocumentRoutes
	Artifact  *ArtifactRoutes
	MCPServer *MCPServerRoutes
}

func NewRouteRegistry(
	setupRoutes *SetupRoutes,
	iamRoutes *IAMRoutes,
	systemRoutes *SystemRoutes,
	auditRoutes *AuditRoutes,
	workspaceRoutes *WorkspaceRoutes,
	clarifyRoutes *ClarifyRoutes,
	documentRoutes *DocumentRoutes,
	artifactRoutes *ArtifactRoutes,
	mcpServerRoutes *MCPServerRoutes,
) *RouteRegistry {
	return &RouteRegistry{
		Setup:     setupRoutes,
		IAM:       iamRoutes,
		System:    systemRoutes,
		Audit:     auditRoutes,
		Workspace: workspaceRoutes,
		Clarify:   clarifyRoutes,
		Document:  documentRoutes,
		Artifact:  artifactRoutes,
		MCPServer: mcpServerRoutes,
	}
}

// Register 按 public / shared / user / adminAuth / admin 安全边界隔离挂载全站路由。
func (r *RouteRegistry) Register(root gorp.Router, mode ServerMode, mw Middlewares) {
	if root == nil {
		return
	}
	if r.MCPServer != nil {
		r.MCPServer.RegisterMCP(root, mw.PATAuth)
	}
	v1 := root.Group("/api/v1")

	// 1. public：无需鉴权公开接口（初始化引导、登录、刷新令牌、验证码、需求附件静态读取）
	public := v1
	if r.Setup != nil {
		r.Setup.RegisterPublic(public)
	}
	if r.IAM != nil {
		r.IAM.RegisterPublic(public)
	}
	if r.Clarify != nil {
		r.Clarify.RegisterPublic(public)
	}

	// 2. shared：跨端共享认证路由预留隔离树
	shared := v1.Group("")
	if mw.Auth != nil {
		shared.Use(mw.Auth)
	}
	_ = shared

	// 3. user：用户端路由预留隔离树（SERVER_MODE=all/user 时生效）
	if mode == ServerModeAll || mode == ServerModeUser {
		user := v1.Group("")
		if mw.Auth != nil {
			user.Use(mw.Auth)
		}
		_ = user
	}

	// 4. adminAuth & admin：后台管理路由隔离树（SERVER_MODE=all/admin 时生效）
	if mode == ServerModeAll || mode == ServerModeAdmin {
		adminAuth := v1.Group("")
		if mw.Auth != nil {
			adminAuth.Use(mw.Auth)
		}
		if mw.OperationLog != nil {
			adminAuth.Use(mw.OperationLog)
		}
		if r.IAM != nil {
			r.IAM.RegisterAdminAuth(adminAuth)
		}
		if r.System != nil {
			r.System.RegisterAdminAuth(adminAuth)
		}
		if r.Workspace != nil {
			r.Workspace.RegisterAdminAuth(adminAuth)
		}
		if r.Clarify != nil {
			r.Clarify.RegisterAdminAuth(adminAuth)
		}
		if r.Document != nil {
			r.Document.RegisterAdminAuth(adminAuth)
		}
		if r.Artifact != nil {
			r.Artifact.RegisterAdminAuth(adminAuth)
		}
		if r.MCPServer != nil {
			r.MCPServer.RegisterAdminAuth(adminAuth)
		}

		admin := adminAuth.Group("")
		if mw.Casbin != nil {
			admin.Use(mw.Casbin)
		}
		if r.IAM != nil {
			r.IAM.RegisterAdmin(admin)
		}
		if r.System != nil {
			r.System.RegisterAdmin(admin)
		}
		if r.Audit != nil {
			r.Audit.RegisterAdmin(admin)
		}
	}
}
