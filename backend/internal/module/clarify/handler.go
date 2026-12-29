package clarify

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/wire"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/model"
	pkgerr "github.com/ngq/admin-platform/internal/pkg/errors"
	gorp "github.com/ngq/gorp"
	"github.com/ngq/gorp/framework/httpx"
)

// ProviderSet 导出 clarify 业务域 Wire 依赖集合。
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
	httpx.Success(ctx, map[string]any{"module": "clarify", "status": "ready"})
}

func (h *Handler) ListReqs(ctx gorp.Context) {
	list, err := h.svc.ListReqs(ctx.Context(), ctx.Query("workspace_id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) CreateReq(ctx gorp.Context) {
	var req struct {
		WorkspaceID string `json:"workspace_id" binding:"required"`
		Key         string `json:"key" binding:"required"`
		Title       string `json:"title" binding:"required"`
		RiskLevel   string `json:"risk_level"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	r, err := h.svc.CreateReq(ctx.Context(), req.WorkspaceID, req.Key, req.Title, req.RiskLevel)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, r)
}

func (h *Handler) GetReq(ctx gorp.Context) {
	r, err := h.svc.GetReqDetail(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, r)
}

func (h *Handler) UpdateReq(ctx gorp.Context) {
	var req struct {
		Key       string `json:"key"`
		Title     string `json:"title" binding:"required"`
		RiskLevel string `json:"risk_level"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	r, err := h.svc.UpdateReq(ctx.Context(), ctx.Param("id"), req.Key, req.Title, req.RiskLevel)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, r)
}

func (h *Handler) DeleteReq(ctx gorp.Context) {
	if err := h.svc.DeleteReq(ctx.Context(), ctx.Param("id")); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"deleted": true, "archived": true})
}

