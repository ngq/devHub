package mcpserver

import (
	"github.com/google/wire"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 mcpserver 业务域 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewHandler,
)

// Handler 承载 Streamable HTTP /mcp 协议端点适配层。
type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

// Health 返回 MCP 协议端点能力概览（迭代 0 冒烟验证端点）。
func (h *Handler) Health(ctx gorp.Context) {
	httpx.Success(ctx, map[string]any{
		"module":    "mcpserver",
		"transport": "streamable-http",
		"status":    "ready",
	})
}
