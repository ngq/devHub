package iam

import (
	"strconv"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/httpcommon"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type createRoleRequest struct {
	Name        string `json:"name" validate:"required,max=50"`
	Code        string `json:"code" validate:"required,max=50"`
	ParentID    int64  `json:"parent_id"`
	Sort        int    `json:"sort"`
	DataScope   int8   `json:"data_scope" validate:"omitempty,oneof=1 2 3 4"`
	Status      int8   `json:"status" validate:"omitempty,oneof=1 2"`
	Description string `json:"description" validate:"max=200"`
}

type updateRoleRequest struct {
	Name        string `json:"name" validate:"max=50"`
	Code        string `json:"code" validate:"max=50"`
	ParentID    int64  `json:"parent_id"`
	Sort        int    `json:"sort"`
	DataScope   int8   `json:"data_scope" validate:"omitempty,oneof=1 2 3 4"`
	Status      int8   `json:"status" validate:"omitempty,oneof=1 2"`
	Description string `json:"description" validate:"max=200"`
}

type assignMenusRequest struct {
	MenuIDs []int64 `json:"menu_ids" validate:"required"`
}

type assignAPIsRequest struct {
	APIIDs []int64 `json:"api_ids" validate:"required"`
}

type assignButtonsRequest struct {
	ButtonIDs []int64 `json:"button_ids" validate:"required"`
}

type assignPermissionConfigRequest struct {
	MenuIDs   []int64 `json:"menu_ids"`
	APIIDs    []int64 `json:"api_ids"`
	ButtonIDs []int64 `json:"button_ids"`
}

type RoleHandler struct {
	svc *RoleService
}

func NewRoleHandler(svc *RoleService) *RoleHandler {
	return &RoleHandler{svc: svc}
}

func (h *RoleHandler) List(ctx gorp.Context) {
	pg := httpcommon.ParsePagination(ctx, 20, 100)
	roles, total, err := h.svc.List(ctx.Context(), pg.Page, pg.PageSize, ctx.Query("name"), ctx.Query("code"), ctx.Query("status"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.SuccessPaginated(ctx, roles, total, pg.Page, pg.PageSize)
}

func (h *RoleHandler) Get(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	role, err := h.svc.GetByID(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, role)
}

func (h *RoleHandler) Create(ctx gorp.Context) {
	var req createRoleRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	role := &Role{
		Name:        req.Name,
		Code:        req.Code,
		ParentID:    req.ParentID,
		Sort:        req.Sort,
		DataScope:   req.DataScope,
		Status:      req.Status,
		Description: req.Description,
	}
	if err := h.svc.Create(ctx.Context(), role); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *RoleHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	var req updateRoleRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	role := &Role{
		ID:          id,
		Name:        req.Name,
		Code:        req.Code,
		ParentID:    req.ParentID,
		Sort:        req.Sort,
		DataScope:   req.DataScope,
		Status:      req.Status,
		Description: req.Description,
	}
	if err := h.svc.Update(ctx.Context(), role); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *RoleHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	if err := h.svc.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *RoleHandler) AssignMenus(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	var req assignMenusRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	if err := h.svc.AssignMenus(ctx.Context(), id, req.MenuIDs); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *RoleHandler) AssignAPIs(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	var req assignAPIsRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	if err := h.svc.AssignAPIs(ctx.Context(), id, req.APIIDs); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *RoleHandler) AssignButtons(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	var req assignButtonsRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	if err := h.svc.AssignButtons(ctx.Context(), id, req.ButtonIDs); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *RoleHandler) GetMenuIDs(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	menuIDs, err := h.svc.GetMenuIDs(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"menu_ids": menuIDs})
}

func (h *RoleHandler) GetAPIIDs(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	apiIDs, err := h.svc.GetAPIIDs(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"api_ids": apiIDs})
}

func (h *RoleHandler) GetButtonIDs(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	buttonIDs, err := h.svc.GetButtonIDs(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"button_ids": buttonIDs})
}

func (h *RoleHandler) GetPermissionConfig(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	config, err := h.svc.GetPermissionConfig(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, config)
}

func (h *RoleHandler) AssignPermissionConfig(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的角色 ID"))
		return
	}
	var req assignPermissionConfigRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	if err := h.svc.AssignPermissions(ctx.Context(), id, req.MenuIDs, req.APIIDs, req.ButtonIDs); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}
