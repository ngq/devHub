package clarify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/qualitylint"
)

// ConflictDetail 用于 409 并发冲突时返回最新版数据，支撑前端保留草稿与并排合并。
type ConflictDetail struct {
	Reason           string         `json:"reason"` // stale_clarification|stale_item|invalid_receipt_state
	Message          string         `json:"message"`
	CurrentEntry     *EntryStateRow `json:"current_entry,omitempty"`
	LatestResolution *Resolution    `json:"latest_resolution,omitempty"`
}

func (e *ConflictDetail) Error() string { return e.Message }

// ResolveInput 统一澄清结论、追问评论、已答复确认与已合入回执的写入入参。
type ResolveInput struct {
	ReqID        string          `json:"req_id"`
	EntryID      string          `json:"entry_id"`
	QuestionID   *string         `json:"question_id,omitempty"`
	Action       string          `json:"action"` // resolved|reopened|dismissed|ack_reply|comment|applied
	Conclusion   string          `json:"conclusion"`
	Evidence     string          `json:"evidence"`
	SourceRefs   json.RawMessage `json:"source_refs"`
	ActorID      string          `json:"actor_id"`
	ActorRole    string          `json:"actor_role"`
	BaseRev      *int            `json:"base_rev,omitempty"`
	BaseHash     string          `json:"base_hash,omitempty"`
	ResolutionID string          `json:"resolution_id,omitempty"` // action=applied 时强制校验最新澄清 ID
	Note         string          `json:"note,omitempty"`
}

