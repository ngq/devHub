package clarify

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/module/artifact"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Run against a migrated, isolated PostgreSQL database. No schema creation or
// fixture cleanup is needed: even the append-only records are rolled back.
func TestDocCoveragePostgres(t *testing.T) {
	dsn := os.Getenv("DEVHUB_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set DEVHUB_TEST_POSTGRES_DSN to run the PostgreSQL delivery regression")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	must(err)
	pool, err := db.DB()
	must(err)
	defer pool.Close()
	tx := db.Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	must(tx.Error)
	defer tx.Rollback()
	ctx := context.Background()
	data := (&datainfra.Data{}).WithTx(tx)
	art := artifact.NewService(artifact.NewStore(data))
	space, req, doc := uuid.NewString(), uuid.NewString(), uuid.NewString()
	must(tx.Exec(`INSERT INTO dh_workspace(id, name) VALUES (?, ?)`, space, space).Error)
	must(tx.Exec(`INSERT INTO dh_req(id, workspace_id, key, title, current_stage) VALUES (?, ?, 'REQ-1', '会话', 's2_freeze')`, req, space).Error)
	must(tx.Exec(`INSERT INTO dh_document(id, workspace_id, req_id, owner_id, kind, title, rev, published_rev, source_rev, markdown)
		VALUES (?, ?, ?, 'owner', 'doc', '会话', 2, 2, 1, '登录需求')`, doc, space, req).Error)
	spec, err := art.EnsureReqSpec(ctx, req)
	must(err)
	blocks, _, err := art.ApplyBlocks(ctx, spec.ID, []artifact.BlockPatch{
		{Anchor: "raw_prd", ContentMD: "登录需求", Origin: model.OriginHuman},
		{Anchor: "ac.login", ContentMD: "登录成功", Origin: model.OriginConfirmed},
	}, "owner", "product", "human")
	must(err)
	cases, err := art.CreateArtifact(ctx, req, "test_case", "", "会话", "qa", "author")
	must(err)
	tests, _, err := art.ApplyBlocks(ctx, cases.ID, []artifact.BlockPatch{
		{Anchor: "test.session", ContentMD: "检查令牌", Origin: model.OriginAI},
	}, "author", "qa", "human")
	must(err)
	rev, source := 2, 1
	s := docDelivery{db: tx, ctx: ctx, actor: "owner", role: "product", kind: "human", art: art, svc: NewService(NewStore(data)),
		in: deliveryCommand{ExpectRev: &rev, SourceRev: &source, Version: "v0.0", Stage: model.StageFreeze, Reason: "会话符合预期"}}
	must(s.load(doc, "owner", true))
	zero, yes := int64(0), true
	s.in.Coverage = deliveryCoverageInput{ACID: blocks[1].ID, ACRev: 1, TestID: tests[0].ID, TestRev: 1, ExpectID: &zero, Required: &yes}
	_, err = s.setTestCoverage()
	must(err)
	if _, err := s.setTestCoverage(); err == nil || !strings.Contains(err.Error(), "必测关系已变更") {
		t.Fatalf("stale approval overwrote a concurrent mapping: %v", err)
	}
	linkID := func() int64 {
		t.Helper()
		links, err := s.testCoverage()
		must(err)
		if len(links) != 1 || !links[0].Required || links[0].ACID != blocks[1].ID || links[0].TestID != tests[0].ID {
			t.Fatalf("wrong required set for %s: %+v", s.req.Version, links)
		}
		return links[0].ID
	}
	s.in.Test = deliveryTestInput{ACID: blocks[1].ID, ACRev: 1, TestID: tests[0].ID, TestRev: 1,
		CoverageID: linkID(), Result: "passed", Evidence: "CI #382"}
	if _, err := s.recordTest(); err == nil {
		t.Fatal("accepted evidence for an unconfirmed case")
	}
	review := func(verdict string) error {
		_, err := art.SubmitReview(ctx, cases.ID, "reviewer", "qa", "human", verdict, "复核", nil)
		return err
	}
	must(review("approve"))
	_, err = s.recordTest()
	must(err)
	gate, err := art.AdvanceDocumentStage(ctx, req, model.StageFreeze, "owner", "human", "会话基线")
	must(err)
	if !gate.Passed {
		t.Fatalf("freeze rejected: %+v", gate.Missing)
	}
	// The design/implementation stages do not affect evidence. Start this
	// scenario at S7 with the actual frozen version and carried obligations.
	must(tx.Exec(`UPDATE dh_req SET current_stage = 's7_test', status = 'testing' WHERE id = ?`, req).Error)
	s.in.Version, s.in.Stage = "v1.0", model.StageTest
	must(s.load(doc, "owner", true))
	if _, err := art.AdvanceStage(ctx, req, model.StageTest, "owner", "human", ""); err == nil {
		t.Fatal("legacy stage endpoint bypassed S7 document evidence")
	}
	if _, err := s.advance(); err == nil {
		t.Fatal("execution from before freeze satisfied S7")
	}
	if _, err := s.recordTest(); err == nil {
		t.Fatal("a previous version's approval was accepted")
	}
	s.in.Test.CoverageID = linkID()
	_, err = s.recordTest()
	must(err)
	_, err = s.advance()
	must(err)
	s.in.Stage = model.StageAccept
	must(s.load(doc, "owner", true))
	if s.req.CurrentStage != model.StageAccept {
		t.Fatalf("current test evidence did not pass S7: %s", s.req.CurrentStage)
	}
	must(review("request_changes"))
	if _, err := s.sign(); err == nil || !strings.Contains(err.Error(), "尚未确认") {
		t.Fatalf("S8 did not recheck the post-S7 review: %v", err)
	}
	must(review("approve"))
	if _, err := s.sign(); err == nil {
		t.Fatal("re-approval revived evidence from before the review")
	}
	s.in.Coverage.ExpectID, s.in.Coverage.TestRev = &s.in.Test.CoverageID, 2
	_, err = s.setTestCoverage()
	must(err)
	s.in.Test.CoverageID, s.in.Test.TestRev = linkID(), 2
	for _, result := range []string{"passed", "blocked"} {
		s.in.Test.Result = result
		_, err = s.recordTest()
		must(err)
	}
	if _, err := s.sign(); err == nil {
		t.Fatal("blocked retest was ignored at signature")
	}
	s.in.Test.Result = "passed"
	_, err = s.recordTest()
	must(err)
	_, err = s.sign()
	must(err)
	must(s.load(doc, "owner", true))
	if s.req.Status != "accepted" {
		t.Fatalf("successful signature left requirement %s", s.req.Status)
	}
	assertClosed := func(path string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "已验收") {
			t.Fatalf("%s must enforce the accepted state: %v", path, err)
		}
	}
	_, err = s.recordTest()
	assertClosed("record", err)
	_, err = s.setTestCoverage()
	assertClosed("mapping", err)
	_, err = art.CreateArtifact(ctx, req, "test_case", "", "额外用例", "qa", "author")
	assertClosed("legacy create", err)
	_, _, err = art.ApplyBlocks(ctx, cases.ID, []artifact.BlockPatch{{Anchor: "test.extra", ContentMD: "额外用例"}}, "author", "qa", "human")
	assertClosed("legacy edit", err)
	assertClosed("review", review("reject"))
	_, err = s.svc.transferDocumentSuggestion(ctx, doc, "owner", "product", "human", assistTransfer{
		Rev: &rev, ReqID: req, Action: "acceptance", Target: "test_case", Title: "额外用例", Markdown: "检查会话"})
	assertClosed("AI transfer", err)
	if _, err := art.AdvanceStage(ctx, req, model.StageAccept, "owner", "human", ""); err == nil {
		t.Fatal("legacy endpoint re-accepted a signed requirement")
	}

	// Plain workbench requirements have no document owner or mapping UI.
	legacy := uuid.NewString()
	must(tx.Exec(`INSERT INTO dh_req(id, workspace_id, key, title, current_stage) VALUES (?, ?, 'REQ-2', '旧工作台', 's7_test')`, legacy, space).Error)
	legacyCases, err := art.CreateArtifact(ctx, legacy, "test_case", "", "工作台用例", "qa", "author")
	must(err)
	_, _, err = art.ApplyBlocks(ctx, legacyCases.ID, []artifact.BlockPatch{
		{Anchor: "test.legacy", ContentMD: "检查会话", Origin: model.OriginConfirmed},
	}, "author", "qa", "human")
	must(err)
	gate, err = art.AdvanceStage(ctx, legacy, model.StageTest, "owner", "human", "")
	must(err)
	if !gate.Passed {
		t.Fatalf("non-document flow required document coverage: %+v", gate.Missing)
	}
}
