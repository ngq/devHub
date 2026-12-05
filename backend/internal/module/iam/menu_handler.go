package iam

import (
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/httpcommon"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type createMenuRequest struct {
	ParentID  int64  `json:"parent_id"`
	Name      string `json:"name" validate:"required,max=50"`
	Path      string `json:"path" validate:"max=200"`
	Component string `json:"component" validate:"max=200"`
	Redirect  string `json:"redirect" validate:"max=200"`
	Icon      string `json:"icon" validate:"max=50"`
	Sort      int    `json:"sort"`
	Type      int8   `json:"type" validate:"required,oneof=1 2 3"`
	Visible   int8   `json:"visible" validate:"omitempty,oneof=0 1"`
	Status    int8   `json:"status" validate:"omitempty,oneof=1 2"`
}

type updateMenuRequest struct {
	ParentID  int64  `json:"parent_id"`
	Name      string `json:"name" validate:"max=50"`
	Path      string `json:"path" validate:"max=200"`
	Component string `json:"component" validate:"max=200"`
	Redirect  string `json:"redirect" validate:"max=200"`
	Icon      string `json:"icon" validate:"max=50"`
	Sort      int    `json:"sort"`
	Type      int8   `json:"type" validate:"omitempty,oneof=1 2 3"`
	Visible   int8   `json:"visible" validate:"omitempty,oneof=0 1"`
	Status    int8   `json:"status" validate:"omitempty,oneof=1 2"`
}

// MenuHandler 菜单管理处理器（Handler -> Store 直达）。
type MenuHandler struct {
	menuStore *MenuStore
	roleStore *RoleStore
}

func NewMenuHandler(menuStore *MenuStore, roleStore *RoleStore) *MenuHandler {
	return &MenuHandler{menuStore: menuStore, roleStore: roleStore}
}

func (h *MenuHandler) List(ctx gorp.Context) {
	pg := httpcommon.ParsePagination(ctx, 20, 100)
	menus, total, err := h.menuStore.List(ctx.Context(), pg.Page, pg.PageSize, ctx.Query("name"), ctx.Query("status"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.SuccessPaginated(ctx, menus, total, pg.Page, pg.PageSize)
}

func (h *MenuHandler) GetTree(ctx gorp.Context) {
	menus, err := h.menuStore.GetTree(ctx.Context())
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, menus)
}

func (h *MenuHandler) GetAll(ctx gorp.Context) {
	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}

	roles, err := h.roleStore.GetByUserID(ctx.Context(), claims.SubjectID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	if len(roles) == 0 {
		httpx.Success(ctx, []*Menu{})
		return
	}

	roleIDs := make([]int64, 0, len(roles))
	for _, r := range roles {
		roleIDs = append(roleIDs, r.ID)
	}
	menus, err := h.menuStore.GetByRoleIDs(ctx.Context(), roleIDs)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	if len(menus) == 0 {
		httpx.Success(ctx, []*Menu{})
		return
	}
	httpx.Success(ctx, buildUserMenuTree(menus))
}

func (h *MenuHandler) Get(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的菜单 ID"))
		return
	}
	menu, err := h.menuStore.GetByID(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, menu)
}

func (h *MenuHandler) Create(ctx gorp.Context) {
	var req createMenuRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	menu := &Menu{
		ParentID:  req.ParentID,
		Name:      req.Name,
		Path:      req.Path,
		Component: req.Component,
		Redirect:  req.Redirect,
		Icon:      req.Icon,
		Sort:      req.Sort,
		Type:      req.Type,
		Visible:   req.Visible,
		Status:    req.Status,
	}
	if err := h.menuStore.Create(ctx.Context(), menu); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *MenuHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的菜单 ID"))
		return
	}
	var req updateMenuRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	menu := &Menu{
		ID:        id,
		ParentID:  req.ParentID,
		Name:      req.Name,
		Path:      req.Path,
		Component: req.Component,
		Redirect:  req.Redirect,
		Icon:      req.Icon,
		Sort:      req.Sort,
		Type:      req.Type,
		Visible:   req.Visible,
		Status:    req.Status,
	}
	if err := h.menuStore.Update(ctx.Context(), menu); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *MenuHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的菜单 ID"))
		return
	}
	if err := h.menuStore.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}
