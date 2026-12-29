package clarify

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/contenthash"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/gorm"
)

func newTestClarifyService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	ddls := []string{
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
		`CREATE VIEW v_req_residual AS SELECT id AS req_id, 0 AS residual_count FROM dh_req`,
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

func TestReqRiskLevel_CreateUpdateListGet(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestClarifyService(t)

	// 1. Default risk_level = standard when omitted
	r1, err := svc.CreateReq(ctx, "ws_1", "REQ-001", "默认标准档位需求")
	if err != nil {
		t.Fatalf("CreateReq default failed: %v", err)
	}
	if r1.RiskLevel != model.RiskStandard {
		t.Fatalf("expected default risk_level=%q, got %q", model.RiskStandard, r1.RiskLevel)
	}

	// 2. Explicit valid risk_level (strict)
	r2, err := svc.CreateReq(ctx, "ws_1", "REQ-002", "高风险资金流转需求", "STRICT")
	if err != nil {
		t.Fatalf("CreateReq strict failed: %v", err)
	}
	if r2.RiskLevel != model.RiskStrict {
		t.Fatalf("expected risk_level=%q, got %q", model.RiskStrict, r2.RiskLevel)
	}

	// 3. Invalid risk_level rejected on CreateReq
	if _, err := svc.CreateReq(ctx, "ws_1", "REQ-003", "非法档位", "ultra"); err == nil {
		t.Fatal("expected invalid risk_level on CreateReq to fail")
	}

	// 4. UpdateReq preserves existing risk_level when omitted
	u2, err := svc.UpdateReq(ctx, r2.ID, "", "高风险资金流转需求（改名）")
	if err != nil {
		t.Fatalf("UpdateReq omit risk_level failed: %v", err)
	}
	if u2.RiskLevel != model.RiskStrict {
		t.Fatalf("expected UpdateReq without risk_level to preserve %q, got %q", model.RiskStrict, u2.RiskLevel)
	}

	// 5. UpdateReq rejects invalid risk_level
	if _, err := svc.UpdateReq(ctx, r2.ID, "", "改名", "extreme"); err == nil {
		t.Fatal("expected invalid risk_level on UpdateReq to fail")
	}

	// 6. UpdateReq updates risk_level when valid value provided
	u2, err = svc.UpdateReq(ctx, r2.ID, "", "轻量改名", model.RiskLight)
	if err != nil {
		t.Fatalf("UpdateReq set light failed: %v", err)
	}
	if u2.RiskLevel != model.RiskLight {
		t.Fatalf("expected risk_level=%q, got %q", model.RiskLight, u2.RiskLevel)
	}

	// 7. GetReq & ListReqs expose risk_level
	got, err := svc.GetReq(ctx, r2.ID)
	if err != nil || got.RiskLevel != model.RiskLight {
		t.Fatalf("GetReq risk_level mismatch: got=%+v err=%v", got, err)
	}
	list, err := svc.ListReqs(ctx, "ws_1")
	if err != nil {
		t.Fatalf("ListReqs failed: %v", err)
	}
	byID := map[string]ReqSummaryRow{}
	for _, row := range list {
		byID[row.ID] = row
	}
	if byID[r1.ID].RiskLevel != model.RiskStandard || byID[r2.ID].RiskLevel != model.RiskLight {
		t.Fatalf("ListReqs risk_level mismatch: r1=%q r2=%q", byID[r1.ID].RiskLevel, byID[r2.ID].RiskLevel)
	}
}

func TestVerification_BatchUpsertResolveAndList(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestClarifyService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-100", "核实事项测试需求")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}

	// Batch upsert with 2 valid items (empty code -> V1, V2) and 3 invalid items
	res, err := svc.BatchUpsertVerifications(ctx, reqObj.ID, []model.VerificationItem{
		{
			CPID:             "CP1",
			FactNeeded:       "确认旧订单表是否允许空门店 ID",
			RequiredMaterial: "SELECT count(*) FROM orders WHERE store_id IS NULL",
			OwnerRole:        "dev",
			DueStage:         model.StageFreeze,
			Impact:           "影响数据迁移脚本",
		},
		{
			CPID:       "CP2",
			FactNeeded: "确认生产环境 Redis 集群是否启用 Lua 脚本",
			OwnerRole:  "ops",
			DueStage:   model.StageDesign,
		},
		{
			FactNeeded: "", // invalid: empty fact_needed
		},
		{
			FactNeeded: "非法角色",
			OwnerRole:  "ceo",
		},
		{
			FactNeeded: "非法阶段",
			DueStage:   model.StageImplBE,
		},
	})
	if err != nil {
		t.Fatalf("BatchUpsertVerifications: %v", err)
	}
	if res.OKCount != 2 || res.FailedCount != 3 || len(res.Results) != 5 {
		t.Fatalf("unexpected batch result: ok=%d failed=%d len=%d (%+v)", res.OKCount, res.FailedCount, len(res.Results), res.Results)
	}

	// Ensure deterministic created_at ordering check
	v1ID := res.Results[0].ID
	v2ID := res.Results[1].ID
	earlier := time.Now().UTC().Add(-2 * time.Minute)
	later := time.Now().UTC().Add(-1 * time.Minute)
	db.Model(&model.VerificationItem{}).Where("id = ?", v1ID).Update("created_at", earlier)
	db.Model(&model.VerificationItem{}).Where("id = ?", v2ID).Update("created_at", later)

	items, err := svc.ListVerifications(ctx, reqObj.ID, "", "", "")
	if err != nil {
		t.Fatalf("ListVerifications: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 verifications, got %d", len(items))
	}
	if items[0].Code != "V1" || items[1].Code != "V2" {
		t.Fatalf("expected auto-generated codes V1, V2 in created_at ASC order, got %q, %q", items[0].Code, items[1].Code)
	}

	// Update by ID (preserve code V1) and update by (req_id, code) for V2
	updRes, err := svc.BatchUpsertVerifications(ctx, reqObj.ID, []model.VerificationItem{
		{
			ID:         v1ID,
			FactNeeded: "确认旧订单表是否允许空门店 ID（已补充范围）",
			OwnerRole:  "qa",
		},
		{
			Code:       "V2",
			FactNeeded: "确认生产环境 Redis 集群 Lua 与单节点限流配置",
			DueStage:   model.StagePlan,
		},
	})
	if err != nil || updRes.OKCount != 2 || updRes.FailedCount != 0 {
		t.Fatalf("BatchUpsertVerifications update failed: res=%+v err=%v", updRes, err)
	}

	// Filter by owner_role=qa
	qaItems, err := svc.ListVerifications(ctx, reqObj.ID, "", "qa", "")
	if err != nil || len(qaItems) != 1 || qaItems[0].ID != v1ID || qaItems[0].Code != "V1" {
		t.Fatalf("expected 1 qa item V1, got %+v err=%v", qaItems, err)
	}

	// Filter by due_stage=s4_plan
	planItems, err := svc.ListVerifications(ctx, reqObj.ID, "", "", model.StagePlan)
	if err != nil || len(planItems) != 1 || planItems[0].ID != v2ID || planItems[0].Code != "V2" {
		t.Fatalf("expected 1 s4_plan item V2, got %+v err=%v", planItems, err)
	}

	// Resolve V1 -> verified
	resolved, err := svc.ResolveVerification(ctx, v1ID, model.VerifyVerified, "历史表存在 12 条空值", "DBA 查询截图 #42", "u:7")
	if err != nil {
		t.Fatalf("ResolveVerification: %v", err)
	}
	if resolved.Status != model.VerifyVerified || resolved.Result != "历史表存在 12 条空值" ||
		resolved.Evidence != "DBA 查询截图 #42" || resolved.VerifiedBy != "u:7" || resolved.VerifiedAt == nil {
		t.Fatalf("unexpected resolved verification: %+v", resolved)
	}

	// Invalid resolve status (escalated must go through EscalateVerification)
	if _, err := svc.ResolveVerification(ctx, v1ID, model.VerifyEscalated, "x", "y", "u:7"); err == nil {
		t.Fatal("expected ResolveVerification with status=escalated to fail")
	}

	// Filter by status=verified
	verifiedItems, err := svc.ListVerifications(ctx, reqObj.ID, model.VerifyVerified, "", "")
	if err != nil || len(verifiedItems) != 1 || verifiedItems[0].ID != v1ID {
		t.Fatalf("expected 1 verified item, got %+v err=%v", verifiedItems, err)
	}
}

func TestVerification_EscalateToEntryAndDoubleEscalateGuard(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestClarifyService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-200", "升级澄清条目测试")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}

	batch, err := svc.BatchUpsertVerifications(ctx, reqObj.ID, []model.VerificationItem{
		{FactNeeded: "确认退款超时天数是否按自然日计算", OwnerRole: "dev", DueStage: model.StageFreeze},
		{FactNeeded: "确认多币种汇率精度", OwnerRole: "product", DueStage: model.StageFreeze},
	})
	if err != nil || batch.OKCount != 2 {
		t.Fatalf("seed verifications failed: %+v err=%v", batch, err)
	}
	v1ID := batch.Results[0].ID
	v2ID := batch.Results[1].ID

	// Invalid severity rejected without side effects
	if _, err := svc.EscalateVerification(ctx, v1ID, "refund", "critical", "标题", "正文", "u:1"); err == nil {
		t.Fatal("expected invalid severity to be rejected")
	}

	// Escalate first verification item
	esc1, err := svc.EscalateVerification(
		ctx,
		v1ID,
		"refund",
		"blocking",
		"退款超时天数按自然日还是工作日计算？",
		"取证发现历史代码按工作日，PRD 写自然日，需产品拍板。",
		"u:10",
	)
	if err != nil {
		t.Fatalf("EscalateVerification failed: %v", err)
	}
	if esc1.Entry == nil || esc1.Verification == nil {
		t.Fatalf("expected both verification and entry, got %+v", esc1)
	}
	if esc1.Entry.Code != "VE1" || esc1.Entry.Kind != "requirement" || esc1.Entry.GroupKey != "refund" || esc1.Entry.Severity != "blocking" {
		t.Fatalf("unexpected escalated entry: %+v", esc1.Entry)
	}
	wantHash := contenthash.DigestMarkdown(esc1.Entry.Title + "\n" + esc1.Entry.Severity + "\n" + esc1.Entry.BodyMD)
	if esc1.Entry.ContentHash != wantHash {
		t.Fatalf("entry content_hash mismatch: got %q want %q", esc1.Entry.ContentHash, wantHash)
	}
	if esc1.Verification.Status != model.VerifyEscalated || esc1.Verification.LinkedEntryID != esc1.Entry.ID ||
		esc1.Verification.VerifiedBy != "u:10" || esc1.Verification.VerifiedAt == nil {
		t.Fatalf("unexpected escalated verification: %+v", esc1.Verification)
	}

	// Double-escalate guard must reject and not create a duplicate Entry
	if _, err := svc.EscalateVerification(ctx, v1ID, "refund", "high", "重复升级", "重复", "u:10"); err == nil {
		t.Fatal("expected double escalation to be rejected")
	}
	var entryCount int64
	if err := db.Model(&model.Entry{}).Where("req_id = ?", reqObj.ID).Count(&entryCount).Error; err != nil {
		t.Fatalf("count entries: %v", err)
	}
	if entryCount != 1 {
		t.Fatalf("expected exactly 1 entry after rejected double-escalate, got %d", entryCount)
	}

	// Escalate second item -> auto-generates VE2 with default title/body/group/severity
	esc2, err := svc.EscalateVerification(ctx, v2ID, "", "", "", "", "u:11")
	if err != nil {
		t.Fatalf("EscalateVerification second item failed: %v", err)
	}
	if esc2.Entry.Code != "VE2" || esc2.Entry.GroupKey != "general" || esc2.Entry.Severity != "medium" || esc2.Entry.Kind != "requirement" {
		t.Fatalf("unexpected second escalated entry: %+v", esc2.Entry)
	}
	if esc2.Entry.Title == "" || esc2.Entry.BodyMD == "" {
		t.Fatalf("expected fallback title/body_md when omitted, got title=%q body=%q", esc2.Entry.Title, esc2.Entry.BodyMD)
	}
}

func TestSourceCoverage_BatchUpsertAndList(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestClarifyService(t)

	reqObj, err := svc.CreateReq(ctx, "ws_1", "REQ-300", "来源覆盖登记测试")
	if err != nil {
		t.Fatalf("CreateReq: %v", err)
	}

	res, err := svc.BatchUpsertSourceCoverage(ctx, reqObj.ID, []model.SourceCoverage{
		{
			SourceKey:  "sec-2.1-支付流程",
			SourceKind: "section",
			Status:     model.CoverageLinked,
			CPRefs:     json.RawMessage(`["CP1","CP2"]`),
			Note:       "已映射到变更点",
		},
		{
			SourceKey:  "att-01-原型图.png",
			SourceKind: "attachment",
			Status:     model.CoverageUnreadable,
			Note:       "图片模糊需补充清晰版本",
		},
		{
			SourceKey:  "", // invalid: empty source_key
			SourceKind: "section",
			Status:     model.CoverageUnchecked,
		},
		{
			SourceKey:  "bad-kind",
			SourceKind: "video", // invalid source_kind
			Status:     model.CoverageBackground,
		},
		{
			SourceKey:  "bad-status",
			SourceKind: "table",
			Status:     "done", // invalid status
		},
	})
	if err != nil {
		t.Fatalf("BatchUpsertSourceCoverage: %v", err)
	}
	if res.OKCount != 2 || res.FailedCount != 3 || len(res.Results) != 5 {
		t.Fatalf("unexpected source coverage batch result: %+v", res)
	}

	// Upsert existing by (req_id, source_key)
	upd, err := svc.BatchUpsertSourceCoverage(ctx, reqObj.ID, []model.SourceCoverage{
		{
			SourceKey: "att-01-原型图.png",
			Status:    model.CoverageLinked,
			CPRefs:    json.RawMessage(`["CP3"]`),
			Note:      "已替换高清图并关联 CP3",
		},
	})
	if err != nil || upd.OKCount != 1 || upd.FailedCount != 0 {
		t.Fatalf("BatchUpsertSourceCoverage update failed: %+v err=%v", upd, err)
	}

	list, err := svc.ListSourceCoverage(ctx, reqObj.ID)
	if err != nil {
		t.Fatalf("ListSourceCoverage: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 source coverage rows, got %d", len(list))
	}
	// Ordered by source_key ASC: "att-01-原型图.png" < "sec-2.1-支付流程"
	if list[0].SourceKey != "att-01-原型图.png" || list[1].SourceKey != "sec-2.1-支付流程" {
		t.Fatalf("expected source_key ASC order, got %q, %q", list[0].SourceKey, list[1].SourceKey)
	}
	if list[0].SourceKind != "attachment" || list[0].Status != model.CoverageLinked || string(list[0].CPRefs) != `["CP3"]` {
		t.Fatalf("unexpected updated source coverage item: %+v", list[0])
	}
}
