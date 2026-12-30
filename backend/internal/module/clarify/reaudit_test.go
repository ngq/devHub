package clarify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/gorm"
)

func newTestReauditService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	ddls := []string{
		`CREATE TABLE dh_repo (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			name TEXT NOT NULL,
			local_path TEXT NOT NULL DEFAULT '',
			remote_url TEXT NOT NULL DEFAULT '',
			auth_token TEXT NOT NULL DEFAULT '',
			default_branch TEXT NOT NULL DEFAULT 'main',
			head_commit TEXT NOT NULL DEFAULT '',
			head_branch TEXT NOT NULL DEFAULT '',
			probe_mode TEXT NOT NULL DEFAULT 'readonly',
			sync_status TEXT NOT NULL DEFAULT 'idle',
			sync_error TEXT NOT NULL DEFAULT '',
			last_synced_at DATETIME,
			last_probed_at DATETIME,
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_req (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			key TEXT NOT NULL,
			title TEXT NOT NULL,
			status TEXT NOT NULL,
			current_stage TEXT NOT NULL,
			version TEXT NOT NULL,
			version_major INTEGER NOT NULL,
			version_minor INTEGER NOT NULL,
			target_repo_id TEXT NOT NULL DEFAULT '',
			target_branch TEXT NOT NULL DEFAULT '',
			risk_level TEXT NOT NULL DEFAULT 'standard',
			archived_at DATETIME NULL DEFAULT NULL,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_grounding (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			repo_id TEXT NOT NULL,
			commit_sha TEXT NOT NULL,
			read_files TEXT NOT NULL DEFAULT '[]',
			symbols TEXT NOT NULL DEFAULT '[]',
			created_at DATETIME NOT NULL,
			UNIQUE (req_id, repo_id, commit_sha)
		)`,
		`CREATE TABLE dh_code_drift (
			id TEXT PRIMARY KEY,
			grounding_id TEXT NOT NULL,
			req_id TEXT NOT NULL,
			repo_id TEXT NOT NULL,
			base_commit TEXT NOT NULL,
			head_commit TEXT NOT NULL,
			drift_level TEXT NOT NULL,
			changed_files TEXT NOT NULL DEFAULT '[]',
			hit_files TEXT NOT NULL DEFAULT '[]',
			hit_symbols TEXT NOT NULL DEFAULT '[]',
			probed_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_drift_waiver (
			id TEXT PRIMARY KEY,
			code_drift_id TEXT NOT NULL,
			req_id TEXT NOT NULL,
			actor_id TEXT NOT NULL,
			reason TEXT NOT NULL,
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_change_point (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT,
			code TEXT NOT NULL,
			type TEXT NOT NULL,
			req_text TEXT NOT NULL DEFAULT '',
			current_ TEXT NOT NULL DEFAULT '',
			target TEXT NOT NULL DEFAULT '',
			symbol_refs TEXT NOT NULL DEFAULT '[]',
			gap TEXT NOT NULL DEFAULT '',
			affects TEXT NOT NULL DEFAULT '[]',
			cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_entry (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			code TEXT NOT NULL,
			group_key TEXT NOT NULL DEFAULT 'general',
			severity TEXT NOT NULL DEFAULT 'medium',
			title TEXT NOT NULL,
			kind TEXT NOT NULL DEFAULT 'requirement',
			body_md TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0,
			rev INTEGER NOT NULL DEFAULT 1,
			updated_at DATETIME NOT NULL,
			UNIQUE (req_id, code)
		)`,
		`CREATE TABLE dh_question (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT,
			code TEXT NOT NULL,
			round INTEGER NOT NULL DEFAULT 1,
			text TEXT NOT NULL,
			options TEXT NOT NULL DEFAULT '[]',
			recommended TEXT NOT NULL DEFAULT '',
			affects TEXT NOT NULL DEFAULT '[]',
			reason TEXT NOT NULL DEFAULT '',
			cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			blocking BOOLEAN NOT NULL DEFAULT 0,
			depends_on TEXT NOT NULL DEFAULT '[]',
			answer_status TEXT NOT NULL DEFAULT 'unanswered',
			answer TEXT NOT NULL DEFAULT '',
			answer_note TEXT NOT NULL DEFAULT '',
			answered_by TEXT NOT NULL DEFAULT '',
			answered_at DATETIME,
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_resolution (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT,
			question_id TEXT,
			conclusion TEXT NOT NULL,
			evidence TEXT NOT NULL DEFAULT '',
			source_refs TEXT NOT NULL DEFAULT '[]',
			resolved_by TEXT NOT NULL,
			actor_role TEXT NOT NULL,
			base_rev INTEGER,
			base_hash TEXT NOT NULL DEFAULT '',
			supersedes TEXT,
			action TEXT NOT NULL,
			resolved_at DATETIME NOT NULL
		)`,
		`CREATE TRIGGER trg_dh_resolution_append_only_delete
		 BEFORE DELETE ON dh_resolution
		 BEGIN
			SELECT RAISE(ABORT, 'dh_resolution is append-only');
		 END`,
		`CREATE TABLE dh_entry_receipt (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT NOT NULL,
			resolution_id TEXT NOT NULL,
			action TEXT NOT NULL,
			actor_id TEXT NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_assumption (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT,
			decision TEXT NOT NULL,
			source_refs TEXT NOT NULL DEFAULT '[]',
			trigger_cond TEXT NOT NULL DEFAULT '',
			cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			affects TEXT NOT NULL DEFAULT '[]',
			origin TEXT NOT NULL DEFAULT 'ai',
			status TEXT NOT NULL DEFAULT 'open',
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_decision (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT,
			code TEXT NOT NULL,
			statement TEXT NOT NULL,
			observable BOOLEAN NOT NULL DEFAULT 1,
			resolved_by TEXT NOT NULL DEFAULT 'unresolved',
			affects TEXT NOT NULL DEFAULT '[]',
			trigger_cond TEXT NOT NULL DEFAULT '',
			cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			created_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_artifact (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			stage TEXT NOT NULL,
			title TEXT NOT NULL,
			status TEXT NOT NULL,
			owner_role TEXT NOT NULL,
			owner_actor TEXT,
			version TEXT NOT NULL,
			content_hash TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_block (
			id TEXT PRIMARY KEY,
			artifact_id TEXT NOT NULL,
			entry_id TEXT,
			anchor TEXT NOT NULL,
			content_md TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL DEFAULT '',
			origin TEXT NOT NULL DEFAULT 'ai',
			rev INTEGER NOT NULL DEFAULT 1,
			updated_by TEXT NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL,
			UNIQUE (artifact_id, anchor)
		)`,
		`CREATE TABLE dh_verification_item (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			code TEXT NOT NULL,
			cp_id TEXT NOT NULL DEFAULT '',
			fact_needed TEXT NOT NULL,
			required_material TEXT NOT NULL DEFAULT '',
			owner_role TEXT NOT NULL DEFAULT 'dev',
			due_stage TEXT NOT NULL DEFAULT 's2_freeze',
			impact TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'open',
			result TEXT NOT NULL DEFAULT '',
			evidence TEXT NOT NULL DEFAULT '',
			linked_entry_id TEXT NOT NULL DEFAULT '',
			verified_by TEXT NOT NULL DEFAULT '',
			verified_at DATETIME,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL,
			UNIQUE (req_id, code)
		)`,
		`CREATE TABLE dh_source_coverage (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			source_key TEXT NOT NULL,
			source_kind TEXT NOT NULL DEFAULT 'section',
			status TEXT NOT NULL DEFAULT 'unchecked',
			cp_refs TEXT NOT NULL DEFAULT '[]',
			note TEXT NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL,
			UNIQUE (req_id, source_key)
		)`,
		`CREATE TABLE dh_review_batch (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			req_version TEXT NOT NULL DEFAULT '',
			trigger_reasons TEXT NOT NULL DEFAULT '[]',
			prd_hash TEXT NOT NULL DEFAULT '',
			skill_version TEXT NOT NULL DEFAULT '',
			code_commit TEXT NOT NULL DEFAULT '',
			idempotency_key TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'draft',
			summary TEXT NOT NULL DEFAULT '{}',
			unchecked_sources TEXT NOT NULL DEFAULT '[]',
			created_by TEXT NOT NULL DEFAULT '',
			actor_kind TEXT NOT NULL DEFAULT 'human',
			reviewed_at DATETIME NOT NULL,
			merged_at DATETIME,
			merged_by TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE UNIQUE INDEX idx_dh_review_batch_idemp ON dh_review_batch(req_id, idempotency_key) WHERE idempotency_key <> ''`,
		`CREATE TABLE dh_review_candidate (
			id TEXT PRIMARY KEY,
			batch_id TEXT NOT NULL,
			req_id TEXT NOT NULL,
			target_type TEXT NOT NULL,
			action TEXT NOT NULL,
			target_id TEXT NOT NULL DEFAULT '',
			target_code TEXT NOT NULL DEFAULT '',
			expect_rev INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL DEFAULT '',
			evidence TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			before_snapshot TEXT NOT NULL DEFAULT '{}',
			after_payload TEXT NOT NULL DEFAULT '{}',
			owner_role TEXT NOT NULL DEFAULT 'product',
			due_stage TEXT NOT NULL DEFAULT 's2_freeze',
			impact_summary TEXT NOT NULL DEFAULT '',
			merge_status TEXT NOT NULL DEFAULT 'pending',
			merged_target_id TEXT NOT NULL DEFAULT '',
			merge_message TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		)`,
		`CREATE TABLE dh_idempotency_receipt (
			req_id TEXT NOT NULL,
			scope TEXT NOT NULL,
			idempotency_key TEXT NOT NULL,
			response_json TEXT NOT NULL DEFAULT '{}',
			created_by TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			PRIMARY KEY (req_id, scope, idempotency_key)
		)`,
		`CREATE VIEW v_entry_state AS
		WITH latest_decision AS (
			SELECT r.entry_id, r.action, r.base_hash, r.id, r.resolved_at,
			       ROW_NUMBER() OVER (PARTITION BY r.entry_id ORDER BY r.resolved_at DESC, r.id DESC) AS rn
			FROM dh_resolution r
			WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'reopened', 'dismissed')
		),
		latest_ack AS (
			SELECT r.entry_id, MAX(r.resolved_at) AS ack_at
			FROM dh_resolution r
			WHERE r.entry_id IS NOT NULL AND r.action IN ('resolved', 'ack_reply', 'dismissed')
			GROUP BY r.entry_id
		),
		latest_question_comment AS (
			SELECT r.entry_id, MAX(r.resolved_at) AS comment_at
			FROM dh_resolution r
			WHERE r.entry_id IS NOT NULL AND r.action = 'comment' AND r.actor_role NOT IN ('product', 'admin')
			GROUP BY r.entry_id
		),
		latest_receipt AS (
			SELECT rc.entry_id, rc.resolution_id, rc.action,
			       ROW_NUMBER() OVER (PARTITION BY rc.entry_id ORDER BY rc.created_at DESC, rc.id DESC) AS rn
			FROM dh_entry_receipt rc
		)
		SELECT
			e.id AS entry_id,
			e.req_id,
			e.code,
			e.group_key,
			e.severity,
			CASE
				WHEN ld.id IS NULL THEN 'open'
				WHEN ld.action = 'dismissed' THEN 'dismissed'
				WHEN ld.action = 'reopened' THEN 'reopened'
				WHEN ld.base_hash IS NOT NULL AND ld.base_hash <> '' AND ld.base_hash <> COALESCE(NULLIF(b.content_hash, ''), e.content_hash, '') THEN 'stale'
				ELSE 'clarified'
			END AS state,
			CASE WHEN COALESCE(ld.action, '') <> 'dismissed'
			      AND lqc.comment_at IS NOT NULL
			      AND (la.ack_at IS NULL OR lqc.comment_at > la.ack_at)
			     THEN 1 ELSE 0 END AS awaiting_reply,
			CASE WHEN ld.id IS NOT NULL
			      AND ld.action = 'resolved'
			      AND (ld.base_hash IS NULL OR ld.base_hash = '' OR ld.base_hash = COALESCE(NULLIF(b.content_hash, ''), e.content_hash, ''))
			      AND lr.resolution_id = ld.id
			      AND lr.action = 'applied'
			     THEN 1 ELSE 0 END AS applied,
			ld.id AS latest_resolution_id,
			ld.base_hash AS resolved_against_hash,
			COALESCE(NULLIF(b.content_hash, ''), e.content_hash, '') AS current_hash,
			CASE WHEN EXISTS (
				SELECT 1 FROM dh_question q WHERE q.entry_id = e.id AND q.answer_status <> 'unanswered'
			) THEN 1 ELSE 0 END AS has_answer
		FROM dh_entry e
		LEFT JOIN latest_decision ld ON ld.entry_id = e.id AND ld.rn = 1
		LEFT JOIN latest_ack la ON la.entry_id = e.id
		LEFT JOIN latest_question_comment lqc ON lqc.entry_id = e.id
		LEFT JOIN latest_receipt lr ON lr.entry_id = e.id AND lr.rn = 1
		LEFT JOIN dh_block b ON b.entry_id = e.id`,
		`CREATE VIEW v_req_residual AS
		SELECT
			r.id AS req_id,
			r.key AS req_key,
			r.status,
			r.current_stage,
			r.version,
			SUM(CASE WHEN d.id IS NOT NULL AND COALESCE(es.state, '') <> 'dismissed' THEN 1 ELSE 0 END) AS residual_count
		FROM dh_req r
		LEFT JOIN dh_decision d ON d.req_id = r.id AND d.observable = 1 AND d.resolved_by = 'unresolved'
		LEFT JOIN v_entry_state es ON es.entry_id = d.entry_id
		GROUP BY r.id`,
	}
	for _, ddl := range ddls {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("exec ddl failed: %v\nsql: %s", err, ddl)
		}
	}
	data := datainfra.NewData(db)
	store := NewStore(data)
	return NewService(store), db
}

