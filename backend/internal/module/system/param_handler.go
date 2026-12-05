package system

import (
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/httpcommon"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ParamHandler 系统参数管理处理器（Handler -> Store 直达）。
type ParamHandler struct {
	store *ParamStore
}

func NewParamHandler(store *ParamStore) *ParamHandler {
	return &ParamHandler{store: store}
}

func (h *ParamHandler) List(ctx gorp.Context) {
	pg := httpcommon.ParsePagination(ctx, 20, 100)
	category := ctx.Query("category")
	key := ctx.Query("key")

	params, total, err := h.store.List(ctx.Context(), pg.Page, pg.PageSize, category, key)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.SuccessPaginated(ctx, params, total, pg.Page, pg.PageSize)
}

func (h *ParamHandler) Get(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的参数 ID"))
		return
	}
	p, err := h.store.GetByID(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, p)
}

func (h *ParamHandler) Create(ctx gorp.Context) {
	var req struct {
		Key         string `json:"key" validate:"required,max=100"`
		Value       string `json:"value" validate:"required"`
		Category    string `json:"category" validate:"max=50"`
		Description string `json:"description" validate:"max=200"`
		Status      int8   `json:"status" validate:"omitempty,oneof=1 2"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}

	p := &SysParam{
		Key:         req.Key,
		Value:       req.Value,
		Category:    req.Category,
		Description: req.Description,
		Status:      req.Status,
	}
	if err := h.store.Create(ctx.Context(), p); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *ParamHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的参数 ID"))
		return
	}

	var req struct {
		Key         string `json:"key" validate:"max=100"`
		Value       string `json:"value"`
		Category    string `json:"category" validate:"max=50"`
		Description string `json:"description" validate:"max=200"`
		Status      int8   `json:"status" validate:"omitempty,oneof=1 2"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}

	p := &SysParam{
		ID:          id,
		Key:         req.Key,
		Value:       req.Value,
		Category:    req.Category,
		Description: req.Description,
		Status:      req.Status,
	}
	if err := h.store.Update(ctx.Context(), p); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *ParamHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的参数 ID"))
		return
	}
	if err := h.store.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}
