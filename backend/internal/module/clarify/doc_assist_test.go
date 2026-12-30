package clarify

import (
	"context"
	docdomain "github.com/ngq/admin-platform/internal/module/document"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ngq/admin-platform/internal/model"
)

func TestDocAssistContextNoImagePayload(t *testing.T) {
	encoded := strings.Repeat("aB2+", assistContextBytes)
	quote := "退款须由主管审批"
	md := strings.Repeat("前", assistContextBytes) + "![流程](data:image/png;base64," + encoded + ")\n" + quote +
		`<img src="DATA:image/webp;base64,` + encoded + `">` + strings.Repeat("后", assistContextBytes)
	window, clipped := assistContext(stripAssistData(md), quote, "clarify")
	if !clipped || !utf8.ValidString(window) || len(window) > assistContextBytes || !strings.Contains(window, quote) {
		t.Fatal("long documents must retain the selected passage in a bounded valid UTF-8 window")
	}
	if strings.Contains(window, "aB2+") || strings.Count(window, "[图片]") != 2 {
		t.Fatal("inline image payload reached model context")
	}
}

func TestDocAssistManualAndDecisionReplay(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestReauditService(t)
	if err := db.AutoMigrate(&docdomain.Record{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE dh_doc_version(id TEXT PRIMARY KEY,doc_id TEXT,rev INTEGER,name TEXT,title TEXT,markdown TEXT,y_state TEXT,actor_id TEXT,created_at DATETIME,epoch INTEGER,automatic BOOLEAN)").Error; err != nil {
		t.Fatal(err)
	}
	req, err := svc.CreateReq(ctx, "workspace", "R-1", "退款审批")
	if err != nil {
		t.Fatal(err)
	}
	doc := docdomain.Record{
		ID: "doc_refund", WorkspaceID: req.WorkspaceID, OwnerID: "u:1", Kind: "doc", Rev: 3,
		Markdown: "超过 **500 元** 的退款须审批。",
	}
	if err := db.Create(&doc).Error; err != nil {
		t.Fatal(err)
	}
	preview, err := svc.assistDocument(ctx, doc.ID, doc.OwnerID, assistRequest{
		Rev: &doc.Rev, Action: "manual", Selection: "超过 500 元 的退款须审批", Instruction: "谁有审批权限？",
	})
	if err != nil || len(preview.Items) != 1 || !strings.Contains(preview.Items[0], "谁有审批权限？") {
		t.Fatalf("manual clarification of formatted text without configured LLM: %+v %v", preview, err)
	}
	in := assistTransfer{Rev: &doc.Rev, ReqID: req.ID, Action: "manual", Target: "decision", Title: "审批权限", Markdown: preview.Items[0]}
	send := func(input assistTransfer) (*assistReceipt, error) {
		return svc.transferDocumentSuggestion(ctx, doc.ID, doc.OwnerID, "product", "human", input)
	}
	if _, err := send(in); err == nil {
		t.Fatal("an unbound docdomain.Record must not write to a caller-selected requirement")
	}
	if err := db.Model(&doc).Update("req_id", req.ID).Error; err != nil {
		t.Fatal(err)
	}
	stale := in
	old := doc.Rev - 1
	stale.Rev = &old
	if _, err := send(stale); err == nil {
		t.Fatal("stale preview unexpectedly created a decision")
	}
	first, err := send(in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := send(in)
	if err != nil || !again.Replayed || again.EntryID != first.EntryID || again.DecisionID != first.DecisionID {
		t.Fatalf("lost-response retry should return the same receipt: %+v %v", again, err)
	}
	decisions, err := svc.ListDecisions(ctx, req.ID)
	if err != nil || len(decisions) != 1 || decisions[0].EntryID == nil || *decisions[0].EntryID != first.EntryID || decisions[0].ResolvedBy != "unresolved" {
		t.Fatalf("expected one unresolved decision linked to the clarification: %+v %v", decisions, err)
	}
	var entries []model.Entry
	if err := db.Where("req_id = ?", req.ID).Find(&entries).Error; err != nil || len(entries) != 1 || !strings.Contains(entries[0].BodyMD, "/docs/"+doc.ID) {
		t.Fatalf("expected one source-linked clarification: %+v %v", entries, err)
	}
	var sourceID string
	if err := db.Table("dh_doc_version").Where("doc_id=? AND rev=3 AND markdown=?", doc.ID, doc.Markdown).Pluck("id", &sourceID).Error; err != nil || sourceID == "" || !strings.Contains(entries[0].BodyMD, "/versions/"+sourceID+")") {
		t.Fatalf("suggestion must link to its immutable original: %v %v", entries, err)
	}
}