func seedRawPRD(t *testing.T, db *gorm.DB, reqID, contentMD string) (string, string) {
	t.Helper()
	now := time.Now().UTC()
	var art model.Artifact
	if err := db.Where("req_id = ? AND kind = ?", reqID, "req_spec").First(&art).Error; err != nil {
		art = model.Artifact{
			ID:          newID("art"),
			ReqID:       reqID,
			Kind:        "req_spec",
			Stage:       model.StageClarify,
			Title:       "PRD 基线",
			Status:      "draft",
			OwnerRole:   "product",
			Version:     "v0.1",
			ContentHash: contenthash.DigestMarkdown(contentMD),
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := db.Create(&art).Error; err != nil {
			t.Fatalf("create req_spec: %v", err)
		}
	}
	var blk model.Block
	if err := db.Where("artifact_id = ? AND anchor = ?", art.ID, "raw_prd").First(&blk).Error; err == nil {
		blk.ContentMD = contentMD
		blk.ContentHash = contenthash.DigestMarkdown(contentMD)
		blk.Rev++
		blk.UpdatedAt = now
		if err := db.Save(&blk).Error; err != nil {
			t.Fatalf("update raw_prd: %v", err)
		}
		return art.ID, blk.ID
	}
	blk = model.Block{
		ID:          newID("blk"),
		ArtifactID:  art.ID,
		Anchor:      "raw_prd",
		ContentMD:   contentMD,
		ContentHash: contenthash.DigestMarkdown(contentMD),
		Origin:      model.OriginHuman,
		Rev:         1,
		UpdatedAt:   now,
	}
	if err := db.Create(&blk).Error; err != nil {
		t.Fatalf("create raw_prd: %v", err)
	}
	return art.ID, blk.ID
}

func TestSoftArchiveDeleteReq(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)

	req1, err := svc.CreateReq(ctx, "ws_1", "REQ-DEL-1", "待软归档需求")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}
	req2, err := svc.CreateReq(ctx, "ws_1", "REQ-KEEP-2", "保留需求")
	if err != nil {
		t.Fatalf("CreateReq 2: %v", err)
	}

	// 写入一条澄清条目和只追加 resolution，确保物理删除会受审计约束，而软归档完全安全
	up, err := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: req1.ID,
		Entries: []model.Entry{
			{Code: "Q1", GroupKey: "order", Severity: "high", Title: "是否支持部分退款", BodyMD: "详情"},
		},
	})
	if err != nil || up.OKCount != 1 {
		t.Fatalf("BatchUpsert: %+v err=%v", up, err)
	}
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:      req1.ID,
		EntryID:    up.Results[0].ID,
		Action:     "resolved",
		Conclusion: "支持部分退款",
		ActorID:    "u:1",
		ActorRole:  "product",
	}); err != nil {
		t.Fatalf("ResolveAdd: %v", err)
	}

	// 执行软归档删除
	if err := svc.DeleteReq(ctx, req1.ID); err != nil {
		t.Fatalf("DeleteReq failed: %v", err)
	}

	// 数据库行仍然存在且 archived_at 非空
	var raw model.Req
	if err := db.Where("id = ?", req1.ID).First(&raw).Error; err != nil {
		t.Fatalf("archived req row should still exist in DB: %v", err)
	}
	if raw.ArchivedAt == nil {
		t.Fatal("expected archived_at to be populated")
	}

	// GetReq / ListReqs / UpdateReq 默认排除已归档需求
	if _, err := svc.GetReq(ctx, req1.ID); err == nil {
		t.Fatal("expected GetReq on archived req to return NotFound")
	}
	if _, err := svc.UpdateReq(ctx, req1.ID, "", "改名"); err == nil {
		t.Fatal("expected UpdateReq on archived req to return NotFound")
	}
	if err := svc.DeleteReq(ctx, req1.ID); err == nil {
		t.Fatal("expected second DeleteReq on archived req to return NotFound")
	}

	list, err := svc.ListReqs(ctx, "ws_1")
	if err != nil {
		t.Fatalf("ListReqs: %v", err)
	}
	if len(list) != 1 || list[0].ID != req2.ID {
		t.Fatalf("expected only active req2 in ListReqs, got %+v", list)
	}
}

