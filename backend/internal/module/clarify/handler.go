package clarify

import (
	"github.com/google/wire"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 clarify 业务域 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewHandler,
)

// Handler 处理大需求澄清、接地、差距表、条目结论与回执相关 HTTP 请求。
type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

// Health 返回 clarify 域模块就绪状态（迭代 0 冒烟验证端点）。
func (h *Handler) Health(ctx gorp.Context) {
	httpx.Success(ctx, map[string]any{
		"module": "clarify",
		"status": "ready",
	})
}
