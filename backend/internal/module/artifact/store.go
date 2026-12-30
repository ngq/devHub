package artifact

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
)

// BlockPatch 表示一次块级写入操作（必须带 expect_rev 防静默覆盖）。
type BlockPatch struct {
	Anchor    string  `json:"anchor"`
	ContentMD string  `json:"content_md"`
	Origin    string  `json:"origin,omitempty"` // ai|human|confirmed（AI 调用时服务端强制降为 ai）
	EntryID   *string `json:"entry_id,omitempty"`
	ExpectRev int     `json:"expect_rev"` // 新建块传 0，更新块传当前 rev
}

// RevConflictDetail 块级乐观锁冲突详情，供前端保留草稿并提示修改者。
type RevConflictDetail struct {
	Anchor       string       `json:"anchor"`
	ExpectRev    int          `json:"expect_rev"`
	CurrentBlock *model.Block `json:"current_block"`
	Message      string       `json:"message"`
}

func (e *RevConflictDetail) Error() string { return e.Message }

// GateIssue 表示一条门禁硬拦截或软提醒。
type GateIssue struct {
	Severity string `json:"severity"` // hard|soft
	Type     string `json:"type"`
	Target   string `json:"target"`
	Desc     string `json:"desc"`
}

// GateSummary 汇总门禁评估维度的关键计数，防止分母为空时误判 100%。
type GateSummary struct {
	ReadyCount           int  `json:"ready_count"`
	BlockedCount         int  `json:"blocked_count"`
	PendingVerifyCount   int  `json:"pending_verify_count"`
	UncheckedSourceCount int  `json:"unchecked_source_count"`
	FailedCheckCount     int  `json:"failed_check_count"`
	HasEvalTargets       bool `json:"has_eval_targets"`
}

// GateResult 为 gate_check 的标准结构化输出。
type GateResult struct {
	ReqID    string      `json:"req_id"`
	Stage    string      `json:"stage"`
	Status   string      `json:"status"` // ready|blocked|pending_verification|check_failed
	Passed   bool        `json:"passed"`
	Summary  GateSummary `json:"summary"`
	Missing  []GateIssue `json:"missing"`
	Warnings []GateIssue `json:"warnings"`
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

func (s *Store) DB(ctx context.Context) *gorm.DB {
	return s.data.DB(ctx)
}

// EnsureTestWritable applies equally to transferred drafts, reviews, test
// reports and signatures. A change request must reopen an accepted baseline.
func EnsureTestWritable(req *model.Req) error {
	if req.Status == "accepted" {
		return errors.Conflict("需求已验收，请先通过变更请求重开需求")
	}
	return nil
}

func testArtifact(kind string) bool {
	return kind == "test_case" || kind == "test_report" || kind == "acceptance"
}

// Serialize mutations with the final signature. Updating (not just locking)
// the parent also invalidates older REPEATABLE READ snapshots, including for
// a newly inserted case which a signature could not have row-locked.
func guardTestArtifact(tx *gorm.DB, a *model.Artifact) error {
	if !testArtifact(a.Kind) {
		return nil
	}
	var req model.Req
	result := tx.Raw(`UPDATE dh_req SET updated_at = ? WHERE id = ? AND archived_at IS NULL RETURNING status`,
		time.Now().UTC(), a.ReqID).Scan(&req)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.NotFound("需求不存在或已归档")
	}
	return EnsureTestWritable(&req)
}

func (s *Store) CreateArtifact(ctx context.Context, a *model.Artifact) (*model.Artifact, error) {
	if a.ID == "" {
		a.ID = newID("art")
	}
	now := time.Now().UTC()
	if a.Status == "" {
		a.Status = "draft"
	}
	if a.Version == "" {
		a.Version = "v0.1"
	}
	a.CreatedAt = now
	a.UpdatedAt = now
	create := func(tx *gorm.DB) error {
		if err := guardTestArtifact(tx, a); err != nil {
			return err
		}
		if err := tx.Create(a).Error; err != nil {
			return errors.InternalError(fmt.Sprintf("创建产物失败: %v", err))
		}
		return nil
	}
	db := s.data.DB(ctx)
	if testArtifact(a.Kind) {
		if err := db.Transaction(create); err != nil {
			return nil, err
		}
	} else if err := create(db); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *Store) ListArtifacts(ctx context.Context, reqID, kind string) ([]model.Artifact, error) {
	var rows []model.Artifact
	q := s.data.DB(ctx).Order("created_at ASC")
	if strings.TrimSpace(reqID) != "" {
		q = q.Where("req_id = ?", reqID)
	}
	if strings.TrimSpace(kind) != "" {
		q = q.Where("kind = ?", kind)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询产物列表失败: %v", err))
	}
	return rows, nil
}

func (s *Store) GetArtifact(ctx context.Context, artifactID string) (*model.Artifact, error) {
	var a model.Artifact
	if err := s.data.DB(ctx).Where("id = ?", artifactID).First(&a).Error; err != nil {
		return nil, errors.NotFound("产物不存在")
	}
	return &a, nil
}

func (s *Store) GetReqSpecArtifact(ctx context.Context, reqID string) (*model.Artifact, error) {
	var a model.Artifact
	err := s.data.DB(ctx).Where("req_id = ? AND kind = 'req_spec'", reqID).First(&a).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) ListBlocks(ctx context.Context, artifactID string, anchors []string) ([]model.Block, error) {
	var rows []model.Block
	q := s.data.DB(ctx).Where("artifact_id = ?", artifactID).Order("anchor ASC")
	if len(anchors) > 0 {
		q = q.Where("anchor IN ?", anchors)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询块列表失败: %v", err))
	}
	return rows, nil
}