func TestDismissAndReopenEntryLifecycle(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-DIS-1", "撤回与恢复测试")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}
	up, err := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{Code: "Q1", GroupKey: "pay", Severity: "blocking", Title: "是否需要二期分账", BodyMD: "需确认是否在当前版本范围"},
		},
	})
	if err != nil || up.OKCount != 1 {
		t.Fatalf("BatchUpsert: %+v err=%v", up, err)
	}
	entryID := up.Results[0].ID

	// 关联一条未决 decision，用于验证 v_req_residual 排除 dismissed
	if _, err := svc.store.UpsertDecision(ctx, &Decision{
		ReqID:      reqObj.ID,
		EntryID:    &entryID,
		Code:       "D1",
		Statement:  "分账开关",
		Observable: true,
		ResolvedBy: "unresolved",
	}); err != nil {
		t.Fatalf("UpsertDecision: %v", err)
	}

	// 1. 缺少原因与依据应拒绝
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:   reqObj.ID,
		EntryID: entryID,
		Action:  "dismissed",
		ActorID: "u:2",
	}); err == nil {
		t.Fatal("expected dismissed without conclusion/evidence to fail")
	}

	// 2. base_rev 不一致应返回 ConflictDetail
	wrongRev := 99
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:      reqObj.ID,
		EntryID:    entryID,
		Action:     "dismissed",
		Conclusion: "不在本期范围",
		BaseRev:    &wrongRev,
		ActorID:    "u:2",
	}); err == nil {
		t.Fatal("expected base_rev mismatch to conflict")
	}

	// 3. 非产品角色先发表一条追问（产生 awaiting_reply=true），随后撤回应清除 awaiting_reply
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:      reqObj.ID,
		EntryID:    entryID,
		Action:     "comment",
		Conclusion: "开发追问：是否要做？",
		ActorID:    "u:dev",
		ActorRole:  "dev",
	}); err != nil {
		t.Fatalf("comment: %v", err)
	}

	cur, err := svc.store.GetEntryState(ctx, entryID)
	if err != nil || !cur.AwaitingReply {
		t.Fatalf("expected awaiting_reply=true before dismiss, got %+v err=%v", cur, err)
	}

	baseRev := cur.Rev
	time.Sleep(2 * time.Millisecond)
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:      reqObj.ID,
		EntryID:    entryID,
		Action:     "dismissed",
		Conclusion: "需求评审确认二期再做，本期移出范围",
		Evidence:   "评审纪要 #2026-12-29",
		BaseRev:    &baseRev,
		BaseHash:   cur.CurrentHash,
		ActorID:    "u:pm",
		ActorRole:  "product",
	}); err != nil {
		t.Fatalf("dismiss failed: %v", err)
	}

	dismissedList, err := svc.ListEntryStates(ctx, reqObj.ID, "", "", "dismissed")
	if err != nil || len(dismissedList) != 1 {
		t.Fatalf("expected 1 dismissed entry, got %+v err=%v", dismissedList, err)
	}
	if dismissedList[0].State != "dismissed" || dismissedList[0].AwaitingReply ||
		dismissedList[0].DismissedReason != "需求评审确认二期再做，本期移出范围" {
		t.Fatalf("unexpected dismissed entry state: %+v", dismissedList[0])
	}

	// 验证 v_req_residual 排除已撤回条目对应的未决决策
	var residual int64
	if err := db.Raw(`SELECT residual_count FROM v_req_residual WHERE req_id = ?`, reqObj.ID).Scan(&residual).Error; err != nil {
		t.Fatalf("query residual: %v", err)
	}
	if residual != 0 {
		t.Fatalf("expected residual_count=0 when entry is dismissed, got %d", residual)
	}

	// 4. reopened 恢复并保留历史
	time.Sleep(2 * time.Millisecond)
	reopenRev := dismissedList[0].Rev
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:      reqObj.ID,
		EntryID:    entryID,
		Action:     "reopened",
		Conclusion: "客户要求一期恢复分账功能",
		BaseRev:    &reopenRev,
		ActorID:    "u:pm",
		ActorRole:  "product",
	}); err != nil {
		t.Fatalf("reopen failed: %v", err)
	}

	restored, err := svc.store.GetEntryState(ctx, entryID)
	if err != nil {
		t.Fatalf("GetEntryState after reopen: %v", err)
	}
	if restored.State != "reopened" || restored.DismissedReason != "" {
		t.Fatalf("expected state=reopened and empty dismissed_reason, got %+v", restored)
	}

	history, err := svc.ListResolutions(ctx, entryID)
	if err != nil || len(history) != 3 {
		t.Fatalf("expected 3 preserved resolution rows (comment, dismissed, reopened), got %d err=%v", len(history), err)
	}
	if history[1].Action != "dismissed" || history[2].Action != "reopened" || history[2].Supersedes == nil || *history[2].Supersedes != history[1].ID {
		t.Fatalf("unexpected resolution supersede chain: %+v", history)
	}
}

