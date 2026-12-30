package artifact

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ArtifactDependency struct {
	ID             string    `gorm:"column:id;primaryKey" json:"id"`
	ReqID          string    `gorm:"column:req_id;not null" json:"req_id"`
	FromArtifactID string    `gorm:"column:from_artifact_id;not null" json:"from_artifact_id"`
	ToArtifactID   string    `gorm:"column:to_artifact_id;not null" json:"to_artifact_id"`
	ToVersion      string    `gorm:"column:to_version;not null" json:"to_version"`
	ToHash         string    `gorm:"column:to_hash;not null" json:"to_hash"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"created_at"`
}

func (ArtifactDependency) TableName() string { return "dh_artifact_dependency" }

type StaleArtifactRow struct {
	ReqID             string `json:"req_id"`
	FromArtifactID    string `json:"from_artifact_id"`
	ToArtifactID      string `json:"to_artifact_id"`
	DependedOnVersion string `json:"depended_on_version"`
	CurrentVersion    string `json:"current_version"`
	DependedOnHash    string `json:"depended_on_hash"`
	CurrentHash       string `json:"current_hash"`
}

type ContextPack struct {
	ID          string          `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string          `gorm:"column:req_id;not null" json:"req_id"`
	Stage       string          `gorm:"column:stage;not null" json:"stage"`
	Consumed    json.RawMessage `gorm:"column:consumed;type:jsonb" json:"consumed"`
	Payload     json.RawMessage `gorm:"column:payload;type:jsonb" json:"payload"`
	ContentHash string          `gorm:"column:content_hash;not null" json:"content_hash"`
	CreatedBy   string          `gorm:"column:created_by" json:"created_by"`
	CreatedAt   time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (ContextPack) TableName() string { return "dh_context_pack" }

type Review struct {
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	ArtifactID   string    `gorm:"column:artifact_id;not null" json:"artifact_id"`
	ReviewerID   string    `gorm:"column:reviewer_id;not null" json:"reviewer_id"`
	ReviewerRole string    `gorm:"column:reviewer_role;not null" json:"reviewer_role"`
	Verdict      string    `gorm:"column:verdict;not null" json:"verdict"` // approve|request_changes|reject
	Summary      string    `gorm:"column:summary" json:"summary"`
	ContentHash  string    `gorm:"column:content_hash" json:"content_hash"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"created_at"`
}

func (Review) TableName() string { return "dh_review" }

type ReviewComment struct {
	ID            string    `gorm:"column:id;primaryKey" json:"id"`
	ReviewID      string    `gorm:"column:review_id;not null" json:"review_id"`
	Anchor        string    `gorm:"column:anchor" json:"anchor,omitempty"`
	Content       string    `gorm:"column:content;not null" json:"content"`
	AuthorID      string    `gorm:"column:author_id;not null" json:"author_id"`
	Resolved      bool      `gorm:"column:resolved;not null" json:"resolved"`
	CodeRef       string    `gorm:"column:code_ref" json:"code_ref,omitempty"`
	ACRef         string    `gorm:"column:ac_ref" json:"ac_ref,omitempty"`
	LineText      string    `gorm:"column:line_text" json:"line_text,omitempty"`
	ContextBefore string    `gorm:"column:context_before" json:"context_before,omitempty"`
	ContextAfter  string    `gorm:"column:context_after" json:"context_after,omitempty"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"created_at"`
}

func (ReviewComment) TableName() string { return "dh_review_comment" }

type ImplTask struct {
	ID             string          `gorm:"column:id;primaryKey" json:"id"`
	ArtifactID     string          `gorm:"column:artifact_id;not null" json:"artifact_id"`
	ReqID          string          `gorm:"column:req_id;not null" json:"req_id"`
	Code           string          `gorm:"column:code;not null;default:''" json:"code"`
	Seq            int             `gorm:"column:seq;not null" json:"seq"`
	Title          string          `gorm:"column:title;not null" json:"title"`
	SliceType      string          `gorm:"column:slice_type;not null" json:"slice_type"` // vertical|horizontal
	OwnerRole      string          `gorm:"column:owner_role;not null;default:''" json:"owner_role"`
	Description    string          `gorm:"column:description;not null;default:''" json:"description"`
	ACRefs         json.RawMessage `gorm:"column:ac_refs;type:jsonb" json:"ac_refs"`
	CPRefs         json.RawMessage `gorm:"column:cp_refs;type:jsonb" json:"cp_refs"`
	SymbolRefs     json.RawMessage `gorm:"column:symbol_refs;type:jsonb" json:"symbol_refs"`
	DependsOn      json.RawMessage `gorm:"column:depends_on;type:jsonb" json:"depends_on"`
	VerifyCmd      string          `gorm:"column:verify_cmd;not null" json:"verify_cmd"`
	Freedom        string          `gorm:"column:freedom;not null" json:"freedom"` // free|constrained
	ForbiddenPaths json.RawMessage `gorm:"column:forbidden_paths;type:jsonb" json:"forbidden_paths"`
	State          string          `gorm:"column:state;not null" json:"state"` // planned|claimed|done|verified
	CreatedAt      time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (ImplTask) TableName() string { return "dh_impl_task" }

type UncoveredCPRow struct {
	ReqID       string `json:"req_id"`
	CPID        string `json:"cp_id"`
	CPType      string `json:"cp_type"`
	Summary     string `json:"summary"`
	CostIfWrong string `json:"cost_if_wrong"`
}

type ChangeRequest struct {
	ID          string     `gorm:"column:id;primaryKey" json:"id"`
	ReqID       string     `gorm:"column:req_id;not null" json:"req_id"`
	OriginReq   string     `gorm:"column:origin_req" json:"origin_req,omitempty"`
	Reason      string     `gorm:"column:reason;not null" json:"reason"`
	BaselineRef string     `gorm:"column:baseline_ref" json:"baseline_ref,omitempty"`
	Status      string     `gorm:"column:status;not null" json:"status"` // open|accepted|dismissed
	CreatedAt   time.Time  `gorm:"column:created_at" json:"created_at"`
	ResolvedAt  *time.Time `gorm:"column:resolved_at" json:"resolved_at,omitempty"`
}

func (ChangeRequest) TableName() string { return "dh_change_request" }

func ensureJSONArr(raw json.RawMessage) json.RawMessage {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return json.RawMessage(`[]`)
	}
	return raw
}

func (s *Store) UpsertDependency(ctx context.Context, dep *ArtifactDependency) (*ArtifactDependency, error) {
	if dep.ID == "" {
		dep.ID = newID("dep")
	}
	dep.CreatedAt = time.Now().UTC()
	err := s.data.DB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "from_artifact_id"}, {Name: "to_artifact_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"to_version", "to_hash"}),
	}).Create(dep).Error
	if err != nil {
		return nil, errors.InternalError(fmt.Sprintf("登记依赖失败: %v", err))
	}
	return dep, nil
}

func (s *Store) ListDependenciesByArtifact(ctx context.Context, artifactID string) ([]ArtifactDependency, error) {
	var rows []ArtifactDependency
	if err := s.data.DB(ctx).Where("from_artifact_id = ?", artifactID).Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询上游依赖失败: %v", err))
	}
	return rows, nil
}

func (s *Store) ListStaleArtifacts(ctx context.Context, reqID, artifactID string) ([]StaleArtifactRow, error) {
	sql := `SELECT * FROM v_stale_artifact WHERE 1=1`
	var args []any
	if strings.TrimSpace(reqID) != "" {
		sql += " AND req_id = ?"
		args = append(args, reqID)
	}
	if strings.TrimSpace(artifactID) != "" {
		sql += " AND from_artifact_id = ?"
		args = append(args, artifactID)
	}
	var rows []StaleArtifactRow
	if err := s.data.DB(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询陈旧产物失败: %v", err))
	}
	return rows, nil
}

func (s *Store) AppendContextPack(ctx context.Context, cp *ContextPack) (*ContextPack, error) {
	if cp.ID == "" {
		cp.ID = newID("ctx")
	}
	cp.CreatedAt = time.Now().UTC()
	if err := s.data.DB(ctx).Create(cp).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("物化上下文包失败: %v", err))
	}
	return cp, nil
}

func (s *Store) SubmitReviewTx(ctx context.Context, art *model.Artifact, rev *Review, comments []ReviewComment) (*Review, error) {
	if rev.ID == "" {
		rev.ID = newID("rev")
	}
	now := time.Now().UTC()
	rev.CreatedAt = now
	rev.ContentHash = art.ContentHash

	err := s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := guardTestArtifact(tx, art); err != nil {
			return err
		}
		if err := tx.Create(rev).Error; err != nil {
			return err
		}
		anchoredTargets := make([]string, 0, len(comments))
		for i := range comments {
			c := comments[i]
			if c.ID == "" {
				c.ID = newID("rc")
			}
			c.ReviewID = rev.ID
			c.AuthorID = rev.ReviewerID
			c.CreatedAt = now
			if err := tx.Create(&c).Error; err != nil {
				return err
			}
			if strings.TrimSpace(c.Anchor) != "" {
				anchoredTargets = append(anchoredTargets, strings.TrimSpace(c.Anchor))
			}
		}

		// 评审结果与 block.origin / artifact.status 联动
		switch rev.Verdict {
		case "approve":
			q := tx.Model(&model.Block{}).Where("artifact_id = ?", art.ID)
			if len(anchoredTargets) > 0 {
				q = q.Where("anchor IN ?", anchoredTargets)
			}
			if err := q.Updates(map[string]any{"origin": model.OriginConfirmed, "updated_at": now}).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.Artifact{}).Where("id = ?", art.ID).
				Updates(map[string]any{"status": "approved", "updated_at": now}).Error; err != nil {
				return err
			}
		case "request_changes", "reject":
			status := "in_progress"
			if rev.Verdict == "reject" {
				status = "draft"
			}
			if rev.Verdict == "request_changes" || art.Kind == "test_case" {
				q := tx.Model(&model.Block{}).Where("artifact_id = ?", art.ID)
				if len(anchoredTargets) > 0 && rev.Verdict != "reject" {
					q = q.Where("anchor IN ?", anchoredTargets)
				}
				updates := map[string]any{"origin": model.OriginHuman, "updated_at": now}
				if art.Kind == "test_case" {
					// A later re-approval must not revive evidence from before rejection.
					updates["rev"] = gorm.Expr("rev + 1")
				}
				if err := q.Updates(updates).Error; err != nil {
					return err
				}
			}
			if err := tx.Model(&model.Artifact{}).Where("id = ?", art.ID).
				Updates(map[string]any{"status": status, "updated_at": now}).Error; err != nil {
				return err
			}
		}

		detailJSON, _ := json.Marshal(map[string]any{"review_id": rev.ID, "verdict": rev.Verdict, "anchors": anchoredTargets})
		return tx.Exec(`
			INSERT INTO dh_audit_log (id, req_id, actor_id, actor_role, action, target, detail, created_at)
			VALUES (?, ?, ?, ?, 'review', ?, ?::jsonb, ?)
		`, newID("aud"), art.ReqID, rev.ReviewerID, rev.ReviewerRole, art.ID, string(detailJSON), now).Error
	})
	return rev, err
}

func (s *Store) ListReviews(ctx context.Context, artifactID string) ([]Review, []ReviewComment, error) {
	var revs []Review
	if err := s.data.DB(ctx).Where("artifact_id = ?", artifactID).Order("created_at DESC").Find(&revs).Error; err != nil {
		return nil, nil, errors.InternalError(fmt.Sprintf("查询评审列表失败: %v", err))
	}
	if len(revs) == 0 {
		return revs, []ReviewComment{}, nil
	}
	revIDs := make([]string, 0, len(revs))
	for _, r := range revs {
		revIDs = append(revIDs, r.ID)
	}
	var comments []ReviewComment
	if err := s.data.DB(ctx).Where("review_id IN ?", revIDs).Order("created_at ASC").Find(&comments).Error; err != nil {
		return nil, nil, errors.InternalError(fmt.Sprintf("查询评审意见失败: %v", err))
	}
	return revs, comments, nil
}

func (s *Store) UpsertImplTask(ctx context.Context, t *ImplTask) (*ImplTask, error) {
	if t.ID == "" {
		t.ID = newID("task")
	}
	if t.SliceType == "" {
		t.SliceType = "vertical"
	}
	if t.Freedom == "" {
		t.Freedom = "constrained"
	}
	if t.State == "" {
		t.State = "planned"
	}
	t.ACRefs = ensureJSONArr(t.ACRefs)
	t.CPRefs = ensureJSONArr(t.CPRefs)
	t.SymbolRefs = ensureJSONArr(t.SymbolRefs)
	t.DependsOn = ensureJSONArr(t.DependsOn)
	t.ForbiddenPaths = ensureJSONArr(t.ForbiddenPaths)
	t.Code = strings.TrimSpace(t.Code)
	t.OwnerRole = strings.TrimSpace(t.OwnerRole)
	t.Description = strings.TrimSpace(t.Description)
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}
	err := s.data.DB(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "artifact_id"}, {Name: "seq"}},
		DoUpdates: clause.AssignmentColumns([]string{"code", "title", "slice_type", "owner_role", "description", "ac_refs", "cp_refs", "symbol_refs", "depends_on", "verify_cmd", "freedom", "forbidden_paths", "state"}),
	}).Create(t).Error
	if err != nil {
		return nil, errors.InternalError(fmt.Sprintf("保存实施任务失败: %v", err))
	}
	return t, nil
}

func (s *Store) ListImplTasks(ctx context.Context, reqID string) ([]ImplTask, error) {
	var rows []ImplTask
	if err := s.data.DB(ctx).Where("req_id = ?", reqID).Order("seq ASC").Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询实施任务失败: %v", err))
	}
	return rows, nil
}

func (s *Store) ListUncoveredCPs(ctx context.Context, reqID string) ([]UncoveredCPRow, error) {
	var rows []UncoveredCPRow
	if err := s.data.DB(ctx).Raw(`SELECT * FROM v_impl_cp_uncovered WHERE req_id = ?`, reqID).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询未覆盖变更点失败: %v", err))
	}
	return rows, nil
}

func (s *Store) CreateChangeRequest(ctx context.Context, cr *ChangeRequest) (*ChangeRequest, error) {
	if cr.ID == "" {
		cr.ID = newID("cr")
	}
	cr.Status = "open"
	cr.CreatedAt = time.Now().UTC()
	if err := s.data.DB(ctx).Create(cr).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("创建变更请求失败: %v", err))
	}
	return cr, nil
}

func (s *Store) ListChangeRequests(ctx context.Context, reqID string) ([]ChangeRequest, error) {
	var rows []ChangeRequest
	if err := s.data.DB(ctx).Where("req_id = ?", reqID).Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询变更请求失败: %v", err))
	}
	return rows, nil
}

func (s *Store) AcceptChangeRequestTx(ctx context.Context, crID, actorID string) (*ChangeRequest, error) {
	var cr ChangeRequest
	err := s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", crID).First(&cr).Error; err != nil {
			return errors.NotFound("变更请求不存在")
		}
		if cr.Status != "open" {
			return errors.BadRequest("该变更请求已处理")
		}
		now := time.Now().UTC()
		cr.Status = "accepted"
		cr.ResolvedAt = &now
		if err := tx.Save(&cr).Error; err != nil {
			return err
		}
		// 触发冻结后修订流：将 req 切回 reopened + s1_clarify，同时历史 req_version 快照永久不可变
		if err := tx.Model(&model.Req{}).Where("id = ?", cr.ReqID).Updates(map[string]any{
			"status":        "reopened",
			"current_stage": model.StageClarify,
			"updated_at":    now,
		}).Error; err != nil {
			return err
		}
		// 将 req_spec 产物状态恢复为 in_progress 供局部修订
		if err := tx.Model(&model.Artifact{}).
			Where("req_id = ? AND kind = 'req_spec'", cr.ReqID).
			Updates(map[string]any{"status": "in_progress", "updated_at": now}).Error; err != nil {
			return err
		}
		detailJSON, _ := json.Marshal(map[string]any{"change_request_id": cr.ID, "reason": cr.Reason})
		return tx.Exec(`
			INSERT INTO dh_audit_log (id, req_id, actor_id, actor_role, action, target, detail, created_at)
			VALUES (?, ?, ?, 'product', 'reopen', ?, ?::jsonb, ?)
		`, newID("aud"), cr.ReqID, actorID, cr.ReqID, string(detailJSON), now).Error
	})
	return &cr, err
}
