package workspace

import (
	"fmt"

	"github.com/google/wire"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 workspace 业务域 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewStore,
	NewService,
	NewHandler,
)

// Handler 处理工作区、仓库与 Git 只读探测相关 HTTP 请求。
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Health(ctx gorp.Context) {
	httpx.Success(ctx, map[string]any{"module": "workspace", "status": "ready"})
}

func (h *Handler) ListWorkspaces(ctx gorp.Context) {
	list, err := h.svc.ListWorkspaces(ctx.Context())
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) CreateWorkspace(ctx gorp.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	ws, err := h.svc.CreateWorkspace(ctx.Context(), req.Name)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, ws)
}

func (h *Handler) ListRepos(ctx gorp.Context) {
	list, err := h.svc.ListRepos(ctx.Context(), ctx.Query("workspace_id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) CreateRepo(ctx gorp.Context) {
	var req struct {
		WorkspaceID   string `json:"workspace_id" binding:"required"`
		Name          string `json:"name" binding:"required"`
		LocalPath     string `json:"local_path" binding:"required"`
		RemoteURL     string `json:"remote_url"`
		DefaultBranch string `json:"default_branch"`
		ProbeMode     string `json:"probe_mode"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	repo, err := h.svc.CreateRepo(ctx.Context(), &model.Repo{
		WorkspaceID:   req.WorkspaceID,
		Name:          req.Name,
		LocalPath:     req.LocalPath,
		RemoteURL:     req.RemoteURL,
		DefaultBranch: req.DefaultBranch,
		ProbeMode:     req.ProbeMode,
	})
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, repo)
}

func (h *Handler) DriftCheck(ctx gorp.Context) {
	reqID := ctx.Param("id")
	res, err := h.svc.DriftCheck(ctx.Context(), reqID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": res})
}

func (h *Handler) DriftStatus(ctx gorp.Context) {
	reqID := ctx.Param("id")
	res, err := h.svc.DriftStatus(ctx.Context(), reqID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": res})
}

func (h *Handler) WaiveFileDrift(ctx gorp.Context) {
	var req struct {
		CodeDriftID string `json:"code_drift_id" binding:"required"`
		Reason      string `json:"reason" binding:"required"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	actorID := "u:unknown"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
	}
	w, err := h.svc.WaiveFileDrift(ctx.Context(), req.CodeDriftID, actorID, req.Reason)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, w)
}