func TestBatchUpsert_IdempotencyAndRevOptimisticLock(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestReauditService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-IDEMP-1", "幂等与乐观锁测试")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}

	// 1. 首次带 idempotency_key 写入
	res1, err := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID:          reqObj.ID,
		IdempotencyKey: "upsert-key-001",
		Entries: []model.Entry{
			{Code: "Q1", GroupKey: "auth", Severity: "high", Title: "登录态有效期", BodyMD: "默认 7 天？"},
		},
	})
	if err != nil || res1.OKCount != 1 || res1.FailedCount != 0 {
		t.Fatalf("first BatchUpsert failed: %+v err=%v", res1, err)
	}
	entryID := res1.Results[0].ID

	// 2. 相同 idempotency_key 重放（即使入参不同也返回缓存回执，不创建新条目）
	res2, err := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID:          reqObj.ID,
		IdempotencyKey: "upsert-key-001",
		Entries: []model.Entry{
			{Code: "Q2", GroupKey: "auth", Severity: "low", Title: "不应被写入的新条目", BodyMD: "内容"},
		},
	})
	if err != nil || res2.OKCount != 1 || res2.Results[0].ID != entryID {
		t.Fatalf("idempotent replay mismatch: %+v err=%v", res2, err)
	}
	entries, _ := svc.ListEntryStates(ctx, reqObj.ID, "", "", "")
	if len(entries) != 1 || entries[0].Code != "Q1" {
		t.Fatalf("expected only Q1 after idempotent replay, got %+v", entries)
	}

	// 3. 传错误 rev 更新已有 entry -> 报告单条 REV_CONFLICT，不静默覆盖
	conflictRes, err := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{ID: entryID, Code: "Q1", Rev: 5, Title: "不应覆盖", BodyMD: "不应覆盖"},
		},
	})
	if err != nil || conflictRes.OKCount != 0 || conflictRes.FailedCount != 1 || conflictRes.Results[0].ErrorCode != "REV_CONFLICT" {
		t.Fatalf("expected REV_CONFLICT on stale rev, got %+v err=%v", conflictRes, err)
	}
	cur, _ := svc.store.GetEntry(ctx, entryID)
	if cur.Title != "登录态有效期" || cur.Rev != 1 {
		t.Fatalf("entry must not be overwritten on rev conflict: %+v", cur)
	}

	// 4. 传正确 rev=1 更新已有 entry -> 成功且 rev 升至 2
	okRes, err := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{ID: entryID, Code: "Q1", Rev: 1, Title: "登录态有效期（已细化）", BodyMD: "7 天 vs 30 天"},
		},
	})
	if err != nil || okRes.OKCount != 1 || okRes.FailedCount != 0 {
		t.Fatalf("expected update with matching rev=1 to succeed, got %+v err=%v", okRes, err)
	}
	cur2, _ := svc.store.GetEntry(ctx, entryID)
	if cur2.Title != "登录态有效期（已细化）" || cur2.Rev != 2 {
		t.Fatalf("expected rev=2 after update, got %+v", cur2)
	}
}

func TestPreviewReaudit_BaselineDriftAndListHints(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-PREV-1", "基线漂移预览测试")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}

	// 1. 空白需求（无 PRD 无条目）-> no_baseline 但 recommended_hint 为空
	p0, err := svc.PreviewReaudit(ctx, reqObj.ID)
	if err != nil {
		t.Fatalf("PreviewReaudit empty: %v", err)
	}
	if p0.RecommendedHint != "" || len(p0.TriggerReasons) != 1 || p0.TriggerReasons[0] != "no_baseline" {
		t.Fatalf("unexpected empty preview: %+v", p0)
	}

	// 2. 写入 PRD -> recommended_hint = "尚未核实"，且 ListReqs / GetReqDetail 携带提示
	seedRawPRD(t, db, reqObj.ID, "# 订单退款需求\n支持 7 天无理由退款。")
	p1, err := svc.PreviewReaudit(ctx, reqObj.ID)
	if err != nil {
		t.Fatalf("PreviewReaudit with PRD: %v", err)
	}
	if p1.Baseline.PRDHash == "" || p1.Baseline.SkillVersion != CurrentSkillVersion || p1.RecommendedHint != "尚未核实" {
		t.Fatalf("unexpected preview with PRD: %+v", p1)
	}

	list, err := svc.ListReqs(ctx, "ws_1")
	if err != nil || len(list) != 1 || list[0].ReauditHint != "尚未核实" {
		t.Fatalf("ListReqs should carry reaudit_hint=尚未核实, got %+v err=%v", list, err)
	}
	detail, err := svc.GetReqDetail(ctx, reqObj.ID)
	if err != nil || detail.ReauditHint != "尚未核实" {
		t.Fatalf("GetReqDetail should carry reaudit_hint=尚未核实, got %+v err=%v", detail, err)
	}

	// 3. 绑定仓库与接地 + 无关提交（drift_level=none）-> 不应误报 code_drift
	now := time.Now().UTC()
	db.Create(&model.Repo{ID: "repo_1", WorkspaceID: "ws_1", Name: "core", HeadCommit: "commit_head_2", CreatedAt: now})
	_, _ = svc.UpdateReqTarget(ctx, reqObj.ID, "repo_1", "main")
	grd, err := svc.store.UpsertGrounding(ctx, &Grounding{
		ReqID:     reqObj.ID,
		RepoID:    "repo_1",
		CommitSHA: "commit_base_1",
		ReadFiles: json.RawMessage(`["internal/order/refund.go"]`),
	})
	if err != nil {
		t.Fatalf("UpsertGrounding: %v", err)
	}
	db.Exec(`INSERT INTO dh_code_drift (id, grounding_id, req_id, repo_id, base_commit, head_commit, drift_level, changed_files, hit_files, hit_symbols, probed_at)
		VALUES (?, ?, ?, ?, ?, ?, 'none', '["README.md"]', '[]', '[]', ?)`,
		"drf_none", grd.ID, reqObj.ID, "repo_1", "commit_base_1", "commit_head_2", now)

	// 保存一次匹配当前基线的复审批次
	saved, err := svc.SaveReviewBatch(ctx, reqObj.ID, SaveReviewBatchInput{
		IdempotencyKey: "base-batch-1",
	}, "u:1", "human")
	if err != nil {
		t.Fatalf("SaveReviewBatch: %v", err)
	}
	if saved.Batch.CodeCommit != "commit_base_1" {
		t.Fatalf("expected code_commit=commit_base_1 from grounding, got %q", saved.Batch.CodeCommit)
	}

	// 无关提交不触发复审提示
	p2, err := svc.PreviewReaudit(ctx, reqObj.ID)
	if err != nil {
		t.Fatalf("PreviewReaudit clean: %v", err)
	}
	if p2.RecommendedHint != "" || len(p2.TriggerReasons) != 0 || len(p2.Baseline.CodeDriftFiles) != 0 {
		t.Fatalf("unrelated repo commit must not trigger false positive: %+v", p2)
	}

	// 4. 修改 PRD + 产生接地文件漂移（drift_level=file）-> 同时触发 prd_changed 与 code_drift
	seedRawPRD(t, db, reqObj.ID, "# 订单退款需求 v2\n新增部分退款阶梯手续费规则。")
	db.Exec(`INSERT INTO dh_code_drift (id, grounding_id, req_id, repo_id, base_commit, head_commit, drift_level, changed_files, hit_files, hit_symbols, probed_at)
		VALUES (?, ?, ?, ?, ?, ?, 'file', '["internal/order/refund.go"]', '["internal/order/refund.go"]', '[]', ?)`,
		"drf_file", grd.ID, reqObj.ID, "repo_1", "commit_base_1", "commit_head_3", now.Add(time.Minute))

	p3, err := svc.PreviewReaudit(ctx, reqObj.ID)
	if err != nil {
		t.Fatalf("PreviewReaudit drifted: %v", err)
	}
	if p3.RecommendedHint != "建议复审" || len(p3.Baseline.CodeDriftFiles) != 1 || p3.Baseline.CodeDriftFiles[0] != "internal/order/refund.go" {
		t.Fatalf("expected code_drift & 建议复审, got %+v", p3)
	}
	hasPRD, hasDrift := false, false
	for _, r := range p3.TriggerReasons {
		if r == "prd_changed" {
			hasPRD = true
		}
		if r == "code_drift" {
			hasDrift = true
		}
	}
	if !hasPRD || !hasDrift {
		t.Fatalf("expected prd_changed and code_drift in trigger_reasons, got %+v", p3.TriggerReasons)
	}
}

