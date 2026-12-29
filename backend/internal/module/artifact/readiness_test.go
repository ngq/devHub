package artifact

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/ngq/gorp/framework/httpx"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTestArtifactService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	schema := []string{
		`CREATE TABLE dh_req (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL DEFAULT 'ws_1',
			key TEXT NOT NULL,
			title TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'clarifying',
			current_stage TEXT NOT NULL DEFAULT 's1_clarify',
			version TEXT NOT NULL DEFAULT 'v0.1',
			version_major INTEGER NOT NULL DEFAULT 0,
			version_minor INTEGER NOT NULL DEFAULT 1,
			target_repo_id TEXT NOT NULL DEFAULT '',
			target_branch TEXT NOT NULL DEFAULT '',
			risk_level TEXT NOT NULL DEFAULT 'standard',
			archived_at DATETIME,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		);`,
		`CREATE TABLE dh_artifact (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			kind TEXT NOT NULL,
			stage TEXT NOT NULL,
			title TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'draft',
			owner_role TEXT NOT NULL DEFAULT 'product',
			owner_actor TEXT NOT NULL DEFAULT '',
			version TEXT NOT NULL DEFAULT 'v0.1',
			content_hash TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		);`,
		`CREATE TABLE dh_block (
			id TEXT PRIMARY KEY,
			artifact_id TEXT NOT NULL,
			entry_id TEXT,
			anchor TEXT NOT NULL,
			content_md TEXT NOT NULL,
			content_hash TEXT NOT NULL DEFAULT '',
			origin TEXT NOT NULL DEFAULT 'ai',
			rev INTEGER NOT NULL DEFAULT 1,
			updated_by TEXT NOT NULL DEFAULT '',
			updated_at DATETIME NOT NULL,
			UNIQUE (artifact_id, anchor)
		);`,
		`CREATE TABLE dh_grounding (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			repo_id TEXT NOT NULL DEFAULT 'repo_1',
			commit_sha TEXT NOT NULL DEFAULT 'abc123',
			read_files TEXT NOT NULL DEFAULT '[]',
			symbols TEXT NOT NULL DEFAULT '[]',
			created_at DATETIME NOT NULL
		);`,
		`CREATE TABLE dh_assumption (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			decision TEXT NOT NULL DEFAULT '',
			trigger_cond TEXT NOT NULL DEFAULT '',
			cost_if_wrong TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE dh_change_point (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT,
			code TEXT NOT NULL,
			type TEXT NOT NULL,
			req_text TEXT NOT NULL DEFAULT '',
			current_ TEXT NOT NULL DEFAULT '',
			target TEXT NOT NULL DEFAULT '',
			gap TEXT NOT NULL DEFAULT '',
			cost_if_wrong TEXT NOT NULL DEFAULT 'medium',
			created_at DATETIME NOT NULL
		);`,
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
			updated_at DATETIME NOT NULL
		);`,
		`CREATE TABLE dh_resolution (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			entry_id TEXT,
			question_id TEXT,
			conclusion TEXT NOT NULL,
			evidence TEXT DEFAULT '',
			source_refs TEXT NOT NULL DEFAULT '[]',
			resolved_by TEXT NOT NULL,
			actor_role TEXT NOT NULL DEFAULT 'product',
			base_rev INTEGER,
			base_hash TEXT,
			supersedes TEXT,
			action TEXT NOT NULL DEFAULT 'resolved',
			resolved_at DATETIME NOT NULL
		);`,
		`CREATE TABLE dh_entry_state_backing (
			entry_id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			code TEXT NOT NULL,
			group_key TEXT NOT NULL DEFAULT 'general',
			severity TEXT NOT NULL DEFAULT 'medium',
			state TEXT NOT NULL DEFAULT 'open',
			awaiting_reply BOOLEAN NOT NULL DEFAULT 0,
			applied BOOLEAN NOT NULL DEFAULT 0
		);`,
		`CREATE VIEW v_entry_state AS
			SELECT entry_id, req_id, code, group_key, severity, state, awaiting_reply, applied
			FROM dh_entry_state_backing;`,
		`CREATE TABLE dh_req_residual_backing (
			req_id TEXT PRIMARY KEY,
			residual_count INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE VIEW v_req_residual AS
			SELECT req_id, residual_count FROM dh_req_residual_backing;`,
		`CREATE TABLE dh_code_drift_backing (
			req_id TEXT NOT NULL,
			grounding_id TEXT NOT NULL,
			drift_status TEXT NOT NULL,
			waived BOOLEAN NOT NULL DEFAULT 0,
			drift_reason TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE VIEW v_code_drift AS
			SELECT req_id, grounding_id, drift_status, waived, drift_reason FROM dh_code_drift_backing;`,
		`CREATE TABLE dh_symbol_check_backing (
			req_id TEXT NOT NULL,
			symbol TEXT NOT NULL,
			check_status TEXT NOT NULL
		);`,
		`CREATE VIEW v_grounding_symbol_check AS
			SELECT req_id, symbol, check_status FROM dh_symbol_check_backing;`,
		`CREATE TABLE dh_impl_task (
			id TEXT PRIMARY KEY,
			artifact_id TEXT NOT NULL,
			req_id TEXT NOT NULL,
			code TEXT NOT NULL DEFAULT '',
			seq INTEGER NOT NULL,
			title TEXT NOT NULL,
			slice_type TEXT NOT NULL DEFAULT 'vertical',
			owner_role TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT '',
			ac_refs TEXT NOT NULL DEFAULT '[]',
			cp_refs TEXT NOT NULL DEFAULT '[]',
			symbol_refs TEXT NOT NULL DEFAULT '[]',
			depends_on TEXT NOT NULL DEFAULT '[]',
			verify_cmd TEXT NOT NULL DEFAULT '',
			freedom TEXT NOT NULL DEFAULT 'constrained',
			forbidden_paths TEXT NOT NULL DEFAULT '[]',
			state TEXT NOT NULL DEFAULT 'planned',
			created_at DATETIME NOT NULL,
			UNIQUE (artifact_id, seq)
		);`,
		`CREATE VIEW v_impl_cp_uncovered AS
			SELECT cp.req_id, cp.code AS cp_id, cp.type AS cp_type, cp.req_text AS summary, cp.cost_if_wrong
			FROM dh_change_point cp
			WHERE cp.type <> 'reuse'
			  AND NOT EXISTS (
				SELECT 1 FROM dh_impl_task t
				WHERE t.req_id = cp.req_id
				  AND (instr(t.cp_refs, '"' || cp.code || '"') > 0 OR instr(t.cp_refs, '"' || cp.id || '"') > 0)
			  );`,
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
		);`,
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
		);`,
		`CREATE TABLE dh_gate_run (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			stage TEXT NOT NULL,
			passed BOOLEAN NOT NULL,
			missing TEXT NOT NULL DEFAULT '[]',
			warnings TEXT NOT NULL DEFAULT '[]',
			evaluated_at DATETIME NOT NULL
		);`,
		`CREATE TABLE dh_context_pack (
			id TEXT PRIMARY KEY,
			req_id TEXT NOT NULL,
			stage TEXT NOT NULL,
			consumed TEXT NOT NULL DEFAULT '[]',
			payload TEXT NOT NULL DEFAULT '{}',
			content_hash TEXT NOT NULL,
			created_by TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL
		);`,
	}

	for _, ddl := range schema {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatalf("exec ddl failed: %v\nSQL: %s", err, ddl)
		}
	}

	data := datainfra.NewData(db)
	return NewService(NewStore(data)), db
}

func seedReq(t *testing.T, db *gorm.DB, id, key, riskLevel, stage string) {
	t.Helper()
	now := time.Now().UTC()
	req := model.Req{
		ID:           id,
		WorkspaceID:  "ws_1",
		Key:          key,
		Title:        "Test " + key,
		Status:       "clarifying",
		CurrentStage: stage,
		Version:      "v0.1",
		VersionMajor: 0,
		VersionMinor: 1,
		RiskLevel:    riskLevel,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := db.Create(&req).Error; err != nil {
		t.Fatalf("seed req %s: %v", id, err)
	}
}

func seedArtifactAndBlock(t *testing.T, db *gorm.DB, artID, reqID, kind, stage string, blocks []model.Block) {
	t.Helper()
	now := time.Now().UTC()
	art := model.Artifact{
		ID:        artID,
		ReqID:     reqID,
		Kind:      kind,
		Stage:     stage,
		Title:     kind + " title",
		Status:    "draft",
		OwnerRole: "product",
		Version:   "v0.1",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := db.Create(&art).Error; err != nil {
		t.Fatalf("seed artifact %s: %v", artID, err)
	}
	for _, b := range blocks {
		b.ArtifactID = artID
		if b.UpdatedAt.IsZero() {
			b.UpdatedAt = now
		}
		if b.Rev == 0 {
			b.Rev = 1
		}
		if err := db.Create(&b).Error; err != nil {
			t.Fatalf("seed block %s: %v", b.Anchor, err)
		}
	}
}

func TestEvaluateGate_CheckFailedOnDBError(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	seedReq(t, db, "req_fail", "REQ-FAIL", model.RiskStandard, model.StageFreeze)

	// 模拟派生视图丢失导致数据库查询失败
	if err := db.Exec(`DROP VIEW v_req_residual`).Error; err != nil {
		t.Fatalf("drop view: %v", err)
	}

	res, err := svc.EvaluateGate(ctx, "req_fail", model.StageFreeze)
	if err != nil {
		t.Fatalf("EvaluateGate returned unexpected error: %v", err)
	}
	if res.Status != model.GateStatusCheckFailed {
		t.Fatalf("expected status=%s, got %s", model.GateStatusCheckFailed, res.Status)
	}
	if res.Passed {
		t.Fatalf("expected passed=false when DB query fails")
	}
	if res.Summary.FailedCheckCount == 0 {
		t.Fatalf("expected failed_check_count > 0, got 0")
	}
	foundCheckFailed := false
	for _, issue := range res.Missing {
		if issue.Type == "check_failed" && issue.Severity == "hard" {
			foundCheckFailed = true
			break
		}
	}
	if !foundCheckFailed {
		t.Fatalf("expected hard check_failed issue in missing, got: %+v", res.Missing)
	}
}

func TestEvaluateGate_RiskLevels_LightStandardStrict(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	now := time.Now().UTC()

	setupReq := func(reqID, key, risk string) {
		seedReq(t, db, reqID, key, risk, model.StageFreeze)
		seedArtifactAndBlock(t, db, "art_"+reqID, reqID, "req_spec", model.StageClarify, []model.Block{
			{ID: "blk_r1_" + reqID, Anchor: "rules.1", ContentMD: "confirmed rule", Origin: model.OriginConfirmed},
			{ID: "blk_ac1_" + reqID, Anchor: "ac.1", ContentMD: "acceptance 1", Origin: model.OriginConfirmed},
		})
		// 一个变更点 + 一个任务（无 verify_cmd）
		if err := db.Exec(`
			INSERT INTO dh_change_point (id, req_id, code, type, req_text, current_, target, gap, cost_if_wrong, created_at)
			VALUES (?, ?, 'CP-1', 'modify', 'req text', 'old', 'new', 'gap', 'medium', ?)
		`, "cp_"+reqID, reqID, now).Error; err != nil {
			t.Fatalf("insert cp: %v", err)
		}
		if err := db.Create(&ImplTask{
			ID:             "task_" + reqID,
			ArtifactID:     "art_plan_" + reqID,
			ReqID:          reqID,
			Code:           "T1",
			Seq:            1,
			Title:          "Manual step",
			SliceType:      "vertical",
			ACRefs:         json.RawMessage(`["ac.1"]`),
			CPRefs:         json.RawMessage(`["CP-1"]`),
			SymbolRefs:     json.RawMessage(`[]`),
			DependsOn:      json.RawMessage(`[]`),
			VerifyCmd:      "",
			Freedom:        "free",
			ForbiddenPaths: json.RawMessage(`[]`),
			State:          "planned",
			CreatedAt:      now,
		}).Error; err != nil {
			t.Fatalf("insert task: %v", err)
		}
		// 一个到期（s2_freeze）待核实事项 + 一个未来阶段（s4_plan）待核实事项
		if err := db.Create(&model.VerificationItem{
			ID:         "ver_due_" + reqID,
			ReqID:      reqID,
			Code:       "V1",
			CPID:       "cp_" + reqID,
			FactNeeded: "确认旧表索引是否存在",
			OwnerRole:  "dev",
			DueStage:   model.StageFreeze,
			Status:     model.VerifyOpen,
			CreatedAt:  now,
			UpdatedAt:  now,
		}).Error; err != nil {
			t.Fatalf("insert due verification: %v", err)
		}
		if err := db.Create(&model.VerificationItem{
			ID:         "ver_future_" + reqID,
			ReqID:      reqID,
			Code:       "V2",
			CPID:       "cp_" + reqID,
			FactNeeded: "计划阶段再核实的细节",
			OwnerRole:  "qa",
			DueStage:   model.StagePlan,
			Status:     model.VerifyOpen,
			CreatedAt:  now,
			UpdatedAt:  now,
		}).Error; err != nil {
			t.Fatalf("insert future verification: %v", err)
		}
		// 一条 unreadable + 一条 unchecked 来源覆盖
		if err := db.Create(&model.SourceCoverage{
			ID:         "sc_unreadable_" + reqID,
			ReqID:      reqID,
			SourceKey:  "attach:scan.pdf",
			SourceKind: "attachment",
			Status:     model.CoverageUnreadable,
			CPRefs:     json.RawMessage(`[]`),
			UpdatedAt:  now,
		}).Error; err != nil {
			t.Fatalf("insert unreadable coverage: %v", err)
		}
		if err := db.Create(&model.SourceCoverage{
			ID:         "sc_unchecked_" + reqID,
			ReqID:      reqID,
			SourceKey:  "sec:appendix",
			SourceKind: "section",
			Status:     model.CoverageUnchecked,
			CPRefs:     json.RawMessage(`[]`),
			UpdatedAt:  now,
		}).Error; err != nil {
			t.Fatalf("insert unchecked coverage: %v", err)
		}
	}

	setupReq("req_light", "REQ-LIGHT", model.RiskLight)
	setupReq("req_std", "REQ-STD", model.RiskStandard)
	setupReq("req_strict", "REQ-STRICT", model.RiskStrict)

	// 1. light 模式：s2_freeze 跳过 no_grounding，不被待核实/不可读来源硬阻断；s4_plan 跳过 missing_verify_cmd
	lightFreeze, err := svc.EvaluateGate(ctx, "req_light", model.StageFreeze)
	if err != nil {
		t.Fatalf("light freeze gate err: %v", err)
	}
	if !lightFreeze.Passed || lightFreeze.Status != model.GateStatusReady {
		t.Fatalf("expected light freeze passed=true status=ready, got passed=%v status=%s missing=%+v", lightFreeze.Passed, lightFreeze.Status, lightFreeze.Missing)
	}
	for _, w := range lightFreeze.Warnings {
		if w.Type == "no_grounding" {
			t.Fatalf("light mode must skip no_grounding warning, got: %+v", lightFreeze.Warnings)
		}
	}

	lightPlan, err := svc.EvaluateGate(ctx, "req_light", model.StagePlan)
	if err != nil {
		t.Fatalf("light plan gate err: %v", err)
	}
	if !lightPlan.Passed {
		t.Fatalf("expected light plan passed=true, got missing=%+v", lightPlan.Missing)
	}
	for _, w := range lightPlan.Warnings {
		if w.Type == "missing_verify_cmd" {
			t.Fatalf("light mode must skip missing_verify_cmd warning, got: %+v", lightPlan.Warnings)
		}
	}

	// 2. standard 模式：s2_freeze 输出 pending_verification 软提醒 + status=pending_verification，且不计入未来阶段 V2
	stdFreeze, err := svc.EvaluateGate(ctx, "req_std", model.StageFreeze)
	if err != nil {
		t.Fatalf("standard freeze gate err: %v", err)
	}
	if !stdFreeze.Passed || stdFreeze.Status != model.GateStatusPending {
		t.Fatalf("expected standard freeze passed=true status=pending_verification, got passed=%v status=%s missing=%+v", stdFreeze.Passed, stdFreeze.Status, stdFreeze.Missing)
	}
	if stdFreeze.Summary.PendingVerifyCount != 1 {
		t.Fatalf("expected pending_verify_count=1 (only s2_freeze due item), got %d", stdFreeze.Summary.PendingVerifyCount)
	}
	if stdFreeze.Summary.UncheckedSourceCount != 2 {
		t.Fatalf("expected unchecked_source_count=2, got %d", stdFreeze.Summary.UncheckedSourceCount)
	}
	hasWarnType := func(list []GateIssue, typ string) bool {
		for _, it := range list {
			if it.Type == typ {
				return true
			}
		}
		return false
	}
	if !hasWarnType(stdFreeze.Warnings, "no_grounding") ||
		!hasWarnType(stdFreeze.Warnings, "pending_verification") ||
		!hasWarnType(stdFreeze.Warnings, "unreadable_source") ||
		!hasWarnType(stdFreeze.Warnings, "unchecked_source") {
		t.Fatalf("standard freeze missing expected soft warnings: %+v", stdFreeze.Warnings)
	}

	stdPlan, err := svc.EvaluateGate(ctx, "req_std", model.StagePlan)
	if err != nil {
		t.Fatalf("standard plan gate err: %v", err)
	}
	if !hasWarnType(stdPlan.Warnings, "missing_verify_cmd") {
		t.Fatalf("standard plan should warn missing_verify_cmd, got: %+v", stdPlan.Warnings)
	}

	// 3. strict 模式：到期未核实事项与 unreadable 来源升级为硬阻塞 missing
	strictFreeze, err := svc.EvaluateGate(ctx, "req_strict", model.StageFreeze)
	if err != nil {
		t.Fatalf("strict freeze gate err: %v", err)
	}
	if strictFreeze.Passed || strictFreeze.Status != model.GateStatusBlocked {
		t.Fatalf("expected strict freeze passed=false status=blocked, got passed=%v status=%s", strictFreeze.Passed, strictFreeze.Status)
	}
	if !hasWarnType(strictFreeze.Missing, "pending_verification") || !hasWarnType(strictFreeze.Missing, "unreadable_source") {
		t.Fatalf("strict freeze must block on pending_verification and unreadable_source, got missing=%+v", strictFreeze.Missing)
	}
	if !hasWarnType(strictFreeze.Warnings, "unchecked_source") {
		t.Fatalf("strict freeze should keep unchecked_source as soft warning, got warnings=%+v", strictFreeze.Warnings)
	}
}

func TestEvaluateGate_EmptyEvalTargets(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	seedReq(t, db, "req_empty", "REQ-EMPTY", model.RiskLight, model.StageClarify)

	res, err := svc.EvaluateGate(ctx, "req_empty", model.StageClarify)
	if err != nil {
		t.Fatalf("EvaluateGate failed: %v", err)
	}
	if res.Summary.HasEvalTargets {
		t.Fatalf("expected has_eval_targets=false when 0 change points and 0 tasks")
	}
	if res.Summary.ReadyCount != 0 {
		t.Fatalf("expected ready_count=0 when has_eval_targets=false, got %d", res.Summary.ReadyCount)
	}
}

func TestUpsertImplTasks_StrictRefValidationAndContract(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	now := time.Now().UTC()

	seedReq(t, db, "req_a", "REQ-A", model.RiskStandard, model.StagePlan)
	seedReq(t, db, "req_b", "REQ-B", model.RiskStandard, model.StagePlan)

	seedArtifactAndBlock(t, db, "art_spec_a", "req_a", "req_spec", model.StageClarify, []model.Block{
		{ID: "blk_a_rule", Anchor: "rules.1", ContentMD: "rule A", Origin: model.OriginConfirmed},
		{ID: "blk_a_ac1", Anchor: "ac.1", ContentMD: "ac A1", Origin: model.OriginConfirmed},
	})
	seedArtifactAndBlock(t, db, "art_spec_b", "req_b", "req_spec", model.StageClarify, []model.Block{
		{ID: "blk_b_ac1", Anchor: "ac.other", ContentMD: "ac B1", Origin: model.OriginConfirmed},
	})

	if err := db.Exec(`
		INSERT INTO dh_change_point (id, req_id, code, type, req_text, created_at)
		VALUES ('cp_id_a', 'req_a', 'CP-A1', 'modify', 'change A', ?),
		       ('cp_id_b', 'req_b', 'CP-B1', 'add', 'change B', ?)
	`, now, now).Error; err != nil {
		t.Fatalf("insert cps: %v", err)
	}

	// 1. 合法引用（支持按 code 和按 id 匹配 cp_ref，及匹配 ac.1）+ 新字段持久化
	saved, err := svc.UpsertImplTasks(ctx, "req_a", "", []ImplTask{
		{
			ID:          "t_01",
			Code:        "T1",
			Seq:         1,
			Title:       "Valid by code",
			OwnerRole:   "be",
			Description: "Implement change A",
			CPRefs:      json.RawMessage(`["CP-A1"]`),
			ACRefs:      json.RawMessage(`["ac.1"]`),
			VerifyCmd:   "go test ./...",
		},
		{
			ID:          "t_02",
			Code:        "T2",
			Seq:         2,
			Title:       "Valid by id",
			OwnerRole:   "fe",
			Description: "Wire UI for change A",
			CPRefs:      json.RawMessage(`["cp_id_a"]`),
			ACRefs:      json.RawMessage(`["ac.1"]`),
			DependsOn:   json.RawMessage(`["t_01"]`),
			VerifyCmd:   "pnpm build",
		},
	})
	if err != nil {
		t.Fatalf("valid UpsertImplTasks failed: %v", err)
	}
	if len(saved) != 2 || saved[0].Code != "T1" || saved[0].OwnerRole != "be" || saved[0].Description != "Implement change A" {
		t.Fatalf("unexpected saved tasks: %+v", saved)
	}

	assertBadRequestContaining := func(name string, tasks []ImplTask, wantSubstr string) {
		t.Helper()
		_, err := svc.UpsertImplTasks(ctx, "req_a", "", tasks)
		if err == nil {
			t.Fatalf("%s: expected BadRequest error, got nil", name)
		}
		var bizErr *httpx.BizError
		if !stderrors.As(err, &bizErr) || bizErr.Code() != httpx.CodeInvalidArgument {
			t.Fatalf("%s: expected BizError InvalidArgument (BadRequest), got %T: %v", name, err, err)
		}
		if !strings.Contains(err.Error(), wantSubstr) {
			t.Fatalf("%s: expected error containing %q, got %q", name, wantSubstr, err.Error())
		}
	}

	// 2. 不存在的 cp_ref
	assertBadRequestContaining("non-existent cp_ref", []ImplTask{{
		Seq: 3, Title: "bad cp", CPRefs: json.RawMessage(`["CP-999"]`),
	}}, "CP-999")

	// 3. 跨需求 cp_ref（按 code）
	assertBadRequestContaining("cross-req cp_ref by code", []ImplTask{{
		Seq: 3, Title: "cross cp code", CPRefs: json.RawMessage(`["CP-B1"]`),
	}}, "CP-B1")

	// 4. 跨需求 cp_ref（按 id）
	assertBadRequestContaining("cross-req cp_ref by id", []ImplTask{{
		Seq: 3, Title: "cross cp id", CPRefs: json.RawMessage(`["cp_id_b"]`),
	}}, "cp_id_b")

	// 5. 不存在的 ac_ref
	assertBadRequestContaining("non-existent ac_ref", []ImplTask{{
		Seq: 3, Title: "bad ac", ACRefs: json.RawMessage(`["ac.404"]`),
	}}, "ac.404")

	// 6. 跨需求 ac_ref
	assertBadRequestContaining("cross-req ac_ref", []ImplTask{{
		Seq: 3, Title: "cross ac", ACRefs: json.RawMessage(`["ac.other"]`),
	}}, "ac.other")

	// 7. 非 ac.* 的 req_spec 块不能作为 ac_ref
	assertBadRequestContaining("non-ac anchor", []ImplTask{{
		Seq: 3, Title: "rule anchor as ac", ACRefs: json.RawMessage(`["rules.1"]`),
	}}, "rules.1")
}

func TestBuildPlanInput_ExcludesDraftBlocksAndContextPackConsistency(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	now := time.Now().UTC()

	seedReq(t, db, "req_plan", "REQ-PLAN", model.RiskLight, model.StagePlan)

	// req_spec: 2 confirmed + 2 drafts (ai / human)
	seedArtifactAndBlock(t, db, "art_spec", "req_plan", "req_spec", model.StageClarify, []model.Block{
		{ID: "b1", Anchor: "rules.confirmed", ContentMD: "CONFIRMED_RULE_FACT", Origin: model.OriginConfirmed},
		{ID: "b2", Anchor: "ac.1", ContentMD: "CONFIRMED_AC_1", Origin: model.OriginConfirmed},
		{ID: "b3", Anchor: "rules.draft_ai", ContentMD: "SECRET_AI_DRAFT_DO_NOT_LEAK", Origin: model.OriginAI},
		{ID: "b4", Anchor: "rules.draft_human", ContentMD: "SECRET_HUMAN_DRAFT_DO_NOT_LEAK", Origin: model.OriginHuman},
	})
	// design artifact: 1 confirmed + 1 draft
	seedArtifactAndBlock(t, db, "art_api", "req_plan", "api_contract", model.StageDesign, []model.Block{
		{ID: "b5", Anchor: "api.v1", ContentMD: "CONFIRMED_API_CONTRACT", Origin: model.OriginConfirmed},
		{ID: "b6", Anchor: "api.draft", ContentMD: "SECRET_API_DRAFT", Origin: model.OriginAI},
	})
	// non-design artifact (be_impl): confirmed block must NOT appear in BuildPlanInput.ConfirmedBlocks
	seedArtifactAndBlock(t, db, "art_impl", "req_plan", "be_impl", model.StageImplBE, []model.Block{
		{ID: "b7", Anchor: "receipt.1", ContentMD: "IMPL_RECEIPT_NOT_PLAN_INPUT", Origin: model.OriginConfirmed},
	})

	// entries: open, stale, clarified
	if err := db.Exec(`
		INSERT INTO dh_entry (id, req_id, code, group_key, severity, title, kind, body_md, sort_order, rev, updated_at)
		VALUES ('e1', 'req_plan', 'R1', 'core', 'high', 'Open entry', 'requirement', 'body1', 1, 1, ?),
		       ('e2', 'req_plan', 'R2', 'core', 'medium', 'Stale entry', 'requirement', 'body2', 2, 1, ?),
		       ('e3', 'req_plan', 'R3', 'core', 'low', 'Clarified entry', 'requirement', 'body3', 3, 1, ?)
	`, now, now, now).Error; err != nil {
		t.Fatalf("insert entries: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_entry_state_backing (entry_id, req_id, code, group_key, severity, state, awaiting_reply, applied)
		VALUES ('e1', 'req_plan', 'R1', 'core', 'high', 'open', 0, 0),
		       ('e2', 'req_plan', 'R2', 'core', 'medium', 'stale', 0, 0),
		       ('e3', 'req_plan', 'R3', 'core', 'low', 'clarified', 0, 1)
	`).Error; err != nil {
		t.Fatalf("insert entry states: %v", err)
	}

	// verifications: open + verified
	if err := db.Create(&model.VerificationItem{
		ID: "v1", ReqID: "req_plan", Code: "V1", CPID: "cp1", FactNeeded: "Need DB check",
		OwnerRole: "dev", DueStage: model.StageFreeze, Status: model.VerifyOpen, CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("insert v1: %v", err)
	}
	if err := db.Create(&model.VerificationItem{
		ID: "v2", ReqID: "req_plan", Code: "V2", CPID: "cp1", FactNeeded: "Already verified",
		OwnerRole: "dev", DueStage: model.StageFreeze, Status: model.VerifyVerified, CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("insert v2: %v", err)
	}

	// change point with current/target/gap
	if err := db.Exec(`
		INSERT INTO dh_change_point (id, req_id, entry_id, code, type, req_text, current_, target, gap, created_at)
		VALUES ('cp1', 'req_plan', 'e1', 'CP-1', 'modify', 'Upgrade export', 'CSV only', 'CSV + XLSX', 'Missing XLSX writer', ?)
	`, now).Error; err != nil {
		t.Fatalf("insert cp1: %v", err)
	}

	input, err := svc.BuildPlanInput(ctx, "req_plan")
	if err != nil {
		t.Fatalf("BuildPlanInput failed: %v", err)
	}

	if input.RiskLevel != model.RiskLight || input.CurrentStage != model.StagePlan {
		t.Fatalf("unexpected req metadata: risk=%s stage=%s", input.RiskLevel, input.CurrentStage)
	}
	if len(input.ConfirmedBlocks) != 3 {
		t.Fatalf("expected exactly 3 confirmed req_spec/design blocks, got %d: %+v", len(input.ConfirmedBlocks), input.ConfirmedBlocks)
	}
	for _, blk := range input.ConfirmedBlocks {
		if blk.Origin != model.OriginConfirmed {
			t.Fatalf("draft block leaked into confirmed_blocks: %+v", blk)
		}
		if strings.Contains(blk.ContentMD, "SECRET_") || blk.ArtifactKind == "be_impl" {
			t.Fatalf("unexpected block in confirmed_blocks: %+v", blk)
		}
	}
	if len(input.UnresolvedEntries) != 2 {
		t.Fatalf("expected 2 unresolved entries (open+stale), got %d: %+v", len(input.UnresolvedEntries), input.UnresolvedEntries)
	}
	if len(input.OpenVerifications) != 1 || input.OpenVerifications[0].Code != "V1" {
		t.Fatalf("expected 1 open verification V1, got %+v", input.OpenVerifications)
	}
	if len(input.ChangePoints) != 1 || input.ChangePoints[0].Current != "CSV only" || input.ChangePoints[0].Target != "CSV + XLSX" || input.ChangePoints[0].Gap != "Missing XLSX writer" {
		t.Fatalf("unexpected change_points: %+v", input.ChangePoints)
	}
	if len(input.ACAnchors) != 1 || input.ACAnchors[0] != "ac.1" {
		t.Fatalf("expected ac_anchors=[ac.1], got %+v", input.ACAnchors)
	}

	// Verify MaterializeContextPack uses BuildPlanInput and never leaks draft blocks
	pack, err := svc.MaterializeContextPack(ctx, "req_plan", model.StagePlan, "u:1", nil, nil)
	if err != nil {
		t.Fatalf("MaterializeContextPack failed: %v", err)
	}
	payloadStr := string(pack.Payload)
	if strings.Contains(payloadStr, "SECRET_AI_DRAFT_DO_NOT_LEAK") ||
		strings.Contains(payloadStr, "SECRET_HUMAN_DRAFT_DO_NOT_LEAK") ||
		strings.Contains(payloadStr, "SECRET_API_DRAFT") {
		t.Fatalf("draft block leaked into ContextPack payload: %s", payloadStr)
	}
	for _, key := range []string{`"confirmed_blocks"`, `"unresolved_entries"`, `"open_verifications"`, `"change_points"`, `"ac_anchors"`, `"risk_level"`} {
		if !strings.Contains(payloadStr, key) {
			t.Fatalf("ContextPack payload missing unified key %s: %s", key, payloadStr)
		}
	}
}

func TestGetReadiness_TraceabilityMatrix(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	now := time.Now().UTC()

	seedReq(t, db, "req_ready", "REQ-READY", model.RiskStandard, model.StagePlan)
	seedArtifactAndBlock(t, db, "art_spec_r", "req_ready", "req_spec", model.StageClarify, []model.Block{
		{ID: "br1", Anchor: "ac.1", ContentMD: "AC 1", Origin: model.OriginConfirmed},
	})

	// 4 change points: reuse, ready (with task + clarified entry), pending_verification, blocked (uncovered)
	if err := db.Exec(`
		INSERT INTO dh_change_point (id, req_id, entry_id, code, type, req_text, created_at)
		VALUES ('cp_reuse', 'req_ready', '', 'CP-1', 'reuse', 'Reuse auth', ?),
		       ('cp_ok', 'req_ready', 'e_ok', 'CP-2', 'modify', 'Update order', ?),
		       ('cp_ver', 'req_ready', '', 'CP-3', 'add', 'Add audit', ?),
		       ('cp_blk', 'req_ready', '', 'CP-4', 'conflict', 'Conflict flow', ?)
	`, now, now, now, now).Error; err != nil {
		t.Fatalf("insert cps: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_entry (id, req_id, code, group_key, severity, title, kind, body_md, sort_order, rev, updated_at)
		VALUES ('e_ok', 'req_ready', 'R1', 'core', 'high', 'Order rule', 'requirement', 'CP-2 details', 1, 1, ?)
	`, now).Error; err != nil {
		t.Fatalf("insert entry: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_entry_state_backing (entry_id, req_id, code, group_key, severity, state, awaiting_reply, applied)
		VALUES ('e_ok', 'req_ready', 'R1', 'core', 'high', 'clarified', 0, 1)
	`).Error; err != nil {
		t.Fatalf("insert entry state: %v", err)
	}
	if err := db.Create(&model.VerificationItem{
		ID: "vi_3", ReqID: "req_ready", Code: "V1", CPID: "CP-3", FactNeeded: "Check audit retention",
		OwnerRole: "ops", DueStage: model.StagePlan, Status: model.VerifyOpen, CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("insert vi: %v", err)
	}
	if err := db.Create(&model.SourceCoverage{
		ID: "sc_1", ReqID: "req_ready", SourceKey: "sec:1", SourceKind: "section", Status: model.CoverageLinked, CPRefs: json.RawMessage(`["CP-2"]`), UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("insert sc: %v", err)
	}
	if _, err := svc.UpsertImplTasks(ctx, "req_ready", "", []ImplTask{
		{ID: "t_1", Code: "T1", Seq: 1, Title: "Update order", CPRefs: json.RawMessage(`["CP-2"]`), ACRefs: json.RawMessage(`["ac.1"]`), VerifyCmd: "go test ./..."},
	}); err != nil {
		t.Fatalf("upsert tasks: %v", err)
	}

	rd, err := svc.GetReadiness(ctx, "req_ready", "")
	if err != nil {
		t.Fatalf("GetReadiness failed: %v", err)
	}
	if rd.ReqID != "req_ready" || rd.RiskLevel != model.RiskStandard || rd.CurrentStage != model.StagePlan {
		t.Fatalf("unexpected readiness header: %+v", rd)
	}
	if rd.SourceCoverageSummary.Total != 1 || rd.SourceCoverageSummary.Linked != 1 {
		t.Fatalf("unexpected source coverage summary: %+v", rd.SourceCoverageSummary)
	}
	if len(rd.TraceabilityRows) != 4 {
		t.Fatalf("expected 4 traceability rows, got %d", len(rd.TraceabilityRows))
	}

	byCode := map[string]TraceabilityRow{}
	for _, r := range rd.TraceabilityRows {
		byCode[r.CPCode] = r
	}
	if byCode["CP-1"].Status != "reuse" {
		t.Fatalf("expected CP-1 reuse, got %+v", byCode["CP-1"])
	}
	if byCode["CP-2"].Status != "ready" || len(byCode["CP-2"].LinkedEntries) != 1 || len(byCode["CP-2"].Tasks) != 1 || len(byCode["CP-2"].ACRefs) != 1 || byCode["CP-2"].ACRefs[0] != "ac.1" {
		t.Fatalf("expected CP-2 ready with linked entry/task/ac, got %+v", byCode["CP-2"])
	}
	if byCode["CP-3"].Status != "pending_verification" || len(byCode["CP-3"].LinkedVerifications) != 1 {
		t.Fatalf("expected CP-3 pending_verification, got %+v", byCode["CP-3"])
	}
	if byCode["CP-4"].Status != "blocked" || byCode["CP-4"].Blocker == "" {
		t.Fatalf("expected CP-4 blocked with blocker, got %+v", byCode["CP-4"])
	}
}

func TestDismissedAndReopenedEntry_GatePlanInputAndReadiness(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	now := time.Now().UTC()

	seedReq(t, db, "req_dis", "REQ-DIS", model.RiskLight, model.StageFreeze)
	seedArtifactAndBlock(t, db, "art_dis_spec", "req_dis", "req_spec", model.StageClarify, []model.Block{
		{ID: "blk_dis_r1", Anchor: "rules.1", ContentMD: "confirmed rule", Origin: model.OriginConfirmed},
		{ID: "blk_dis_ac1", Anchor: "ac.1", ContentMD: "confirmed ac", Origin: model.OriginConfirmed},
	})

	// 变更点绑定到高危条目 e_dis（初始处于 dismissed，且模拟 awaiting_reply=1, applied=0 验证绝不误拦）
	if err := db.Exec(`
		INSERT INTO dh_change_point (id, req_id, entry_id, code, type, req_text, current_, target, gap, created_at)
		VALUES ('cp_dis', 'req_dis', 'e_dis', 'CP-DIS-1', 'modify', 'Legacy export toggle', 'old', 'new', 'gap', ?)
	`, now).Error; err != nil {
		t.Fatalf("insert cp_dis: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_entry (id, req_id, code, group_key, severity, title, kind, body_md, sort_order, rev, updated_at)
		VALUES ('e_dis', 'req_dis', 'R-DIS-1', '导出模块', 'blocking', '旧版导出开关是否保留', 'requirement', '现状：旧开关存在\n影响：配置项\n待确认：是否移除？', 1, 1, ?)
	`, now).Error; err != nil {
		t.Fatalf("insert e_dis: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_entry_state_backing (entry_id, req_id, code, group_key, severity, state, awaiting_reply, applied)
		VALUES ('e_dis', 'req_dis', 'R-DIS-1', '导出模块', 'blocking', 'dismissed', 1, 0)
	`).Error; err != nil {
		t.Fatalf("insert e_dis state: %v", err)
	}
	// 两条 dismissed 决议，验证 BuildPlanInput 取最新一条的撤回理由与证据
	if err := db.Exec(`
		INSERT INTO dh_resolution (id, req_id, entry_id, conclusion, evidence, resolved_by, actor_role, action, resolved_at)
		VALUES ('res_dis_old', 'req_dis', 'e_dis', '初版撤回理由', 'old evidence', 'pm_1', 'product', 'dismissed', ?),
		       ('res_dis_new', 'req_dis', 'e_dis', '需求范围已移除旧版导出开关', 'PRD v2 §3.2', 'pm_2', 'product', 'dismissed', ?)
	`, now.Add(-10*time.Minute), now).Error; err != nil {
		t.Fatalf("insert dismissed resolutions: %v", err)
	}

	// 1. dismissed 状态：不阻塞 s2_freeze，不出现在 UnresolvedEntries，出现在 DismissedEntries，且 traceability_row 不标记为 blocked
	freezeGate, err := svc.EvaluateGate(ctx, "req_dis", model.StageFreeze)
	if err != nil {
		t.Fatalf("EvaluateGate(s2_freeze) dismissed err: %v", err)
	}
	if !freezeGate.Passed || freezeGate.Status != model.GateStatusReady {
		t.Fatalf("dismissed entry must NOT block s2_freeze, got passed=%v status=%s missing=%+v warnings=%+v",
			freezeGate.Passed, freezeGate.Status, freezeGate.Missing, freezeGate.Warnings)
	}
	if len(freezeGate.Warnings) != 0 {
		t.Fatalf("dismissed entry must NOT emit awaiting_reply or other warnings in s2_freeze, got %+v", freezeGate.Warnings)
	}

	planInput, err := svc.BuildPlanInput(ctx, "req_dis")
	if err != nil {
		t.Fatalf("BuildPlanInput dismissed err: %v", err)
	}
	if len(planInput.UnresolvedEntries) != 0 {
		t.Fatalf("dismissed entry must NOT appear in UnresolvedEntries, got %+v", planInput.UnresolvedEntries)
	}
	if len(planInput.DismissedEntries) != 1 {
		t.Fatalf("expected 1 entry in DismissedEntries, got %+v", planInput.DismissedEntries)
	}
	de := planInput.DismissedEntries[0]
	if de.ID != "e_dis" || de.Code != "R-DIS-1" || de.State != "dismissed" ||
		de.DismissedReason != "需求范围已移除旧版导出开关" || de.Evidence != "PRD v2 §3.2" || de.DismissedBy != "pm_2" {
		t.Fatalf("unexpected DismissedEntries[0]: %+v", de)
	}

	readiness, err := svc.GetReadiness(ctx, "req_dis", model.StageFreeze)
	if err != nil {
		t.Fatalf("GetReadiness dismissed err: %v", err)
	}
	if len(readiness.TraceabilityRows) != 1 {
		t.Fatalf("expected 1 traceability row, got %d", len(readiness.TraceabilityRows))
	}
	row := readiness.TraceabilityRows[0]
	if row.Status == "blocked" || row.Blocker != "" {
		t.Fatalf("dismissed entry must NOT mark traceability_row as blocked, got status=%s blocker=%q", row.Status, row.Blocker)
	}
	if len(row.LinkedEntries) != 1 || row.LinkedEntries[0].ID != "e_dis" || row.LinkedEntries[0].State != "dismissed" {
		t.Fatalf("expected dismissed entry visible in linked_entries, got %+v", row.LinkedEntries)
	}

	// 2. 同一条目被 reopened 后：必须阻塞 s2_freeze，重新出现在 UnresolvedEntries，退出 DismissedEntries，并标记 traceability_row 为 blocked
	if err := db.Exec(`
		UPDATE dh_entry_state_backing SET state = 'reopened', awaiting_reply = 0, applied = 0 WHERE entry_id = 'e_dis'
	`).Error; err != nil {
		t.Fatalf("reopen e_dis state: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_resolution (id, req_id, entry_id, conclusion, evidence, resolved_by, actor_role, action, resolved_at)
		VALUES ('res_reopen', 'req_dis', 'e_dis', '恢复该澄清项继续确认', '', 'pm_2', 'product', 'reopened', ?)
	`, now.Add(time.Minute)).Error; err != nil {
		t.Fatalf("insert reopen resolution: %v", err)
	}

	reopenedGate, err := svc.EvaluateGate(ctx, "req_dis", model.StageFreeze)
	if err != nil {
		t.Fatalf("EvaluateGate(s2_freeze) reopened err: %v", err)
	}
	if reopenedGate.Passed || reopenedGate.Status != model.GateStatusBlocked {
		t.Fatalf("reopened entry MUST block s2_freeze, got passed=%v status=%s missing=%+v",
			reopenedGate.Passed, reopenedGate.Status, reopenedGate.Missing)
	}
	foundStale := false
	for _, m := range reopenedGate.Missing {
		if m.Type == "stale_entry" && m.Target == "R-DIS-1" {
			foundStale = true
			break
		}
	}
	if !foundStale {
		t.Fatalf("expected stale_entry missing for reopened R-DIS-1, got %+v", reopenedGate.Missing)
	}

	reopenedPlan, err := svc.BuildPlanInput(ctx, "req_dis")
	if err != nil {
		t.Fatalf("BuildPlanInput reopened err: %v", err)
	}
	if len(reopenedPlan.UnresolvedEntries) != 1 || reopenedPlan.UnresolvedEntries[0].ID != "e_dis" || reopenedPlan.UnresolvedEntries[0].State != "reopened" {
		t.Fatalf("reopened entry MUST reappear in UnresolvedEntries, got %+v", reopenedPlan.UnresolvedEntries)
	}
	if len(reopenedPlan.DismissedEntries) != 0 {
		t.Fatalf("reopened entry must NOT remain in DismissedEntries, got %+v", reopenedPlan.DismissedEntries)
	}

	reopenedReadiness, err := svc.GetReadiness(ctx, "req_dis", model.StageFreeze)
	if err != nil {
		t.Fatalf("GetReadiness reopened err: %v", err)
	}
	reopenedRow := reopenedReadiness.TraceabilityRows[0]
	if reopenedRow.Status != "blocked" || reopenedRow.Blocker == "" {
		t.Fatalf("reopened entry MUST mark traceability_row as blocked, got status=%s blocker=%q", reopenedRow.Status, reopenedRow.Blocker)
	}
	if len(reopenedRow.LinkedEntries) != 1 || reopenedRow.LinkedEntries[0].State != "reopened" {
		t.Fatalf("expected reopened state in linked_entries, got %+v", reopenedRow.LinkedEntries)
	}
}

func TestEvaluateGate_ClarifyDismissedAndConflictWarning(t *testing.T) {
	svc, db := newTestArtifactService(t)
	ctx := context.Background()
	now := time.Now().UTC()

	seedReq(t, db, "req_cdis", "REQ-CDIS", model.RiskLight, model.StageClarify)

	// 冲突变更点 CP-CONF 关联一条 dismissed 条目（刻意留空 body_md + general 分组，验证 s1_clarify 不报 entry_incomplete / qualitylint / conflict_unlinked，但报 conflict_entry_dismissed 软提醒）
	if err := db.Exec(`
		INSERT INTO dh_change_point (id, req_id, entry_id, code, type, req_text, created_at)
		VALUES ('cp_conf', 'req_cdis', 'e_cdis', 'CP-CONF', 'conflict', 'Conflict billing rule', ?)
	`, now).Error; err != nil {
		t.Fatalf("insert cp_conf: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_entry (id, req_id, code, group_key, severity, title, kind, body_md, sort_order, rev, updated_at)
		VALUES ('e_cdis', 'req_cdis', 'R-CONF', 'general', 'high', '现网计费冲突条目', 'requirement', '', 1, 1, ?)
	`, now).Error; err != nil {
		t.Fatalf("insert e_cdis: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO dh_entry_state_backing (entry_id, req_id, code, group_key, severity, state, awaiting_reply, applied)
		VALUES ('e_cdis', 'req_cdis', 'R-CONF', 'general', 'high', 'dismissed', 0, 0)
	`).Error; err != nil {
		t.Fatalf("insert e_cdis state: %v", err)
	}

	gateDis, err := svc.EvaluateGate(ctx, "req_cdis", model.StageClarify)
	if err != nil {
		t.Fatalf("EvaluateGate(s1_clarify) dismissed err: %v", err)
	}
	if !gateDis.Passed {
		t.Fatalf("expected s1_clarify passed=true when linked entry is dismissed, got missing=%+v", gateDis.Missing)
	}
	foundConflictDismissed := false
	for _, w := range gateDis.Warnings {
		if w.Type == "conflict_entry_dismissed" && w.Target == "CP-CONF" && w.Severity == "soft" {
			foundConflictDismissed = true
		}
		if w.Target == "R-CONF" {
			t.Fatalf("dismissed entry R-CONF must NOT emit qualitylint warning, got %+v", w)
		}
	}
	if !foundConflictDismissed {
		t.Fatalf("expected soft warning conflict_entry_dismissed for CP-CONF, got warnings=%+v", gateDis.Warnings)
	}

	// 将 R-CONF 恢复为 reopened 后：entry_incomplete 与 qualitylint 恢复生效，conflict_entry_dismissed 消失
	if err := db.Exec(`UPDATE dh_entry_state_backing SET state = 'reopened' WHERE entry_id = 'e_cdis'`).Error; err != nil {
		t.Fatalf("reopen e_cdis: %v", err)
	}
	gateReopen, err := svc.EvaluateGate(ctx, "req_cdis", model.StageClarify)
	if err != nil {
		t.Fatalf("EvaluateGate(s1_clarify) reopened err: %v", err)
	}
	if gateReopen.Passed {
		t.Fatalf("expected s1_clarify passed=false when reopened entry has empty body_md")
	}
	foundIncomplete := false
	for _, m := range gateReopen.Missing {
		if m.Type == "entry_incomplete" && m.Target == "R-CONF" {
			foundIncomplete = true
		}
	}
	if !foundIncomplete {
		t.Fatalf("expected entry_incomplete for reopened R-CONF, got missing=%+v", gateReopen.Missing)
	}
	foundLint := false
	for _, w := range gateReopen.Warnings {
		if w.Type == "conflict_entry_dismissed" {
			t.Fatalf("reopened conflict entry must NOT emit conflict_entry_dismissed, got %+v", w)
		}
		if w.Target == "R-CONF" {
			foundLint = true
		}
	}
	if !foundLint {
		t.Fatalf("expected qualitylint warning for reopened R-CONF, got warnings=%+v", gateReopen.Warnings)
	}
}
