package artifact

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/wire"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 artifact 业务域 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewStore,
	NewService,
	NewHandler,
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Health(ctx gorp.Context) {
	httpx.Success(ctx, map[string]any{"module": "artifact", "status": "ready"})
}

func (h *Handler) ListArtifacts(ctx gorp.Context) {
	list, err := h.svc.ListArtifacts(ctx.Context(), ctx.Query("req_id"), ctx.Query("kind"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) EnsureReqSpec(ctx gorp.Context) {
	art, err := h.svc.EnsureReqSpec(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, art)
}

func (h *Handler) GetArtifact(ctx gorp.Context) {
	var anchors []string
	if raw := strings.TrimSpace(ctx.Query("anchors")); raw != "" {
		anchors = strings.Split(raw, ",")
	}
	art, blocks, err := h.svc.GetArtifactWithBlocks(ctx.Context(), ctx.Param("id"), anchors)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{
		"artifact": art,
		"blocks":   blocks,
	})
}

func (h *Handler) ApplyBlocks(ctx gorp.Context) {
	var req struct {
		Patches []BlockPatch `json:"patches" binding:"required"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	actorID, actorRole := "u:unknown", "product"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
		if len(claims.Roles) > 0 {
			actorRole = claims.Roles[0]
		}
	}
	blocks, hash, err := h.svc.ApplyBlocks(ctx.Context(), ctx.Param("id"), req.Patches, actorID, actorRole, "human")
	if err != nil {
		var conflict *RevConflictDetail
		if errors.As(err, &conflict) {
			httpx.Success(ctx, map[string]any{
				"ok":       false,
				"conflict": conflict,
			})
			return
		}
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{
		"blocks":        blocks,
		"artifact_hash": hash,
	})
}

func (h *Handler) ExportMarkdown(ctx gorp.Context) {
	md, err := h.svc.ExportMarkdown(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"markdown": md})
}

func (h *Handler) GateCheck(ctx gorp.Context) {
	stage := ctx.Query("stage")
	if stage == "" {
		stage = "s2_freeze"
	}
	res, err := h.svc.EvaluateGate(ctx.Context(), ctx.Param("id"), stage)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) StageAdvance(ctx gorp.Context) {
	var req struct {
		Stage     string `json:"stage" binding:"required"`
		Changelog string `json:"changelog"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	actorID := "u:unknown"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
	}
	res, err := h.svc.AdvanceStage(ctx.Context(), ctx.Param("id"), req.Stage, actorID, "human", req.Changelog)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}