func TestSaveAndGetReviewBatch_IdempotencyAndStats(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestReauditService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-SAVE-1", "批次保存与互斥统计")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}
	up, _ := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{Code: "Q1", GroupKey: "order", Severity: "high", Title: "已有条目一", BodyMD: "原始说明"},
		},
	})
	entryID := up.Results[0].ID

	// 非法 target_type 拒绝
	if _, err := svc.SaveReviewBatch(ctx, reqObj.ID, SaveReviewBatchInput{
		Candidates: []SaveReviewCandidateInput{{TargetType: "invalid", Action: "add", Title: "x"}},
	}, "ai:bot", "ai"); err == nil {
		t.Fatal("expected invalid target_type to fail")
	}
	// 非法 action 拒绝
	if _, err := svc.SaveReviewBatch(ctx, reqObj.ID, SaveReviewBatchInput{
		Candidates: []SaveReviewCandidateInput{{TargetType: "entry", Action: "delete", Title: "x"}},
	}, "ai:bot", "ai"); err == nil {
		t.Fatal("expected invalid action to fail")
	}

	// AI 允许保存复审批次，自动填充 before_snapshot，并计算互斥统计
	in := SaveReviewBatchInput{
		IdempotencyKey:   "save-batch-001",
		UncheckedSources: []string{"sec-4-附件模糊"},
		Candidates: []SaveReviewCandidateInput{
			{TargetType: model.CandidateTargetEntry, Action: model.CandidateActionKeep, TargetID: entryID, Title: "保留 Q1"},
			{TargetType: model.CandidateTargetEntry, Action: model.CandidateActionRevise, TargetCode: "Q1", Title: "修订 Q1", Reason: "补充边界"},
			{TargetType: model.CandidateTargetEntry, Action: model.CandidateActionDismiss, TargetID: entryID, Title: "撤回示例", Reason: "过时"},
			{TargetType: model.CandidateTargetEntry, Action: model.CandidateActionReviewNeeded, TargetID: entryID, Title: "需复核示例", Reason: "冲突"},
			{TargetType: model.CandidateTargetVerification, Action: model.CandidateActionAdd, Title: "新增核实事项"},
			{TargetType: model.CandidateTargetAcceptance, Action: model.CandidateActionAdd, Title: "新增 AC"},
		},
	}
	res1, err := svc.SaveReviewBatch(ctx, reqObj.ID, in, "ai:claude", "ai")
	if err != nil {
		t.Fatalf("SaveReviewBatch failed: %v", err)
	}
	if res1.IdempotentReplay || res1.Batch.ActorKind != "ai" || len(res1.Candidates) != 6 {
		t.Fatalf("unexpected save result: %+v", res1)
	}
	// before_snapshot 应自动回填自数据库
	if !strings.Contains(string(res1.Candidates[1].BeforeSnapshot), "已有条目一") || res1.Candidates[1].TargetID != entryID {
		t.Fatalf("expected auto-filled before_snapshot & target_id, got snap=%s id=%s", string(res1.Candidates[1].BeforeSnapshot), res1.Candidates[1].TargetID)
	}
	if res1.Stats.Keep != 1 || res1.Stats.Revise != 1 || res1.Stats.Dismiss != 1 ||
		res1.Stats.ReviewNeeded != 1 || res1.Stats.Unchecked != 1 || res1.Stats.OriginalTotal != 4 ||
		res1.Stats.NewTotal != 2 || res1.Stats.NewByType["verification"] != 1 || res1.Stats.NewByType["acceptance"] != 1 {
		t.Fatalf("unexpected mutually-exclusive stats: %+v", res1.Stats)
	}

	// 同 idempotency_key 重放
	res2, err := svc.SaveReviewBatch(ctx, reqObj.ID, in, "ai:claude", "ai")
	if err != nil || !res2.IdempotentReplay || res2.Batch.ID != res1.Batch.ID {
		t.Fatalf("expected idempotent replay with same batch ID, got %+v err=%v", res2, err)
	}

	// GetReviewBatch & ListReviewBatches
	detail, err := svc.GetReviewBatch(ctx, res1.Batch.ID)
	if err != nil || detail.Batch.ID != res1.Batch.ID || len(detail.Candidates) != 6 || detail.Stats.OriginalTotal != 4 {
		t.Fatalf("GetReviewBatch mismatch: %+v err=%v", detail, err)
	}
	batches, err := svc.ListReviewBatches(ctx, reqObj.ID)
	if err != nil || len(batches) != 1 {
		t.Fatalf("ListReviewBatches mismatch: %+v err=%v", batches, err)
	}
}

func TestMergeReviewBatch_AIForbidden(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestReauditService(t)

	reqObj, _ := svc.CreateReq(ctx, "ws_1", "REQ-AI-GUARD", "AI 禁合并测试")
	saved, err := svc.SaveReviewBatch(ctx, reqObj.ID, SaveReviewBatchInput{
		Candidates: []SaveReviewCandidateInput{
			{TargetType: model.CandidateTargetEntry, Action: model.CandidateActionAdd, Title: "新增澄清"},
		},
	}, "ai:bot", "ai")
	if err != nil {
		t.Fatalf("SaveReviewBatch: %v", err)
	}
	candID := saved.Candidates[0].ID

	if _, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, []string{candID}, "k1", "ai:bot", "product", "ai"); err == nil {
		t.Fatal("expected actorKind=ai to be forbidden on merge")
	} else if !strings.Contains(err.Error(), "AI 角色禁止直接合并复审候选") {
		t.Fatalf("unexpected forbidden message: %v", err)
	}

	if _, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, []string{candID}, "k2", "u:9", "ai", "human"); err == nil {
		t.Fatal("expected actorRole=ai to be forbidden on merge")
	}

	// 确认无任何条目被写入
	entries, _ := svc.ListEntryStates(ctx, reqObj.ID, "", "", "")
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries after AI forbidden merge, got %d", len(entries))
	}
}

