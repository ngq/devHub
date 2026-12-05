package iam

import (
	"strconv"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type createButtonRequest struct {
	MenuID      int64  `json:"menu_id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
}

type updateButtonRequest struct {
	MenuID      int64  `json:"menu_id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
}

// ButtonHandler 按钮权限管理处理器（Handler -> Store 直达）。
type ButtonHandler struct {
	store *ButtonStore
}

func NewButtonHandler(store *ButtonStore) *ButtonHandler {
	return &ButtonHandler{store: store}
}

func (h *ButtonHandler) GetByMenuID(ctx gorp.Context) {
	menuID, err := strconv.ParseInt(ctx.Query("menuId"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的菜单 ID"))
		return
	}
	buttons, err := h.store.GetByMenuID(ctx.Context(), menuID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, buttons)
}

func (h *ButtonHandler) Create(ctx gorp.Context) {
	var req createButtonRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	button := &Button{
		MenuID:      req.MenuID,
		Name:        req.Name,
		Code:        req.Code,
		Description: req.Description,
	}
	if err := h.store.Create(ctx.Context(), button); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *ButtonHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的按钮 ID"))
		return
	}
	var req updateButtonRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("参数绑定失败: "+err.Error()))
		return
	}
	button := &Button{
		ID:          id,
		MenuID:      req.MenuID,
		Name:        req.Name,
		Code:        req.Code,
		Description: req.Description,
	}
	if err := h.store.Update(ctx.Context(), button); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *ButtonHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的按钮 ID"))
		return
	}
	if err := h.store.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}
