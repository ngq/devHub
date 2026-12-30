package document

import (
	"strings"
	"testing"
)

func TestReviewChangeMatches(t *testing.T) {
	for _, tc := range []struct {
		name, before, after, quote, proposal string
		want                                 bool
	}{
		{"moved block", "上文\n\n原文", "上文\n\n修订后", "原文", "修订后", true},
		{"duplicate", "旧版 / 旧版", "旧版 / 新版", "旧版", "新版", true},
		{"overlapping insert", "aa", "aba", "a", "ba", true},
		{"inline marks", "原**文**内容", "修订内容", "原文", "修订", true},
		{"escaped literal", "原文", `a\*b`, "原文", "a*b", true},
		{"deletion", "前缀删除后缀", "前缀后缀", "删除", "", true},
		{"last paragraph", "正文\n\n删除", "正文", "删除", "", true},
		{"stale", "变更", "修订", "原文", "修订", false},
		{"missing range", "短", "修订", "更长的文字", "修订", false},
		{"unrelated edit", "原文其他", "修订其余", "原文", "修订", false},
		{"unrelated deletion", "前文原文", "原文", "原文", "", false},
		{"unchanged", "原文", "原文", "原文", "修订", false},
		{"wrong proposal", "原文", "篡改", "原文", "修订", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := reviewChangeMatches(tc.before, tc.after, &docReviewAnchor{Text: tc.quote}, tc.proposal); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReviewChangeRequiresContextOfRepeatedQuote(t *testing.T) {
	anchor := &docReviewAnchor{Text: "可退款", Prefix: "普通会员可退款，高级会员", Suffix: "。"}
	before := "普通会员可退款，高级会员可退款。"
	if reviewChangeMatches(before, "普通会员不可退款，高级会员可退款。", anchor, "不可退款") {
		t.Fatal("accepted an edit of the first occurrence instead of the quoted second occurrence")
	}
	if !reviewChangeMatches(before, "普通会员可退款，高级会员不可退款。", anchor, "不可退款") {
		t.Fatal("rejected the contextual replacement")
	}
	before = "新用户**可退款**，高级会员**可退款**。"
	if reviewChangeMatches(before, "新用户**不可退款**，高级会员**可退款**。", anchor, "不可退款") {
		t.Fatal("ignored the remaining context in marked text")
	}
	if !reviewChangeMatches(before, "新用户**可退款**，高级会员**不可退款**。", anchor, "不可退款") {
		t.Fatal("rejected a valid replacement after a prefix edit")
	}
}

func singleBlockAnchor() *docReviewAnchor {
	return &docReviewAnchor{
		BlockID: "seed-0", StartBlockID: "seed-0", EndBlockID: "seed-0", Epoch: 2,
		StartRel: "AAACAA==", EndRel: "AAADQQ==", Text: "删除", From: 1, To: 3,
	}
}

func TestReviewAcceptanceRejectsRestoredAndLegacyQuotes(t *testing.T) {
	r := docReview{Anchor: singleBlockAnchor(), Proposal: "修订"}
	d := Record{Epoch: r.Anchor.Epoch, Markdown: r.Anchor.Text}
	if err := r.validateAcceptance(&d, "修订"); err != nil {
		t.Fatal(err)
	}
	d.Epoch++
	if err := r.validateAcceptance(&d, "修订"); err == nil {
		t.Fatal("accepted a pre-restore suggestion against an identical restored Record")
	}
	d.Epoch = 0
	r.Anchor = &docReviewAnchor{BlockID: "seed-0", Text: "删除", From: 1, To: 3}
	if err := r.validateAcceptance(&d, "修订"); err == nil {
		t.Fatal("accepted a legacy offset-only suggestion")
	}
}

func TestReviewDeletionMustBeExplicit(t *testing.T) {
	in := docReviewInput{Kind: "suggestion", Anchor: singleBlockAnchor()}
	if in.validate() == nil {
		t.Fatal("accepted a missing proposal as a deletion")
	}
	in.Proposal = new(string)
	if err := in.validate(); err != nil {
		t.Fatal(err)
	}
	in.Anchor.BlockID = ""
	if in.validate() == nil {
		t.Fatal("accepted a deletion without a stable block anchor")
	}
}

func TestReviewRejectsUnsafeAnchors(t *testing.T) {
	for name, mutate := range map[string]func(*docReviewAnchor){
		"legacy offsets":     func(a *docReviewAnchor) { a.StartRel, a.EndRel = "", "" },
		"bad encoding":       func(a *docReviewAnchor) { a.EndRel = "not-an-anchor" },
		"truncated item":     func(a *docReviewAnchor) { a.StartRel = "AAAA" },
		"unknown epoch":      func(a *docReviewAnchor) { a.Epoch = -1 },
		"different block":    func(a *docReviewAnchor) { a.EndBlockID = "seed-4" },
		"too much context":   func(a *docReviewAnchor) { a.Suffix = strings.Repeat("字", 33) },
		"bad JSONB text":     func(a *docReviewAnchor) { a.Prefix = "\x00" },
		"wrong UTF16 length": func(a *docReviewAnchor) { a.Text = "𠮷野" },
	} {
		t.Run(name, func(t *testing.T) {
			a := singleBlockAnchor()
			mutate(a)
			if (docReviewInput{Kind: "suggestion", Anchor: a, Proposal: new(string)}).validate() == nil {
				t.Fatal("accepted a malformed review anchor")
			}
		})
	}
}

func TestReviewCrossBlockCommentAndUTF16(t *testing.T) {
	a := singleBlockAnchor()
	a.Text, a.To = "𠮷野", 4
	if err := (docReviewInput{Kind: "comment", Anchor: a}).validate(); err != nil {
		t.Fatal(err)
	}
	a.Text, a.To, a.BlockID, a.EndBlockID = "甲\n乙", 5, "", "seed-3"
	if err := (docReviewInput{Kind: "comment", Anchor: a}).validate(); err != nil {
		t.Fatal(err)
	}
	if err := (docReviewInput{Kind: "suggestion", Anchor: a, Proposal: new(string)}).validate(); err == nil {
		t.Fatal("accepted a cross-block suggestion")
	}
}