func TestMergeReviewBatch_AllSixTargetTypesAndIdempotency(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-MERGE-ALL", "六大目标合并测试")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}

	// 预置既有对象：entry(revise/dismiss/review_needed), verification(dismiss), assumption(dismiss), confirmed AC block
	up, _ := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{Code: "Q1", GroupKey: "order", Severity: "high", Title: "旧条目 Q1", BodyMD: "旧正文"},
			{Code: "Q2", GroupKey: "order", Severity: "medium", Title: "待撤回条目 Q2", BodyMD: "过时问题"},
			{Code: "Q3", GroupKey: "order", Severity: "high", Title: "已答复需复核 Q3", BodyMD: "旧问题"},
		},
		Assumptions: []Assumption{
			{Decision: "默认按自然日计算", TriggerCond: "超时触发", CostIfWrong: "medium"},
		},
	})
	q1ID := up.Results[0].ID
	q2ID := up.Results[1].ID
	q3ID := up.Results[2].ID
	asmID := up.Results[3].ID

	// 给 Q3 写入一条已确认结论，确保 review_needed 不覆盖原结论
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:      reqObj.ID,
		EntryID:    q3ID,
		Action:     "resolved",
		Conclusion: "原产品结论：支持重试 3 次",
		ActorID:    "u:pm",
		ActorRole:  "product",
	}); err != nil {
		t.Fatalf("resolve Q3: %v", err)
	}

	verRes, _ := svc.BatchUpsertVerifications(ctx, reqObj.ID, []model.VerificationItem{
		{FactNeeded: "旧接口是否仍在使用", OwnerRole: "dev", DueStage: model.StageFreeze},
	})
	verID := verRes.Results[0].ID

	// 预置一条已签收确认的 AC block（origin=confirmed）
	artID, _ := seedRawPRD(t, db, reqObj.ID, "# PRD 正文")
	confirmedBlk := model.Block{
		ID:          newID("blk"),
		ArtifactID:  artID,
		Anchor:      "ac.confirmed_1",
		ContentMD:   "已签收验收标准内容",
		ContentHash: contenthash.DigestMarkdown("已签收验收标准内容"),
		Origin:      model.OriginConfirmed,
		Rev:         1,
		UpdatedAt:   time.Now().UTC(),
	}
	if err := db.Create(&confirmedBlk).Error; err != nil {
		t.Fatalf("seed confirmed block: %v", err)
	}

	// 确保 batch.ReviewedAt 晚于 Q3 的既有 resolution
	time.Sleep(5 * time.Millisecond)

	saved, err := svc.SaveReviewBatch(ctx, reqObj.ID, SaveReviewBatchInput{
		IdempotencyKey: "all-six-batch",
		Candidates: []SaveReviewCandidateInput{
			// 1. entry: add
			{
				TargetType:   model.CandidateTargetEntry,
				Action:       model.CandidateActionAdd,
				Title:        "新增澄清条目",
				AfterPayload: json.RawMessage(`{"group_key":"refund","severity":"blocking","title":"退款并发锁策略","body_md":"方案 A：悲观锁\n方案 B：乐观锁"}`),
			},
			// 2. entry: revise
			{
				TargetType:   model.CandidateTargetEntry,
				Action:       model.CandidateActionRevise,
				TargetID:     q1ID,
				ExpectRev:    1,
				Title:        "修订 Q1",
				AfterPayload: json.RawMessage(`{"title":"修订后 Q1 标题","body_md":"修订后正文","severity":"blocking"}`),
			},
			// 3. entry: dismiss
			{
				TargetType: model.CandidateTargetEntry,
				Action:     model.CandidateActionDismiss,
				TargetID:   q2ID,
				ExpectRev:  1, Title: "撤回 Q2",
				Reason:   "新版 PRD 已明确删除该功能",
				Evidence: "PRD §3.2",
			},
			// 4. entry: review_needed
			{
				TargetType: model.CandidateTargetEntry,
				Action:     model.CandidateActionReviewNeeded,
				TargetID:   q3ID,
				Title:      "Q3 与新版 PRD 冲突",
				Reason:     "新版 PRD 写最多重试 5 次，与原结论 3 次不一致",
			},
			// 5. verification: add + dismiss
			{
				TargetType:   model.CandidateTargetVerification,
				Action:       model.CandidateActionAdd,
				Title:        "核实退款表索引",
				AfterPayload: json.RawMessage(`{"cp_id":"CP1","fact_needed":"核实 refund_order 表是否存在联合索引","owner_role":"dev","due_stage":"s2_freeze"}`),
			},
			{
				TargetType: model.CandidateTargetVerification,
				Action:     model.CandidateActionDismiss,
				TargetID:   verID,
				Title:      "旧核实不再适用",
				Reason:     "旧接口已下线",
			},
			// 6. source_coverage: add
			{
				TargetType:   model.CandidateTargetSourceCoverage,
				Action:       model.CandidateActionAdd,
				TargetCode:   "sec-2.3-手续费",
				Title:        "登记手续费段落覆盖",
				AfterPayload: json.RawMessage(`{"source_key":"sec-2.3-手续费","source_kind":"section","status":"linked","cp_refs":["CP1"],"note":"已映射"}`),
			},
			// 7. change_point: add
			{
				TargetType:   model.CandidateTargetChangePoint,
				Action:       model.CandidateActionAdd,
				TargetCode:   "CP-NEW",
				Title:        "新增变更点",
				AfterPayload: json.RawMessage(`{"code":"CP-NEW","type":"add","req_text":"新增退款并发锁","target":"加分布式锁","gap":"当前无并发控制","cost_if_wrong":"high"}`),
			},
			// 8. acceptance: add + conflict on confirmed
			{
				TargetType:   model.CandidateTargetAcceptance,
				Action:       model.CandidateActionAdd,
				TargetCode:   "ac.refund_lock",
				Title:        "新增退款锁 AC",
				AfterPayload: json.RawMessage(`{"anchor":"ac.refund_lock","content_md":"并发发起两笔相同退款请求时，仅第一笔成功，第二笔幂等返回"}`),
			},
			{
				TargetType: model.CandidateTargetAcceptance,
				Action:     model.CandidateActionRevise,
				TargetID:   confirmedBlk.ID, ExpectRev: 1,
				TargetCode:   "ac.confirmed_1",
				Title:        "尝试覆盖已签收 AC",
				AfterPayload: json.RawMessage(`{"anchor":"ac.confirmed_1","content_md":"企图静默改写"}`),
			},
			// 9. assumption: add + dismiss
			{
				TargetType:   model.CandidateTargetAssumption,
				Action:       model.CandidateActionAdd,
				Title:        "新增假设",
				AfterPayload: json.RawMessage(`{"decision":"退款渠道异步回调在 5 分钟内到达","trigger_cond":"渠道超时","cost_if_wrong":"high"}`),
			},
			{
				TargetType: model.CandidateTargetAssumption,
				Action:     model.CandidateActionDismiss,
				TargetID:   asmID,
				Title:      "废弃旧假设",
				Reason:     "已明确按工作日计算",
			},
		},
	}, "ai:auditor", "ai")
	if err != nil {
		t.Fatalf("SaveReviewBatch: %v", err)
	}

	ids := make([]string, 0, len(saved.Candidates))
	for _, c := range saved.Candidates {
		ids = append(ids, c.ID)
	}

	mergeRes, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, ids, "merge-key-001", "u:pm", "product", "human")
	if err != nil {
		t.Fatalf("MergeReviewBatch failed: %v", err)
	}
	if len(mergeRes.Results) != 12 {
		t.Fatalf("expected 12 merge results, got %d", len(mergeRes.Results))
	}
	// 第 10 个（index 9）是 confirmed AC block -> conflict，其余 11 个全部 merged
	for i, r := range mergeRes.Results {
		if i == 9 {
			if r.Status != model.MergeStatusConflict {
				t.Fatalf("expected confirmed AC block to report conflict, got %+v", r)
			}
		} else if r.Status != model.MergeStatusMerged {
			t.Fatalf("candidate[%d] (%s/%s) expected merged, got %+v", i, r.TargetType, r.Action, r)
		}
	}
	if mergeRes.Batch.Status != model.BatchStatusPartial {
		t.Fatalf("expected batch status=partial when 1 candidate conflicted, got %q", mergeRes.Batch.Status)
	}

	// 验证所有目标表落库结果
	q1, _ := svc.store.GetEntry(ctx, q1ID)
	if q1.Title != "修订后 Q1 标题" || q1.Rev != 2 || q1.Severity != "blocking" {
		t.Fatalf("Q1 not revised properly: %+v", q1)
	}
	q2State, _ := svc.store.GetEntryState(ctx, q2ID)
	if q2State.State != "dismissed" || q2State.DismissedReason != "新版 PRD 已明确删除该功能" {
		t.Fatalf("Q2 not dismissed properly: %+v", q2State)
	}
	q3State, _ := svc.store.GetEntryState(ctx, q3ID)
	if q3State.State != "clarified" {
		t.Fatalf("Q3 review_needed must not overwrite clarified state, got %+v", q3State)
	}
	q3Res, _ := svc.ListResolutions(ctx, q3ID)
	if len(q3Res) != 2 || q3Res[1].Action != "comment" || !strings.Contains(q3Res[1].Conclusion, "[复审需复核]") {
		t.Fatalf("Q3 should have review_needed comment appended: %+v", q3Res)
	}

	vers, _ := svc.ListVerifications(ctx, reqObj.ID, "", "", "")
	if len(vers) != 2 {
		t.Fatalf("expected 2 verifications, got %d", len(vers))
	}
	var oldVer *model.VerificationItem
	for i := range vers {
		if vers[i].ID == verID {
			oldVer = &vers[i]
		}
	}
	if oldVer == nil || oldVer.Status != model.VerifyNotApplicable {
		t.Fatalf("expected dismissed verification to be not_applicable, got %+v", oldVer)
	}

	covs, _ := svc.ListSourceCoverage(ctx, reqObj.ID)
	if len(covs) != 1 || covs[0].SourceKey != "sec-2.3-手续费" {
		t.Fatalf("unexpected source coverage: %+v", covs)
	}

	cps, _ := svc.ListChangePoints(ctx, reqObj.ID)
	if len(cps) != 1 || cps[0].Code != "CP-NEW" {
		t.Fatalf("unexpected change points: %+v", cps)
	}

	var newAC, checkConfirmed model.Block
	if err := db.Where("artifact_id = ? AND anchor = ?", artID, "ac.refund_lock").First(&newAC).Error; err != nil || newAC.Origin != model.OriginHuman {
		t.Fatalf("expected new human AC block, got %+v err=%v", newAC, err)
	}
	_ = db.Where("id = ?", confirmedBlk.ID).First(&checkConfirmed).Error
	if checkConfirmed.ContentMD != "已签收验收标准内容" {
		t.Fatalf("confirmed AC block must not be overwritten: %+v", checkConfirmed)
	}

	asms, _ := svc.ListAssumptions(ctx, reqObj.ID)
	if len(asms) != 2 {
		t.Fatalf("expected 2 assumptions, got %d", len(asms))
	}
	for _, a := range asms {
		if a.ID == asmID && a.Status != "rejected" {
			t.Fatalf("expected dismissed assumption status=rejected, got %+v", a)
		}
	}

	// 验证同 idempotency_key 重放
	replayRes, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, ids, "merge-key-001", "u:pm", "product", "human")
	if err != nil || !replayRes.IdempotentReplay || len(replayRes.Results) != 12 {
		t.Fatalf("expected idempotent replay on merge, got %+v err=%v", replayRes, err)
	}

	// 用新 key 再次选中已合并的 candidate[0] -> 干净跳过 skipped
	skipRes, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, []string{ids[0]}, "merge-key-002", "u:pm", "product", "human")
	if err != nil || len(skipRes.Results) != 1 || skipRes.Results[0].Status != model.MergeStatusSkipped {
		t.Fatalf("expected already merged candidate to be skipped, got %+v err=%v", skipRes, err)
	}
}