func (h *Handler) ApplyClarifications(ctx gorp.Context) {
	var req struct {
		UseAI bool `json:"use_ai"`
	}
	_ = ctx.Bind(&req)
	actorID := "pm"
	if v, ok := ctx.Get("username"); ok {
		actorID = fmt.Sprint(v)
	}
	res, err := h.svc.ApplyClarificationsToSpec(ctx.Context(), ctx.Param("id"), actorID, req.UseAI)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) UpdateReqTarget(ctx gorp.Context) {
	var req struct {
		TargetRepoID string `json:"target_repo_id"`
		TargetBranch string `json:"target_branch"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	r, err := h.svc.UpdateReqTarget(ctx.Context(), ctx.Param("id"), req.TargetRepoID, req.TargetBranch)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, r)
}

func (h *Handler) RunAIAudit(ctx gorp.Context) {
	var req struct {
		RepoID   string `json:"repo_id"`
		Branch   string `json:"branch"`
		MaxTurns int    `json:"max_turns"`
	}
	_ = ctx.Bind(&req)
	res, err := h.svc.RunAIAudit(ctx.Context(), AIAuditInput{
		ReqID:    ctx.Param("id"),
		RepoID:   req.RepoID,
		Branch:   req.Branch,
		MaxTurns: req.MaxTurns,
	})
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) RunAIAuditStream(ctx gorp.Context) {
	var req struct {
		RepoID   string `json:"repo_id"`
		Branch   string `json:"branch"`
		MaxTurns int    `json:"max_turns"`
	}
	_ = ctx.Bind(&req)
	input := AIAuditInput{
		ReqID:    ctx.Param("id"),
		RepoID:   req.RepoID,
		Branch:   req.Branch,
		MaxTurns: req.MaxTurns,
	}

	ctx.SetHeader("Cache-Control", "no-cache")
	ctx.SetHeader("Connection", "keep-alive")
	ctx.SetHeader("X-Accel-Buffering", "no")

	_ = ctx.Stream("text/event-stream; charset=utf-8", func(w gorp.StreamWriter) error {
		send := func(ev AuditProgressEvent) {
			b, err := json.Marshal(ev)
			if err != nil {
				return
			}
			_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
			_ = w.Flush()
		}
		res, err := h.svc.RunAIAuditStream(ctx.Context(), input, send)
		if err != nil {
			send(AuditProgressEvent{Stage: "error", Message: err.Error()})
			return nil
		}
		send(AuditProgressEvent{Stage: "done", Message: "AI 审阅完成并已写入澄清工作台", Result: res})
		return nil
	})
}

func (h *Handler) ListEntries(ctx gorp.Context) {
	list, err := h.svc.ListEntryStates(
		ctx.Context(),
		ctx.Param("id"),
		ctx.Query("group_key"),
		ctx.Query("severity"),
		ctx.Query("state"),
	)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) ListResolutions(ctx gorp.Context) {
	list, err := h.svc.ListResolutions(ctx.Context(), ctx.Param("entry_id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) ResolveAdd(ctx gorp.Context) {
	var in ResolveInput
	if err := ctx.Bind(&in); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	in.EntryID = ctx.Param("entry_id")
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		in.ActorID = fmt.Sprintf("u:%d", claims.SubjectID)
		if len(claims.Roles) > 0 && in.ActorRole == "" {
			in.ActorRole = claims.Roles[0]
		}
	}
	res, err := h.svc.ResolveAdd(ctx.Context(), in)
	if err != nil {
		var conflict *ConflictDetail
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
	httpx.Success(ctx, res)
}

func (h *Handler) ListAssumptions(ctx gorp.Context) {
	list, err := h.svc.ListAssumptions(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) UpdateAssumptionStatus(ctx gorp.Context) {
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	if err := h.svc.UpdateAssumptionStatus(ctx.Context(), ctx.Param("assumption_id"), req.Status); err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"updated": true})
}

func (h *Handler) ListChangePoints(ctx gorp.Context) {
	list, err := h.svc.ListChangePoints(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) BatchUpsert(ctx gorp.Context) {
	var in BatchUpsertInput
	if err := ctx.Bind(&in); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	in.ReqID = ctx.Param("id")
	res, err := h.svc.BatchUpsert(ctx.Context(), in)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func actorIDFromContext(ctx gorp.Context) string {
	if id, ok := middleware.GetPATIdentity(ctx); ok && id != nil {
		if id.UserID > 0 {
			return fmt.Sprintf("u:%d", id.UserID)
		}
		if s := strings.TrimSpace(id.Username); s != "" {
			return s
		}
	}
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		return fmt.Sprintf("u:%d", claims.SubjectID)
	}
	if v, ok := ctx.Get("username"); ok {
		if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
			return s
		}
	}
	return ""
}

func actorMetaFromContext(ctx gorp.Context) (actorID, actorRole, actorKind string) {
	actorKind = "human"
	if id, ok := middleware.GetPATIdentity(ctx); ok && id != nil {
		if id.UserID > 0 {
			actorID = fmt.Sprintf("u:%d", id.UserID)
		} else {
			actorID = strings.TrimSpace(id.Username)
		}
		if len(id.Roles) > 0 {
			actorRole = id.Roles[0]
		}
		if k := strings.TrimSpace(id.ActorKind); k != "" {
			actorKind = k
		}
	}
	if claims, ok := gorp.ClaimsFromContext(ctx); ok && claims != nil {
		if actorID == "" {
			actorID = fmt.Sprintf("u:%d", claims.SubjectID)
		}
		if actorRole == "" && len(claims.Roles) > 0 {
			actorRole = claims.Roles[0]
		}
	}
	if actorID == "" {
		actorID = actorIDFromContext(ctx)
	}
	if v, ok := ctx.Get("actor_kind"); ok && actorKind == "human" {
		if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
			actorKind = s
		}
	}
	if actorRole == "" {
		actorRole = "product"
	}
	return actorID, actorRole, actorKind
}

func (h *Handler) ListVerifications(ctx gorp.Context) {
	list, err := h.svc.ListVerifications(
		ctx.Context(),
		ctx.Param("id"),
		ctx.Query("status"),
		ctx.Query("owner_role"),
		ctx.Query("due_stage"),
	)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) BatchUpsertVerifications(ctx gorp.Context) {
	var req struct {
		Items []model.VerificationItem `json:"items"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	res, err := h.svc.BatchUpsertVerifications(ctx.Context(), ctx.Param("id"), req.Items)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) ResolveVerification(ctx gorp.Context) {
	var req struct {
		Status   string `json:"status" binding:"required"`
		Result   string `json:"result"`
		Evidence string `json:"evidence"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	item, err := h.svc.ResolveVerification(
		ctx.Context(),
		ctx.Param("item_id"),
		req.Status,
		req.Result,
		req.Evidence,
		actorIDFromContext(ctx),
	)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, item)
}

func (h *Handler) EscalateVerification(ctx gorp.Context) {
	var req struct {
		GroupKey string `json:"group_key"`
		Severity string `json:"severity"`
		Title    string `json:"title"`
		BodyMD   string `json:"body_md"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	res, err := h.svc.EscalateVerification(
		ctx.Context(),
		ctx.Param("item_id"),
		req.GroupKey,
		req.Severity,
		req.Title,
		req.BodyMD,
		actorIDFromContext(ctx),
	)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) ListSourceCoverage(ctx gorp.Context) {
	list, err := h.svc.ListSourceCoverage(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) BatchUpsertSourceCoverage(ctx gorp.Context) {
	var req struct {
		Items []model.SourceCoverage `json:"items"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	res, err := h.svc.BatchUpsertSourceCoverage(ctx.Context(), ctx.Param("id"), req.Items)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) PreviewReaudit(ctx gorp.Context) {
	res, err := h.svc.PreviewReaudit(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) ListReviewBatches(ctx gorp.Context) {
	list, err := h.svc.ListReviewBatches(ctx.Context(), ctx.Param("id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": list})
}

func (h *Handler) GetReviewBatch(ctx gorp.Context) {
	detail, err := h.svc.GetReviewBatch(ctx.Context(), ctx.Param("batch_id"))
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, detail)
}

func (h *Handler) SaveReviewBatch(ctx gorp.Context) {
	var in SaveReviewBatchInput
	if err := ctx.Bind(&in); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	actorID, _, actorKind := actorMetaFromContext(ctx)
	res, err := h.svc.SaveReviewBatch(ctx.Context(), ctx.Param("id"), in, actorID, actorKind)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}

func (h *Handler) MergeReviewBatch(ctx gorp.Context) {
	var req struct {
		CandidateIDs   []string `json:"candidate_ids"`
		IdempotencyKey string   `json:"idempotency_key"`
	}
	if err := ctx.Bind(&req); err != nil {
		httpx.Error(ctx, pkgerr.BadRequest("请求参数错误"))
		return
	}
	actorID, actorRole, actorKind := actorMetaFromContext(ctx)
	res, err := h.svc.MergeReviewBatch(ctx.Context(), ctx.Param("batch_id"), req.CandidateIDs, req.IdempotencyKey, actorID, actorRole, actorKind)
	if err != nil {
		httpx.Error(ctx, err)
		return
	}
	httpx.Success(ctx, res)
}
