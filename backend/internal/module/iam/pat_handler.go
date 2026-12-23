package iam

import (
	"slices"

	"github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

type CreatePATRequest struct {
	Name        string   `json:"name" binding:"required"`
	Scopes      []string `json:"scopes"`
	ExpiresDays int      `json:"expires_days"`
}

// PATHandler 处理个人访问令牌（PAT）自助管理请求。
type PATHandler struct {
	store *PATStore
}

func NewPATHandler(store *PATStore) *PATHandler {
	return &PATHandler{store: store}
}

func (h *PATHandler) ListMine(ctx gorp.Context) {
	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}
	list, err := h.store.ListByUser(ctx.Context(), uint64(claims.SubjectID))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *PATHandler) Create(ctx gorp.Context) {
	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}
	var req CreatePATRequest
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	plain, rec, err := h.store.Create(ctx.Context(), uint64(claims.SubjectID), req.Name, req.Scopes, req.ExpiresDays)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{
		"token":  plain, // 明文仅返回这一次
		"record": rec,
	})
}

func (h *PATHandler) Revoke(ctx gorp.Context) {
	claims, ok := gorp.ClaimsFromContext(ctx)
	if !ok || claims == nil {
		httpx.Error(ctx, errors.Unauthorized("未认证"))
		return
	}
	tokenID := ctx.Param("id")
	isAdmin := slices.Contains(claims.Roles, "admin") ||
		slices.Contains(claims.Roles, "super_admin") ||
		slices.Contains(claims.Roles, "super-admin")
	if err := h.store.Revoke(ctx.Context(), tokenID, uint64(claims.SubjectID), isAdmin); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"revoked": true})
}
