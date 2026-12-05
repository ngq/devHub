package mcpserver

import (
	"github.com/google/wire"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 mcpserver 业务域 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewEngine,
	NewHandler,
)

// Handler 承载 Streamable HTTP /mcp 协议端点适配层。
type Handler struct {
	engine *Engine
}

func NewHandler(engine *Engine) *Handler {
	return &Handler{engine: engine}
}

func (h *Handler) Health(ctx gorp.Context) {
	httpx.Success(ctx, map[string]any{
		"module":    "mcpserver",
		"transport": "streamable-http",
		"tools":     len(phase1Tools()),
		"status":    "ready",
	})
}

func (h *Handler) HandleMCP(ctx gorp.Context) {
	h.engine.ServeHTTP(ctx)
}
