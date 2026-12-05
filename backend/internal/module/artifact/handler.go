package artifact

import (
	"github.com/google/wire"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 artifact 业务域 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewHandler,
)

// Handler 处理产物容器、块级写入、评审、工位、实施计划与 8 阶段门禁 HTTP 请求。
type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

// Health 返回 artifact 域模块就绪状态（迭代 0 冒烟验证端点）。
func (h *Handler) Health(ctx gorp.Context) {
	httpx.Success(ctx, map[string]any{
		"module": "artifact",
		"status": "ready",
	})
}