// BatchItemResult 遵循「批量部分失败不压成单布尔」约定。
type BatchItemResult struct {
	Target    string `json:"target"`
	OK        bool   `json:"ok"`
	ID        string `json:"id,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	Message   string `json:"message,omitempty"`
}

// BatchUpsertInput 对应 MCP clarify_upsert 原子/分项写入。
type BatchUpsertInput struct {
	ReqID          string        `json:"req_id"`
	IdempotencyKey string        `json:"idempotency_key,omitempty"`
	Groundings     []Grounding   `json:"groundings,omitempty"`
	ChangePoints   []ChangePoint `json:"change_points,omitempty"`
	Entries        []model.Entry `json:"entries,omitempty"`
	Questions      []Question    `json:"questions,omitempty"`
	Assumptions    []Assumption  `json:"assumptions,omitempty"`
	Decisions      []Decision    `json:"decisions,omitempty"`
}

type BatchUpsertResult struct {
	OKCount         int                   `json:"ok_count"`
	FailedCount     int                   `json:"failed_count"`
	Results         []BatchItemResult     `json:"results"`
	QualityWarnings []qualitylint.Warning `json:"quality_warnings,omitempty"`
}

type Service struct {
	store *Store
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

func normalizeRiskLevel(level string, defaultStandard bool) (string, error) {
	v := strings.ToLower(strings.TrimSpace(level))
	if v == "" {
		if defaultStandard {
			return model.RiskStandard, nil
		}
		return "", nil
	}
	switch v {
	case model.RiskLight, model.RiskStandard, model.RiskStrict:
		return v, nil
	default:
		return "", errors.BadRequest(fmt.Sprintf("risk_level 必须为 light|standard|strict（当前为 %q）", level))
	}
}

func (s *Service) CreateReq(ctx context.Context, workspaceID, key, title string, riskLevel ...string) (*model.Req, error) {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(key) == "" || strings.TrimSpace(title) == "" {
		return nil, errors.BadRequest("workspace_id、key、title 不能为空")
	}
	rawLevel := ""
	if len(riskLevel) > 0 {
		rawLevel = riskLevel[0]
	}
	rl, err := normalizeRiskLevel(rawLevel, true)
	if err != nil {
		return nil, err
	}
	return s.store.CreateReq(ctx, workspaceID, key, title, rl)
}

func (s *Service) ListReqs(ctx context.Context, workspaceID string) ([]ReqSummaryRow, error) {
	return s.store.ListReqs(ctx, workspaceID)
}

func (s *Service) GetReq(ctx context.Context, reqID string) (*model.Req, error) {
	return s.store.GetReq(ctx, reqID)
}

func (s *Service) ListEntryStates(ctx context.Context, reqID, groupKey, severity, state string) ([]EntryStateRow, error) {
	return s.store.ListEntryStates(ctx, reqID, groupKey, severity, state)
}

func (s *Service) ListResolutions(ctx context.Context, entryID string) ([]Resolution, error) {
	return s.store.ListResolutions(ctx, entryID)
}

func (s *Service) ListChangePoints(ctx context.Context, reqID string) ([]ChangePoint, error) {
	return s.store.ListChangePoints(ctx, reqID)
}

func (s *Service) ListQuestions(ctx context.Context, reqID string) ([]Question, error) {
	return s.store.ListQuestions(ctx, reqID)
}

func (s *Service) ListAssumptions(ctx context.Context, reqID string) ([]Assumption, error) {
	return s.store.ListAssumptions(ctx, reqID)
}

func (s *Service) UpdateAssumptionStatus(ctx context.Context, id, status string) error {
	switch status {
	case "open", "accepted", "overridden", "rejected":
		return s.store.UpdateAssumptionStatus(ctx, id, status)
	default:
		return errors.BadRequest("无效的假设状态")
	}
}

func (s *Service) ListDecisions(ctx context.Context, reqID string) ([]Decision, error) {
	return s.store.ListDecisions(ctx, reqID)
}

// ResolveAdd 执行带两级基线令牌并发保护的澄清结论/追问/回执写入。
func (s *Service) ResolveAdd(ctx context.Context, in ResolveInput) (any, error) {
	if strings.TrimSpace(in.EntryID) == "" {
		return nil, errors.BadRequest("entry_id 不能为空")
	}
	action := strings.TrimSpace(in.Action)
	if action == "" {
		action = "resolved"
	}

	cur, err := s.store.GetEntryState(ctx, in.EntryID)
	if err != nil {
		return nil, err
	}
	if in.ReqID == "" {
		in.ReqID = cur.ReqID
	}
	latestRes, _ := s.store.LatestResolution(ctx, in.EntryID)

	// 1. applied 回执分支（借鉴 spec-clarify apply.md 纪律）
	if action == "applied" {
		if cur.State != "clarified" {
			return nil, &ConflictDetail{
				Reason:           "stale_item",
				Message:          fmt.Sprintf("条目当前状态为 %s，仅 clarified 条目可标记已合入基线", cur.State),
				CurrentEntry:     cur,
				LatestResolution: latestRes,
			}
		}
		if cur.AwaitingReply {
			return nil, &ConflictDetail{
				Reason:           "awaiting_reply",
				Message:          "该条目存在未回复追问，禁止静默标记已合入基线",
				CurrentEntry:     cur,
				LatestResolution: latestRes,
			}
		}
		if latestRes == nil || (in.ResolutionID != "" && in.ResolutionID != latestRes.ID) {
			return nil, &ConflictDetail{
				Reason:           "stale_clarification",
				Message:          "期间已产生更新的澄清结论，请核对最新版后再标记回执",
				CurrentEntry:     cur,
				LatestResolution: latestRes,
			}
		}
		return s.store.AppendEntryReceipt(ctx, &EntryReceipt{
			ReqID:        cur.ReqID,
			EntryID:      cur.EntryID,
			ResolutionID: latestRes.ID,
			Action:       "applied",
			ActorID:      in.ActorID,
			Note:         in.Note,
		})
	}

	// 2. comment / ack_reply 分支（驱动 awaiting_reply 派生，不改条目结论）
	if action == "comment" || action == "ack_reply" {
		if action == "comment" && strings.TrimSpace(in.Conclusion) == "" {
			return nil, errors.BadRequest("评论内容不能为空")
		}
		conclusion := in.Conclusion
		if action == "ack_reply" && strings.TrimSpace(conclusion) == "" {
			conclusion = "已答复（原结论不变）"
		}
		entryID := cur.EntryID
		res := &Resolution{
			ReqID:      cur.ReqID,
			EntryID:    &entryID,
			QuestionID: in.QuestionID,
			Conclusion: conclusion,
			Evidence:   in.Evidence,
			SourceRefs: in.SourceRefs,
			ResolvedBy: in.ActorID,
			ActorRole:  defaultRole(in.ActorRole),
			Action:     action,
		}
		if err := s.store.AppendResolutionAndBumpRev(ctx, res, ""); err != nil {
			return nil, errors.InternalError(fmt.Sprintf("写入记录失败: %v", err))
		}
		return res, nil
	}

	// 3. resolved / reopened / dismissed 分支（强制校验两级基线令牌 base_rev + base_hash）
	if action != "resolved" && action != "reopened" && action != "dismissed" {
		return nil, errors.BadRequest("无效的 action（支持 resolved|reopened|dismissed|ack_reply|comment|applied）")
	}
	trimmedConclusion := strings.TrimSpace(in.Conclusion)
	trimmedEvidence := strings.TrimSpace(in.Evidence)
	if action == "dismissed" {
		if trimmedConclusion == "" && trimmedEvidence == "" {
			return nil, errors.BadRequest("撤回条目必须填写原因或依据（conclusion 或 evidence 不能为空）")
		}
		if trimmedConclusion == "" {
			trimmedConclusion = trimmedEvidence
		}
	} else if trimmedConclusion == "" {
		return nil, errors.BadRequest("澄清结论不能为空")
	}
	if in.BaseRev != nil && *in.BaseRev != cur.Rev {
		return nil, &ConflictDetail{
			Reason:           "stale_clarification",
			Message:          fmt.Sprintf("期间已有更新（当前版本 rev=%d，你的基线 rev=%d），请查看最新版并合并草稿", cur.Rev, *in.BaseRev),
			CurrentEntry:     cur,
			LatestResolution: latestRes,
		}
	}
	if in.BaseHash != "" && in.BaseHash != cur.CurrentHash {
		return nil, &ConflictDetail{
			Reason:           "stale_item",
			Message:          "被澄清的条目原文已变动，请基于最新原文重新确认",
			CurrentEntry:     cur,
			LatestResolution: latestRes,
		}
	}

	entryID := cur.EntryID
	var supersedes *string
	if latestRes != nil {
		supersedes = &latestRes.ID
	}
	baseRev := cur.Rev
	res := &Resolution{
		ReqID:      cur.ReqID,
		EntryID:    &entryID,
		QuestionID: in.QuestionID,
		Conclusion: trimmedConclusion,
		Evidence:   trimmedEvidence,
		SourceRefs: in.SourceRefs,
		ResolvedBy: in.ActorID,
		ActorRole:  defaultRole(in.ActorRole),
		BaseRev:    &baseRev,
		BaseHash:   cur.CurrentHash,
		Supersedes: supersedes,
		Action:     action,
	}
	if err := s.store.AppendResolutionAndBumpRev(ctx, res, cur.EntryID); err != nil {
		return nil, errors.InternalError(fmt.Sprintf("写入澄清结论失败: %v", err))
	}
	return res, nil
}

// BatchUpsert 供 MCP clarify_upsert 一次性批量写入澄清期对象，逐项返回结果。
func (s *Service) BatchUpsert(ctx context.Context, in BatchUpsertInput) (*BatchUpsertResult, error) {
	if strings.TrimSpace(in.ReqID) == "" {
		return nil, errors.BadRequest("req_id 不能为空")
	}
	if _, err := s.store.GetReq(ctx, in.ReqID); err != nil {
		return nil, err
	}
	idempKey := strings.TrimSpace(in.IdempotencyKey)
	if idempKey != "" {
		if rcpt, err := s.store.GetIdempotencyReceipt(ctx, in.ReqID, "clarify_upsert", idempKey); err == nil && rcpt != nil {
			var cached BatchUpsertResult
			if uErr := json.Unmarshal(rcpt.ResponseJSON, &cached); uErr == nil {
				return &cached, nil
			}
		}
	}
	out := &BatchUpsertResult{Results: make([]BatchItemResult, 0)}
	record := func(target, id string, err error) {
		if err != nil {
			out.FailedCount++
			out.Results = append(out.Results, BatchItemResult{Target: target, OK: false, ErrorCode: "UPSERT_FAILED", Message: err.Error()})
		} else {
			out.OKCount++
			out.Results = append(out.Results, BatchItemResult{Target: target, OK: true, ID: id})
		}
	}
	recordConflict := func(target, id, msg string) {
		out.FailedCount++
		out.Results = append(out.Results, BatchItemResult{Target: target, OK: false, ID: id, ErrorCode: "REV_CONFLICT", Message: msg})
	}

	for i := range in.Groundings {
		g := in.Groundings[i]
		g.ReqID = in.ReqID
		target := "grounding:" + g.RepoID + "@" + g.CommitSHA
		if strings.TrimSpace(g.RepoID) == "" || strings.TrimSpace(g.CommitSHA) == "" {
			record(target, "", errors.BadRequest("groundings 必须提供非空的 repo_id 与 commit_sha"))
			continue
		}
		saved, err := s.store.UpsertGrounding(ctx, &g)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record(target, id, err)
	}
	for i := range in.ChangePoints {
		cp := in.ChangePoints[i]
		cp.ReqID = in.ReqID
		cp.Code = strings.TrimSpace(cp.Code)
		cp.Type = strings.ToLower(strings.TrimSpace(cp.Type))
		target := "change_point:" + cp.Code
		if cp.Code == "" {
			record(fmt.Sprintf("change_point[%d]", i), "", errors.BadRequest("change_points.code 不能为空"))
			continue
		}
		if cp.Type != "reuse" && cp.Type != "modify" && cp.Type != "conflict" && cp.Type != "add" {
			record(target, "", errors.BadRequest(fmt.Sprintf("change_points.type 必填且必须为 reuse|modify|conflict|add（当前为 %q）", cp.Type)))
			continue
		}
		if strings.TrimSpace(cp.ReqText) == "" && strings.TrimSpace(cp.Gap) == "" {
			record(target, "", errors.BadRequest("change_points.req_text（或 gap）不能为空"))
			continue
		}
		saved, err := s.store.UpsertChangePoint(ctx, &cp)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record(target, id, err)
	}
	for i := range in.Entries {
		e := in.Entries[i]
		e.ReqID = in.ReqID
		e.ID = strings.TrimSpace(e.ID)
		e.Code = strings.TrimSpace(e.Code)
		e.Title = strings.TrimSpace(e.Title)
		e.BodyMD = strings.TrimSpace(e.BodyMD)
		e.GroupKey = strings.TrimSpace(e.GroupKey)
		e.Severity = strings.ToLower(strings.TrimSpace(e.Severity))
		target := "entry:" + e.Code
		if e.Code == "" && e.ID != "" {
			target = "entry:" + e.ID
		}
		if e.Code == "" && e.ID == "" {
			record(fmt.Sprintf("entry[%d]", i), "", errors.BadRequest("entries.code 不能为空"))
			continue
		}
		if e.Title == "" {
			record(target, "", errors.BadRequest("entries.title 不能为空"))
			continue
		}
		if e.BodyMD == "" {
			record(target, "", errors.BadRequest("entries.body_md 不能为空"))
			continue
		}
		if e.Severity != "" && e.Severity != "blocking" && e.Severity != "high" && e.Severity != "medium" && e.Severity != "low" {
			record(target, "", errors.BadRequest(fmt.Sprintf("entries.severity 必须为 blocking|high|medium|low（当前为 %q）", e.Severity)))
			continue
		}
		if e.ID != "" && e.Rev > 0 {
			existing, getErr := s.store.GetEntry(ctx, e.ID)
			if getErr == nil && existing != nil && existing.ReqID == in.ReqID && existing.Rev != e.Rev {
				recordConflict(target, existing.ID, fmt.Sprintf("条目版本冲突（期望 rev=%d，当前 rev=%d），禁止静默覆盖", e.Rev, existing.Rev))
				continue
			}
		}
		saved, err := s.store.UpsertEntry(ctx, &e)
		id := ""
		if saved != nil {
			id = saved.ID
			out.QualityWarnings = append(out.QualityWarnings, qualitylint.LintEntry(*saved)...)
		}
		record(target, id, err)
	}
	for i := range in.Questions {
		q := in.Questions[i]
		q.ReqID = in.ReqID
		q.Code = strings.TrimSpace(q.Code)
		q.Text = strings.TrimSpace(q.Text)
		target := "question:" + q.Code
		if q.Code == "" || q.Text == "" {
			record(fmt.Sprintf("question[%d]", i), "", errors.BadRequest("questions.code 与 questions.text 均不能为空"))
			continue
		}
		saved, err := s.store.UpsertQuestion(ctx, &q)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record(target, id, err)
	}
	for i := range in.Assumptions {
		a := in.Assumptions[i]
		a.ReqID = in.ReqID
		a.Decision = strings.TrimSpace(a.Decision)
		a.TriggerCond = strings.TrimSpace(a.TriggerCond)
		if a.Decision == "" {
			record(fmt.Sprintf("assumption[%d]", i), "", errors.BadRequest("assumptions.decision 不能为空（请使用 decision 字段，而非 statement）"))
			continue
		}
		saved, err := s.store.UpsertAssumption(ctx, &a)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record("assumption:"+id, id, err)
	}
	for i := range in.Decisions {
		d := in.Decisions[i]
		d.ReqID = in.ReqID
		d.Code = strings.TrimSpace(d.Code)
		d.Statement = strings.TrimSpace(d.Statement)
		target := "decision:" + d.Code
		if d.Code == "" || d.Statement == "" {
			record(fmt.Sprintf("decision[%d]", i), "", errors.BadRequest("decisions.code 与 decisions.statement 均不能为空"))
			continue
		}
		saved, err := s.store.UpsertDecision(ctx, &d)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record(target, id, err)
	}
	if idempKey != "" {
		_ = s.store.SaveIdempotencyReceipt(ctx, in.ReqID, "clarify_upsert", idempKey, "", out)
	}
	return out, nil
}

func defaultRole(r string) string {
	if strings.TrimSpace(r) == "" {
		return "product"
	}
	return strings.TrimSpace(r)
}