func TestMergeReviewBatch_ExpectRevAndPostPreviewResolutionConflict(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestReauditService(t)

	reqObj, _ := svc.CreateReq(ctx, "ws_1", "REQ-CONF-1", "冲突检测测试")
	up, _ := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{Code: "Q1", GroupKey: "pay", Severity: "high", Title: "版本冲突测试", BodyMD: "正文1"},
			{Code: "Q2", GroupKey: "pay", Severity: "high", Title: "预览后新答复测试", BodyMD: "正文2"},
		},
	})
	q1ID := up.Results[0].ID
	q2ID := up.Results[1].ID

	saved, err := svc.SaveReviewBatch(ctx, reqObj.ID, SaveReviewBatchInput{
		Candidates: []SaveReviewCandidateInput{
			{
				TargetType:   model.CandidateTargetEntry,
				Action:       model.CandidateActionRevise,
				TargetID:     q1ID,
				ExpectRev:    1,
				Title:        "修订 Q1",
				AfterPayload: json.RawMessage(`{"title":"修订 Q1"}`),
			},
			{
				TargetType:   model.CandidateTargetEntry,
				Action:       model.CandidateActionRevise,
				TargetID:     q2ID,
				ExpectRev:    0, // 不校验 rev，专门触发 post-preview resolution 冲突
				Title:        "修订 Q2",
				AfterPayload: json.RawMessage(`{"title":"修订 Q2"}`),
			},
		},
	}, "ai:bot", "ai")
	if err != nil {
		t.Fatalf("SaveReviewBatch: %v", err)
	}

	// 1. 修改 Q1 令其 rev 升为 2（触发 expect_rev 冲突）
	_, _ = svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{ID: q1ID, Code: "Q1", Rev: 1, Title: "人工中途修改了 Q1", BodyMD: "新正文"},
		},
	})

	// 2. 在 batch.ReviewedAt 之后给 Q2 写入一条新答复（触发 post-preview resolution 冲突）
	time.Sleep(10 * time.Millisecond)
	if _, err := svc.ResolveAdd(ctx, ResolveInput{
		ReqID:      reqObj.ID,
		EntryID:    q2ID,
		Action:     "resolved",
		Conclusion: "产品在复审期间刚给出了新答复",
		ActorID:    "u:pm",
		ActorRole:  "product",
	}); err != nil {
		t.Fatalf("ResolveAdd on Q2: %v", err)
	}

	ids := []string{saved.Candidates[0].ID, saved.Candidates[1].ID}
	mergeRes, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, ids, "conf-merge-1", "u:pm", "product", "human")
	if err != nil {
		t.Fatalf("MergeReviewBatch: %v", err)
	}
	if mergeRes.Results[0].Status != model.MergeStatusConflict || !strings.Contains(mergeRes.Results[0].Message, "期望 rev=1") {
		t.Fatalf("expected expect_rev conflict on Q1, got %+v", mergeRes.Results[0])
	}
	if mergeRes.Results[1].Status != model.MergeStatusConflict || mergeRes.Results[1].Message != "复审预览后收到新答复，请重新比对" {
		t.Fatalf("expected post-preview resolution conflict on Q2, got %+v", mergeRes.Results[1])
	}
}

