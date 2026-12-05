package iam

import (
	"strconv"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/httpcommon"
	"github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type CreateUserRequest struct {
	Username string  `json:"username" binding:"required"`
	Password string  `json:"password" binding:"required,min=6"`
	Nickname string  `json:"nickname"`
	DeptID   int64   `json:"dept_id"`
	Email    string  `json:"email"`
	Phone    string  `json:"phone"`
	Avatar   string  `json:"avatar"`
	Status   int8    `json:"status"`
	RoleIDs  []int64 `json:"roleIds"`
}

type UpdateUserRequest struct {
	Nickname string `json:"nickname"`
	DeptID   int64  `json:"dept_id"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Avatar   string `json:"avatar"`
	Status   int8   `json:"status"`
}

type ResetPasswordRequest struct {
	NewPassword string `json:"newPassword" binding:"required,min=6"`
}

type AssignRolesRequest struct {
	RoleIDs []int64 `json:"roleIds" binding:"required"`
}

type UserHandler struct {
	svc   *UserService
	store *UserStore
}

func NewUserHandler(svc *UserService, store *UserStore) *UserHandler {
	return &UserHandler{svc: svc, store: store}
}

func (h *UserHandler) List(ctx gorp.Context) {
	pg := httpcommon.ParsePagination(ctx, 20, 100)
	username := ctx.Query("username")
	status := ctx.Query("status")
	deptID, _ := strconv.ParseInt(firstNonEmpty(ctx.Query("dept_id"), ctx.Query("deptId")), 10, 64)

	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}

	users, total, err := h.svc.ListByCurrentUserScope(ctx.Context(), claims.SubjectID, pg.Page, pg.PageSize, username, status, deptID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.SuccessPaginated(ctx, users, total, pg.Page, pg.PageSize)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (h *UserHandler) Get(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的用户 ID"))
		return
	}
	user, err := h.svc.GetByID(ctx.Context(), id)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, user)
}

func (h *UserHandler) Create(ctx gorp.Context) {
	var req CreateUserRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}

	user := &User{
		Username: req.Username,
		Password: req.Password,
		Nickname: req.Nickname,
		DeptID:   req.DeptID,
		Email:    req.Email,
		Phone:    req.Phone,
		Avatar:   req.Avatar,
		Status:   req.Status,
	}
	if user.Status == 0 {
		user.Status = UserStatusNormal
	}

	if err := h.svc.Create(ctx.Context(), user); err != nil {
		httpx.Error(ctx, err)
		return
	}
	if len(req.RoleIDs) > 0 {
		if err := h.store.UpdateRoles(ctx.Context(), user.ID, req.RoleIDs); err != nil {
			httpx.Error(ctx, err)
			return
		}
	}
	httpx.Success(ctx, user)
}

func (h *UserHandler) Update(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的用户 ID"))
		return
	}
	var req UpdateUserRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}

	user := &User{
		ID:       id,
		Nickname: req.Nickname,
		DeptID:   req.DeptID,
		Email:    req.Email,
		Phone:    req.Phone,
		Avatar:   req.Avatar,
		Status:   req.Status,
	}
	if err := h.store.Update(ctx.Context(), user); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *UserHandler) Delete(ctx gorp.Context) {
	id, err := ctx.Int64Param("id")
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的用户 ID"))
		return
	}
	if err := h.store.Delete(ctx.Context(), id); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *UserHandler) UpdatePassword(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的用户 ID"))
		return
	}
	var req ResetPasswordRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}

	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}
	isAdmin := false
	for _, role := range claims.Roles {
		if role == "super-admin" || role == "admin" {
			isAdmin = true
			break
		}
	}
	if !isAdmin {
		httpx.Error(ctx, errors.Forbidden("无权限重置他人密码"))
		return
	}

	if err := h.svc.ResetPassword(ctx.Context(), id, req.NewPassword); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}

func (h *UserHandler) AssignRoles(ctx gorp.Context) {
	id, err := strconv.ParseInt(ctx.Query("id"), 10, 64)
	if err != nil {
		httpx.Error(ctx, errors.BadRequest("无效的用户 ID"))
		return
	}
	var req AssignRolesRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	if err := h.store.UpdateRoles(ctx.Context(), id, req.RoleIDs); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, nil)
}
