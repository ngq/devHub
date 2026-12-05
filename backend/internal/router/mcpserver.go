package router

import (
	"github.com/ngq/admin-platform/internal/module/mcpserver"
	gorp "github.com/ngq/gorp"
)

// MCPServerRoutes MCP Streamable HTTP 协议路由注册器。
type MCPServerRoutes struct {
	h *mcpserver.Handler
}

func NewMCPServerRoutes(h *mcpserver.Handler) *MCPServerRoutes {
	return &MCPServerRoutes{h: h}
}

func (r *MCPServerRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	if r == nil || r.h == nil {
		return
	}
	adminAuth.GET("/devhub/mcp/health", r.h.Health)
}