// ApplyBlocksTx 原子执行全量校验（origin 保护 + 乐观锁）并落库，自动重算产物 content_hash 与写审计日志。
func (s *Store) ApplyBlocksTx(ctx context.Context, art *model.Artifact, patches []BlockPatch, actorID, actorRole, actorKind string) ([]model.Block, string, error) {
	isAI := strings.EqualFold(actorKind, "ai") || strings.EqualFold(actorRole, "ai")
	isAdmin := strings.EqualFold(actorRole, "admin") ||
		strings.EqualFold(actorRole, "super_admin") ||
		strings.EqualFold(actorRole, "super-admin")

	var updatedBlocks []model.Block
	var newArtHash string

	err := s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := guardTestArtifact(tx, art); err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, p := range patches {
			anchor := strings.TrimSpace(p.Anchor)
			if anchor == "" {
				return errors.BadRequest("block anchor 不能为空")
			}
			origin := strings.TrimSpace(p.Origin)
			if isAI {
				// 硬不变量：AI 产出永远是 ai，不可写 confirmed
				origin = model.OriginAI
			} else if origin == "" {
				origin = model.OriginHuman
			}

			var existing model.Block
			findErr := tx.Where("artifact_id = ? AND anchor = ?", art.ID, anchor).First(&existing).Error
			if findErr == nil {
				// 1. confirmed 不可变保护
				if existing.Origin == model.OriginConfirmed && (isAI || (!isAdmin && actorRole != art.OwnerRole)) {
					return errors.Forbidden(fmt.Sprintf("块 %s 已确认（confirmed），当前角色无权改写", anchor))
				}
				// 2. 字段级乐观锁
				if existing.Rev != p.ExpectRev {
					return &RevConflictDetail{
						Anchor:       anchor,
						ExpectRev:    p.ExpectRev,
						CurrentBlock: &existing,
						Message:      fmt.Sprintf("块 %s 已被 %s 修改（当前 rev=%d，你的版本 rev=%d）", anchor, existing.UpdatedBy, existing.Rev, p.ExpectRev),
					}
				}
				existing.ContentMD = p.ContentMD
				existing.ContentHash = contenthash.DigestMarkdown(p.ContentMD)
				existing.Origin = origin
				existing.Rev++
				existing.UpdatedBy = actorID
				existing.UpdatedAt = now
				if p.EntryID != nil {
					existing.EntryID = p.EntryID
				}
				if err := tx.Save(&existing).Error; err != nil {
					return err
				}
				updatedBlocks = append(updatedBlocks, existing)
			} else if findErr == gorm.ErrRecordNotFound {
				if p.ExpectRev != 0 {
					return errors.BadRequest(fmt.Sprintf("块 %s 不存在，新建时 expect_rev 必须为 0", anchor))
				}
				nb := model.Block{
					ID:          newID("blk"),
					ArtifactID:  art.ID,
					EntryID:     p.EntryID,
					Anchor:      anchor,
					ContentMD:   p.ContentMD,
					ContentHash: contenthash.DigestMarkdown(p.ContentMD),
					Origin:      origin,
					Rev:         1,
					UpdatedBy:   actorID,
					UpdatedAt:   now,
				}
				if err := tx.Create(&nb).Error; err != nil {
					return err
				}
				updatedBlocks = append(updatedBlocks, nb)
			} else {
				return findErr
			}
		}

		// 重算产物级 content_hash
		var allBlocks []model.Block
		if err := tx.Where("artifact_id = ?", art.ID).Find(&allBlocks).Error; err != nil {
			return err
		}
		hashMap := make(map[string]string, len(allBlocks))
		for _, b := range allBlocks {
			hashMap[b.Anchor] = b.ContentHash
		}
		newArtHash = contenthash.DigestArtifact(hashMap)
		if err := tx.Model(&model.Artifact{}).
			Where("id = ?", art.ID).
			Updates(map[string]any{
				"content_hash": newArtHash,
				"updated_at":   now,
			}).Error; err != nil {
			return err
		}

		// 只追加事件与审计日志
		anchors := make([]string, 0, len(patches))
		for _, p := range patches {
			anchors = append(anchors, p.Anchor)
		}
		detailJSON, _ := json.Marshal(map[string]any{"artifact_id": art.ID, "anchors": anchors, "new_hash": newArtHash})
		if err := tx.Exec(`
			INSERT INTO dh_event (id, req_id, artifact_id, actor_id, type, payload, created_at)
			VALUES (?, ?, ?, ?, 'block_changed', ?::jsonb, ?)
		`, newID("evt"), art.ReqID, art.ID, actorID, string(detailJSON), now).Error; err != nil {
			return err
		}
		return tx.Exec(`
			INSERT INTO dh_audit_log (id, req_id, actor_id, actor_role, action, target, detail, created_at)
			VALUES (?, ?, ?, ?, 'apply_block', ?, ?::jsonb, ?)
		`, newID("aud"), art.ReqID, actorID, actorRole, art.ID, string(detailJSON), now).Error
	})
	return updatedBlocks, newArtHash, err
}

func (s *Store) AppendGateRun(ctx context.Context, res *GateResult) error {
	missingJSON, _ := json.Marshal(res.Missing)
	warnJSON, _ := json.Marshal(res.Warnings)
	return s.data.DB(ctx).Create(&model.GateRun{
		ID:          newID("gate"),
		ReqID:       res.ReqID,
		Stage:       res.Stage,
		Passed:      res.Passed,
		Missing:     missingJSON,
		Warnings:    warnJSON,
		EvaluatedAt: time.Now().UTC(),
	}).Error
}
