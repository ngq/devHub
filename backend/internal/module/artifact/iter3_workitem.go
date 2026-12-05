package artifact

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	"github.com/ngq/admin-platform/internal/pkg/errors"
	"github.com/ngq/admin-platform/internal/pkg/gitprobe"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type WorkItem struct {
	ID           string          `gorm:"column:id;primaryKey" json:"id"`
	ArtifactID   string          `gorm:"column:artifact_id;not null" json:"artifact_id"`
	ReqID        string          `gorm:"column:req_id;not null" json:"req_id"`
	SlotAnchor   string          `gorm:"column:slot_anchor" json:"slot_anchor,omitempty"`
	AssigneeID   string          `gorm:"column:assignee_id;not null" json:"assignee_id"`
	AssigneeRole string          `gorm:"column:assignee_role;not null" json:"assignee_role"`
	State        string          `gorm:"column:state;not null" json:"state"` // pending|claimed|in_progress|submitted|reviewed
	GateSpec     string          `gorm:"column:gate_spec" json:"gate_spec,omitempty"`
	ACRefs       json.RawMessage `gorm:"column:ac_refs;type:jsonb" json:"ac_refs"`
	ImplRef      string          `gorm:"column:impl_ref" json:"impl_ref,omitempty"`
	Branch       string          `gorm:"column:branch" json:"branch,omitempty"`
	ClaimedAt    *time.Time      `gorm:"column:claimed_at" json:"claimed_at,omitempty"`
	CreatedAt    time.Time       `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    time.Time       `gorm:"column:updated_at" json:"updated_at"`
}

func (WorkItem) TableName() string { return "dh_work_item" }

type WorkItemCommit struct {
	ID           string          `gorm:"column:id;primaryKey" json:"id"`
	WorkItemID   string          `gorm:"column:work_item_id;not null" json:"work_item_id"`
	ReqID        string          `gorm:"column:req_id;not null" json:"req_id"`
	CommitSHA    string          `gorm:"column:commit_sha;not null" json:"commit_sha"`
	RepoID       string          `gorm:"column:repo_id;not null" json:"repo_id"`
	Branch       string          `gorm:"column:branch" json:"branch,omitempty"`
	ACRefs       json.RawMessage `gorm:"column:ac_refs;type:jsonb" json:"ac_refs"`
	FilesChanged json.RawMessage `gorm:"column:files_changed;type:jsonb" json:"files_changed"`
	VerifyPassed bool            `gorm:"column:verify_passed;not null" json:"verify_passed"`
	Note         string          `gorm:"column:note" json:"note,omitempty"`
	CreatedAt    time.Time       `gorm:"column:created_at" json:"created_at"`
}

func (WorkItemCommit) TableName() string { return "dh_work_item_commit" }

type MyWorkItemRow struct {
	WorkItemID    string          `json:"work_item_id"`
	AssigneeID    string          `json:"assignee_id"`
	AssigneeRole  string          `json:"assignee_role"`
	State         string          `json:"state"`
	ReqID         string          `json:"req_id"`
	ReqKey        string          `json:"req_key"`
	ReqTitle      string          `json:"req_title"`
	ArtifactID    string          `json:"artifact_id"`
	ArtifactKind  string          `json:"artifact_kind"`
	ArtifactTitle string          `json:"artifact_title"`
	Stage         string          `json:"stage"`
	ACRefs        json.RawMessage `json:"ac_refs"`
	Branch        string          `json:"branch,omitempty"`
	CommitCount   int64           `json:"commit_count"`
	LastCommitAt  *time.Time      `json:"last_commit_at,omitempty"`
}

type ACCoverageRow struct {
	ReqID         string  `json:"req_id"`
	ACRef         string  `json:"ac_ref"`
	WorkItemCount int64   `json:"work_item_count"`
	CommitCount   int64   `json:"commit_count"`
	LatestCommit  *string `json:"latest_commit,omitempty"`
	Commits       *string `json:"commits,omitempty"`
	ReviewedItems int64   `json:"reviewed_items"`
	CoverageState string  `json:"coverage_state"` // not_started|assigned|in_progress|reviewed
}

type CodeAnchoredReviewRow struct {
	CommentID    string    `json:"comment_id"`
	CodeRef      string    `json:"code_ref"`
	ACRef        string    `json:"ac_ref,omitempty"`
	Content      string    `json:"content"`
	AuthorID     string    `json:"author_id"`
	Resolved     bool      `json:"resolved"`
	ArtifactID   string    `json:"artifact_id"`
	ReviewerRole string    `json:"reviewer_role"`
	ReqID        string    `json:"req_id"`
	CreatedAt    time.Time `json:"created_at"`
}

// WorkItemActionInput 对应 MCP work_item_action 与 Web 工位操作。
type WorkItemActionInput struct {
	Action       string          `json:"action"` // create|claim|link_commit|submit
	WorkItemID   string          `json:"work_item_id,omitempty"`
	ReqID        string          `json:"req_id,omitempty"`
	ArtifactID   string          `json:"artifact_id,omitempty"`
	SlotAnchor   string          `json:"slot_anchor,omitempty"`
	AssigneeID   string          `json:"assignee_id,omitempty"`
	AssigneeRole string          `json:"assignee_role,omitempty"`
	ACRefs       json.RawMessage `json:"ac_refs,omitempty"`
	Branch       string          `json:"branch,omitempty"`
	RepoID       string          `json:"repo_id,omitempty"`
	CommitSHA    string          `json:"commit_sha,omitempty"`
	FilesChanged json.RawMessage `json:"files_changed,omitempty"`
	VerifyPassed bool            `json:"verify_passed,omitempty"`
	Note         string          `json:"note,omitempty"`
}

func (s *Service) WorkItemAction(ctx context.Context, in WorkItemActionInput, actorID, actorRole string) (any, error) {
	db := s.store.DB(ctx)
	now := time.Now().UTC()

	switch strings.TrimSpace(in.Action) {
	case "create":
		if in.ReqID == "" || in.ArtifactID == "" {
			return nil, errors.BadRequest("req_id 与 artifact_id 不能为空")
		}
		assignee := in.AssigneeID
		if assignee == "" {
			assignee = actorID
		}
		role := in.AssigneeRole
		if role == "" {
			role = actorRole
		}
		w := &WorkItem{
			ID:           newID("wi"),
			ArtifactID:   in.ArtifactID,
			ReqID:        in.ReqID,
			SlotAnchor:   in.SlotAnchor,
			AssigneeID:   assignee,
			AssigneeRole: role,
			State:        "pending",
			ACRefs:       ensureJSONArr(in.ACRefs),
			Branch:       in.Branch,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := db.Create(w).Error; err != nil {
			return nil, errors.InternalError(fmt.Sprintf("创建工位失败: %v", err))
		}
		return w, nil

	case "claim":
		if in.WorkItemID == "" {
			return nil, errors.BadRequest("work_item_id 不能为空")
		}
		var w WorkItem
		if err := db.Where("id = ?", in.WorkItemID).First(&w).Error; err != nil {
			return nil, errors.NotFound("工位不存在")
		}
		w.AssigneeID = actorID
		w.State = "claimed"
		w.ClaimedAt = &now
		w.UpdatedAt = now
		if err := db.Save(&w).Error; err != nil {
			return nil, errors.InternalError(fmt.Sprintf("领取工位失败: %v", err))
		}
		return &w, nil

	case "link_commit":
		if in.WorkItemID == "" || strings.TrimSpace(in.CommitSHA) == "" || strings.TrimSpace(in.RepoID) == "" {
			return nil, errors.BadRequest("work_item_id、repo_id、commit_sha 不能为空")
		}
		var w WorkItem
		if err := db.Where("id = ?", in.WorkItemID).First(&w).Error; err != nil {
			return nil, errors.NotFound("工位不存在")
		}
		// 若仓库本地路径存在，则用 git cat-file -t 校验 commit 真实存在并自动提取变更文件
		var repo model.Repo
		filesJSON := ensureJSONArr(in.FilesChanged)
		if err := db.Where("id = ?", in.RepoID).First(&repo).Error; err == nil && repo.LocalPath != "" {
			prober := gitprobe.NewProber(repo.LocalPath)
			if objType, err := prober.ObjectType(ctx, in.CommitSHA); err == nil && objType == "commit" {
				if len(in.FilesChanged) == 0 || string(in.FilesChanged) == "[]" {
					if files, ferr := prober.CommitFiles(ctx, in.CommitSHA); ferr == nil && len(files) > 0 {
						filesJSON, _ = json.Marshal(files)
					}
				}
			}
		}

		commitRec := &WorkItemCommit{
			ID:           newID("wic"),
			WorkItemID:   w.ID,
			ReqID:        w.ReqID,
			CommitSHA:    strings.TrimSpace(in.CommitSHA),
			RepoID:       in.RepoID,
			Branch:       in.Branch,
			ACRefs:       ensureJSONArr(in.ACRefs),
			FilesChanged: filesJSON,
			VerifyPassed: in.VerifyPassed,
			Note:         in.Note,
			CreatedAt:    now,
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "work_item_id"}, {Name: "commit_sha"}},
				DoUpdates: clause.AssignmentColumns([]string{"ac_refs", "files_changed", "verify_passed", "note"}),
			}).Create(commitRec).Error; err != nil {
				return err
			}
			if w.State == "pending" || w.State == "claimed" {
				_ = tx.Model(&WorkItem{}).Where("id = ?", w.ID).
					Updates(map[string]any{"state": "in_progress", "updated_at": now}).Error
			}
			// 自动物化 be_impl / fe_impl 实现回执块（开发零手写 Markdown）
			return s.refreshImplReceiptBlockTx(tx, &w, actorID)
		})
		if err != nil {
			return nil, errors.InternalError(fmt.Sprintf("关联 commit 失败: %v", err))
		}
		return commitRec, nil

	case "submit":
		if in.WorkItemID == "" {
			return nil, errors.BadRequest("work_item_id 不能为空")
		}
		var w WorkItem
		if err := db.Where("id = ?", in.WorkItemID).First(&w).Error; err != nil {
			return nil, errors.NotFound("工位不存在")
		}
		w.State = "submitted"
		w.UpdatedAt = now
		if err := db.Save(&w).Error; err != nil {
			return nil, errors.InternalError(fmt.Sprintf("提交工位失败: %v", err))
		}
		_ = db.Model(&model.Artifact{}).Where("id = ?", w.ArtifactID).
			Updates(map[string]any{"status": "reviewing", "updated_at": now}).Error
		return &w, nil

	default:
		return nil, errors.BadRequest("无效的 work_item action（支持 create|claim|link_commit|submit）")
	}
}

// refreshImplReceiptBlockTx 根据 dh_work_item_commit 自动物化 be_impl / fe_impl 的摘要回执块。
func (s *Service) refreshImplReceiptBlockTx(tx *gorm.DB, w *WorkItem, actorID string) error {
	var commits []WorkItemCommit
	if err := tx.Where("work_item_id = ?", w.ID).Order("created_at ASC").Find(&commits).Error; err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "### 自动实现回执（工位 `%s`）\n\n", w.ID)
	fmt.Fprintf(&b, "- 负责人：`%s`（%s）\n", w.AssigneeID, w.AssigneeRole)
	fmt.Fprintf(&b, "- 覆盖 AC：`%s`\n\n", string(w.ACRefs))
	fmt.Fprintf(&b, "| Commit | 验证通过 | 说明 |\n| --- | --- | --- |\n")
	for _, c := range commits {
		shortSHA := c.CommitSHA
		if len(shortSHA) > 10 {
			shortSHA = shortSHA[:10]
		}
		status := "未验证"
		if c.VerifyPassed {
			status = "通过"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", shortSHA, status, strings.ReplaceAll(c.Note, "|", "/"))
	}
	md := b.String()
	anchor := "receipt." + w.ID
	now := time.Now().UTC()

	var existing model.Block
	err := tx.Where("artifact_id = ? AND anchor = ?", w.ArtifactID, anchor).First(&existing).Error
	if err == nil {
		existing.ContentMD = md
		existing.ContentHash = contenthash.DigestMarkdown(md)
		existing.Rev++
		existing.UpdatedBy = actorID
		existing.UpdatedAt = now
		return tx.Save(&existing).Error
	}
	return tx.Create(&model.Block{
		ID:          newID("blk"),
		ArtifactID:  w.ArtifactID,
		Anchor:      anchor,
		ContentMD:   md,
		ContentHash: contenthash.DigestMarkdown(md),
		Origin:      model.OriginHuman,
		Rev:         1,
		UpdatedBy:   actorID,
		UpdatedAt:   now,
	}).Error
}

func (s *Service) ListWorkItems(ctx context.Context, reqID, assigneeID string) ([]MyWorkItemRow, error) {
	sql := `SELECT * FROM v_my_workitem WHERE 1=1`
	var args []any
	if strings.TrimSpace(reqID) != "" {
		sql += " AND req_id = ?"
		args = append(args, reqID)
	}
	if strings.TrimSpace(assigneeID) != "" {
		sql += " AND assignee_id = ?"
		args = append(args, assigneeID)
	}
	sql += " ORDER BY updated_at DESC"
	var rows []MyWorkItemRow
	if err := s.store.DB(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询工位列表失败: %v", err))
	}
	return rows, nil
}

func (s *Service) ListACCoverage(ctx context.Context, reqID string) ([]ACCoverageRow, error) {
	var rows []ACCoverageRow
	if err := s.store.DB(ctx).Raw(`SELECT * FROM v_ac_impl_coverage WHERE req_id = ? ORDER BY ac_ref ASC`, reqID).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询 AC 覆盖矩阵失败: %v", err))
	}
	return rows, nil
}

func (s *Service) ListCodeAnchoredReviews(ctx context.Context, reqID string) ([]CodeAnchoredReviewRow, error) {
	var rows []CodeAnchoredReviewRow
	if err := s.store.DB(ctx).Raw(`SELECT * FROM v_code_anchored_review WHERE req_id = ? ORDER BY created_at DESC`, reqID).Scan(&rows).Error; err != nil {
		return nil, errors.InternalError(fmt.Sprintf("查询代码锚定评审失败: %v", err))
	}
	return rows, nil
}

// ExportOfflineHTML 导出自包含单 HTML 静态快照（零外链、内嵌 JSON，供离线/会议室评审）。
func (s *Service) ExportOfflineHTML(ctx context.Context, artifactID string) (string, error) {
	art, blocks, err := s.GetArtifactWithBlocks(ctx, artifactID, nil)
	if err != nil {
		return "", err
	}
	payloadJSON, _ := json.MarshalIndent(map[string]any{
		"artifact": art,
		"blocks":   blocks,
		"exported": time.Now().UTC().Format(time.RFC3339),
	}, "", "  ")

	var blocksHTML strings.Builder
	for _, blk := range blocks {
		fmt.Fprintf(&blocksHTML,
			`<section class="blk"><div class="blk-head"><code>%s</code><span class="tag">%s · rev %d</span></div><pre>%s</pre></section>`,
			html.EscapeString(blk.Anchor),
			html.EscapeString(blk.Origin),
			blk.Rev,
			html.EscapeString(blk.ContentMD),
		)
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<title>%s · %s (DevHub 离线快照)</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei", sans-serif; color: #111; background: #fff; max-width: 860px; margin: 32px auto; padding: 0 20px; line-height: 1.65; }
  header { border-bottom: 1px solid #d4d4d4; padding-bottom: 12px; margin-bottom: 24px; }
  h1 { font-size: 20px; margin: 0 0 6px; font-weight: 600; }
  .meta { font-size: 12px; color: #666; font-family: ui-monospace, SFMono-Regular, monospace; }
  .blk { border: 1px solid #e5e5e5; border-radius: 3px; margin-bottom: 16px; padding: 14px 16px; }
  .blk-head { display: flex; justify-content: space-between; font-size: 12px; margin-bottom: 8px; border-bottom: 1px solid #f0f0f0; padding-bottom: 6px; }
  .tag { color: #555; font-family: ui-monospace, monospace; }
  pre { white-space: pre-wrap; margin: 0; font-family: inherit; font-size: 14px; }
</style>
</head>
<body>
<header>
  <h1>%s</h1>
  <div class="meta">kind=%s | version=%s | status=%s | hash=%s</div>
</header>
%s
<script id="devhub-snapshot" type="application/json">%s</script>
</body>
</html>`,
		html.EscapeString(art.Title),
		html.EscapeString(art.Version),
		html.EscapeString(art.Title),
		html.EscapeString(art.Kind),
		html.EscapeString(art.Version),
		html.EscapeString(art.Status),
		html.EscapeString(art.ContentHash),
		blocksHTML.String(),
		strings.ReplaceAll(string(payloadJSON), "</script>", `<\/script>`),
	), nil
}
