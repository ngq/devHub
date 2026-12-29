package artifact

import (
	"encoding/json"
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

func (h *Handler) GetReadiness(ctx gorp.Context) {
	res, err := h.svc.GetReadiness(ctx.Context(), ctx.Param("id"), ctx.Query("stage"))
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

func (h *Handler) CreateArtifact(ctx gorp.Context) {
	var req struct {
		ReqID     string `json:"req_id" binding:"required"`
		Kind      string `json:"kind" binding:"required"`
		Stage     string `json:"stage"`
		Title     string `json:"title" binding:"required"`
		OwnerRole string `json:"owner_role"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	actorID := ""
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
	}
	art, err := h.svc.CreateArtifact(ctx.Context(), req.ReqID, req.Kind, req.Stage, req.Title, req.OwnerRole, actorID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, art)
}

func (h *Handler) ManageDependency(ctx gorp.Context) {
	var req struct {
		ToArtifactID string `json:"to_artifact_id" binding:"required"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	dep, err := h.svc.ManageDependency(ctx.Context(), ctx.Param("id"), req.ToArtifactID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, dep)
}

func (h *Handler) ListDependencies(ctx gorp.Context) {
	deps, stale, err := h.svc.ListDependencies(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"dependencies": deps, "stale": stale})
}

func (h *Handler) MaterializeContextPack(ctx gorp.Context) {
	var req struct {
		Stage   string   `json:"stage" binding:"required"`
		Include []string `json:"include"`
		Exclude []string `json:"exclude"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	actorID := "u:unknown"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
	}
	pack, err := h.svc.MaterializeContextPack(ctx.Context(), ctx.Param("id"), req.Stage, actorID, req.Include, req.Exclude)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, pack)
}

func (h *Handler) SubmitReview(ctx gorp.Context) {
	var req struct {
		Verdict  string          `json:"verdict" binding:"required"`
		Summary  string          `json:"summary"`
		Comments []ReviewComment `json:"comments"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	reviewerID, reviewerRole := "u:unknown", "product"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		reviewerID = fmt.Sprintf("u:%d", claims.SubjectID)
		if len(claims.Roles) > 0 {
			reviewerRole = claims.Roles[0]
		}
	}
	rev, err := h.svc.SubmitReview(ctx.Context(), ctx.Param("id"), reviewerID, reviewerRole, "human", req.Verdict, req.Summary, req.Comments)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, rev)
}

func (h *Handler) ListReviews(ctx gorp.Context) {
	revs, comments, err := h.svc.ListReviews(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"reviews": revs, "comments": comments})
}

func (h *Handler) UpsertImplTasks(ctx gorp.Context) {
	var req struct {
		ArtifactID string     `json:"artifact_id"`
		Tasks      []ImplTask `json:"tasks" binding:"required"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	saved, err := h.svc.UpsertImplTasks(ctx.Context(), ctx.Param("id"), req.ArtifactID, req.Tasks)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": saved})
}

func (h *Handler) ListImplTasks(ctx gorp.Context) {
	tasks, uncovered, err := h.svc.ListImplTasksWithCoverage(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"tasks": tasks, "uncovered_change_points": uncovered})
}

func (h *Handler) SyncImplTasksToWorkItems(ctx gorp.Context) {
	actorID := "dev"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
	}
	res, err := h.svc.SyncImplTasksToWorkItems(ctx.Context(), ctx.Param("id"), actorID)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) RunAIPlanStream(ctx gorp.Context) {
	reqID := ctx.Param("id")
	ctx.SetHeader("Cache-Control", "no-cache")
	ctx.SetHeader("Connection", "keep-alive")
	ctx.SetHeader("X-Accel-Buffering", "no")

	_ = ctx.Stream("text/event-stream; charset=utf-8", func(w gorp.StreamWriter) error {
		send := func(ev PlanProgressEvent) {
			b, err := json.Marshal(ev)
			if err != nil {
				return
			}
			_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
			_ = w.Flush()
		}
		res, err := h.svc.RunAIPlanStream(ctx.Context(), reqID, send)
		if err != nil {
			send(PlanProgressEvent{Stage: "error", Message: err.Error()})
			return nil
		}
		send(PlanProgressEvent{Stage: "done", Message: "垂直切片计划已生成并落库", Result: res})
		return nil
	})
}

func (h *Handler) CreateChangeRequest(ctx gorp.Context) {
	var req struct {
		OriginReq   string `json:"origin_req"`
		Reason      string `json:"reason" binding:"required"`
		BaselineRef string `json:"baseline_ref"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	cr, err := h.svc.CreateChangeRequest(ctx.Context(), ctx.Param("id"), req.OriginReq, req.Reason, req.BaselineRef)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, cr)
}

func (h *Handler) ListChangeRequests(ctx gorp.Context) {
	list, err := h.svc.ListChangeRequests(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) AcceptChangeRequest(ctx gorp.Context) {
	actorID := "u:unknown"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
	}
	cr, err := h.svc.AcceptChangeRequest(ctx.Context(), ctx.Param("cr_id"), actorID, "human")
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, cr)
}

func (h *Handler) ListWorkItems(ctx gorp.Context) {
	list, err := h.svc.ListWorkItems(ctx.Context(), ctx.Query("req_id"), ctx.Query("assignee_id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) WorkItemAction(ctx gorp.Context) {
	var in WorkItemActionInput
	if err := ctx.Bind(&in); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	actorID, actorRole := "u:unknown", "dev"
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		actorID = fmt.Sprintf("u:%d", claims.SubjectID)
		if len(claims.Roles) > 0 {
			actorRole = claims.Roles[0]
		}
	}
	res, err := h.svc.WorkItemAction(ctx.Context(), in, actorID, actorRole)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) ListACCoverage(ctx gorp.Context) {
	cov, err := h.svc.ListACCoverage(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	reviews, _ := h.svc.ListCodeAnchoredReviews(ctx.Context(), ctx.Param("id"))
	httpx.Success(ctx, map[string]any{
		"ac_coverage":  cov,
		"code_reviews": reviews,
	})
}

func (h *Handler) ExportOfflineHTML(ctx gorp.Context) {
	htmlDoc, err := h.svc.ExportOfflineHTML(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"html": htmlDoc})
}
