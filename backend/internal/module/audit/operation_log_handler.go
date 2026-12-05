package audit

import (
	"time"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/httpcommon"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// OperationLogHandler 操作日志处理器（Handler -> Store 直达）。
type OperationLogHandler struct {
	store *OperationLogStore
}

func NewOperationLogHandler(store *OperationLogStore) *OperationLogHandler {
	return &OperationLogHandler{store: store}
}

func (h *OperationLogHandler) List(ctx gorp.Context) {
	pg := httpcommon.ParsePagination(ctx, 20, 100)
	username := ctx.Query("username")
	method := ctx.Query("method")
	path := ctx.Query("path")
	startTimeStr := ctx.Query("start_time")
	endTimeStr := ctx.Query("end_time")

	var st, et *time.Time
	if startTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, startTimeStr); err == nil {
			st = &t
		}
	}
	if endTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, endTimeStr); err == nil {
			et = &t
		}
	}

	logs, total, err := h.store.List(ctx.Context(), pg.Page, pg.PageSize, username, method, path, st, et)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.SuccessPaginated(ctx, logs, total, pg.Page, pg.PageSize)
}

func (h *OperationLogHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的日志 ID"))
		return
	}
	if err := h.store.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *OperationLogHandler) BatchDelete(ctx gorp.Context) {
	var req struct {
		IDs []int64 `json:"ids" validate:"required,min=1"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	if err := h.store.BatchDelete(ctx.Context(), req.IDs); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}
