package clarify

import (
	"strings"
	"testing"
)

func acceptanceFixture() ([]deliveryBlock, []deliveryCoverage, []deliveryRun) {
	blocks := []deliveryBlock{
		{ID: "a", Kind: "req_spec", Anchor: "ac.login", Rev: 3, ContentMD: "登录"},
		{ID: "b", Kind: "req_spec", Anchor: "ac.logout", Rev: 2, ContentMD: "退出"},
		{ID: "x", Kind: "test_case", Anchor: "test.login", Rev: 1, Origin: "confirmed", ContentMD: "提交凭据"},
		{ID: "y", Kind: "test_case", Anchor: "test.session", Rev: 5, Origin: "confirmed", ContentMD: "检查会话"},
	}
	links := []deliveryCoverage{
		{ID: 10, Version: "v1.1", SourceRev: 3, ACID: "a", ACRev: 3, TestID: "x", TestRev: 1, Required: true},
		{ID: 11, Version: "v1.1", SourceRev: 3, ACID: "b", ACRev: 2, TestID: "y", TestRev: 5, Required: true},
		{ID: 12, Version: "v1.1", SourceRev: 3, ACID: "a", ACRev: 3, TestID: "y", TestRev: 5, Required: true},
	}
	runs := make([]deliveryRun, len(links))
	for i, link := range links {
		runs[i] = deliveryRun{ID: int64(i + 1), Version: link.Version, SourceRev: link.SourceRev, CoverageID: link.ID,
			ACID: link.ACID, ACRev: link.ACRev, TestID: link.TestID, TestRev: link.TestRev,
			Result: "passed", IsCurrent: true, Evidence: "CI #382", ActorID: "qa"}
	}
	return blocks, links, runs
}

func TestDocDeliveryRequiresEveryApprovedPair(t *testing.T) {
	blocks, links, runs := acceptanceFixture()
	// Every identity appears in runs 1 and 2. The cross-edge must still block.
	if proof, err := assembleAcceptanceProof("v1.1", 3, blocks, links, runs[:2]); err == nil || proof != "" || !strings.Contains(err.Error(), "ac.login ← test.session") {
		t.Fatalf("漏检必测关联: proof=%q err=%v", proof, err)
	}
	failed := runs[2]
	failed.ID, failed.Result = 4, "failed"
	retest := runs[2]
	retest.ID = 5
	proof, err := assembleAcceptanceProof("v1.1", 3, blocks, links, append(runs, retest, failed))
	if err != nil || strings.Count(proof, "测试报告") != 3 || !strings.Contains(proof, "ac.login ← test.session") ||
		!strings.Contains(proof, "run.5") || strings.Contains(proof, "run.3") || strings.Contains(proof, "run.4") {
		t.Fatalf("验收单未逐组引用最新复测: %q, %v", proof, err)
	}
	links[2].Required = false
	proof, err = assembleAcceptanceProof("v1.1", 3, blocks, links, runs)
	if err != nil || strings.Contains(proof, "test.session · 必测 #12") || strings.Count(proof, "测试报告") != 2 {
		t.Fatalf("已解除的关系不应成为签署依据: %q, %v", proof, err)
	}
}

func TestDocDeliveryRejectsStaleOrIncompleteAcceptance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func([]deliveryBlock, []deliveryCoverage, []deliveryRun)
	}{
		{"test awaiting review", func(b []deliveryBlock, _ []deliveryCoverage, _ []deliveryRun) { b[3].Origin = "human" }},
		{"unconfirmed AI test", func(b []deliveryBlock, _ []deliveryCoverage, _ []deliveryRun) { b[3].Origin = "ai" }},
		{"test revised", func(b []deliveryBlock, _ []deliveryCoverage, _ []deliveryRun) { b[3].Rev++ }},
		{"criterion revised", func(b []deliveryBlock, _ []deliveryCoverage, _ []deliveryRun) { b[0].Rev++ }},
		{"unmapped criterion", func(_ []deliveryBlock, l []deliveryCoverage, _ []deliveryRun) { l[1].Required = false }},
		{"unmapped test", func(_ []deliveryBlock, l []deliveryCoverage, _ []deliveryRun) { l[0].Required = false }},
		{"reinstated pair", func(_ []deliveryBlock, l []deliveryCoverage, _ []deliveryRun) { l[2].ID++ }},
		{"wrong link source", func(_ []deliveryBlock, l []deliveryCoverage, _ []deliveryRun) { l[2].SourceRev-- }},
		{"old version evidence", func(_ []deliveryBlock, _ []deliveryCoverage, r []deliveryRun) { r[2].Version = "v1.0" }},
		{"old source evidence", func(_ []deliveryBlock, _ []deliveryCoverage, r []deliveryRun) { r[2].SourceRev-- }},
		{"wrong test revision", func(_ []deliveryBlock, _ []deliveryCoverage, r []deliveryRun) { r[2].TestRev-- }},
		{"wrong criterion revision", func(_ []deliveryBlock, _ []deliveryCoverage, r []deliveryRun) { r[2].ACRev-- }},
		{"blank evidence", func(_ []deliveryBlock, _ []deliveryCoverage, r []deliveryRun) { r[2].Evidence = " \n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blocks, links, runs := acceptanceFixture()
			tc.change(blocks, links, runs)
			if proof, err := assembleAcceptanceProof("v1.1", 3, blocks, links, runs); err == nil || proof != "" {
				t.Fatalf("错误签署: %q, %v", proof, err)
			}
		})
	}
}

func TestDocDeliveryLatestFailedOrInvalidAttemptSupersedesPass(t *testing.T) {
	blocks, links, runs := acceptanceFixture()
	for _, result := range []string{"blocked", "failed", "passed"} {
		attempt := runs[2]
		attempt.ID, attempt.Result, attempt.IsCurrent = 4, result, result != "passed"
		if proof, err := assembleAcceptanceProof("v1.1", 3, blocks, links, append(runs, attempt)); err == nil || proof != "" {
			t.Fatalf("最新记录 %+v 不应沿用旧的通过记录: %q, %v", attempt, proof, err)
		}
	}
}

func TestDocDeliveryDiffDistinguishesInlineReplacements(t *testing.T) {
	before := deliveryText("登录截图 ![UI](data:image/png;base64,AABBCC==) 请核对")
	after := deliveryText("登录截图 ![UI](data:image/png;base64,AABBCD==) 请核对")
	if before == after || strings.Contains(before, "AABBCC") || !strings.HasSuffix(before, ") 请核对") {
		t.Fatalf("应隐藏图片载荷，但保留替换差异及周边文字: %q, %q", before, after)
	}
}
