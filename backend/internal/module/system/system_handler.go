package system

import (
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// SystemHandler 系统信息处理器（仪表盘、运行信息、健康检查）。
type SystemHandler struct {
	query *SystemQuery
}

func NewSystemHandler(query *SystemQuery) *SystemHandler {
	return &SystemHandler{query: query}
}

func (h *SystemHandler) Dashboard(ctx gorp.Context) {
	data, err := h.query.GetDashboard(ctx.Context())
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, data)
}

func (h *SystemHandler) SystemInfo(ctx gorp.Context) {
	data, err := h.query.GetSystemInfo(ctx.Context())
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, data)
}

func (h *SystemHandler) HealthCheck(ctx gorp.Context) {
	httpx.Success(ctx, map[string]string{"status": "ok"})
}
