package clarify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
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
	Action       string          `json:"action"` // resolved|reopened|ack_reply|comment|applied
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
	ReqID        string        `json:"req_id"`
	Groundings   []Grounding   `json:"groundings,omitempty"`
	ChangePoints []ChangePoint `json:"change_points,omitempty"`
	Entries      []model.Entry `json:"entries,omitempty"`
	Questions    []Question    `json:"questions,omitempty"`
	Assumptions  []Assumption  `json:"assumptions,omitempty"`
	Decisions    []Decision    `json:"decisions,omitempty"`
}

type BatchUpsertResult struct {
	OKCount     int               `json:"ok_count"`
	FailedCount int               `json:"failed_count"`
	Results     []BatchItemResult `json:"results"`
}

type Service struct {
	store *Store
}

func NewService(store *Store) *Service {
	return &Service{store: store}
}

func (s *Service) CreateReq(ctx context.Context, workspaceID, key, title string) (*model.Req, error) {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(key) == "" || strings.TrimSpace(title) == "" {
		return nil, errors.BadRequest("workspace_id、key、title 不能为空")
	}
	return s.store.CreateReq(ctx, workspaceID, key, title)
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

	// 3. resolved / reopened 分支（强制校验两级基线令牌 base_rev + base_hash）
	if action != "resolved" && action != "reopened" {
		return nil, errors.BadRequest("无效的 action（支持 resolved|reopened|ack_reply|comment|applied）")
	}
	if strings.TrimSpace(in.Conclusion) == "" {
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
		Conclusion: strings.TrimSpace(in.Conclusion),
		Evidence:   strings.TrimSpace(in.Evidence),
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

	for i := range in.Groundings {
		g := in.Groundings[i]
		g.ReqID = in.ReqID
		saved, err := s.store.UpsertGrounding(ctx, &g)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record("grounding:"+g.RepoID+"@"+g.CommitSHA, id, err)
	}
	for i := range in.ChangePoints {
		cp := in.ChangePoints[i]
		cp.ReqID = in.ReqID
		saved, err := s.store.UpsertChangePoint(ctx, &cp)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record("change_point:"+cp.Code, id, err)
	}
	for i := range in.Entries {
		e := in.Entries[i]
		e.ReqID = in.ReqID
		saved, err := s.store.UpsertEntry(ctx, &e)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record("entry:"+e.Code, id, err)
	}
	for i := range in.Questions {
		q := in.Questions[i]
		q.ReqID = in.ReqID
		saved, err := s.store.UpsertQuestion(ctx, &q)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record("question:"+q.Code, id, err)
	}
	for i := range in.Assumptions {
		a := in.Assumptions[i]
		a.ReqID = in.ReqID
		saved, err := s.store.UpsertAssumption(ctx, &a)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record("assumption:"+a.ID, id, err)
	}
	for i := range in.Decisions {
		d := in.Decisions[i]
		d.ReqID = in.ReqID
		saved, err := s.store.UpsertDecision(ctx, &d)
		id := ""
		if saved != nil {
			id = saved.ID
		}
		record("decision:"+d.Code, id, err)
	}
	return out, nil
}

func defaultRole(r string) string {
	if strings.TrimSpace(r) == "" {
		return "product"
	}
	return strings.TrimSpace(r)
}
