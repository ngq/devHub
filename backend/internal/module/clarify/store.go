package clarify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Grounding struct {
	ID        string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID     string          `gorm:"column:req_id;not null" json:"req_id"`
	RepoID    string          `gorm:"column:repo_id;not null" json:"repo_id"`
	CommitSHA string          `gorm:"column:commit_sha;not null" json:"commit_sha"`
	ReadFiles json.RawMessage `gorm:"column:read_files;type:jsonb" json:"read_files"`
	Symbols   json.RawMessage `gorm:"column:symbols;type:jsonb" json:"symbols"`
	CreatedAt time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (Grounding) TableName() string { return "dh_grounding" }

type ChangePoint struct {
	ID          string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string          `gorm:"column:req_id;not null" json:"req_id"`
	EntryID     *string         `gorm:"column:entry_id" json:"entry_id,omitempty"`
	Code        string          `gorm:"column:code;not null" json:"code"`
	Type        string          `gorm:"column:type;not null" json:"type"` // reuse|modify|conflict|add
	ReqText     string          `gorm:"column:req_text" json:"req_text"`
	Current     string          `gorm:"column:current_" json:"current"`
	Target      string          `gorm:"column:target" json:"target"`
	SymbolRefs  json.RawMessage `gorm:"column:symbol_refs;type:jsonb" json:"symbol_refs"`
	Gap         string          `gorm:"column:gap" json:"gap"`
	Affects     json.RawMessage `gorm:"column:affects;type:jsonb" json:"affects"`
	CostIfWrong string          `gorm:"column:cost_if_wrong;not null" json:"cost_if_wrong"`
	CreatedAt   time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (ChangePoint) TableName() string { return "dh_change_point" }

type Question struct {
	ID           string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID        string          `gorm:"column:req_id;not null" json:"req_id"`
	EntryID      *string         `gorm:"column:entry_id" json:"entry_id,omitempty"`
	Code         string          `gorm:"column:code;not null" json:"code"`
	Round        int             `gorm:"column:round;not null" json:"round"`
	Text         string          `gorm:"column:text;not null" json:"text"`
	Options      json.RawMessage `gorm:"column:options;type:jsonb" json:"options"`
	Recommended  string          `gorm:"column:recommended" json:"recommended"`
	Affects      json.RawMessage `gorm:"column:affects;type:jsonb" json:"affects"`
	Reason       string          `gorm:"column:reason" json:"reason"`
	CostIfWrong  string          `gorm:"column:cost_if_wrong;not null" json:"cost_if_wrong"`
	Blocking     bool            `gorm:"column:blocking;not null" json:"blocking"`
	DependsOn    json.RawMessage `gorm:"column:depends_on;type:jsonb" json:"depends_on"`
	AnswerStatus string          `gorm:"column:answer_status;not null" json:"answer_status"`
	Answer       string          `gorm:"column:answer" json:"answer"`
	AnswerNote   string          `gorm:"column:answer_note" json:"answer_note"`
	AnsweredBy   string          `gorm:"column:answered_by" json:"answered_by"`
	AnsweredAt   *time.Time      `gorm:"column:answered_at" json:"answered_at,omitempty"`
	CreatedAt    time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (Question) TableName() string { return "dh_question" }

type Resolution struct {
	ID         string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID      string          `gorm:"column:req_id;not null" json:"req_id"`
	EntryID    *string         `gorm:"column:entry_id" json:"entry_id,omitempty"`
	QuestionID *string         `gorm:"column:question_id" json:"question_id,omitempty"`
	Conclusion string          `gorm:"column:conclusion;not null" json:"conclusion"`
	Evidence   string          `gorm:"column:evidence" json:"evidence"`
	SourceRefs json.RawMessage `gorm:"column:source_refs;type:jsonb" json:"source_refs"`
	ResolvedBy string          `gorm:"column:resolved_by;not null" json:"resolved_by"`
	ActorRole  string          `gorm:"column:actor_role;not null" json:"actor_role"`
	BaseRev    *int            `gorm:"column:base_rev" json:"base_rev,omitempty"`
	BaseHash   string          `gorm:"column:base_hash" json:"base_hash,omitempty"`
	Supersedes *string         `gorm:"column:supersedes" json:"supersedes,omitempty"`
	Action     string          `gorm:"column:action;not null" json:"action"` // resolved|reopened|ack_reply|comment
	ResolvedAt time.Time       `gorm:"column:resolved_at" json:"resolved_at"`
}

func (Resolution) TableName() string { return "dh_resolution" }

type EntryReceipt struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	ReqID        string    `gorm:"column:req_id;not null" json:"req_id"`
	EntryID      string    `gorm:"column:entry_id;not null" json:"entry_id"`
	ResolutionID string    `gorm:"column:resolution_id;not null" json:"resolution_id"`
	Action       string    `gorm:"column:action;not null" json:"action"` // applied|reopened
	ActorID      string    `gorm:"column:actor_id;not null" json:"actor_id"`
	Note         string    `gorm:"column:note" json:"note"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
}

func (EntryReceipt) TableName() string { return "dh_entry_receipt" }

type Assumption struct {
	ID          string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string          `gorm:"column:req_id;not null" json:"req_id"`
	EntryID     *string         `gorm:"column:entry_id" json:"entry_id,omitempty"`
	Decision    string          `gorm:"column:decision;not null" json:"decision"`
	SourceRefs  json.RawMessage `gorm:"column:source_refs;type:jsonb" json:"source_refs"`
	TriggerCond string          `gorm:"column:trigger_cond" json:"trigger_cond"`
	CostIfWrong string          `gorm:"column:cost_if_wrong;not null" json:"cost_if_wrong"`
	Affects     json.RawMessage `gorm:"column:affects;type:jsonb" json:"affects"`
	Origin      string          `gorm:"column:origin;not null" json:"origin"`
	Status      string          `gorm:"column:status;not null" json:"status"`
	CreatedAt   time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (Assumption) TableName() string { return "dh_assumption" }

type Decision struct {
	ID          string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string          `gorm:"column:req_id;not null" json:"req_id"`
	EntryID     *string         `gorm:"column:entry_id" json:"entry_id,omitempty"`
	Code        string          `gorm:"column:code;not null" json:"code"`
	Statement   string          `gorm:"column:statement;not null" json:"statement"`
	Observable  bool            `gorm:"column:observable;not null" json:"observable"`
	ResolvedBy  string          `gorm:"column:resolved_by;not null" json:"resolved_by"` // human|ai_default|unresolved
	Affects     json.RawMessage `gorm:"column:affects;type:jsonb" json:"affects"`
	TriggerCond string          `gorm:"column:trigger_cond" json:"trigger_cond"`
	CostIfWrong string          `gorm:"column:cost_if_wrong;not null" json:"cost_if_wrong"`
	CreatedAt   time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (Decision) TableName() string { return "dh_decision" }

// EntryStateRow 汇总 dh_entry 与 v_entry_state 派生状态（state/awaiting_reply/applied）。
type EntryStateRow struct {
	EntryID             string    `json:"entry_id"`
	ReqID               string    `json:"req_id"`
	Code                string    `json:"code"`
	GroupKey            string    `json:"group_key"`
	Severity            string    `json:"severity"`
	Title               string    `json:"title"`
	Kind                string    `json:"kind"`
	BodyMD              string    `json:"body_md"`
	Rev                 int       `json:"rev"`
	State               string    `json:"state"` // open|clarified|stale|reopened|dismissed
	AwaitingReply       bool      `json:"awaiting_reply"`
	Applied             bool      `json:"applied"`
	LatestResolutionID  *string   `json:"latest_resolution_id,omitempty"`
	ResolvedAgainstHash *string   `json:"resolved_against_hash,omitempty"`
	CurrentHash         string    `json:"current_hash"`
	HasAnswer           bool      `json:"has_answer"`
	DismissedReason     string    `json:"dismissed_reason,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// ReqSummaryRow 需求列表摘要行（含残余量与轻量复审提示）。
type ReqSummaryRow struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspace_id"`
	Key            string    `json:"key"`
	Title          string    `json:"title"`
	Status         string    `json:"status"`
	CurrentStage   string    `json:"current_stage"`
	Version        string    `json:"version"`
	RiskLevel      string    `json:"risk_level"`
	ResidualCount  int64     `json:"residual_count"`
	ReauditHint    string    `json:"reaudit_hint,omitempty" gorm:"-"`
	ReauditReasons []string  `json:"reaudit_reasons,omitempty" gorm:"-"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Store struct {
	data *datainfra.Data
}

func NewStore(data *datainfra.Data) *Store {
	return &Store{data: data}
}

func newID(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
}

func ensureJSONArray(raw json.RawMessage) json.RawMessage {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return json.RawMessage(`[]`)
	}
	return raw
}

func (s *Store) CreateReq(ctx context.Context, workspaceID, key, title string, riskLevel ...string) (*model.Req, error) {
	rl := model.RiskStandard
	if len(riskLevel) > 0 && strings.TrimSpace(riskLevel[0]) != "" {
		rl = strings.ToLower(strings.TrimSpace(riskLevel[0]))
	}
	now := time.Now().UTC()
	r := &model.Req{
		ID:           newID("req"),
		WorkspaceID:  workspaceID,
		Key:          strings.TrimSpace(key),
		Title:        strings.TrimSpace(title),
		Status:       "clarifying",
		CurrentStage: model.StageClarify,
		Version:      "v0.1",
		VersionMajor: 0,
		VersionMinor: 1,
		RiskLevel:    rl,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := s.data.DB(ctx).Create(r).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("创建需求失败: %v", err))
	}
	return r, nil
}

func (s *Store) ListReqs(ctx context.Context, workspaceID string) ([]ReqSummaryRow, error) {
	var rows []ReqSummaryRow
	sql := `
		SELECT r.id, r.workspace_id, r.key, r.title, r.status, r.current_stage, r.version, r.risk_level,
		       COALESCE(vr.residual_count, 0) AS residual_count, r.updated_at
		FROM dh_req r
		LEFT JOIN v_req_residual vr ON vr.req_id = r.id
		WHERE r.archived_at IS NULL
	`
	var args []any
	if strings.TrimSpace(workspaceID) != "" {
		sql += " AND r.workspace_id = ?"
		args = append(args, workspaceID)
	}
	sql += " ORDER BY r.updated_at DESC"
	if err := s.data.DB(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询需求列表失败: %v", err))
	}
	if rows == nil {
		rows = make([]ReqSummaryRow, 0)
	}
	s.enrichReqReauditHints(ctx, rows)
	return rows, nil
}

func (s *Store) GetReq(ctx context.Context, reqID string) (*model.Req, error) {
	var r model.Req
	if err := s.data.DB(ctx).Where("id = ? AND archived_at IS NULL", reqID).First(&r).Error; err != nil {
		return nil, errors.NotFound("需求不存在")
	}
	return &r, nil
}

func (s *Store) UpsertGrounding(ctx context.Context, g *Grounding) (*Grounding, error) {
	if g.ID == "" {
		g.ID = newID("grd")
	}
	g.ReadFiles = ensureJSONArray(g.ReadFiles)
	g.Symbols = ensureJSONArray(g.Symbols)
	g.CreatedAt = time.Now().UTC()
	err := s.data.DB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "req_id"}, {Name: "repo_id"}, {Name: "commit_sha"}},
		DoUpdates: clause.AssignmentColumns([]string{"read_files", "symbols"}),
	}).Create(g).Error
	if err != nil {
		return nil, errors.InternalError(fmt.Sprintf("写入接地清单失败: %v", err))
	}
	return g, nil
}

func (s *Store) UpsertChangePoint(ctx context.Context, cp *ChangePoint) (*ChangePoint, error) {
	if cp.ID == "" && strings.TrimSpace(cp.Code) != "" {
		var existing ChangePoint
		if err := s.data.DB(ctx).Where("req_id = ? AND code = ?", cp.ReqID, cp.Code).First(&existing).Error; err == nil {
			cp.ID = existing.ID
		}
	}
	if cp.ID == "" {
		cp.ID = newID("cp")
	}
	if cp.CostIfWrong == "" {
		cp.CostIfWrong = "medium"
	}
	cp.SymbolRefs = ensureJSONArray(cp.SymbolRefs)
	cp.Affects = ensureJSONArray(cp.Affects)
	cp.CreatedAt = time.Now().UTC()
	if err := s.data.DB(ctx).Save(cp).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("写入差距表失败: %v", err))
	}
	return cp, nil
}

func (s *Store) ListChangePoints(ctx context.Context, reqID string) ([]ChangePoint, error) {
	var rows []ChangePoint
	if err := s.data.DB(ctx).Where("req_id = ?", reqID).Order("code ASC").Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询差距表失败: %v", err))
	}
	return rows, nil
}

func (s *Store) UpsertEntry(ctx context.Context, e *model.Entry) (*model.Entry, error) {
	if e.GroupKey == "" {
		e.GroupKey = "general"
	}
	if e.Severity == "" {
		e.Severity = "medium"
	}
	if e.Kind == "" {
		e.Kind = "requirement"
	}
	e.ContentHash = contenthash.DigestMarkdown(e.Title + "\n" + e.Severity + "\n" + e.BodyMD)
	e.UpdatedAt = time.Now().UTC()

	var existing model.Entry
	found := false
	if strings.TrimSpace(e.ID) != "" {
		if err := s.data.DB(ctx).Where("id = ? AND req_id = ?", e.ID, e.ReqID).First(&existing).Error; err == nil {
			found = true
		}
	}
	if !found && strings.TrimSpace(e.Code) != "" {
		if err := s.data.DB(ctx).Where("req_id = ? AND code = ?", e.ReqID, e.Code).First(&existing).Error; err == nil {
			found = true
		}
	}
	if found {
		e.ID = existing.ID
		if e.Code == "" {
			e.Code = existing.Code
		}
		e.Rev = existing.Rev + 1
		if saveErr := s.data.DB(ctx).Save(e).Error; saveErr != nil {
			return nil, errors.InternalError(fmt.Sprintf("更新条目失败: %v", saveErr))
		}
		return e, nil
	}
	if e.ID == "" {
		e.ID = newID("ent")
	}
	e.Rev = 1
	if err := s.data.DB(ctx).Create(e).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("创建条目失败: %v", err))
	}
	return e, nil
}

func (s *Store) GetEntry(ctx context.Context, entryID string) (*model.Entry, error) {
	var e model.Entry
	if err := s.data.DB(ctx).Where("id = ?", entryID).First(&e).Error; err != nil {
		return nil, errors.NotFound("澄清条目不存在")
	}
	return &e, nil
}

func (s *Store) GetEntryState(ctx context.Context, entryID string) (*EntryStateRow, error) {
	var row EntryStateRow
	err := s.data.DB(ctx).Raw(`
		SELECT v.entry_id, v.req_id, v.code, v.group_key, v.severity,
		       e.title, e.kind, e.body_md, e.rev,
		       v.state, v.awaiting_reply, v.applied,
		       v.latest_resolution_id, v.resolved_against_hash, v.current_hash, v.has_answer,
		       CASE WHEN v.state = 'dismissed' THEN COALESCE(
		           (SELECT COALESCE(NULLIF(r.conclusion, ''), r.evidence, '')
		            FROM dh_resolution r
		            WHERE r.entry_id = v.entry_id AND r.action = 'dismissed'
		            ORDER BY r.resolved_at DESC, r.id DESC
		            LIMIT 1),
		           ''
		       ) ELSE '' END AS dismissed_reason,
		       e.updated_at
		FROM v_entry_state v
		JOIN dh_entry e ON e.id = v.entry_id
		WHERE v.entry_id = ?
	`, entryID).Scan(&row).Error
	if err != nil || row.EntryID == "" {
		return nil, errors.NotFound("条目状态不存在")
	}
	return &row, nil
}

func (s *Store) ListEntryStates(ctx context.Context, reqID, groupKey, severity, state string) ([]EntryStateRow, error) {
	sql := `
		SELECT v.entry_id, v.req_id, v.code, v.group_key, v.severity,
		       e.title, e.kind, e.body_md, e.rev,
		       v.state, v.awaiting_reply, v.applied,
		       v.latest_resolution_id, v.resolved_against_hash, v.current_hash, v.has_answer,
		       CASE WHEN v.state = 'dismissed' THEN COALESCE(
		           (SELECT COALESCE(NULLIF(r.conclusion, ''), r.evidence, '')
		            FROM dh_resolution r
		            WHERE r.entry_id = v.entry_id AND r.action = 'dismissed'
		            ORDER BY r.resolved_at DESC, r.id DESC
		            LIMIT 1),
		           ''
		       ) ELSE '' END AS dismissed_reason,
		       e.updated_at
		FROM v_entry_state v
		JOIN dh_entry e ON e.id = v.entry_id
		WHERE v.req_id = ?
	`
	args := []any{reqID}
	if strings.TrimSpace(groupKey) != "" {
		sql += " AND v.group_key = ?"
		args = append(args, groupKey)
	}
	if strings.TrimSpace(severity) != "" {
		sql += " AND v.severity = ?"
		args = append(args, severity)
	}
	if strings.TrimSpace(state) != "" && state != "all" {
		sql += " AND v.state = ?"
		args = append(args, state)
	}
	sql += ` ORDER BY
		CASE v.severity WHEN 'blocking' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END,
		e.sort_order ASC, e.code ASC`

	var rows []EntryStateRow
	if err := s.data.DB(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询条目树失败: %v", err))
	}
	return rows, nil
}

func (s *Store) UpsertQuestion(ctx context.Context, q *Question) (*Question, error) {
	if q.ID == "" {
		q.ID = newID("q")
	}
	if q.Round == 0 {
		q.Round = 1
	}
	if q.CostIfWrong == "" {
		q.CostIfWrong = "medium"
	}
	if q.AnswerStatus == "" {
		q.AnswerStatus = "unanswered"
	}
	q.Options = ensureJSONArray(q.Options)
	q.Affects = ensureJSONArray(q.Affects)
	q.DependsOn = ensureJSONArray(q.DependsOn)
	if q.CreatedAt.IsZero() {
		q.CreatedAt = time.Now().UTC()
	}
	if err := s.data.DB(ctx).Save(q).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("保存问题失败: %v", err))
	}
	return q, nil
}

func (s *Store) ListQuestions(ctx context.Context, reqID string) ([]Question, error) {
	var rows []Question
	if err := s.data.DB(ctx).Where("req_id = ?", reqID).Order("blocking DESC, code ASC").Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询问题列表失败: %v", err))
	}
	return rows, nil
}

func (s *Store) UpsertAssumption(ctx context.Context, a *Assumption) (*Assumption, error) {
	if a.ID == "" {
		a.ID = newID("asm")
	}
	if a.CostIfWrong == "" {
		a.CostIfWrong = "medium"
	}
	if a.Origin == "" {
		a.Origin = "ai"
	}
	if a.Status == "" {
		a.Status = "open"
	}
	a.SourceRefs = ensureJSONArray(a.SourceRefs)
	a.Affects = ensureJSONArray(a.Affects)
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	if err := s.data.DB(ctx).Save(a).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("保存假设失败: %v", err))
	}
	return a, nil
}

func (s *Store) ListAssumptions(ctx context.Context, reqID string) ([]Assumption, error) {
	var rows []Assumption
	if err := s.data.DB(ctx).Where("req_id = ?", reqID).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询假设清单失败: %v", err))
	}
	return rows, nil
}

func (s *Store) UpdateAssumptionStatus(ctx context.Context, id, status string) error {
	res := s.data.DB(ctx).Model(&Assumption{}).Where("id = ?", id).Update("status", status)
	if res.Error != nil {
		return errors.InternalError(fmt.Sprintf("更新假设状态失败: %v", res.Error))
	}
	if res.RowsAffected == 0 {
		return errors.NotFound("假设不存在")
	}
	return nil
}

func (s *Store) UpsertDecision(ctx context.Context, d *Decision) (*Decision, error) {
	if d.ID == "" {
		d.ID = newID("dec")
	}
	if d.ResolvedBy == "" {
		d.ResolvedBy = "unresolved"
	}
	if d.CostIfWrong == "" {
		d.CostIfWrong = "medium"
	}
	d.Affects = ensureJSONArray(d.Affects)
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	if err := s.data.DB(ctx).Save(d).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("保存决策台账失败: %v", err))
	}
	return d, nil
}

func (s *Store) ListDecisions(ctx context.Context, reqID string) ([]Decision, error) {
	var rows []Decision
	if err := s.data.DB(ctx).Where("req_id = ?", reqID).Order("code ASC").Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询决策台账失败: %v", err))
	}
	return rows, nil
}

func (s *Store) LatestResolution(ctx context.Context, entryID string) (*Resolution, error) {
	var r Resolution
	err := s.data.DB(ctx).
		Where("entry_id = ? AND action IN ('resolved','reopened','dismissed')", entryID).
		Order("resolved_at DESC, id DESC").
		First(&r).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &r, nil
}

func (s *Store) ListResolutions(ctx context.Context, entryID string) ([]Resolution, error) {
	var rows []Resolution
	if err := s.data.DB(ctx).
		Where("entry_id = ?", entryID).
		Order("resolved_at ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询澄清历史失败: %v", err))
	}
	return rows, nil
}

func (s *Store) AppendResolutionAndBumpRev(ctx context.Context, r *Resolution, bumpEntryID string) error {
	if r.ID == "" {
		r.ID = newID("res")
	}
	r.SourceRefs = ensureJSONArray(r.SourceRefs)
	r.ResolvedAt = time.Now().UTC()

	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(r).Error; err != nil {
			return err
		}
		if bumpEntryID != "" {
			if err := tx.Model(&model.Entry{}).
				Where("id = ?", bumpEntryID).
				Updates(map[string]any{
					"rev":        gorm.Expr("rev + 1"),
					"updated_at": time.Now().UTC(),
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) AppendEntryReceipt(ctx context.Context, rc *EntryReceipt) (*EntryReceipt, error) {
	if rc.ID == "" {
		rc.ID = newID("rcpt")
	}
	rc.CreatedAt = time.Now().UTC()
	if err := s.data.DB(ctx).Create(rc).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("写入回执失败: %v", err))
	}
	return rc, nil
}

func (s *Store) GetIdempotencyReceipt(ctx context.Context, reqID, scope, key string) (*model.IdempotencyReceipt, error) {
	if strings.TrimSpace(key) == "" {
		return nil, nil
	}
	var rcpt model.IdempotencyReceipt
	err := s.data.DB(ctx).
		Where("req_id = ? AND scope = ? AND idempotency_key = ?", reqID, scope, strings.TrimSpace(key)).
		First(&rcpt).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &rcpt, nil
}

func (s *Store) SaveIdempotencyReceipt(ctx context.Context, reqID, scope, key, createdBy string, payload any) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	rcpt := &model.IdempotencyReceipt{
		ReqID:          reqID,
		Scope:          scope,
		IdempotencyKey: key,
		ResponseJSON:   json.RawMessage(raw),
		CreatedBy:      strings.TrimSpace(createdBy),
		CreatedAt:      time.Now().UTC(),
	}
	return s.data.DB(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(rcpt).Error
}
