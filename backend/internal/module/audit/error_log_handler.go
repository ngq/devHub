package audit

import (
	"strconv"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/httpcommon"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ErrorLogHandler 错误日志处理器（Handler -> Store 直达）。
type ErrorLogHandler struct {
	store *ErrorLogStore
}

func NewErrorLogHandler(store *ErrorLogStore) *ErrorLogHandler {
	return &ErrorLogHandler{store: store}
}

func (h *ErrorLogHandler) List(ctx gorp.Context) {
	pg := httpcommon.ParsePagination(ctx, 20, 100)
	username := ctx.Query("username")
	path := ctx.Query("path")
	statusStr := ctx.Query("status")

	var status int8
	if statusStr != "" {
		s, _ := strconv.ParseInt(statusStr, 10, 8)
		status = int8(s)
	}

	logs, total, err := h.store.List(ctx.Context(), pg.Page, pg.PageSize, username, path, status)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.SuccessPaginated(ctx, logs, total, pg.Page, pg.PageSize)
}

func (h *ErrorLogHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的日志 ID"))
		return
	}

	var req struct {
		Status int8 `json:"status" validate:"required"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}

	if err := h.store.UpdateStatus(ctx.Context(), id, req.Status); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *ErrorLogHandler) Delete(ctx gorp.Context) {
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

func (h *ErrorLogHandler) BatchDelete(ctx gorp.Context) {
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
