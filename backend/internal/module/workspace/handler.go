package workspace

import (
	"fmt"
	"strconv"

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
		LocalPath     string `json:"local_path"`
		RemoteURL     string `json:"remote_url"`
		AuthToken     string `json:"auth_token"`
		DefaultBranch string `json:"default_branch"`
		ProbeMode     string `json:"probe_mode"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	repo, err := h.svc.RegisterRepoWithMirror(ctx.Context(), &model.Repo{
		WorkspaceID:   req.WorkspaceID,
		Name:          req.Name,
		LocalPath:     req.LocalPath,
		RemoteURL:     req.RemoteURL,
		AuthToken:     req.AuthToken,
		DefaultBranch: req.DefaultBranch,
		ProbeMode:     req.ProbeMode,
	})
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, repo)
}

func (h *Handler) SyncRepo(ctx gorp.Context) {
	repo, err := h.svc.SyncRepo(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, repo)
}

func (h *Handler) ListRepoRefs(ctx gorp.Context) {
	refs, err := h.svc.ListRepoRefs(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": refs})
}

func (h *Handler) ListRepoTree(ctx gorp.Context) {
	files, err := h.svc.ListRepoTree(ctx.Context(), ctx.Param("id"), ctx.Query("ref"), ctx.Query("prefix"), 200)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": files})
}

func (h *Handler) ReadRepoFile(ctx gorp.Context) {
	startLine, _ := strconv.Atoi(ctx.Query("start"))
	endLine, _ := strconv.Atoi(ctx.Query("end"))
	res, err := h.svc.ReadRepoFileSlice(ctx.Context(), ctx.Param("id"), ctx.Query("ref"), ctx.Query("path"), startLine, endLine)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) UpdateRepo(ctx gorp.Context) {
	var req struct {
		Name          string `json:"name"`
		LocalPath     string `json:"local_path"`
		RemoteURL     string `json:"remote_url"`
		AuthToken     string `json:"auth_token"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	repo, err := h.svc.UpdateRepo(ctx.Context(), ctx.Param("id"), &model.Repo{
		Name:          req.Name,
		LocalPath:     req.LocalPath,
		RemoteURL:     req.RemoteURL,
		AuthToken:     req.AuthToken,
		DefaultBranch: req.DefaultBranch,
	})
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, repo)
}

func (h *Handler) DeleteRepo(ctx gorp.Context) {
	if err := h.svc.DeleteRepo(ctx.Context(), ctx.Param("id")); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"deleted": true})
}

func (h *Handler) GetLLMConfig(ctx gorp.Context) {
	cfg, err := h.svc.GetLLMConfig(ctx.Context())
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, cfg)
}

func (h *Handler) SaveLLMConfig(ctx gorp.Context) {
	var req struct {
		Name    string `json:"name"`
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
		Model   string `json:"model"`
		Enabled bool   `json:"enabled"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, errors.BadRequest("请求参数错误"))
		return
	}
	cfg, err := h.svc.SaveLLMConfig(ctx.Context(), &model.LLMConfig{
		Name:    req.Name,
		BaseURL: req.BaseURL,
		APIKey:  req.APIKey,
		Model:   req.Model,
		Enabled: req.Enabled,
	})
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, cfg)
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
