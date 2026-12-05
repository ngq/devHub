package workspace

import (
	"github.com/google/wire"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 workspace 业务域 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewHandler,
)

// Handler 处理工作区、仓库与 Git 只读探测相关 HTTP 请求。
type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

// Health 返回 workspace 域模块就绪状态（迭代 0 冒烟验证端点）。
func (h *Handler) Health(ctx gorp.Context) {
	httpx.Success(ctx, map[string]any{
		"module": "workspace",
		"status": "ready",
	})
}
