package iam

import (
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/httpcommon"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type createAPIRequest struct {
	Group          string `json:"group"`
	Path           string `json:"path"`
	Method         string `json:"method"`
	Description    string `json:"description"`
	MenuID         int64  `json:"menu_id"`
	ActionType     string `json:"action_type"`
	PermissionMode string `json:"permission_mode"`
	Ignored        int8   `json:"ignored"`
}

type updateAPIRequest struct {
	Group          string `json:"group"`
	Path           string `json:"path"`
	Method         string `json:"method"`
	Description    string `json:"description"`
	MenuID         int64  `json:"menu_id"`
	ActionType     string `json:"action_type"`
	PermissionMode string `json:"permission_mode"`
	Ignored        int8   `json:"ignored"`
}

type batchDeleteAPIRequest struct {
	IDs []int64 `json:"ids"`
}

// APIHandler API 资源管理处理器（Handler -> Store 直达）。
type APIHandler struct {
	store *APIStore
}

func NewAPIHandler(store *APIStore) *APIHandler {
	return &APIHandler{store: store}
}

func (h *APIHandler) List(ctx gorp.Context) {
	pg := httpcommon.ParsePagination(ctx, 20, 100)
	apis, total, err := h.store.List(ctx.Context(), pg.Page, pg.PageSize, ctx.Query("group"), ctx.Query("path"), ctx.Query("method"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.SuccessPaginated(ctx, apis, total, pg.Page, pg.PageSize)
}

func (h *APIHandler) GetAll(ctx gorp.Context) {
	apis, err := h.store.GetAll(ctx.Context())
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, apis)
}

func (h *APIHandler) Create(ctx gorp.Context) {
	var req createAPIRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	api := &APIResource{
		Group:          req.Group,
		Path:           req.Path,
		Method:         req.Method,
		Description:    req.Description,
		MenuID:         req.MenuID,
		ActionType:     req.ActionType,
		PermissionMode: req.PermissionMode,
		Ignored:        req.Ignored,
	}
	if err := h.store.Create(ctx.Context(), api); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *APIHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的 API 资源 ID"))
		return
	}
	var req updateAPIRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	api := &APIResource{
		ID:             id,
		Group:          req.Group,
		Path:           req.Path,
		Method:         req.Method,
		Description:    req.Description,
		MenuID:         req.MenuID,
		ActionType:     req.ActionType,
		PermissionMode: req.PermissionMode,
		Ignored:        req.Ignored,
	}
	if err := h.store.Update(ctx.Context(), api); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *APIHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的 API 资源 ID"))
		return
	}
	if err := h.store.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *APIHandler) BatchDelete(ctx gorp.Context) {
	var req batchDeleteAPIRequest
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
