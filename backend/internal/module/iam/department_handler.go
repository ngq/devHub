package iam

import (
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type departmentRequest struct {
	ParentID     int64  `json:"parent_id"`
	Name         string `json:"name" validate:"required,max=64"`
	LeaderUserID int64  `json:"leader_user_id"`
	Sort         int    `json:"sort"`
	Status       int8   `json:"status" validate:"omitempty,oneof=1 2"`
}

// DepartmentHandler 部门管理处理器（Handler -> Store 直达）。
type DepartmentHandler struct {
	store *DepartmentStore
}

func NewDepartmentHandler(store *DepartmentStore) *DepartmentHandler {
	return &DepartmentHandler{store: store}
}

func (h *DepartmentHandler) List(ctx gorp.Context) {
	depts, err := h.store.ListTree(ctx.Context(), ctx.Query("name"), ctx.Query("status"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, depts)
}

func (h *DepartmentHandler) Get(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的部门 ID"))
		return
	}
	dept, err := h.store.GetByID(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, dept)
}

func (h *DepartmentHandler) Create(ctx gorp.Context) {
	var req departmentRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	dept := departmentFromRequest(req)
	if err := h.store.Create(ctx.Context(), dept); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, dept)
}

func (h *DepartmentHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的部门 ID"))
		return
	}
	var req departmentRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	if req.ParentID == id {
		httpx.Error(ctx, errors.BadRequest("上级部门不能选择自己"))
		return
	}
	dept := departmentFromRequest(req)
	dept.ID = id
	if err := h.store.Update(ctx.Context(), dept); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *DepartmentHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的部门 ID"))
		return
	}
	if err := h.store.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func departmentFromRequest(req departmentRequest) *Department {
	status := req.Status
	if status == 0 {
		status = DepartmentStatusNormal
	}
	return &Department{
		ParentID:     req.ParentID,
		Name:         req.Name,
		LeaderUserID: req.LeaderUserID,
		Sort:         req.Sort,
		Status:       status,
	}
}