func TestMergeReviewBatch_FrozenReqProtection(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)

	reqObj, _ := svc.CreateReq(ctx, "ws_1", "REQ-FRZ-1", "已冻结需求保护测试")
	up, _ := svc.BatchUpsert(ctx, BatchUpsertInput{
		ReqID: reqObj.ID,
		Entries: []model.Entry{
			{Code: "Q1", GroupKey: "core", Severity: "high", Title: "冻结前规则", BodyMD: "原始规则"},
		},
	})
	q1ID := up.Results[0].ID
	artID, _ := seedRawPRD(t, db, reqObj.ID, "# 冻结版 PRD")
	acBlk := model.Block{
		ID:          newID("blk"),
		ArtifactID:  artID,
		Anchor:      "ac.core_1",
		ContentMD:   "冻结版验收标准",
		ContentHash: contenthash.DigestMarkdown("冻结版验收标准"),
		Origin:      model.OriginHuman,
		Rev:         1,
		UpdatedAt:   time.Now().UTC(),
	}
	db.Create(&acBlk)

	// 推进到 s3_design 并标记 req_spec 为 frozen
	db.Model(&model.Req{}).Where("id = ?", reqObj.ID).Updates(map[string]any{
		"current_stage": model.StageDesign,
		"status":        "frozen",
	})
	db.Model(&model.Artifact{}).Where("id = ?", artID).Update("status", "frozen")

	preview, err := svc.PreviewReaudit(ctx, reqObj.ID)
	if err != nil || !preview.Frozen {
		t.Fatalf("expected preview.Frozen=true, got %+v err=%v", preview, err)
	}

	saved, err := svc.SaveReviewBatch(ctx, reqObj.ID, SaveReviewBatchInput{
		Candidates: []SaveReviewCandidateInput{
			{
				TargetType:   model.CandidateTargetEntry,
				Action:       model.CandidateActionRevise,
				TargetID:     q1ID,
				Title:        "企图修改冻结条目",
				AfterPayload: json.RawMessage(`{"title":"篡改"}`),
			},
			{
				TargetType: model.CandidateTargetEntry,
				Action:     model.CandidateActionDismiss,
				TargetID:   q1ID,
				Title:      "企图撤回冻结条目",
				Reason:     "撤回",
			},
			{
				TargetType:   model.CandidateTargetAcceptance,
				Action:       model.CandidateActionRevise,
				TargetID:     acBlk.ID,
				TargetCode:   "ac.core_1",
				Title:        "企图修改冻结 AC",
				AfterPayload: json.RawMessage(`{"anchor":"ac.core_1","content_md":"篡改 AC"}`),
			},
		},
	}, "ai:bot", "ai")
	if err != nil {
		t.Fatalf("SaveReviewBatch: %v", err)
	}

	ids := []string{saved.Candidates[0].ID, saved.Candidates[1].ID, saved.Candidates[2].ID}
	mergeRes, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, ids, "frz-merge-1", "u:pm", "product", "human")
	if err != nil {
		t.Fatalf("MergeReviewBatch: %v", err)
	}
	for i, r := range mergeRes.Results {
		if r.Status != model.MergeStatusConflict || r.Message != "需求已冻结，修改业务规则请走变更升版流程" {
			t.Fatalf("candidate[%d] expected frozen conflict, got %+v", i, r)
		}
	}

	// 确认冻结条目与冻结 AC 均未被修改
	q1, _ := svc.store.GetEntry(ctx, q1ID)
	if q1.Title != "冻结前规则" || q1.Rev != 1 {
		t.Fatalf("frozen entry was unexpectedly modified: %+v", q1)
	}
	var acCheck model.Block
	db.Where("id = ?", acBlk.ID).First(&acCheck)
	if acCheck.ContentMD != "冻结版验收标准" || acCheck.Rev != 1 {
		t.Fatalf("frozen AC block was unexpectedly modified: %+v", acCheck)
	}
}

func TestReauditMergeGuards(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)
	req, err := svc.CreateReq(ctx, "ws_1", "REQ-MERGE-GUARDS", "复审保护")
	if err != nil {
		t.Fatal(err)
	}
	artID, _ := seedRawPRD(t, db, req.ID, "original")
	ac := model.Block{ID: newID("blk"), ArtifactID: artID, Anchor: "ac.old", Origin: model.OriginHuman, Rev: 1, ContentMD: "old"}
	if err := db.Create(&ac).Error; err != nil {
		t.Fatal(err)
	}
	in := SaveReviewBatchInput{IdempotencyKey: "save", Candidates: []SaveReviewCandidateInput{
		{TargetType: "acceptance", Action: "add", TargetCode: "ac.old", Title: "overwrite"},
		{TargetType: "acceptance", Action: "revise", TargetID: ac.ID, Title: "missing rev"},
		{TargetType: "acceptance", Action: "add", TargetCode: "ac.new", Title: "new"},
		{TargetType: "entry", Action: "add", Title: "question", Reason: "evidence"},
	}}
	saved, err := svc.SaveReviewBatch(ctx, req.ID, in, "ai", "ai")
	if err != nil {
		t.Fatal(err)
	}
	in.Candidates[0].Title = "different"
	if _, err := svc.SaveReviewBatch(ctx, req.ID, in, "ai", "ai"); err == nil {
		t.Fatal("same save key must not accept different content")
	}
	merge := func(key string, index ...int) (*MergeReviewBatchResult, error) {
		ids := []string{}
		for _, i := range index {
			ids = append(ids, saved.Candidates[i].ID)
		}
		return svc.MergeReviewBatch(ctx, saved.Batch.ID, ids, key, "pm", "product", "human")
	}
	result, err := merge("one", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range result.Results {
		if r.Status != "conflict" {
			t.Fatalf("unsafe acceptance change: %+v", r)
		}
	}
	if _, err := merge("one", 2); err == nil {
		t.Fatal("different selection replayed")
	}
	if err := db.Model(&model.Req{}).Where("id = ?", req.ID).Update("status", "frozen").Error; err != nil {
		t.Fatal(err)
	}
	result, err = merge("frozen", 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range result.Results {
		if r.Status != "conflict" {
			t.Fatalf("add on frozen version: %+v", r)
		}
	}
	if err := db.Model(&model.Block{}).Where("id = ?", ac.ID).First(&ac).Error; err != nil || ac.ContentMD != "old" {
		t.Fatal("original AC changed")
	}
}

func TestReauditReceiptFailureRollsBackAndStalePRDRejects(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)
	req, err := svc.CreateReq(ctx, "ws_1", "REQ-ROLLBACK", "回执事务")
	if err != nil {
		t.Fatal(err)
	}
	seedRawPRD(t, db, req.ID, "first")
	saved, err := svc.SaveReviewBatch(ctx, req.ID, SaveReviewBatchInput{Candidates: []SaveReviewCandidateInput{{TargetType: "entry", Action: "add", Title: "question", Reason: "reason"}}}, "ai", "ai")
	if err != nil {
		t.Fatal(err)
	}
	merge := func() error {
		_, err := svc.MergeReviewBatch(ctx, saved.Batch.ID, []string{saved.Candidates[0].ID}, "merge", "pm", "product", "human")
		return err
	}
	if err := db.Exec("CREATE TRIGGER reject_receipt BEFORE INSERT ON dh_idempotency_receipt BEGIN SELECT RAISE(ABORT,'receipt failed'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := merge(); err == nil || !strings.Contains(err.Error(), "receipt failed") {
		t.Fatalf("expected receipt failure: %v", err)
	}
	var n int64
	if err := db.Model(&model.Entry{}).Where("req_id = ?", req.ID).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("formal entry not rolled back")
	}
	detail, err := svc.GetReviewBatch(ctx, saved.Batch.ID)
	if err != nil || detail.Candidates[0].MergeStatus != "pending" {
		t.Fatal("candidate not rolled back")
	}
	if err := db.Exec("DROP TRIGGER reject_receipt").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Block{}).Where("anchor = ?", "raw_prd").Update("content_md", "changed").Error; err != nil {
		t.Fatal(err)
	}
	if err := merge(); err == nil {
		t.Fatal("stale PRD was accepted")
	}
}
